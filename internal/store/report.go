package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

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
	merged, err := mergeReport(raw, patch)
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
	merged, err := mergeReport(car.report, patch)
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

func mergeReport(prev []byte, patch map[string]any) ([]byte, error) {
	base := map[string]any{}
	if len(prev) > 0 && json.Unmarshal(prev, &base) != nil {
		base = map[string]any{}
	}
	for key, value := range patch {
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
	return json.Marshal(base)
}
