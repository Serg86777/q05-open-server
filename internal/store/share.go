package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/jackc/pgx/v5"
)

const SharePrefix = "share-"

func shareHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func (p *PG) CreateShare(ctx context.Context, user, car string) (string, error) {
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	code := SharePrefix + hex.EncodeToString(key)
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if err = lockShareOwner(ctx, tx, user, car); err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `INSERT INTO access_invites (car_id, owner_id, code_hash, expires_at)
		VALUES ($1,$2,$3,now()+interval '5 minutes')
		ON CONFLICT (car_id) DO UPDATE SET owner_id=EXCLUDED.owner_id,
		code_hash=EXCLUDED.code_hash, expires_at=EXCLUDED.expires_at`, car, user, shareHash(code))
	if err != nil {
		return "", err
	}
	return code, tx.Commit(ctx)
}

func lockShareOwner(ctx context.Context, tx pgx.Tx, user, car string) error {
	var id string
	err := tx.QueryRow(ctx, `SELECT car_id FROM members
		WHERE car_id=$1 AND max_user_id=$2 AND role='owner' FOR UPDATE`, car, user).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBadCode
	}
	return err
}

func (p *PG) AcceptShare(ctx context.Context, user, code string) (string, error) {
	if len(code) != len(SharePrefix)+48 {
		return "", ErrBadCode
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var car, owner string
	hash := shareHash(code)
	err = tx.QueryRow(ctx, `SELECT car_id, owner_id FROM access_invites
		WHERE code_hash=$1 AND expires_at>now()`, hash).Scan(&car, &owner)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner == user) {
		return "", ErrBadCode
	}
	if err != nil {
		return "", err
	}
	if err = lockShareOwner(ctx, tx, owner, car); err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM access_invites
		WHERE car_id=$1 AND code_hash=$2 AND expires_at>clock_timestamp()`, car, hash)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrBadCode
	}
	_, err = tx.Exec(ctx, `INSERT INTO members(max_user_id,car_id,role)
		VALUES($1,$2,'guest') ON CONFLICT DO NOTHING`, user, car)
	if err != nil {
		return "", err
	}
	return car, tx.Commit(ctx)
}

func (p *PG) RevokeShares(ctx context.Context, user, car string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockShareOwner(ctx, tx, user, car); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM access_invites WHERE car_id=$1`, car); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM members WHERE car_id=$1 AND role='guest'`, car); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
