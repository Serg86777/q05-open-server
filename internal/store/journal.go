package store

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type chargeRow struct {
	carID string
	start time.Time
	end   *time.Time
	kind  string
	soc0  *float64
	soc1  *float64
	pMin  float64
	pMax  float64
	pSum  float64
	pN    int
	lat   *float64
	lng   *float64
}

func (p *PG) RememberName(ctx context.Context, maxUserID, name string) error {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return nil
	}
	name = cleanName(name)
	_, err = p.pool.Exec(ctx, `
		INSERT INTO people (max_user_id, name) VALUES ($1, $2)
		ON CONFLICT (max_user_id) DO UPDATE SET name = CASE WHEN $2 = '' THEN people.name ELSE $2 END`, user, name)
	return err
}

func (p *PG) PersonName(ctx context.Context, maxUserID string) (string, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return "", nil
	}
	var name string
	err = p.pool.QueryRow(ctx, `SELECT name FROM people WHERE max_user_id = $1`, user).Scan(&name)
	if err != nil {
		return "", nil
	}
	return name, nil
}

func (p *PG) LogCommand(ctx context.Context, row CommandLog) error {
	user, err := normalizeUser(row.UserID)
	if err != nil || row.CarID == "" || row.Code == "" {
		return nil
	}
	_, err = p.pool.Exec(ctx, `
		INSERT INTO command_log (car_id, max_user_id, name, code, label, at)
		VALUES ($1, $2, $3, $4, $5, $6)`, row.CarID, user, cleanName(row.Name), row.Code, row.Label, row.At.UTC())
	return err
}

