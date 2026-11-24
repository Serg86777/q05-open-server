package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p *PG) RegisterWebDevice(ctx context.Context, pubkey string, now time.Time) (WebDevice, error) {
	key, err := normalizeWebPubKey(pubkey)
	if err != nil {
		return WebDevice{}, err
	}
	var dev WebDevice
	err = p.pool.QueryRow(ctx, `
		SELECT id, pubkey, challenge, challenge_exp, created_at, last_seen
		FROM web_devices WHERE pubkey = $1`, key).Scan(
		&dev.ID, &dev.PubKey, &dev.Challenge, &dev.ChallengeExp, &dev.CreatedAt, &dev.LastSeen,
	)
	if err == nil {
		_, _ = p.pool.Exec(ctx, `UPDATE web_devices SET last_seen = $2 WHERE id = $1`, dev.ID, now)
		dev.LastSeen = now
		return dev, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return WebDevice{}, err
	}
	id, err := newID()
	if err != nil {
		return WebDevice{}, err
	}
	_, err = p.pool.Exec(ctx, `
		INSERT INTO web_devices (id, pubkey, created_at, last_seen)
		VALUES ($1, $2, $3, $3)`, id, key, now)
	if err != nil {
		return WebDevice{}, err
	}
	return WebDevice{ID: id, PubKey: key, CreatedAt: now, LastSeen: now}, nil
}

func (p *PG) WebDevice(ctx context.Context, id string) (WebDevice, error) {
	var dev WebDevice
	err := p.pool.QueryRow(ctx, `
		SELECT id, pubkey, challenge, challenge_exp, created_at, last_seen
		FROM web_devices WHERE id = $1`, id).Scan(
		&dev.ID, &dev.PubKey, &dev.Challenge, &dev.ChallengeExp, &dev.CreatedAt, &dev.LastSeen,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return WebDevice{}, ErrWebDevice
	}
	if err != nil {
		return WebDevice{}, err
	}
	return dev, nil
}

func (p *PG) SetWebChallenge(ctx context.Context, id, challenge string, exp time.Time) error {
	tag, err := p.pool.Exec(ctx, `
		UPDATE web_devices SET challenge = $2, challenge_exp = $3 WHERE id = $1`, id, challenge, exp)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrWebDevice
	}
	return nil
}

func (p *PG) TouchWebDevice(ctx context.Context, id string, now time.Time) error {
	tag, err := p.pool.Exec(ctx, `UPDATE web_devices SET last_seen = $2 WHERE id = $1`, id, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrWebDevice
	}
	return nil
}
