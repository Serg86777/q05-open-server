package maxbot

import "testing"

func TestLinkUsesStartPayload(t *testing.T) {
	got, err := Link("@q05car", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://max.ru/q05car?start=abc123" {
		t.Fatalf("%s", got)
	}
}

func TestLinkRejectsUnsafeName(t *testing.T) {
	if _, err := Link("q05car/../evil", "abc"); err == nil {
		t.Fatal("accepted a name that can leave max.ru")
	}
	if _, err := Link("", "abc"); err == nil {
		t.Fatal("accepted an empty name")
	}
}

func TestPayloadLimit(t *testing.T) {
	if !ValidPayload("abcdef0123456789") {
		t.Fatal("hex key")
	}
	if ValidPayload("has space") || ValidPayload("") {
		t.Fatal("accepted a payload MAX would strip or reject")
	}
}
