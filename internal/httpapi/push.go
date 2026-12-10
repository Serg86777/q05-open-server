package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"q05/internal/notify"
	"q05/internal/store"
)

func (h *handlers) appPush(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	db, ok := h.d.DB.(*store.PG)
	if !ok || !strings.HasPrefix(user, "web:") || h.d.PushKey == "" {
		http.Error(w, "Пуш-уведомления недоступны", http.StatusServiceUnavailable)
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/online"):
		var body struct {
			Car string `json:"car_id"`
		}
		if readJSON(r, &body) != nil || body.Car == "" {
			http.Error(w, "Укажите автомобиль", http.StatusBadRequest)
			return
		}
		owned, err := db.Owns(r.Context(), user, body.Car)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		if !owned {
			http.Error(w, "Нет доступа к автомобилю", http.StatusForbidden)
			return
		}
		fp, err := db.Fingerprint(r.Context(), body.Car)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		if h.d.Fleet.Online(fp) {
			writeJSON(w, map[string]bool{"already_online": true})
			return
		}
		if err = db.ArmOnlinePush(r.Context(), user, body.Car); err != nil {
			http.Error(w, "Сначала включите пуш-уведомления в аккаунте", http.StatusConflict)
			return
		}
	case r.Method == http.MethodGet:
		enabled, err := db.HasPush(r.Context(), user)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"public_key": h.d.PushKey, "enabled": enabled})
		return
	case r.Method == http.MethodDelete:
		if err = db.DeletePush(r.Context(), user); err != nil {
			writeStoreErr(w, err)
			return
		}
	default:
		var sub json.RawMessage
		if readJSON(r, &sub) != nil {
			http.Error(w, "Подписка не получена", http.StatusBadRequest)
			return
		}
		if _, err = notify.Decode(sub); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err = db.PutPush(r.Context(), user, sub); err != nil {
			writeStoreErr(w, err)
			return
		}
	}
	writeJSON(w, map[string]bool{"ok": true})
}
