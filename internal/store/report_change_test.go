package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestReportChangeTimes(t *testing.T) {
	ctx := context.Background()
	db := NewMemory()
	fp := strings.Repeat("ab", 32)
	car, err := db.Adopt(ctx, fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	t1 := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	t3 := t2.Add(time.Minute)
	for _, report := range []struct {
		at    time.Time
		patch map[string]any
	}{
		{t1, map[string]any{"doors": map[string]any{"driver": false}, "low_beam": false}},
		{t2, map[string]any{"doors": map[string]any{"driver": true}, "low_beam": false}},
		{t3, map[string]any{"doors": map[string]any{"driver": nil}, "low_beam": false}},
	} {
		if err := db.SaveReport(ctx, fp, report.patch, report.at); err != nil {
			t.Fatal(err)
		}
	}
	state, _, err := db.Report(ctx, car)
	if err != nil {
		t.Fatal(err)
	}
	times := state["state_changed_at"].(map[string]any)
	if times["doors.driver"] != t2.Format(time.RFC3339) || times["low_beam"] != t1.Format(time.RFC3339) {
		t.Fatalf("unexpected times: %+v", times)
	}
}
