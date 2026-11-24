// Package store keeps cars, one-time pair codes, and who may see a car.
// A fingerprint is the SHA-256 of the car certificate. The private key stays
// on the car.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const pairTTL = 10 * time.Minute
const maxPending = 10000

type pending struct {
	carID   string
	fp      string
	expires time.Time
}

// codeCache holds enrollments until a person confirms them.
// Expired rows are dropped on the next read, so a restart or a quiet
// minute clears them without touching the database.
type codeCache struct {
	code map[string]*pending
	fp   stringMap
}

type stringMap map[string]string

func (c *codeCache) prune(now time.Time) {
	for hash, row := range c.code {
		if now.After(row.expires) {
			if c.fp[row.fp] == hash {
				delete(c.fp, row.fp)
			}
			delete(c.code, hash)
		}
	}
}

func (c *codeCache) put(fp, carID, code string, now time.Time) (string, error) {
	if c.code == nil {
		c.code = map[string]*pending{}
		c.fp = stringMap{}
	}
	c.prune(now)
	if hash := c.fp[fp]; hash != "" {
		if carID == "" {
			if row := c.code[hash]; row != nil {
				carID = row.carID
			}
		}
		delete(c.code, hash)
		delete(c.fp, fp)
	}
	if carID == "" {
		var err error
		carID, err = newID()
		if err != nil {
			return "", err
		}
	}
	if len(c.code) >= maxPending {
		return "", errTooMany
	}
	hash := codeHash(code)
	c.code[hash] = &pending{carID: carID, fp: fp, expires: now.Add(pairTTL)}
	c.fp[fp] = hash
	return carID, nil
}

func (c *codeCache) lookup(code string, now time.Time) (string, string, error) {
	c.prune(now)
	hash := codeHash(code)
	row := c.code[hash]
	if row == nil || now.After(row.expires) {
		if row != nil {
			if c.fp[row.fp] == hash {
				delete(c.fp, row.fp)
			}
			delete(c.code, hash)
		}
		return "", "", ErrBadCode
	}
	return row.carID, row.fp, nil
}

func (c *codeCache) take(code string, now time.Time) (string, string, error) {
	carID, fp, err := c.lookup(code, now)
	if err != nil {
		return "", "", err
	}
	hash := codeHash(code)
	if c.fp[fp] == hash {
		delete(c.fp, fp)
	}
	delete(c.code, hash)
	return carID, fp, nil
}

func (c *codeCache) expire(code string) {
	if row := c.code[codeHash(code)]; row != nil {
		row.expires = time.Now().Add(-time.Second)
	}
}

var (
	// ErrBadCode is an unknown, used, or expired pair code.
	ErrBadCode = errors.New("код недействителен")
	// ErrDID means this certificate and the device id no longer match.
	ErrDID = errors.New("сертификат уже закреплён за другим идентификатором")
	// ErrTaken means another person already confirmed this car.
	ErrTaken = errors.New("машина уже привязана")
	// ErrTitle means a car name is empty, too long, or not only letters and digits.
	ErrTitle   = errors.New("имя")
	errTooMany = errors.New("слишком много кодов")
)

// Membership is one person allowed to see one car.
type Membership struct {
	CarID       string
	Role        string
	Fingerprint string
}

