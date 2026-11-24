package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"q05/internal/fleet"
	"q05/internal/store"
)

func (h *handlers) appJournal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppErr(w, "unauthorized")
		return
	}
	carID := r.URL.Query().Get("car_id")
	ok, err := h.d.DB.Owns(r.Context(), user, carID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !ok {
		writeStoreErr(w, fleet.ErrNotOwner)
		return
	}
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 90 {
			days = n
		}
	}
	to := time.Now().UTC().Add(time.Minute)
	from := to.AddDate(0, 0, -days)
	switch r.URL.Query().Get("part") {
	case "commands":
		rows, err := h.d.DB.Commands(r.Context(), carID, 50)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			name := row.Name
			if name == "" {
				name = "Без имени"
			}
			out = append(out, map[string]any{"id": row.ID, "at": row.At.Format(time.RFC3339), "label": row.Label, "name": name, "status": row.Status, "updated_at": row.UpdatedAt.Format(time.RFC3339Nano)})
		}
		writeJSON(w, map[string]any{"commands": out})
	case "people":
		rows, err := h.d.DB.MembersOf(r.Context(), carID)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			name := row.Name
			if name == "" {
				name = "Без имени"
			}
			item := map[string]any{"name": name}
			if !row.Since.IsZero() {
				item["since"] = row.Since.Format(time.RFC3339)
			}
			out = append(out, item)
		}
		writeJSON(w, map[string]any{"people": out})
	case "trips":
		points, err := h.d.DB.Tracks(r.Context(), carID, from, to)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"trips": FoldTrips(points)})
	case "charges":
		rows, err := h.d.DB.Charges(r.Context(), carID, from, to)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			item := map[string]any{"start": row.Start.Format(time.RFC3339), "kind": row.Kind}
			if row.End != nil {
				item["end"] = row.End.Format(time.RFC3339)
			}
			if row.SOCStart != nil {
				item["soc_start"] = *row.SOCStart
			}
			if row.SOCEnd != nil {
				item["soc_end"] = *row.SOCEnd
			}
			if row.PowerMin != nil {
				item["power_min"] = round3(*row.PowerMin)
				item["power_avg"] = round3(*row.PowerAvg)
				item["power_max"] = round3(*row.PowerMax)
			}
			if row.Lat != nil && row.Lng != nil {
				item["lat"] = *row.Lat
				item["lng"] = *row.Lng
			}
			out = append(out, item)
		}
		writeJSON(w, map[string]any{"charges": out})
	default:
		http.Error(w, "журнал", http.StatusBadRequest)
	}
}

func FoldTrips(points []store.TrackPoint) []map[string]any {
	var groups [][]store.TrackPoint
	var cur []store.TrackPoint
	for _, point := range points {
		if len(cur) > 0 && point.At.Sub(cur[len(cur)-1].At) > 8*time.Minute {
			groups = append(groups, cur)
			cur = nil
		}
		cur = append(cur, point)
	}
	if len(cur) > 0 {
		groups = append(groups, cur)
	}
	out := make([]map[string]any, 0)
	for _, group := range groups {
		km := tripKm(group)
		if km < 0.3 {
			continue
		}
		item := map[string]any{
			"start": group[0].At.Format(time.RFC3339),
			"end":   group[len(group)-1].At.Format(time.RFC3339),
			"km":    round3(km),
			"path":  thinPath(group, 80),
		}
		if soc := firstSOC(group); soc != nil {
			item["soc_from"] = *soc
		}
		if soc := lastSOC(group); soc != nil {
			item["soc_to"] = *soc
		}
		out = append(out, item)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func tripKm(points []store.TrackPoint) float64 {
	first, last := -1, -1
	for i, point := range points {
		if point.OdometerKm == nil {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first >= 0 && last > first {
		delta := *points[last].OdometerKm - *points[first].OdometerKm
		if delta >= 0.05 && delta < 800 {
			return delta
		}
	}
	var sum float64
	for i := 1; i < len(points); i++ {
		step := fleet.Haversine(points[i-1].Lat, points[i-1].Lng, points[i].Lat, points[i].Lng)
		if step < 2 {
			sum += step
		}
	}
	return sum
}

func thinPath(points []store.TrackPoint, limit int) [][]float64 {
	if len(points) == 0 {
		return nil
	}
	step := 1
	if len(points) > limit {
		step = int(math.Ceil(float64(len(points)) / float64(limit)))
	}
	out := make([][]float64, 0, len(points)/step+1)
	for i := 0; i < len(points); i += step {
		out = append(out, []float64{points[i].Lat, points[i].Lng})
	}
	last := points[len(points)-1]
	tail := out[len(out)-1]
	if tail[0] != last.Lat || tail[1] != last.Lng {
		out = append(out, []float64{last.Lat, last.Lng})
	}
	return out
}

func firstSOC(points []store.TrackPoint) *float64 {
	for _, point := range points {
		if point.SOC != nil {
			return point.SOC
		}
	}
	return nil
}

func lastSOC(points []store.TrackPoint) *float64 {
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].SOC != nil {
			return points[i].SOC
		}
	}
	return nil
}

func round3(v float64) float64 {
	return math.Round(v*10) / 10
}
