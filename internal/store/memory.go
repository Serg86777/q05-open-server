package store

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Memory is an in-process Store for tests.
type Memory struct {
	mu              sync.Mutex
	byFP            map[string]*memCar
	byID            map[string]*memCar
	cache           codeCache
	binds           map[string]Membership
	names           map[string]string
	pins            map[string]PinState
	cmds            []CommandLog
	sends           []CommandSend
	commandBarriers map[string]bool
	holds           map[string]Hold
	track           []TrackPoint
	power           []chargeRow
	webByID         map[string]*WebDevice
	webByKey        map[string]string
	webAuthn        map[string]WebAuthnCred
}

type memCar struct {
	id              string
	fp              string
	did             string
	model           string
	title           string
	seen            bool
	report          []byte
	reportAt        time.Time
	eventReceivedAt time.Time
}

func NewMemory() *Memory {
	return &Memory{
		byFP:     map[string]*memCar{},
		byID:     map[string]*memCar{},
		binds:    map[string]Membership{},
		webByID:  map[string]*WebDevice{},
		webByKey: map[string]string{},
	}
}

func (m *Memory) Enroll(_ context.Context, fingerprint string) (string, string, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return "", "", err
	}
	code, err := newID()
	if err != nil {
		return "", "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	carID := ""
	if car := m.byFP[fp]; car != nil {
		carID = car.id
	}
	carID, err = m.cache.put(fp, carID, code, time.Now())
	if err != nil {
		return "", "", err
	}
	return carID, code, nil
}

func (m *Memory) Lookup(_ context.Context, code string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cache.lookup(code, time.Now())
}

func (m *Memory) Pair(_ context.Context, code, maxUserID string) (string, string, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return "", "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	carID, fp, err := m.cache.take(code, time.Now())
	if err != nil {
		return "", "", err
	}
	car := m.byFP[fp]
	if car == nil {
		car = &memCar{id: carID, fp: fp}
		m.byFP[fp] = car
		m.byID[carID] = car
	}
	for key, member := range m.binds {
		if member.CarID == car.id && strings.HasPrefix(key, "telegram:") != strings.HasPrefix(user, "telegram:") {
			return "", "", ErrTaken
		}
	}
	m.binds[user+"\x00"+car.id] = Membership{CarID: car.id, Role: "owner", Fingerprint: fp}
	return car.id, fp, nil
}

func (m *Memory) Adopt(_ context.Context, fingerprint, maxUserID string) (string, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return "", err
	}
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byFP[fp]
	if car == nil {
		id, err := newID()
		if err != nil {
			return "", err
		}
		car = &memCar{id: id, fp: fp}
		m.byFP[fp] = car
		m.byID[id] = car
	}
	for key, row := range m.binds {
		if row.Fingerprint == fp && !strings.HasPrefix(key, user+"\x00") {
			return "", ErrTaken
		}
	}
	m.binds[user+"\x00"+car.id] = Membership{CarID: car.id, Role: "owner", Fingerprint: fp}
	return car.id, nil
}

func (m *Memory) Confirmed(_ context.Context, fingerprint string) (bool, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.binds {
		if row.Fingerprint == fp {
			return true, nil
		}
	}
	return false, nil
}

func (m *Memory) Owns(_ context.Context, maxUserID, carID string) (bool, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.binds[user+"\x00"+carID]
	return ok, nil
}

func (m *Memory) Cars(_ context.Context, maxUserID string) ([]Membership, error) {
	user, err := normalizeUser(maxUserID)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	prefix := user + "\x00"
	var out []Membership
	for key, row := range m.binds {
		if strings.HasPrefix(key, prefix) {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *Memory) Touch(_ context.Context, fingerprint, did string) (string, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byFP[fp]
	if car == nil {
		id, err := newID()
		if err != nil {
			return "", err
		}
		car = &memCar{id: id, fp: fp}
		m.byFP[fp] = car
		m.byID[id] = car
	}
	if did == "" || car.did == did {
		return car.id, nil
	}
	if car.did != "" {
		return "", ErrDID
	}
	for _, other := range m.byID {
		if other.did != did || other.id == car.id {
			continue
		}
		if !sameOwner(m.binds, car.id, other.id) {
			return "", ErrDID
		}
		other.did = ""
	}
	car.did = did
	return car.id, nil
}

func sameOwner(binds map[string]Membership, a, b string) bool {
	users := map[string]bool{}
	for key, row := range binds {
		if row.CarID != a {
			continue
		}
		user, _, _ := strings.Cut(key, "\x00")
		users[user] = true
	}
	for key, row := range binds {
		if row.CarID != b {
			continue
		}
		user, _, _ := strings.Cut(key, "\x00")
		if users[user] {
			return true
		}
	}
	return false
}

func (m *Memory) MarkSeen(_ context.Context, fingerprint string) error {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if car := m.byFP[fp]; car != nil {
		car.seen = true
	}
	return nil
}

func (m *Memory) Seen(_ context.Context, fingerprint string) (bool, error) {
	fp, err := normalizeFP(fingerprint)
	if err != nil {
		return false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byFP[fp]
	return car != nil && car.seen, nil
}

func (m *Memory) Fingerprint(_ context.Context, carID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byID[carID]
	if car == nil {
		return "", nil
	}
	return car.fp, nil
}

func (m *Memory) Model(_ context.Context, carID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byID[carID]
	if car == nil {
		return "", nil
	}
	return car.model, nil
}

func (m *Memory) SetModel(_ context.Context, carID, model string) error {
	model = strings.ToLower(strings.TrimSpace(model))
	if carID == "" || model == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byID[carID]
	if car == nil {
		return nil
	}
	car.model = model
	return nil
}

func (m *Memory) Title(_ context.Context, carID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byID[carID]
	if car == nil {
		return "", nil
	}
	return car.title, nil
}

func (m *Memory) SetTitle(_ context.Context, carID, title string) error {
	if !ValidTitle(title) {
		return ErrTitle
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	car := m.byID[carID]
	if car == nil {
		return nil
	}
	car.title = title
	return nil
}

// Expire is a test hook.
func (m *Memory) Expire(code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cache.expire(code)
}
