package httpapi

import (
	"testing"
	"time"

	"q05/internal/store"
)

func TestFoldTripsSplitsOnAGap(t *testing.T) {
	start := time.Date(2026, 10, 23, 6, 0, 0, 0, time.UTC)
	km := func(v float64) *float64 { return &v }
	soc := func(v float64) *float64 { return &v }
	points := []store.TrackPoint{
		{At: start, Lat: 55.75, Lng: 37.61, OdometerKm: km(10), SOC: soc(80)},
		{At: start.Add(2 * time.Minute), Lat: 55.76, Lng: 37.62, OdometerKm: km(12), SOC: soc(78)},
		{At: start.Add(20 * time.Minute), Lat: 55.80, Lng: 37.70, OdometerKm: km(20), SOC: soc(70)},
		{At: start.Add(24 * time.Minute), Lat: 55.84, Lng: 37.74, OdometerKm: km(28), SOC: soc(64)},
	}
	trips := FoldTrips(points)
	if len(trips) != 2 {
		t.Fatalf("%d %+v", len(trips), trips)
	}
	if trips[0]["km"] != 8.0 {
		t.Fatalf("newest first: %+v", trips[0])
	}
	if trips[1]["km"] != 2.0 {
		t.Fatalf("older second: %+v", trips[1])
	}
}
