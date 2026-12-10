package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

type PushWatch struct {
	User, Car, Fingerprint string
}

func (p *PG) PutPush(ctx context.Context, user string, sub json.RawMessage) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO push_subscriptions VALUES ($1,$2)
		ON CONFLICT (user_id) DO UPDATE SET subscription=EXCLUDED.subscription`, user, sub)
	return err
}
func (p *PG) HasPush(ctx context.Context, user string) (bool, error) {
	var exists bool
	err := p.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM push_subscriptions WHERE user_id=$1)`, user).Scan(&exists)
	return exists, err
}
func (p *PG) DeletePush(ctx context.Context, user string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id=$1`, user)
	return err
}
func (p *PG) ArmOnlinePush(ctx context.Context, user, car string) error {
	tag, err := p.pool.Exec(ctx, `INSERT INTO push_online_watches(user_id,car_id,expires_at)
		SELECT m.max_user_id,m.car_id,now()+interval '24 hours'
		FROM members m JOIN push_subscriptions s ON s.user_id=m.max_user_id
		WHERE m.max_user_id=$1 AND m.car_id=$2
		ON CONFLICT (user_id,car_id) DO UPDATE SET expires_at=EXCLUDED.expires_at,next_attempt=now()`, user, car)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrBadCode
	}
	return err
}
func (p *PG) OnlinePushWatches(ctx context.Context) ([]PushWatch, error) {
	if _, err := p.pool.Exec(ctx, `DELETE FROM push_online_watches WHERE expires_at<=now()`); err != nil {
		return nil, err
	}
	rows, err := p.pool.Query(ctx, `SELECT w.user_id,w.car_id,c.fingerprint
		FROM push_online_watches w JOIN cars c ON c.id=w.car_id WHERE w.next_attempt<=now()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var watches []PushWatch
	for rows.Next() {
		var w PushWatch
		if err := rows.Scan(&w.User, &w.Car, &w.Fingerprint); err != nil {
			return nil, err
		}
		watches = append(watches, w)
	}
	return watches, rows.Err()
}
func (p *PG) LeaseOnlinePush(ctx context.Context, w PushWatch) (json.RawMessage, error) {
	var sub json.RawMessage
	err := p.pool.QueryRow(ctx, `UPDATE push_online_watches w SET next_attempt=now()+interval '1 minute' FROM push_subscriptions s
		WHERE w.user_id=$1 AND w.car_id=$2 AND s.user_id=w.user_id AND w.expires_at>now() AND w.next_attempt<=now()
		RETURNING s.subscription`, w.User, w.Car).Scan(&sub)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return sub, err
}

func (p *PG) FinishOnlinePush(ctx context.Context, w PushWatch) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM push_online_watches WHERE user_id=$1 AND car_id=$2`, w.User, w.Car)
	return err
}
