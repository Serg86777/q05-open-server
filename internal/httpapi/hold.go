package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"q05/internal/maxapp"
)

func (h *handlers) appHold(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		kind := "unauthorized"
		if errors.Is(err, maxapp.ErrStale) {
			kind = "expired"
		}
		writeAppErr(w, kind)
		return
	}

	if r.Method == http.MethodDelete {
		carID := strings.TrimSpace(r.URL.Query().Get("car_id"))
		if carID == "" {
			http.Error(w, "Укажите машину", http.StatusBadRequest)
			return
		}
		if _, err := h.d.Fleet.SetHoldMinutes(r.Context(), user, carID, 0); err != nil {
			writeStoreErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var body struct {
		CarID   string `json:"car_id"`
		Minutes int    `json:"minutes"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.CarID) == "" || (body.Minutes != -1 && body.Minutes < 1) {
		http.Error(w, "Укажите машину и длительность (минуты > 0 или -1 без ограничений)", http.StatusBadRequest)
		return
	}
	until, err := h.d.Fleet.SetHoldMinutes(r.Context(), user, strings.TrimSpace(body.CarID), body.Minutes)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	result := map[string]any{"hold_minutes": body.Minutes}
	if !until.IsZero() {
		result["hold_until"] = until
	}
	writeJSON(w, result)
}
