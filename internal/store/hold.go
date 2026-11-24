package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const HoldInterval = 15 * time.Second

// HoldUnlimitedMinutes keeps polling until the setting is turned off.
const HoldUnlimitedMinutes = -1

// HoldUnlimitedSpan is the active window stored for unlimited holds.
const HoldUnlimitedSpan = 100 * 365 * 24 * time.Hour

func holdUntil(now time.Time, minutes int) time.Time {
	if minutes < 0 {
		return now.Add(HoldUnlimitedSpan)
	}
	return now.Add(time.Duration(minutes) * time.Minute)
}

type Hold struct {
	CarID   string
	User    string
	Started time.Time
	Until   time.Time
	Next    time.Time
	Minutes int
}

func (m *Memory) SetHoldMinutes(_ context.Context, user, carID string, minutes int, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if minutes == 0 {
		delete(m.holds, carID)
		return nil
	}
	if m.holds == nil {
		m.holds = make(map[string]Hold)
	}
	hold := m.holds[carID]
	if hold.Minutes == 0 {
		hold = Hold{CarID: carID, Started: now, Until: now, Next: now}
	}
	hold.User, hold.Minutes = user, minutes
	m.holds[carID] = hold
	return nil
}

func (m *Memory) ActivateHold(_ context.Context, carID string, now time.Time) (Hold, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hold := m.holds[carID]
	if hold.Minutes == 0 || hold.Until.After(now) {
		return Hold{}, nil
	}
	hold.Started = now
	hold.Until = holdUntil(now, hold.Minutes)
	hold.Next = now.Add(HoldInterval)
	m.holds[carID] = hold
	return hold, nil
}

func (m *Memory) HoldSettings(_ context.Context, carID string, now time.Time) (int, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hold := m.holds[carID]
	if hold.Until.After(now) {
		return hold.Minutes, hold.Until, nil
	}
	return hold.Minutes, time.Time{}, nil
}

func (m *Memory) ClaimHolds(_ context.Context, now, since time.Time) ([]Hold, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var due []Hold
	for id, hold := range m.holds {
		if !hold.Until.After(now) || hold.Next.After(now) {
			continue
		}
		if !hold.Next.Before(since) && now.Sub(hold.Next) < HoldInterval {
			due = append(due, hold)
		}
		hold.Next = hold.Started.Add(now.Sub(hold.Started).Truncate(HoldInterval) + HoldInterval)
		m.holds[id] = hold
	}
	return due, nil
}

func (p *PG) SetHoldMinutes(ctx context.Context, user, carID string, minutes int, now time.Time) error {
	if minutes == 0 {
		_, err := p.pool.Exec(ctx, `DELETE FROM vehicle_holds WHERE car_id = $1`, carID)
		return err
	}
	_, err := p.pool.Exec(ctx, `
		INSERT INTO vehicle_holds AS h (car_id, max_user_id, started_at, ends_at, next_at, minutes)
		VALUES ($1, $2, $3, $3, $3, $4)
		ON CONFLICT (car_id) DO UPDATE SET
			max_user_id = EXCLUDED.max_user_id,
			minutes = EXCLUDED.minutes,
			ends_at = CASE WHEN h.minutes = 0 THEN EXCLUDED.ends_at ELSE h.ends_at END`,
		carID, user, now, minutes)
	return err
}

func (p *PG) ActivateHold(ctx context.Context, carID string, now time.Time) (Hold, error) {
	var hold Hold
	err := p.pool.QueryRow(ctx, `
		UPDATE vehicle_holds
		SET started_at = $2,
			ends_at = CASE
				WHEN minutes < 0 THEN $2::timestamptz + ($4::double precision * interval '1 second')
				ELSE $2::timestamptz + minutes * interval '1 minute'
			END,
			next_at = $3
		WHERE car_id = $1 AND minutes <> 0 AND ends_at <= $2
		RETURNING car_id, max_user_id, started_at, ends_at`,
		carID, now, now.Add(HoldInterval), HoldUnlimitedSpan.Seconds()).
		Scan(&hold.CarID, &hold.User, &hold.Started, &hold.Until)
	if err == pgx.ErrNoRows {
		return Hold{}, nil
	}
	return hold, err
}

func (p *PG) HoldSettings(ctx context.Context, carID string, now time.Time) (int, time.Time, error) {
	var minutes int
	var until *time.Time
	err := p.pool.QueryRow(ctx, `
		SELECT minutes, CASE WHEN ends_at > $2 THEN ends_at END
		FROM vehicle_holds WHERE car_id = $1 AND minutes <> 0`, carID, now).Scan(&minutes, &until)
	if err == pgx.ErrNoRows {
		return 0, time.Time{}, nil
	}
	if until == nil {
		return minutes, time.Time{}, err
	}
	return minutes, *until, err
}

func (p *PG) ClaimHolds(ctx context.Context, now, since time.Time) ([]Hold, error) {
	rows, err := p.pool.Query(ctx, `
		WITH due AS (
			SELECT car_id, next_at FROM vehicle_holds
			WHERE minutes <> 0 AND next_at <= $1 AND ends_at > $1
			FOR UPDATE SKIP LOCKED
		), claimed AS (
			UPDATE vehicle_holds h
			SET next_at = h.started_at + (floor(extract(epoch FROM ($1::timestamptz - h.started_at)) / $3::double precision) + 1)
				* ($3 * interval '1 second')
			FROM due WHERE due.car_id = h.car_id
			RETURNING h.car_id, h.max_user_id, h.started_at, h.ends_at, due.next_at
		)
		SELECT * FROM claimed WHERE next_at >= $2 AND next_at > $1 - ($3 * interval '1 second')`,
		now, since, HoldInterval.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var holds []Hold
	for rows.Next() {
		var hold Hold
		if err := rows.Scan(&hold.CarID, &hold.User, &hold.Started, &hold.Until, &hold.Next); err != nil {
			return nil, err
		}
		holds = append(holds, hold)
	}
	return holds, rows.Err()
}
