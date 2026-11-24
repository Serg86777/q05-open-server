package store

import (
	"context"
	"strings"
	"time"
)

func (m *Memory) RegisterWebDevice(_ context.Context, pubkey string, now time.Time) (WebDevice, error) {
	key, err := normalizeWebPubKey(pubkey)
	if err != nil {
		return WebDevice{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if id := m.webByKey[key]; id != "" {
		dev := m.webByID[id]
		dev.LastSeen = now
		return *dev, nil
	}
	id, err := newID()
	if err != nil {
		return WebDevice{}, err
	}
	dev := &WebDevice{
		ID:        id,
		PubKey:    key,
		CreatedAt: now,
		LastSeen:  now,
	}
	m.webByID[id] = dev
	m.webByKey[key] = id
	return *dev, nil
}

func (m *Memory) WebDevice(_ context.Context, id string) (WebDevice, error) {
	id = strings.TrimSpace(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	dev := m.webByID[id]
	if dev == nil {
		return WebDevice{}, ErrWebDevice
	}
	return *dev, nil
}

func (m *Memory) SetWebChallenge(_ context.Context, id, challenge string, exp time.Time) error {
	id = strings.TrimSpace(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	dev := m.webByID[id]
	if dev == nil {
		return ErrWebDevice
	}
	dev.Challenge = challenge
	dev.ChallengeExp = exp
	return nil
}

func (m *Memory) TouchWebDevice(_ context.Context, id string, now time.Time) error {
	id = strings.TrimSpace(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	dev := m.webByID[id]
	if dev == nil {
		return ErrWebDevice
	}
	dev.LastSeen = now
	return nil
}
