package webapp

import (
	"testing"
	"time"
)

func TestSessionRoundTrip(t *testing.T) {
	now := time.Now()
	raw, exp := Session("secret", "abcdef0123456789abcdef0123456789", now)
	if !exp.After(now) {
		t.Fatal(exp)
	}
	user, err := User("secret", raw, now)
	if err != nil || user != "abcdef0123456789abcdef0123456789" {
		t.Fatal(user, err)
	}
	if _, err := User("other", raw, now); err == nil {
		t.Fatal("wrong secret accepted")
	}
	if _, err := User("secret", raw, exp.Add(time.Second)); err == nil {
		t.Fatal("expired accepted")
	}
}
