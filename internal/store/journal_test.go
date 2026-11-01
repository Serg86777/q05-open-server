package store

import (
	"context"
	"testing"
	"time"
)

func TestJournalKeepsCommandsMembersAndCharge(t *testing.T) {
	mem := NewMemory()
	ctx := context.Background()
	fp := "ab"
	for len(fp) < 64 {
		fp += "ab"
	}
	_, code, err := mem.Enroll(ctx, fp[:64])
	if err != nil {
		t.Fatal(err)
	}
	carID, _, err := mem.Pair(ctx, code, "10")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mem.Pair(ctx, mustEnroll(t, mem, fp[:64]), "11"); err != nil {
		t.Fatal(err)
	}
	if err := mem.RememberName(ctx, "10", "Павел"); err != nil {
		t.Fatal(err)
	}
	if err := mem.RememberName(ctx, "11", "Анна"); err != nil {
		t.Fatal(err)
	}
	people, err := mem.MembersOf(ctx, carID)
	if err != nil || len(people) != 2 {
		t.Fatalf("%v %+v", err, people)
	}
	now := time.Now().UTC()
	if err := mem.LogCommand(ctx, CommandLog{CarID: carID, UserID: "10", Name: "Павел", Code: "LockDoor", Label: "Закрыть двери", At: now}); err != nil {
		t.Fatal(err)
	}
	rows, err := mem.Commands(ctx, carID, 50)
	if err != nil || len(rows) != 1 || rows[0].Name != "Павел" {
		t.Fatalf("%v %+v", err, rows)
	}
	kw := 7.2
	soc := 40.0
	if err := mem.NoteCharge(ctx, ChargeNote{CarID: carID, At: now, On: true, Kind: "AC", PowerKW: &kw, SOC: &soc}); err != nil {
		t.Fatal(err)
	}
	kw = 11
	if err := mem.NoteCharge(ctx, ChargeNote{CarID: carID, At: now.Add(time.Minute), On: true, Kind: "AC", PowerKW: &kw}); err != nil {
		t.Fatal(err)
	}
	end := 70.0
	if err := mem.NoteCharge(ctx, ChargeNote{CarID: carID, At: now.Add(2 * time.Minute), On: false, SOC: &end}); err != nil {
		t.Fatal(err)
	}
	charges, err := mem.Charges(ctx, carID, now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil || len(charges) != 1 || charges[0].End == nil || charges[0].PowerMin == nil || *charges[0].PowerMin > 8 || *charges[0].PowerMax < 10 {
		t.Fatalf("%v %+v", err, charges)
	}
}

func mustEnroll(t *testing.T, mem *Memory, fp string) string {
	t.Helper()
	_, code, err := mem.Enroll(context.Background(), fp)
	if err != nil {
		t.Fatal(err)
	}
	return code
}
