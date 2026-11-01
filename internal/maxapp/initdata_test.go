package maxapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLaunchAcceptedInsideTenMinutes(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	raw := signed("bot-secret", url.Values{
		"auth_date": {strconv.FormatInt(now.Add(-time.Minute).Unix(), 10)},
		"query_id":  {"q1"},
		"user":      {`{"id":42,"first_name":"Иван","last_name":"Петров"}`},
	})
	got, err := Parse(raw, "bot-secret", now)
	if err != nil {
		t.Fatal(err)
	}
	if got.User != "42" || got.Name != "Иван Петров" {
		t.Fatalf("%+v", got)
	}
	_, exp := Session("bot-secret", got.User, got.At, now)
	if exp.Sub(now) > MaxAge || exp.Sub(now) <= 0 {
		t.Fatalf("session lives %s", exp.Sub(now))
	}
	user, err := User("bot-secret", seal(sessionKey("bot-secret"), got.User, exp), now.Add(time.Minute))
	if err != nil || user != "42" {
		t.Fatalf("%s %v", user, err)
	}
}

func TestLaunchRejectedWhenOlderThanTenMinutes(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	raw := signed("bot-secret", url.Values{
		"auth_date": {strconv.FormatInt(now.Add(-MaxAge-time.Second).Unix(), 10)},
		"user":      {`{"id":42,"first_name":"Иван"}`},
	})
	if _, err := Parse(raw, "bot-secret", now); err != ErrStale {
		t.Fatalf("%v", err)
	}
}

func TestTamperedLaunchIsDenied(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	raw := signed("bot-secret", url.Values{
		"auth_date": {strconv.FormatInt(now.Unix(), 10)},
		"user":      {`{"id":42,"first_name":"Иван"}`},
	})
	raw = strings.Replace(raw, "42", "43", 1)
	if _, err := Parse(raw, "bot-secret", now); err != ErrDenied {
		t.Fatalf("%v", err)
	}
}

func TestSessionCannotOutliveTenMinutes(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	raw := seal(sessionKey("bot-secret"), "42", now.Add(time.Hour))
	if _, err := User("bot-secret", raw, now); err != ErrStale {
		t.Fatalf("%v", err)
	}
	_, exp := Session("bot-secret", "42", now.Add(-9*time.Minute), now)
	if exp.Sub(now) > time.Minute+time.Second {
		t.Fatalf("leftover life %s", exp.Sub(now))
	}
}

func signed(token string, values url.Values) string {
	pairs := make([]string, 0, len(values))
	for key, vals := range values {
		for _, v := range vals {
			pairs = append(pairs, key+"="+v)
		}
	}
	sort.Strings(pairs)
	macKey := hmac.New(sha256.New, []byte("WebAppData"))
	macKey.Write([]byte(token))
	mac := hmac.New(sha256.New, macKey.Sum(nil))
	mac.Write([]byte(strings.Join(pairs, "\n")))
	values.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return values.Encode()
}