// Store is the production database. Memory is the stand-in used by tests.
type Store interface {
	SetHoldMinutes(ctx context.Context, user, carID string, minutes int, now time.Time) error
	ActivateHold(ctx context.Context, carID string, now time.Time) (Hold, error)
	HoldSettings(ctx context.Context, carID string, now time.Time) (int, time.Time, error)
	ClaimHolds(ctx context.Context, now, since time.Time) ([]Hold, error)
	Enroll(ctx context.Context, fingerprint string) (carID, code string, err error)
	Lookup(ctx context.Context, code string) (carID, fingerprint string, err error)
	Pair(ctx context.Context, code, maxUserID string) (carID, fingerprint string, err error)
	Owns(ctx context.Context, maxUserID, carID string) (bool, error)
	Cars(ctx context.Context, maxUserID string) ([]Membership, error)
	Touch(ctx context.Context, fingerprint, did string) (carID string, err error)
	Fingerprint(ctx context.Context, carID string) (string, error)
	Model(ctx context.Context, carID string) (string, error)
	SetModel(ctx context.Context, carID, model string) error
	Title(ctx context.Context, carID string) (string, error)
	SetTitle(ctx context.Context, carID, title string) error
	Confirmed(ctx context.Context, fingerprint string) (bool, error)
	Adopt(ctx context.Context, fingerprint, maxUserID string) (carID string, err error)
	// MarkSeen records that this car has been on the link at least once.
	MarkSeen(ctx context.Context, fingerprint string) error
	// Seen reports whether MarkSeen has run for this car.
	Seen(ctx context.Context, fingerprint string) (bool, error)
	// SaveReport merges the latest projected fields and stamps when they arrived.
	SaveReport(ctx context.Context, fingerprint string, patch map[string]any, at time.Time) error
	// Report returns the stored projection and the time of the last saved report.
	Report(ctx context.Context, carID string) (map[string]any, time.Time, error)
	SaveEventReceived(ctx context.Context, fingerprint string, at time.Time) error
	EventReceived(ctx context.Context, carID string) (time.Time, error)
	RememberName(ctx context.Context, maxUserID, name string) error
	PersonName(ctx context.Context, maxUserID string) (string, error)
	LoadPin(ctx context.Context, maxUserID string) (PinState, error)
	SavePin(ctx context.Context, maxUserID string, state PinState) error
	Release(ctx context.Context, maxUserID, carID string) error
	LogCommand(ctx context.Context, row CommandLog) error
	Commands(ctx context.Context, carID string, limit int) ([]CommandLog, error)
	CreateAction(ctx context.Context, row CommandLog) (string, error)
	BeginCommandSend(ctx context.Context, actionID, carID, code, requestID string) (bool, error)
	MarkCommandAmbiguous(ctx context.Context, carID, code string) error
	ResolveCommandSend(ctx context.Context, carID, code, requestID, status string) error
	UnknownCommandSend(ctx context.Context, requestID string) error
	FinishCommandAction(ctx context.Context, actionID string) error
	RecoverCommandActions(ctx context.Context) error
	MembersOf(ctx context.Context, carID string) ([]Member, error)
	AddTrack(ctx context.Context, row TrackPoint) error
	Tracks(ctx context.Context, carID string, from, to time.Time) ([]TrackPoint, error)
	NoteCharge(ctx context.Context, row ChargeNote) error
	Charges(ctx context.Context, carID string, from, to time.Time) ([]ChargeSession, error)
	RegisterWebDevice(ctx context.Context, pubkey string, now time.Time) (WebDevice, error)
	WebDevice(ctx context.Context, id string) (WebDevice, error)
	SetWebChallenge(ctx context.Context, id, challenge string, exp time.Time) error
	TouchWebDevice(ctx context.Context, id string, now time.Time) error
	SaveWebAuthnCred(ctx context.Context, cred WebAuthnCred) error
	WebAuthnCreds(ctx context.Context, user, device string) ([]WebAuthnCred, error)
	DeleteWebAuthnCreds(ctx context.Context, user, device string) error
	HasWebAuthnCred(ctx context.Context, user, device string) (bool, error)
}

// CommandLog is one command that left the server for a car.
type CommandLog struct {
	ID        string
	CarID     string
	UserID    string
	Name      string
	Code      string
	Label     string
	At        time.Time
	Status    string
	UpdatedAt time.Time
	Expected  int
	Finished  bool
	Late      bool
}

// Member is one person allowed to use a car.
type Member struct {
	UserID string
	Name   string
	Since  time.Time
}

// TrackPoint is one stored GPS sample.
type TrackPoint struct {
	CarID      string
	At         time.Time
	Lat        float64
	Lng        float64
	SOC        *float64
	OdometerKm *float64
	Speed      *float64
}

// ChargeNote is one observation of whether the car is charging.
type ChargeNote struct {
	CarID   string
	At      time.Time
	On      bool
	Kind    string
	PowerKW *float64
	SOC     *float64
	Lat     *float64
	Lng     *float64
}

// ChargeSession is one stored charging period.
type ChargeSession struct {
	Start    time.Time
	End      *time.Time
	Kind     string
	SOCStart *float64
	SOCEnd   *float64
	PowerMin *float64
	PowerAvg *float64
	PowerMax *float64
	Lat      *float64
	Lng      *float64
}

func normalizeFP(fingerprint string) (string, error) {
	fp := strings.ToLower(strings.TrimSpace(fingerprint))
	if len(fp) != 64 {
		return "", errors.New("отпечаток")
	}
	if _, err := hex.DecodeString(fp); err != nil {
		return "", errors.New("отпечаток")
	}
	return fp, nil
}

func normalizeUser(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 64 || strings.ContainsAny(id, "\r\n\t") {
		return "", errors.New("человек")
	}
	return id, nil
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func codeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}
