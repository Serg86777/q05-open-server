package fleet

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"q05/internal/mqtt"
	"q05/internal/protocol"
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

func TestSeatCommandsRequireClimate(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemory()
	svc := New(mem, &mqtt.Server{}, "$vdp/40001", nil)
	fp := strings.Repeat("ab", 32)
	carID, err := mem.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	req := vehicle.Request{Code: "SeatHeating"}
	for _, on := range []any{nil, false, true} {
		if on != nil {
			if err := mem.SaveReport(ctx, fp, map[string]any{"climate_on": on}, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		wait, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
		_, err := svc.Command(wait, "42", carID, req)
		cancel()
		if on == true {
			if !errors.Is(err, ErrSend) {
				t.Fatalf("climate on: %v", err)
			}
		} else if !errors.Is(err, ErrClimateOff) {
			t.Fatalf("climate %v: %v", on, err)
		}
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

func TestEventReceiptIsSeparateFromReport(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemory()
	svc := New(mem, &mqtt.Server{}, "$vdp/40001", nil)
	fp := strings.Repeat("cd", 32)
	carID, err := mem.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	if err := mem.SaveReport(ctx, fp, map[string]any{"soc": 50}, old); err != nil {
		t.Fatal(err)
	}
	sess := &mqtt.Session{FP: fp}
	if err := svc.OnPublish(sess, "events/up", []byte(`{"mt":"events","sers":[{"event_code":"IgnitionEvent","params":{}}]}`)); err != nil {
		t.Fatal(err)
	}
	state, err := svc.State(ctx, "42", carID)
	if err != nil {
		t.Fatal(err)
	}
	if state["updated_at"] != old.Format(time.RFC3339) {
		t.Fatalf("report time changed: %+v", state)
	}
	when, err := time.Parse(time.RFC3339, state["event_received_at"].(string))
	if err != nil || time.Since(when) > 5*time.Second {
		t.Fatalf("event receipt: %+v, %v", state, err)
	}
	if _, err := svc.State(ctx, "other", carID); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("unauthorized: %v", err)
	}
}

func TestStateDoesNotReplaceFreshTemperaturesWithOldSessionMessages(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemory()
	srv := &mqtt.Server{DBMode: true}
	h := New(mem, srv, "$vdp/40001", nil)
	fp := strings.Repeat("ab", 32)
	carID, _, err := mem.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mem.Pair(ctx, mustCode(t, mem), "max-1"); err != nil {
		t.Fatal(err)
	}
	sess := &mqtt.Session{FP: fp}
	sess.Remember("properties/up", []byte(`[{"params":{"environmentalTemp":130,"vehicleTemperature":114}}]`))
	srv.ForceOnline(sess)
	if err := mem.SaveReport(ctx, fp, vehicle.Project([][]byte{[]byte(`[{"params":{"environmentalTemp":110,"vehicleTemperature":116}}]`)}), time.Now()); err != nil {
		t.Fatal(err)
	}
	result, err := h.State(ctx, "max-1", carID)
	if err != nil {
		t.Fatal(err)
	}
	state := result["state"].(map[string]any)
	if state["outside_c"] != float64(15) || state["cabin_c"] != float64(18) {
		t.Fatalf("stale temperatures: %+v", state)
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

func TestCommandRejectedMessages(t *testing.T) {
	for code, want := range map[int]string{
		1000: "cmdRejected (1000): Неизвестная ошибка",
		1015: "cmdRejected (1015): Уже находится в этом состоянии",
		1024: "cmdRejected (1024): Тайм-аут ответа контроллера",
		1032: "cmdRejected (1032): Режим питания не OFF",
		1036: "cmdRejected (1036): Автомобиль не в режиме удалённого запуска",
		9999: "cmdRejected (9999)",
		0:    "cmdRejected",
	} {
		err := &CommandRejectedError{Code: code}
		if err.Error() != want || !errors.Is(err, ErrCommandRejected) {
			t.Fatalf("code %d: %s", code, err)
		}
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

func TestCommandsWaitForMatchingReply(t *testing.T) {
	mem := store.NewMemory()
	srv := &mqtt.Server{}
	svc := New(mem, srv, "$vdp/40001", nil)
	fp := strings.Repeat("ef", 32)
	carID, err := mem.Adopt(context.Background(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	sess := &mqtt.Session{FP: fp, Conn: left, Topics: map[string]byte{"$vdp/40001": 1}, NextID: 1, Version: 5, DID: "car", SessionKey: "123456789012345678901234"}
	srv.ForceOnline(sess)
	results := make(chan error, 2)
	send := func(code string) {
		_, err := svc.Command(context.Background(), "42", carID, vehicle.Request{Code: code, Confirm: true})
		results <- err
	}
	go send("OpenWindow")
	reader := bufio.NewReader(right)
	if _, _, _, err := mqtt.ReadPacket(reader); err != nil {
		t.Fatal(err)
	}
	go send("CloseWindow")
	sess.NoteReply([]byte(`[{"success":true,"command_code":"Other"}]`))
	_ = right.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, _, err := mqtt.ReadPacket(reader); err == nil {
		t.Fatal("second command sent before reply")
	}
	_ = right.SetReadDeadline(time.Time{})
	sess.NoteReply([]byte(`[{"success":true,"command_code":"OpenWindow"}]`))
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := mqtt.ReadPacket(reader); err != nil {
		t.Fatal(err)
	}
	sess.NoteReply([]byte(`[{"code":1032,"success":false,"command_code":"CloseWindow","msg":"电源挡位不为OFF挡"}]`))
	err = <-results
	var rejected *CommandRejectedError
	if !errors.Is(err, ErrCommandRejected) || !errors.As(err, &rejected) || rejected.Code != 1032 || rejected.Message != "电源挡位不为OFF挡" || !strings.Contains(err.Error(), "OFF") {
		t.Fatalf("got %v", err)
	}
}

func TestLateReplyUpdatesActionAfterServiceRestart(t *testing.T) {
	ctx := context.Background()
	db := store.NewMemory()
	fp := strings.Repeat("ac", 32)
	carID, err := db.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	action, err := db.CreateAction(ctx, store.CommandLog{CarID: carID, UserID: "42", Code: "OpenWindow", Label: "Открыть", Expected: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.BeginCommandSend(ctx, action, carID, "OpenWindow", "req-1"); err != nil {
		t.Fatal(err)
	}
	srv := &mqtt.Server{}
	svc := New(db, srv, "$vdp/40001", nil)
	rows, _ := db.Commands(ctx, carID, 50)
	if rows[0].Status != "unknown" {
		t.Fatalf("recovery: %+v", rows)
	}
	sess := &mqtt.Session{FP: fp, CarID: carID, DID: "car", SessionKey: "123456789012345678901234"}
	send := func(id string) {
		t.Helper()
		plain := []byte(`[{"command_code":"OpenWindow","service_req_id":"` + id + `","success":true}]`)
		encrypted, err := protocol.Encrypt(plain, sess.SessionKey, "wire-id")
		if err != nil {
			t.Fatal(err)
		}
		frame, err := json.Marshal(map[string]any{"did": "car", "r": "wire-id", "mt": "commands", "rs": encrypted})
		if err != nil {
			t.Fatal(err)
		}
		if err = svc.OnPublish(sess, "cmd/up", frame); err != nil {
			t.Fatal(err)
		}
	}
	send("other")
	rows, _ = db.Commands(ctx, carID, 50)
	if rows[0].Status != "unknown" {
		t.Fatal("wrong ID matched")
	}
	send("req-1")
	rows, _ = db.Commands(ctx, carID, 50)
	if rows[0].Status != "confirmed" || !rows[0].Late {
		t.Fatalf("late ACK: %+v", rows[0])
	}
}

type failingSendStore struct{ store.Store }

func (f failingSendStore) BeginCommandSend(context.Context, string, string, string, string) (bool, error) {
	return false, errors.New("disk failure")
}

func TestCommandNotPublishedWhenSendCannotBeStored(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemory()
	fp := strings.Repeat("ad", 32)
	carID, err := mem.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	srv := &mqtt.Server{}
	svc := New(failingSendStore{mem}, srv, "$vdp/40001", nil)
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	srv.ForceOnline(&mqtt.Session{FP: fp, Conn: left, Topics: map[string]byte{"$vdp/40001": 1}, Version: 5, DID: "car", SessionKey: "123456789012345678901234"})
	_, err = svc.Command(ctx, "42", carID, vehicle.Request{Code: "OpenWindow", Confirm: true})
	if err == nil {
		t.Fatal("expected storage failure")
	}
	_ = right.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	var b [1]byte
	if _, err = right.Read(b[:]); err == nil {
		t.Fatal("published without durable record")
	}
}

func TestCompoundActionStopsOnFirstRejection(t *testing.T) {
	ctx := context.Background()
	db := store.NewMemory()
	fp := strings.Repeat("ae", 32)
	carID, err := db.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	srv := &mqtt.Server{}
	svc := New(db, srv, "$vdp/40001", nil)
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	sess := &mqtt.Session{FP: fp, Conn: left, Topics: map[string]byte{"$vdp/40001": 1}, Version: 5, DID: "car", SessionKey: "123456789012345678901234"}
	srv.ForceOnline(sess)
	done := make(chan error, 1)
	go func() {
		_, err := svc.CommandAction(ctx, "42", carID, "seat", "Сиденья", []vehicle.Request{{Code: "OpenWindow", Confirm: true}, {Code: "CloseWindow", Confirm: true}})
		done <- err
	}()
	if _, _, _, err := mqtt.ReadPacket(bufio.NewReader(right)); err != nil {
		t.Fatal(err)
	}
	sess.NoteReply([]byte(`[{"command_code":"OpenWindow","success":false}]`))
	if err = <-done; !errors.Is(err, ErrCommandRejected) {
		t.Fatalf("%v", err)
	}
	rows, err := db.Commands(ctx, carID, 50)
	if err != nil || len(rows) != 1 || rows[0].Status != "incomplete" {
		t.Fatalf("action: %+v %v", rows, err)
	}
	_ = right.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	var b [1]byte
	if _, err = right.Read(b[:]); err == nil {
		t.Fatal("second command was sent")
	}
}
