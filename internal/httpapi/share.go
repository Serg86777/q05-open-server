package httpapi

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

type shareStore interface {
	CreateShare(context.Context, string, string) (string, error)
	AcceptShare(context.Context, string, string) (string, error)
	RevokeShares(context.Context, string, string) error
}

func (h *handlers) appShare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	if !strings.HasPrefix(user, "web:") {
		http.Error(w, "Доступно в веб-приложении", http.StatusForbidden)
		return
	}
	db, ok := h.d.DB.(shareStore)
	if !ok {
		http.Error(w, "Общий доступ недоступен", http.StatusServiceUnavailable)
		return
	}
	pin, err := h.d.DB.LoadPin(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if pin.Enabled && pin.Hash != "" && !h.grantOK(user, r.Header.Get("X-Q05-Device"), r.Header.Get("X-Q05-Grant")) {
		http.Error(w, "Разблокируйте аккаунт", http.StatusForbidden)
		return
	}
	var body struct {
		CarID string `json:"car_id"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.CarID) == "" {
		http.Error(w, "Укажите машину", http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodDelete {
		if err := db.RevokeShares(r.Context(), user, body.CarID); err != nil {
			writeStoreErr(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	code, err := db.CreateShare(r.Context(), user, body.CarID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	png, err := qrcode.Encode(code, qrcode.Medium, 320)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"qr": base64.StdEncoding.EncodeToString(png)})
}
