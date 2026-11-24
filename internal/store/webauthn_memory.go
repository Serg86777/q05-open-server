package store

import (
	"context"
	"time"
)

func (m *Memory) SaveWebAuthnCred(_ context.Context, cred WebAuthnCred) error {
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
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.webAuthn == nil {
		m.webAuthn = map[string]WebAuthnCred{}
	}
	for id, row := range m.webAuthn {
		if row.UserID == user && row.Device == device {
			delete(m.webAuthn, id)
		}
	}
	cred.UserID = user
	cred.Device = device
	if cred.CreatedAt.IsZero() {
		cred.CreatedAt = time.Now()
	}
	m.webAuthn[cred.CredID] = cred
	return nil
}

func (m *Memory) WebAuthnCreds(_ context.Context, user, device string) ([]WebAuthnCred, error) {
	user, err := normalizeUser(user)
	if err != nil {
		return nil, err
	}
	device, err = normalizeDevice(device)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]WebAuthnCred, 0)
	for _, row := range m.webAuthn {
		if row.UserID == user && row.Device == device {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *Memory) DeleteWebAuthnCreds(_ context.Context, user, device string) error {
	user, err := normalizeUser(user)
	if err != nil {
		return err
	}
	device, err = normalizeDevice(device)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, row := range m.webAuthn {
		if row.UserID == user && row.Device == device {
			delete(m.webAuthn, id)
		}
	}
	return nil
}

func (m *Memory) HasWebAuthnCred(ctx context.Context, user, device string) (bool, error) {
	rows, err := m.WebAuthnCreds(ctx, user, device)
	return len(rows) > 0, err
}
