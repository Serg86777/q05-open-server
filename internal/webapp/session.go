// Package webapp seals long-lived PWA sessions for device-bound web users.
package webapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// MaxAge is how long a registered web device session may live.
	MaxAge = 30 * 24 * time.Hour
	// ChallengeTTL is how long a signed challenge stays valid.
	ChallengeTTL = 5 * time.Minute
)

var (
	ErrDenied = errors.New("web session denied")
	ErrStale  = errors.New("web session expired")
)

// Session seals a device id into a cookie value.
func Session(secret, deviceID string, now time.Time) (string, time.Time) {
	exp := now.Add(MaxAge)
	return seal(sessionKey(secret), deviceID, exp), exp
}

// User reads a session cookie and returns the device id.
func User(secret, raw string, now time.Time) (string, error) {
	if secret == "" || raw == "" {
		return "", ErrDenied
	}
	user, exp, err := open(sessionKey(secret), raw)
	if err != nil {
		return "", ErrDenied
	}
	if !exp.After(now) || exp.After(now.Add(MaxAge+time.Minute)) {
		return "", ErrStale
	}
	if !deviceIDOK(user) {
		return "", ErrDenied
	}
	return user, nil
}

func sessionKey(secret string) []byte {
	mac := hmac.New(sha256.New, []byte("WebAppSession"))
	mac.Write([]byte("web-session:" + secret))
	return mac.Sum(nil)
}

func seal(key []byte, user string, exp time.Time) string {
	payload := user + " " + strconv.FormatInt(exp.Unix(), 10)
	body := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	return body + "." + hex.EncodeToString(mac.Sum(nil))
}

func open(key []byte, raw string) (string, time.Time, error) {
	body, sig, ok := strings.Cut(raw, ".")
	if !ok || body == "" || len(sig) != 64 {
		return "", time.Time{}, ErrDenied
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	want := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
		return "", time.Time{}, ErrDenied
	}
	plain, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", time.Time{}, ErrDenied
	}
	user, expText, ok := strings.Cut(string(plain), " ")
	if !ok {
		return "", time.Time{}, ErrDenied
	}
	expUnix, err := strconv.ParseInt(expText, 10, 64)
	if err != nil {
		return "", time.Time{}, ErrDenied
	}
	return user, time.Unix(expUnix, 0), nil
}

func deviceIDOK(id string) bool {
	if len(id) < 16 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !unicode.Is(unicode.ASCII_Hex_Digit, r) {
			return false
		}
	}
	return true
}
