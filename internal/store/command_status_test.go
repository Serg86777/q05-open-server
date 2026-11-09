package store

import (
	"context"
	"os"
	"testing"
)

func TestPostgresCommandLifecycle(t *testing.T) {
	url := os.Getenv("Q05_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("Q05_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.pool.Close()
	car, err := newID()
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.CreateAction(ctx, CommandLog{CarID: car, UserID: "42", Code: "lock", Expected: 1})
	if err != nil {
		t.Fatal(err)
	}
	allow, err := db.BeginCommandSend(ctx, id, car, "Lock", "pg-"+car)
	if err != nil || !allow {
		t.Fatalf("begin: %v %v", allow, err)
	}
	if err = db.RecoverCommandActions(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Commands(ctx, car, 50)
	if err != nil || len(rows) != 1 || rows[0].Status != "unknown" {
		t.Fatalf("recovery: %+v %v", rows, err)
	}
	if err = db.ResolveCommandSend(ctx, car, "Lock", "pg-"+car, "confirmed"); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Commands(ctx, car, 50)
	if err != nil || rows[0].Status != "confirmed" || !rows[0].Late {
		t.Fatalf("late: %+v %v", rows, err)
	}
	id2, err := db.CreateAction(ctx, CommandLog{CarID: car, UserID: "42", Code: "lock", Expected: 1})
	if err != nil {
		t.Fatal(err)
	}
	allow, err = db.BeginCommandSend(ctx, id2, car, "Lock", "pg2-"+car)
	if err != nil || allow {
		t.Fatalf("ambiguity: %v %v", allow, err)
	}
}

func TestCommandStatusLifecycle(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	id, err := m.CreateAction(ctx, CommandLog{CarID: "car", UserID: "user", Code: "lock", Expected: 1})
	if err != nil {
		t.Fatal(err)
	}
	allow, err := m.BeginCommandSend(ctx, id, "car", "Lock", "req1")
	if err != nil || !allow {
		t.Fatalf("%v %v", allow, err)
	}
	if err = m.UnknownCommandSend(ctx, "req1"); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		rows, err := m.Commands(ctx, "car", 50)
		if err != nil || len(rows) != 1 || rows[0].Status != want {
			t.Fatalf("want %s: %+v %v", want, rows, err)
		}
	}
	check("unknown")
	_ = m.ResolveCommandSend(ctx, "other", "Lock", "req1", "confirmed")
	_ = m.ResolveCommandSend(ctx, "car", "Other", "req1", "confirmed")
	check("unknown")
	_ = m.ResolveCommandSend(ctx, "car", "Lock", "req1", "confirmed")
	check("confirmed")
	rows, _ := m.Commands(ctx, "car", 50)
	if !rows[0].Late {
		t.Fatal("late transition not recorded")
	}
	updated := rows[0].UpdatedAt
	_ = m.ResolveCommandSend(ctx, "car", "Lock", "req1", "rejected")
	rows, _ = m.Commands(ctx, "car", 50)
	if rows[0].Status != "confirmed" || !rows[0].UpdatedAt.Equal(updated) {
		t.Fatal("duplicate changed result")
	}
	next, _ := m.CreateAction(ctx, CommandLog{CarID: "car", UserID: "user", Code: "lock", Expected: 1})
	allow, err = m.BeginCommandSend(ctx, next, "car", "Lock", "req2")
	if err != nil || allow {
		t.Fatalf("ambiguous reply accepted after late ACK: %v %v", allow, err)
	}
}

func TestCommandRecoveryAndCompoundAction(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	_ = m.LogCommand(ctx, CommandLog{CarID: "car", UserID: "user", Code: "old"})
	id, _ := m.CreateAction(ctx, CommandLog{CarID: "car", UserID: "user", Code: "seat", Expected: 2})
	_, _ = m.BeginCommandSend(ctx, id, "car", "Seat", "one")
	if err := m.RecoverCommandActions(ctx); err != nil {
		t.Fatal(err)
	}
	rows, _ := m.Commands(ctx, "car", 50)
	if rows[0].Status != "incomplete" || rows[1].Status != "" {
		t.Fatalf("recovery: %+v", rows)
	}
	_ = m.ResolveCommandSend(ctx, "car", "Seat", "one", "confirmed")
	rows, _ = m.Commands(ctx, "car", 50)
	if rows[0].Status != "incomplete" {
		t.Fatalf("late first step completed action: %+v", rows[0])
	}
	id2, _ := m.CreateAction(ctx, CommandLog{CarID: "car", UserID: "user", Code: "seat", Expected: 2})
	allow, _ := m.BeginCommandSend(ctx, id2, "car", "Seat", "two")
	if allow {
		t.Fatal("recovery lost ambiguity")
	}
	_ = m.ResolveCommandSend(ctx, "car", "Seat", "two", "confirmed")
	_, _ = m.BeginCommandSend(ctx, id2, "car", "Seat", "three")
	_ = m.UnknownCommandSend(ctx, "three")
	_ = m.FinishCommandAction(ctx, id2)
	rows, _ = m.Commands(ctx, "car", 50)
	if rows[0].Status != "unknown" {
		t.Fatalf("second timeout: %+v", rows[0])
	}
	_ = m.ResolveCommandSend(ctx, "car", "Seat", "three", "rejected")
	rows, _ = m.Commands(ctx, "car", 50)
	if rows[0].Status != "rejected" || !rows[0].Late {
		t.Fatalf("late rejection: %+v", rows[0])
	}
}

func TestBackgroundQueryAmbiguity(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	_ = m.MarkCommandAmbiguous(ctx, "car", "Query")
	id, _ := m.CreateAction(ctx, CommandLog{CarID: "car", UserID: "user", Code: "query", Expected: 1})
	allow, err := m.BeginCommandSend(ctx, id, "car", "Query", "id")
	if err != nil || allow {
		t.Fatalf("background query barrier: %v %v", allow, err)
	}
}
