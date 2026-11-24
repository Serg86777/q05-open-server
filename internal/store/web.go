package store

import (
	"errors"
	"strings"
	"time"
)

// WebDevice is one browser installation bound by a public key.
type WebDevice struct {
	ID           string
	PubKey       string
	Challenge    string
	ChallengeExp time.Time
	CreatedAt    time.Time
	LastSeen     time.Time
}

var (
	// ErrWebDevice means the device id or public key is unknown.
	ErrWebDevice = errors.New("устройство")
	// ErrWebPubKey means the submitted public key is not acceptable.
	ErrWebPubKey = errors.New("ключ")
)

func normalizeWebPubKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" || len(key) < 80 || len(key) > 512 {
		return "", ErrWebPubKey
	}
	for _, r := range key {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '+' && r != '/' && r != '=' {
			return "", ErrWebPubKey
		}
	}
	return key, nil
}
