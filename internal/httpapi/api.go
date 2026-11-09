package httpapi

import (
	"crypto/hmac"
	"fmt"
	"net/http"
	"strings"

	"q05/internal/bot"
	"q05/internal/vehicle"
)

func (h *handlers) botAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !hmac.Equal([]byte(got), []byte(h.d.BotToken)) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (h *handlers) enroll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "отпечаток", http.StatusBadRequest)
		return
	}
	carID, code, err := h.d.DB.Enroll(r.Context(), body.Fingerprint)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{
		"car_id": carID,
		"code":   code,
		"url":    h.d.PublicURL + "/pair/" + code,
	})
}

func (h *handlers) pairAPI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code      string `json:"code"`
		MaxUserID string `json:"max_user_id"`
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "код", http.StatusBadRequest)
		return
	}
	carID, err := h.d.Fleet.Claim(r.Context(), body.Code, body.MaxUserID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"car_id": carID})
}

func (h *handlers) carsAPI(w http.ResponseWriter, r *http.Request) {
	rows, err := h.d.Fleet.Cars(r.Context(), r.URL.Query().Get("max_user_id"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, rows)
}

func (h *handlers) stateAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	body, err := h.d.Fleet.State(r.Context(), q.Get("max_user_id"), q.Get("car_id"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, body)
}

func (h *handlers) resultAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	body, err := h.d.Fleet.Result(r.Context(), q.Get("max_user_id"), q.Get("car_id"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, body)
}

func (h *handlers) commandAPI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MaxUserID string `json:"max_user_id"`
		CarID     string `json:"car_id"`
		vehicle.Request
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "команда", http.StatusBadRequest)
		return
	}
	result, err := h.d.Fleet.Command(r.Context(), body.MaxUserID, body.CarID, body.Request)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, result)
}

func (h *handlers) pairPage(w http.ResponseWriter, r *http.Request) {
	code := strings.ToLower(strings.TrimSpace(r.PathValue("code")))
	if r.Method == http.MethodGet {
		var maxLink, telegramLink string
		if h.d.Bot != nil {
			maxLink, _ = h.d.Bot.BotLink(r.Context(), code)
		}
		if h.d.TelegramBot != nil {
			telegramLink, _ = h.d.TelegramBot.Link(code)
		}
		if maxLink != "" || telegramLink != "" {
			if !bot.IsFingerprint(code) {
				if _, _, err := h.d.DB.Lookup(r.Context(), code); err != nil {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					page(w, "Не вышло", bot.PublicErr(err), false)
					return
				}
			}
			w.Header().Set("Cache-Control", "no-store")
			if maxLink == "" {
				http.Redirect(w, r, telegramLink, http.StatusFound)
				return
			}
			if telegramLink == "" {
				http.Redirect(w, r, maxLink, http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><meta charset=utf-8><title>Привязка</title><body style="font-family:sans-serif;background:#0c1218;color:#fff;padding:32px"><h1>Выберите мессенджер</h1><p><a href="%s">MAX</a></p><p><a href="%s">Telegram</a></p>`, html(maxLink), html(telegramLink))
			return
		}
	}

	if h.d.MaxToken != "" || h.d.TelegramToken != "" {
		http.Error(w, "Бот временно недоступен", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "форма", http.StatusBadRequest)
			return
		}
		carID, err := h.d.Fleet.Claim(r.Context(), code, r.FormValue("max_user_id"))
		if err != nil {
			page(w, "Не вышло", bot.PublicErr(err), true)
			return
		}
		page(w, "Машина привязана", carID, false)
		return
	}
	page(w, "Привязка", "Введи свой id в Максе. Код с экрана действует десять минут и один раз.", true)
}
