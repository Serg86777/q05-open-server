// Package maxapp checks a MAX mini-app launch and keeps the resulting
// session inside the ten-minute window of that launch.
package maxapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxAge is the longest a launch or the session derived from it may live.
	MaxAge = 10 * time.Minute
	// skew is how far a phone clock may run ahead of the server.
	skew = 30 * time.Second
)

var (
	// ErrStale means auth_date is outside the ten-minute window.
	ErrStale = errors.New("init data expired")
	// ErrDenied means the signature or the payload is not acceptable.
	ErrDenied = errors.New("init data denied")
)

// Identity is the person MAX signed into the launch. It is only returned
// after the signature matches.
type Identity struct {
	User string
	Name string
	At   time.Time
}

// Parse checks window.WebApp.initData. The string is decoded once.
// maxbot.ValidateInitData decodes twice and rejects some real names.
func Parse(initData, botToken string, now time.Time) (Identity, error) {
	if botToken == "" || initData == "" || len(initData) > 8<<10 {
		return Identity{}, ErrDenied
	}
	values, err := url.ParseQuery(initData)
	if err != nil {
		return Identity{}, ErrDenied
	}
	hashValues, ok := values["hash"]
	if !ok || len(hashValues) != 1 || len(hashValues[0]) != 64 {
		return Identity{}, ErrDenied
	}
	received := hashValues[0]
	if _, err := hex.DecodeString(received); err != nil {
		return Identity{}, ErrDenied
	}
	values.Del("hash")

	authDate, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil || authDate <= 0 {
		return Identity{}, ErrDenied
	}
	at := time.Unix(authDate, 0)
	if now.Sub(at) > MaxAge || at.After(now.Add(skew)) {
		return Identity{}, ErrStale
	}

	pairs := make([]string, 0, len(values))
	for key, vals := range values {
		for _, v := range vals {
			pairs = append(pairs, key+"="+v)
		}
	}
	sort.Strings(pairs)
	macKey := hmac.New(sha256.New, []byte("WebAppData"))
	macKey.Write([]byte(botToken))
	mac := hmac.New(sha256.New, macKey.Sum(nil))
	mac.Write([]byte(strings.Join(pairs, "\n")))
	computed := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(received), []byte(computed)) != 1 {
		return Identity{}, ErrDenied
	}

	var user struct {
		ID    int64  `json:"id"`
		First string `json:"first_name"`
		Last  string `json:"last_name"`
	}
	if json.Unmarshal([]byte(values.Get("user")), &user) != nil || user.ID <= 0 {
		return Identity{}, ErrDenied
	}
	return Identity{User: strconv.FormatInt(user.ID, 10), Name: displayName(user.First, user.Last), At: at}, nil
}

func displayName(first, last string) string {
	name := strings.TrimSpace(first + " " + last)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if utf8.RuneCountInString(name) > 80 {
		runes := []rune(name)
		name = string(runes[:80])
	}
	return name
}

// Session is the cookie value for one verified launch.
func Session(botToken, user string, at, now time.Time) (string, time.Time) {
	exp := at.Add(MaxAge)
	limit := now.Add(MaxAge)
	if exp.After(limit) {
		exp = limit
	}
	return seal(sessionKey(botToken), user, exp), exp
}

// User reads a session cookie. A cookie that outlives MaxAge is refused
// even when its signature is valid.
func User(botToken, raw string, now time.Time) (string, error) {
	if botToken == "" || raw == "" {
		return "", ErrDenied
	}
	user, exp, err := open(sessionKey(botToken), raw)
	if err != nil {
		return "", ErrDenied
	}
	if !exp.After(now) || exp.After(now.Add(MaxAge)) {
		return "", ErrStale
	}
	if user == "" || len(user) > 20 {
		return "", ErrDenied
	}
	for _, r := range user {
		if r < '0' || r > '9' {
			return "", ErrDenied
		}
	}
	return user, nil
}

func sessionKey(botToken string) []byte {
	mac := hmac.New(sha256.New, []byte("WebAppSession"))
	mac.Write([]byte(botToken))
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
