package main

import (
	"strings"
	"testing"
)

func TestCheckAPN(t *testing.T) {
	if err := checkAPN("internet.mts.ru"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "a b", "имя", "a/b", strings.Repeat("a", 50)} {
		if err := checkAPN(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestPatchWtnetwork(t *testing.T) {
	raw := append([]byte("head"), append(append([]byte{}, wtnetworkOld...), []byte("tail")...)...)
	got, err := patchWtnetwork(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err := patchWtnetwork(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(got) {
		t.Fatal("second patch changed the file")
	}
	if _, err := patchWtnetwork([]byte("nope")); err == nil {
		t.Fatal("mismatch was accepted")
	}
}

func TestAPNSnapshot(t *testing.T) {
	entries := []apnEntry{
		{Key: "privateAPN-apnName-cmb", Set: true, Value: "old.private"},
		{Key: "internetAPN-apnName-cmb", Set: false},
		{Key: "privateAPN-apnName", Set: true, Value: ""},
		{Key: "internetAPN-apnName", Set: true, Value: "old.internet"},
	}
	raw, err := encodeAPNSnapshot(entries)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeAPNSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(entries) || got[0].Value != "old.private" || got[1].Set {
		t.Fatalf("snapshot changed: %+v", got)
	}
	if _, err := decodeAPNSnapshot([]byte("[]")); err == nil {
		t.Fatal("incomplete snapshot was accepted")
	}
}

func TestValidateWtnetworkPair(t *testing.T) {
	original := append([]byte("head"), append(append([]byte{}, wtnetworkOld...), []byte("tail")...)...)
	patched, err := patchWtnetwork(original)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateWtnetworkPair(patched, original); err != nil {
		t.Fatal(err)
	}
	if err := validateWtnetworkPair(original, original); err != nil {
		t.Fatal(err)
	}
	if err := validateWtnetworkPair([]byte("nope"), original); err == nil {
		t.Fatal("unknown binary was accepted")
	}
	if err := validateWtnetworkPair(patched, patched); err == nil {
		t.Fatal("patched backup was accepted")
	}
}
