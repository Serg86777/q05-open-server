package store

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestEnrollPairAndSecondUse(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	fp := repeatFP(0xab)
	carID, code, err := m.Enroll(ctx, fp)
	if err != nil || carID == "" || code == "" {
		t.Fatal(err)
	}
	again, fresh, err := m.Enroll(ctx, fp)
	if err != nil || again != carID || fresh == "" || fresh == code {
		t.Fatalf("car id changed %s %s %v", carID, again, err)
	}
	if _, _, err := m.Lookup(ctx, code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("old code %v", err)
	}
	ok, err := m.Confirmed(ctx, fp)
	if err != nil || ok {
		t.Fatalf("enroll stored the car %v %v", ok, err)
	}
	got, gotFP, err := m.Pair(ctx, fresh, "max-1")
	if err != nil || got != carID || gotFP != fp {
		t.Fatalf("%s %s %v", got, gotFP, err)
	}
	if _, _, err := m.Pair(ctx, fresh, "max-2"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("%v", err)
	}
	ok, err = m.Owns(ctx, "max-1", carID)
	if err != nil || !ok {
		t.Fatalf("owns %v %v", ok, err)
	}
	ok, err = m.Owns(ctx, "max-2", carID)
	if err != nil || ok {
		t.Fatalf("stranger %v %v", ok, err)
	}
	cars, err := m.Cars(ctx, "max-1")
	if err != nil || len(cars) != 1 || cars[0].CarID != carID || cars[0].Fingerprint != fp {
		t.Fatalf("%+v %v", cars, err)
	}
}

func TestExpiredCode(t *testing.T) {
	m := NewMemory()
	_, code, err := m.Enroll(context.Background(), repeatFP(0x01))
	if err != nil {
		t.Fatal(err)
	}
	m.Expire(code)
	if _, _, err := m.Lookup(context.Background(), code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("%v", err)
	}
}

func TestDIDSticksToCertificate(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	a := repeatFP(0x11)
	b := repeatFP(0x22)
	id, err := m.Touch(ctx, a, "device-a")
	if err != nil || id == "" {
		t.Fatal(err)
	}
	if _, err := m.Touch(ctx, a, "device-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Touch(ctx, a, "other"); !errors.Is(err, ErrDID) {
		t.Fatalf("%v", err)
	}
	if _, err := m.Touch(ctx, b, "device-a"); !errors.Is(err, ErrDID) {
		t.Fatalf("%v", err)
	}
}

func TestReinstallMovesDeviceToTheOwnersNewCertificate(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	oldFP := repeatFP(0x11)
	newFP := repeatFP(0x22)
	stranger := repeatFP(0x33)
	if _, err := m.Adopt(ctx, oldFP, "100"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Touch(ctx, oldFP, "device-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Adopt(ctx, newFP, "100"); err != nil {
		t.Fatal(err)
	}
	id, err := m.Touch(ctx, newFP, "device-a")
	if err != nil || id == "" {
		t.Fatal(err)
	}
	if m.byFP[oldFP].did != "" || m.byFP[newFP].did != "device-a" {
		t.Fatalf("device stayed on the old certificate")
	}
	if _, err := m.Adopt(ctx, stranger, "200"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Touch(ctx, stranger, "device-a"); !errors.Is(err, ErrDID) {
		t.Fatalf("stranger took the device: %v", err)
	}
}

func repeatFP(b byte) string {
	one := hex.EncodeToString([]byte{b})
	return strings.Repeat(one, 32)
}

func TestPairRejectsOwnerFromAnotherPlatform(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	fp := repeatFP(0xab)
	if _, err := m.Adopt(ctx, fp, "42"); err != nil {
		t.Fatal(err)
	}
	_, code, err := m.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Pair(ctx, code, "telegram:42"); !errors.Is(err, ErrTaken) {
		t.Fatalf("got %v", err)
	}
	if _, err := m.Adopt(ctx, fp, "telegram:42"); !errors.Is(err, ErrTaken) {
		t.Fatalf("got %v", err)
	}
}
