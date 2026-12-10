package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// PinState is the account password and the lock that follows wrong tries.
type PinState struct {
	Hash      string
	Enabled   bool
	Skip      time.Duration
	Fails     int
	LockUntil time.Time
	Step      int
}

func (m *Memory) LoadPin(_ context.Context, maxUserID string) (PinState, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return PinState{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pins == nil {
		return PinState{}, nil
	}
	return m.pins[user], nil
}

func (m *Memory) SavePin(_ context.Context, maxUserID string, state PinState) error {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pins == nil {
		m.pins = map[string]PinState{}
	}
	m.pins[user] = state
	return nil
}

func (m *Memory) Release(_ context.Context, maxUserID, carID string) error {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.binds[user+"\x00"+carID]; !ok {
		return ErrBadCode
	}
	delete(m.binds, user+"\x00"+carID)
	if m.holds[carID].User == user {
		delete(m.holds, carID)
	}
	return nil
}

func (p *PG) LoadPin(ctx context.Context, maxUserID string) (PinState, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return PinState{}, err
	}
	var (
		state PinState
		skip  int
		until *time.Time
	)
	err = p.pool.QueryRow(ctx, `
		SELECT pin_hash, enabled, skip_seconds, fails, lock_until, lock_step
		FROM pins WHERE max_user_id = $1`, user).Scan(&state.Hash, &state.Enabled, &skip, &state.Fails, &until, &state.Step)
	if errors.Is(err, pgx.ErrNoRows) {
		return PinState{}, nil
	}
	if err != nil {
		return PinState{}, err
	}
	state.Skip = time.Duration(skip) * time.Second
	if until != nil {
		state.LockUntil = until.UTC()
	}
	return state, nil
}

func (p *PG) SavePin(ctx context.Context, maxUserID string, state PinState) error {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return err
	}
	var until any
	if !state.LockUntil.IsZero() {
		until = state.LockUntil.UTC()
	}
	_, err = p.pool.Exec(ctx, `
		INSERT INTO pins (max_user_id, pin_hash, enabled, skip_seconds, fails, lock_until, lock_step)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (max_user_id) DO UPDATE SET
			pin_hash = EXCLUDED.pin_hash,
			enabled = EXCLUDED.enabled,
			skip_seconds = EXCLUDED.skip_seconds,
			fails = EXCLUDED.fails,
			lock_until = EXCLUDED.lock_until,
			lock_step = EXCLUDED.lock_step`,
		user, state.Hash, state.Enabled, int(state.Skip/time.Second), state.Fails, until, state.Step)
	return err
}

func (p *PG) Release(ctx context.Context, maxUserID, carID string) error {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var role string
	err = tx.QueryRow(ctx, `DELETE FROM members WHERE max_user_id=$1 AND car_id=$2 RETURNING role`, user, carID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBadCode
	}
	if err != nil {
		return err
	}
	if role == "owner" {
		if _, err = tx.Exec(ctx, `DELETE FROM members WHERE car_id=$1 AND role='guest'
			AND NOT EXISTS(SELECT 1 FROM members WHERE car_id=$1 AND role='owner')`, carID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
