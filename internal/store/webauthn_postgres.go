package store

import (
	"context"
	"time"
)

func (p *PG) SaveWebAuthnCred(ctx context.Context, cred WebAuthnCred) error {
	user, err := normalizeUser(cred.UserID)
	if err != nil {
		return err
	}
	device, err := normalizeDevice(cred.Device)
	if err != nil {
		return err
	}
	if cred.CredID == "" || len(cred.Data) == 0 {
		return ErrWebAuthn
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM webauthn_creds WHERE max_user_id = $1 AND device_id = $2`, user, device); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO webauthn_creds (cred_id, max_user_id, device_id, data, created_at)
		VALUES ($1, $2, $3, $4, $5)`, cred.CredID, user, device, cred.Data, time.Now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *PG) WebAuthnCreds(ctx context.Context, user, device string) ([]WebAuthnCred, error) {
	user, err := normalizeUser(user)
	if err != nil {
		return nil, err
	}
	device, err = normalizeDevice(device)
	if err != nil {
		return nil, err
	}
	rows, err := p.pool.Query(ctx, `
		SELECT cred_id, max_user_id, device_id, data, created_at
		FROM webauthn_creds WHERE max_user_id = $1 AND device_id = $2`, user, device)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WebAuthnCred, 0)
	for rows.Next() {
		var row WebAuthnCred
		if err := rows.Scan(&row.CredID, &row.UserID, &row.Device, &row.Data, &row.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (p *PG) DeleteWebAuthnCreds(ctx context.Context, user, device string) error {
	user, err := normalizeUser(user)
	if err != nil {
		return err
	}
	device, err = normalizeDevice(device)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `DELETE FROM webauthn_creds WHERE max_user_id = $1 AND device_id = $2`, user, device)
	return err
}

func (p *PG) HasWebAuthnCred(ctx context.Context, user, device string) (bool, error) {
	user, err := normalizeUser(user)
	if err != nil {
		return false, err
	}
	device, err = normalizeDevice(device)
	if err != nil {
		return false, err
	}
	var ok bool
	err = p.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM webauthn_creds WHERE max_user_id = $1 AND device_id = $2)`, user, device).Scan(&ok)
	return ok, err
}
