package store

import (
	"errors"
	"strings"
	"time"
)

// WebAuthnCred is one platform authenticator bound to a user and device.
type WebAuthnCred struct {
	UserID    string
	Device    string
	CredID    string
	Data      []byte
	CreatedAt time.Time
}

var ErrWebAuthn = errors.New("биометрия")

func normalizeDevice(id string) (string, error) {
	id = strings.TrimSpace(id)
	if len(id) < 8 || len(id) > 64 {
		return "", ErrWebAuthn
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return "", ErrWebAuthn
		}
	}
	return id, nil
}
