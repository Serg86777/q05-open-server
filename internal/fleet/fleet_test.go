package fleet

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"q05/internal/mqtt"
	"q05/internal/store"
	"q05/internal/vehicle"
)

func TestCommandHiddenUntilBound(t *testing.T) {
	mem := store.NewMemory()
	srv := &mqtt.Server{}
	h := New(mem, srv, "$vdp/40001", nil)
	ctx := context.Background()
	carID, _, err := mem.Enroll(ctx, strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Command(ctx, "max-1", carID, vehicle.Request{Code: "QueryVehicleInfo"})
	if !errors.Is(err, ErrNotOwner) {
		t.Fatalf("%v", err)
	}
	if _, _, err := mem.Pair(ctx, mustCode(t, mem), "max-1"); err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	_, err = h.Command(wait, "max-1", carID, vehicle.Request{Code: "QueryVehicleInfo"})
	if !errors.Is(err, ErrSend) {
		t.Fatalf("%v", err)
	}
	state, err := h.State(ctx, "max-1", carID)
	if err != nil || state["online"] != false {
		t.Fatalf("%v %+v", err, state)
	}
	if _, err := h.State(ctx, "max-2", carID); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("%v", err)
	}
}

func TestFreshReportDoesNotNeedASocket(t *testing.T) {
	mem := store.NewMemory()
	srv := &mqtt.Server{}
	h := New(mem, srv, "$vdp/40001", nil)
	ctx := context.Background()
	fp := strings.Repeat("ab", 32)
	carID, _, err := mem.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mem.Pair(ctx, mustCode(t, mem), "max-1"); err != nil {
		t.Fatal(err)
	}
	if err := mem.SaveReport(ctx, fp, map[string]any{"soc": 51}, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	stale, err := h.State(ctx, "max-1", carID)
	if err != nil || stale["online"] != false || stale["updated_at"] == "" {
		t.Fatalf("%v %+v", err, stale)
	}
	if err := mem.SaveReport(ctx, fp, map[string]any{"soc": 52}, time.Now()); err != nil {
		t.Fatal(err)
	}
	fresh, err := h.State(ctx, "max-1", carID)
	if err != nil || fresh["online"] != true {
		t.Fatalf("%v %+v", err, fresh)
	}
	state, _ := fresh["state"].(map[string]any)
	if state["soc"] != float64(52) && state["soc"] != 52 {
		t.Fatalf("%+v", state)
	}
}

func TestClaimDoesNotWaitForTheCar(t *testing.T) {
	mem := store.NewMemory()
	srv := &mqtt.Server{}
	h := New(mem, srv, "$vdp/40001", nil)
	ctx := context.Background()
	fp := strings.Repeat("cd", 32)
	_, code, err := mem.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	carID, err := h.Claim(ctx, code, "max-1")
	if err != nil || carID == "" {
		t.Fatal(err)
	}
	ok, err := mem.Confirmed(ctx, fp)
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if h.Online(fp) {
		t.Fatal("claim required a live connection")
	}
}

func TestOnlyConfirmedFingerprintConnects(t *testing.T) {
	mem := store.NewMemory()
	srv := &mqtt.Server{}
	h := New(mem, srv, "$vdp/40001", nil)
	ctx := context.Background()
	fp1 := strings.Repeat("ab", 32)
	fp2 := strings.Repeat("cd", 32)
	if err := h.Allow(fp1); !errors.Is(err, mqtt.ErrNotConfirmed) {
		t.Fatalf("%v", err)
	}
	if _, err := h.DB.Adopt(ctx, fp1, "42"); err != nil {
		t.Fatal(err)
	}
	if err := h.Allow(fp1); err != nil {
		t.Fatal(err)
	}
	if err := h.Allow(fp2); !errors.Is(err, mqtt.ErrNotConfirmed) {
		t.Fatalf("%v", err)
	}
	if _, err := h.DB.Adopt(ctx, fp1, "77"); !errors.Is(err, store.ErrTaken) {
		t.Fatalf("%v", err)
	}
}

func TestVINStaysOutOfLogs(t *testing.T) {
	if got := vinFromLogin([]byte(`{"b":{"vin":"LS4STAND0EMUL001","model":"b216"}}`)); got != "LS4STAND0EMUL001" {
		t.Fatalf("%s", got)
	}
	if got := vinFromLogin([]byte(`{"b":{"model":"b216"}}`)); got != "" {
		t.Fatalf("%s", got)
	}
}

func mustCode(t *testing.T, mem *store.Memory) string {
	t.Helper()
	_, code, err := mem.Enroll(context.Background(), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	return code
}
