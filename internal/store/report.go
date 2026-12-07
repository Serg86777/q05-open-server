package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p *PG) SaveEventReceived(ctx context.Context, fingerprint string, at time.Time) error {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `UPDATE cars SET event_received_at = GREATEST(event_received_at, $2) WHERE fingerprint = $1`, fp, at.UTC())
	return err
}

func (p *PG) EventReceived(ctx context.Context, carID string) (time.Time, error) {
	var at *time.Time
	err := p.pool.QueryRow(ctx, `SELECT event_received_at FROM cars WHERE id = $1`, carID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && at == nil {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return at.UTC(), nil
}

func (m *Memory) SaveEventReceived(_ context.Context, fingerprint string, at time.Time) error {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if car := m.byFP[fp]; car != nil && at.After(car.eventReceivedAt) {
		car.eventReceivedAt = at.UTC()
	}
	return nil
}

func (m *Memory) EventReceived(_ context.Context, carID string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if car := m.byID[carID]; car != nil {
		return car.eventReceivedAt, nil
	}
	return time.Time{}, nil
}

func (p *PG) SaveReport(ctx context.Context, fingerprint string, patch map[string]any, at time.Time) error {
	fp, err := normalizeFP(fingerprint)
	if err != nil || len(patch) == 0 {
		return nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var prev *[]byte
	err = tx.QueryRow(ctx, `SELECT report FROM cars WHERE fingerprint = $1 FOR UPDATE`, fp).Scan(&prev)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var raw []byte
	if prev != nil {
		raw = *prev
	}
	merged, err := mergeReport(raw, patch, at)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE cars SET report = $2, report_at = $3 WHERE fingerprint = $1`, fp, merged, at.UTC()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *PG) Report(ctx context.Context, carID string) (map[string]any, time.Time, error) {
	var raw *[]byte
	var at *time.Time
	err := p.pool.QueryRow(ctx, `SELECT report, report_at FROM cars WHERE id = $1`, carID).Scan(&raw, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	var body []byte
	if raw != nil {
		body = *raw
	}
	return decodeReport(body, at)
}

func (m *Memory) SaveReport(_ context.Context, fingerprint string, patch map[string]any, at time.Time) error {
	fp, err := normalizeFP(fingerprint)
	if err != nil || len(patch) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byFP[fp]
	if car == nil {
		return nil
	}
	merged, err := mergeReport(car.report, patch, at)
	if err != nil {
		return err
	}
	car.report = merged
	car.reportAt = at.UTC()
	return nil
}

func (m *Memory) Report(_ context.Context, carID string) (map[string]any, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byID[carID]
	if car == nil || car.reportAt.IsZero() && len(car.report) == 0 {
		return nil, time.Time{}, nil
	}
	var stamp *time.Time
	if !car.reportAt.IsZero() {
		stamp = &car.reportAt
	}
	return decodeReport(car.report, stamp)
}

func decodeReport(raw []byte, at *time.Time) (map[string]any, time.Time, error) {
	var when time.Time
	if at != nil {
		when = at.UTC()
	}
	if len(raw) == 0 {
		return nil, when, nil
	}
	var state map[string]any
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, time.Time{}, err
	}
	return state, when, nil
}

func mergeReport(prev []byte, patch map[string]any, at time.Time) ([]byte, error) {
	base := map[string]any{}
	if len(prev) > 0 && json.Unmarshal(prev, &base) != nil {
		base = map[string]any{}
	}
	times, _ := base["state_changed_at"].(map[string]any)
	if times == nil {
		times = map[string]any{}
	}
	stamp := func(path string, previous, next any, exists bool) {
		if next == nil {
			return
		}
		before, err1 := json.Marshal(previous)
		after, err2 := json.Marshal(next)
		if err1 == nil && err2 == nil && (!exists || !bytes.Equal(before, after)) {
			times[path] = at.UTC().Format(time.RFC3339)
		}
	}
	for _, key := range []string{"ignition_on", "power_off", "climate_on", "trunk_open", "hood_open", "high_beam", "low_beam", "rear_defrost"} {
		if value, ok := patch[key]; ok {
			old, exists := base[key]
			stamp(key, old, value, exists)
		}
	}
	for _, key := range []string{"doors", "windows", "tyre_warnings"} {
		group, _ := patch[key].(map[string]any)
		oldGroup, _ := base[key].(map[string]any)
		for inner, value := range group {
			old, exists := oldGroup[inner]
			stamp(key+"."+inner, old, value, exists)
		}
	}
	for key, value := range patch {
		if key == "climate_set" && value == nil && base[key] != nil {
			// A placeholder from an inactive HVAC must not discard the last setpoint.
			continue
		}
		group, ok := value.(map[string]any)
		if !ok {
			base[key] = value
			continue
		}
		dst, _ := base[key].(map[string]any)
		if dst == nil {
			dst = map[string]any{}
		}
		for innerKey, inner := range group {
			if inner != nil {
				dst[innerKey] = inner
			}
		}
		base[key] = dst
	}
	if len(times) > 0 {
		base["state_changed_at"] = times
	}
	return json.Marshal(base)
}
