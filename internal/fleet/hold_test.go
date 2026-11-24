package fleet

import (
	"bufio"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"q05/internal/mqtt"
	"q05/internal/store"
)

func TestHoldScheduleAcrossReconnectAndRestart(t *testing.T) {
	ctx := t.Context()
	db := store.NewMemory()
	server := &mqtt.Server{}
	svc := New(db, server, "$vdp/40001", nil)
	fp := strings.Repeat("ab", 32)
	carID, err := db.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}

	connect := func() *mqtt.Session {
		t.Helper()
		left, right := net.Pipe()
		t.Cleanup(func() { left.Close(); right.Close() })
		session := &mqtt.Session{
			FP: fp, Conn: left, Topics: map[string]byte{"$vdp/40001": 1},
			Version: 5, NextID: 1,
		}
		go func() {
			reader := bufio.NewReader(right)
			for {
				if _, _, _, err := mqtt.ReadPacket(reader); err != nil {
					return
				}
			}
		}()
		server.ForceOnline(session)
		if err := svc.OnPublish(session, "login/down", []byte(`{"mt":"loginout","did":"car","r":"1"}`)); err != nil {
			t.Fatal(err)
		}
		return session
	}

	if until, err := svc.SetHoldMinutes(ctx, "42", carID, 15); err != nil || !until.IsZero() {
		t.Fatalf("configure offline: until=%v err=%v", until, err)
	}
	first := connect()
	_, until, err := db.HoldSettings(ctx, carID, time.Now())
	if err != nil || until.IsZero() || first.NextID != 3 {
		t.Fatalf("login and initial publish: until=%v next=%d err=%v", until, first.NextID, err)
	}
	again, err := svc.SetHoldMinutes(ctx, "42", carID, 60)
	if err != nil || !again.Equal(until) || first.NextID != 3 {
		t.Fatalf("duration change reset active hold: until=%v next=%d err=%v", again, first.NextID, err)
	}
	start := until.Add(-15 * time.Minute)
	second := connect()
	svc.runDueHolds(ctx, start.Add(store.HoldInterval-time.Millisecond), start)
	if second.NextID != 2 {
		t.Fatal("published before the first interval after reconnect")
	}
	svc.runDueHolds(ctx, start.Add(store.HoldInterval), start)
	if second.NextID != 3 || first.NextID != 3 {
		t.Fatal("interval did not use the replacement session")
	}

	restarted := New(db, server, "$vdp/40001", nil)
	boot := start.Add(2*store.HoldInterval + store.HoldInterval/2)
	restarted.runDueHolds(ctx, boot, boot)
	if second.NextID != 3 {
		t.Fatal("replayed an interval missed during downtime")
	}
	restarted.runDueHolds(ctx, start.Add(3*store.HoldInterval), boot)
	if second.NextID != 4 {
		t.Fatal("did not resume on the original schedule")
	}
	if _, err := restarted.SetHoldMinutes(ctx, "43", carID, 0); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("non-owner disable: %v", err)
	}
	restarted.runDueHolds(ctx, until, boot)
	if second.NextID != 4 {
		t.Fatal("published at or after expiration")
	}
	if minutes, active, err := db.HoldSettings(ctx, carID, until); err != nil || minutes != 60 || !active.IsZero() {
		t.Fatalf("expiry did not keep setting: minutes=%d until=%v err=%v", minutes, active, err)
	}
	if _, err := restarted.SetHoldMinutes(ctx, "42", carID, 0); err != nil {
		t.Fatal(err)
	}
	restarted.runDueHolds(ctx, start.Add(30*time.Minute), start)
	third := connect()
	if second.NextID != 4 || third.NextID != 2 {
		t.Fatal("published after disabling")
	}
	past := time.Now().Add(-10 * time.Minute)
	if err := db.SetHoldMinutes(ctx, "42", carID, 5, past); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ActivateHold(ctx, carID, past); err != nil {
		t.Fatal(err)
	}
	fourth := connect()
	if fourth.NextID != 3 {
		t.Fatal("did not start a new hold on login after expiration")
	}

}