func (p *PG) Commands(ctx context.Context, carID string, limit int) ([]CommandLog, error) {
	if limit < 1 || limit > 50 {
		limit = 50
	}
	rows, err := p.pool.Query(ctx, `
		SELECT COALESCE(action_id, ''), max_user_id, name, code, label, at, status, COALESCE(updated_at, at), expected, finished, late
		FROM command_log WHERE car_id = $1
		ORDER BY at DESC LIMIT $2`, carID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CommandLog
	for rows.Next() {
		var row CommandLog
		row.CarID = carID
		if err := rows.Scan(&row.ID, &row.UserID, &row.Name, &row.Code, &row.Label, &row.At, &row.Status, &row.UpdatedAt, &row.Expected, &row.Finished, &row.Late); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *PG) MembersOf(ctx context.Context, carID string) ([]Member, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT m.max_user_id, COALESCE(p.name, ''), m.created_at
		FROM members m
		LEFT JOIN people p ON p.max_user_id = m.max_user_id
		WHERE m.car_id = $1
		ORDER BY m.created_at`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var row Member
		if err := rows.Scan(&row.UserID, &row.Name, &row.Since); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *PG) AddTrack(ctx context.Context, row TrackPoint) error {
	if row.CarID == "" {
		return nil
	}
	_, err := p.pool.Exec(ctx, `
		INSERT INTO gps_log (car_id, at, lat, lng, soc, odometer_km, speed_kmh)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		row.CarID, row.At.UTC(), row.Lat, row.Lng, row.SOC, row.OdometerKm, row.Speed)
	return err
}

func (p *PG) Tracks(ctx context.Context, carID string, from, to time.Time) ([]TrackPoint, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT at, lat, lng, soc, odometer_km, speed_kmh
		FROM gps_log
		WHERE car_id = $1 AND at >= $2 AND at < $3
		ORDER BY at
		LIMIT 5000`, carID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrackPoint
	for rows.Next() {
		var row TrackPoint
		row.CarID = carID
		if err := rows.Scan(&row.At, &row.Lat, &row.Lng, &row.SOC, &row.OdometerKm, &row.Speed); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *PG) NoteCharge(ctx context.Context, note ChargeNote) error {
	if note.CarID == "" {
		return nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var (
		id         int64
		kind       string
		pMin, pMax *float64
		pSum       float64
		pN         int
		found      bool
	)
	err = tx.QueryRow(ctx, `
		SELECT id, kind, power_min, power_max, power_sum, power_n
		FROM charge_log
		WHERE car_id = $1 AND ended_at IS NULL
		ORDER BY id DESC LIMIT 1`, note.CarID).Scan(&id, &kind, &pMin, &pMax, &pSum, &pN)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	found = err == nil
	if !found {
		if !note.On {
			return nil
		}
		minV, maxV, sum, n := powerSeed(note.PowerKW)
		_, err = tx.Exec(ctx, `
			INSERT INTO charge_log (car_id, started_at, kind, soc_start, soc_end, power_min, power_max, power_sum, power_n, lat, lng)
			VALUES ($1, $2, $3, $4, $4, $5, $6, $7, $8, $9, $10)`,
			note.CarID, note.At.UTC(), note.Kind, note.SOC, minV, maxV, sum, n, note.Lat, note.Lng)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if !note.On {
		_, err = tx.Exec(ctx, `UPDATE charge_log SET ended_at = $2, soc_end = COALESCE($3, soc_end) WHERE id = $1`, id, note.At.UTC(), note.SOC)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if note.Kind == "DC" {
		kind = "DC"
	} else if kind == "" {
		kind = note.Kind
	}
	minV, maxV, sum, n := foldPower(pMin, pMax, pSum, pN, note.PowerKW)
	_, err = tx.Exec(ctx, `
		UPDATE charge_log
		SET kind = $2, soc_end = COALESCE($3, soc_end), power_min = $4, power_max = $5, power_sum = $6, power_n = $7
		WHERE id = $1`, id, kind, note.SOC, minV, maxV, sum, n)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *PG) Charges(ctx context.Context, carID string, from, to time.Time) ([]ChargeSession, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT started_at, ended_at, kind, soc_start, soc_end, power_min, power_max, power_sum, power_n, lat, lng
		FROM charge_log
		WHERE car_id = $1 AND started_at >= $2 AND started_at < $3
		ORDER BY started_at DESC
		LIMIT 200`, carID, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChargeSession
	for rows.Next() {
		var (
			row        ChargeSession
			sum        float64
			n          int
			minV, maxV *float64
		)
		if err := rows.Scan(&row.Start, &row.End, &row.Kind, &row.SOCStart, &row.SOCEnd, &minV, &maxV, &sum, &n, &row.Lat, &row.Lng); err != nil {
			return nil, err
		}
		row.PowerMin, row.PowerMax, row.PowerAvg = powerView(minV, maxV, sum, n)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (m *Memory) RememberName(_ context.Context, maxUserID, name string) error {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.names == nil {
		m.names = map[string]string{}
	}
	if clean := cleanName(name); clean != "" || m.names[user] == "" {
		if clean != "" {
			m.names[user] = clean
		}
	}
	return nil
}

func (m *Memory) PersonName(_ context.Context, maxUserID string) (string, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return "", nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.names[user], nil
}

func (m *Memory) LogCommand(_ context.Context, row CommandLog) error {
	user, err := normalizeUser(row.UserID)
	if err != nil || row.CarID == "" || row.Code == "" {
		return nil
	}
	row.UserID = user
	row.Name = cleanName(row.Name)
	row.At = row.At.UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cmds = append(m.cmds, row)
	return nil
}

func (m *Memory) Commands(_ context.Context, carID string, limit int) ([]CommandLog, error) {
	if limit < 1 || limit > 50 {
		limit = 50
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []CommandLog
	for i := len(m.cmds) - 1; i >= 0 && len(out) < limit; i-- {
		if m.cmds[i].CarID == carID {
			out = append(out, m.cmds[i])
		}
	}
	return out, nil
}

func (m *Memory) MembersOf(_ context.Context, carID string) ([]Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Member
	for key, row := range m.binds {
		if row.CarID != carID {
			continue
		}
		user, _, _ := strings.Cut(key, "\x00")
		out = append(out, Member{UserID: user, Name: m.names[user]})
	}
	return out, nil
}

func (m *Memory) AddTrack(_ context.Context, row TrackPoint) error {
	if row.CarID == "" {
		return nil
	}
	row.At = row.At.UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.track = append(m.track, row)
	return nil
}

func (m *Memory) Tracks(_ context.Context, carID string, from, to time.Time) ([]TrackPoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []TrackPoint
	for _, row := range m.track {
		if row.CarID == carID && !row.At.Before(from) && row.At.Before(to) {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *Memory) NoteCharge(_ context.Context, note ChargeNote) error {
	if note.CarID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	open := -1
	for i := range m.power {
		if m.power[i].carID == note.CarID && m.power[i].end == nil {
			open = i
		}
	}
	if open < 0 {
		if !note.On {
			return nil
		}
		row := chargeRow{carID: note.CarID, start: note.At.UTC(), kind: note.Kind, soc0: note.SOC, soc1: note.SOC, lat: note.Lat, lng: note.Lng}
		if note.PowerKW != nil {
			row.pMin, row.pMax, row.pSum, row.pN = *note.PowerKW, *note.PowerKW, *note.PowerKW, 1
		}
		m.power = append(m.power, row)
		return nil
	}
	row := &m.power[open]
	if !note.On {
		at := note.At.UTC()
		row.end = &at
		if note.SOC != nil {
			row.soc1 = note.SOC
		}
		return nil
	}
	if note.Kind == "DC" || row.kind == "" {
		row.kind = note.Kind
	}
	if note.SOC != nil {
		row.soc1 = note.SOC
	}
	if note.PowerKW != nil {
		if row.pN == 0 || *note.PowerKW < row.pMin {
			row.pMin = *note.PowerKW
		}
		if *note.PowerKW > row.pMax {
			row.pMax = *note.PowerKW
		}
		row.pSum += *note.PowerKW
		row.pN++
	}
	return nil
}

func (m *Memory) Charges(_ context.Context, carID string, from, to time.Time) ([]ChargeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ChargeSession
	for i := len(m.power) - 1; i >= 0; i-- {
		row := m.power[i]
		if row.carID != carID || row.start.Before(from) || !row.start.Before(to) {
			continue
		}
		item := ChargeSession{Start: row.start, End: row.end, Kind: row.kind, SOCStart: row.soc0, SOCEnd: row.soc1, Lat: row.lat, Lng: row.lng}
		if row.pN > 0 {
			minV, maxV := row.pMin, row.pMax
			avg := row.pSum / float64(row.pN)
			item.PowerMin, item.PowerMax, item.PowerAvg = &minV, &maxV, &avg
		}
		out = append(out, item)
	}
	return out, nil
}

func cleanName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > 80 {
		name = name[:80]
	}
	return strings.ReplaceAll(name, "\n", " ")
}

func powerSeed(power *float64) (*float64, *float64, float64, int) {
	if power == nil {
		return nil, nil, 0, 0
	}
	return power, power, *power, 1
}

func foldPower(minV, maxV *float64, sum float64, n int, power *float64) (*float64, *float64, float64, int) {
	if power == nil {
		return minV, maxV, sum, n
	}
	value := *power
	low, high := value, value
	if minV != nil {
		low = *minV
	}
	if maxV != nil {
		high = *maxV
	}
	if value < low {
		low = value
	}
	if value > high {
		high = value
	}
	return &low, &high, sum + value, n + 1
}

func powerView(minV, maxV *float64, sum float64, n int) (*float64, *float64, *float64) {
	if n < 1 {
		return nil, nil, nil
	}
	avg := sum / float64(n)
	return minV, maxV, &avg
}
