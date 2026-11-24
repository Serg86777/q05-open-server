package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"q05/internal/fleet"
	"q05/internal/maxapp"
	"q05/internal/store"
)

const pinLockBase = 30 * time.Second

var pinSkips = map[int]bool{
	0:      true,
	3600:   true,
	43200:  true,
	86400:  true,
	259200: true,
	604800: true,
}

func (h *handlers) appAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	body, err := h.accountView(r.Context(), user, r.Header.Get("X-Q05-Device"), r.Header.Get("X-Q05-Grant"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, body)
}

func (h *handlers) appUnlock(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	var body struct {
		Pin    string `json:"pin"`
		Device string `json:"device"`
	}
	if err := readJSON(r, &body); err != nil || !pinCode(body.Pin) {
		http.Error(w, "пароль", http.StatusBadRequest)
		return
	}
	grant, until, wait, left, ok, err := h.checkPin(r.Context(), user, body.Device, body.Pin)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !ok {
		writeJSON(w, map[string]any{"ok": false, "lock_for": lockSeconds(wait), "left": left})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "grant": grant, "until": until.Unix()})
}

func (h *handlers) appSetPin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	var body struct {
		Pin string `json:"pin"`
	}
	if err := readJSON(r, &body); err != nil || !pinCode(body.Pin) {
		http.Error(w, "пароль", http.StatusBadRequest)
		return
	}
	state, err := h.d.DB.LoadPin(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Pin), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "пароль", http.StatusBadRequest)
		return
	}
	state.Hash = string(hash)
	state.Enabled = true
	state.Fails = 0
	state.LockUntil = time.Time{}
	state.Step = 0
	if err := h.d.DB.SavePin(r.Context(), user, state); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (h *handlers) appPinSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
		Skip    *int  `json:"skip"`
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "настройка", http.StatusBadRequest)
		return
	}
	state, err := h.d.DB.LoadPin(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if state.Hash == "" {
		http.Error(w, "пароль", http.StatusConflict)
		return
	}
	if body.Enabled != nil {
		state.Enabled = *body.Enabled
		if !*body.Enabled {
			device := r.Header.Get("X-Q05-Device")
			if deviceOK(device) {
				_ = h.d.DB.DeleteWebAuthnCreds(r.Context(), user, device)
			}
		}
	}
	if body.Skip != nil {
		if !pinSkips[*body.Skip] {
			http.Error(w, "период", http.StatusBadRequest)
			return
		}
		state.Skip = time.Duration(*body.Skip) * time.Second
	}
	if err := h.d.DB.SavePin(r.Context(), user, state); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (h *handlers) appRelease(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	var body struct {
		CarID string `json:"car_id"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.CarID) == "" {
		http.Error(w, "машина", http.StatusBadRequest)
		return
	}
	if err := h.d.DB.Release(r.Context(), user, strings.TrimSpace(body.CarID)); err != nil {
		if errors.Is(err, store.ErrBadCode) {
			writeStoreErr(w, fleet.ErrNotOwner)
			return
		}
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (h *handlers) appRename(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	var body struct {
		CarID string `json:"car_id"`
		Name  string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.CarID) == "" || !store.ValidTitle(body.Name) {
		http.Error(w, "имя", http.StatusBadRequest)
		return
	}
	ok, err := h.d.DB.Owns(r.Context(), user, strings.TrimSpace(body.CarID))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !ok {
		writeStoreErr(w, fleet.ErrNotOwner)
		return
	}
	if err := h.d.DB.SetTitle(r.Context(), strings.TrimSpace(body.CarID), body.Name); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (h *handlers) accountView(ctx context.Context, user, device, grant string) (map[string]any, error) {
	name, err := h.d.DB.PersonName(ctx, user)
	if err != nil {
		return nil, err
	}
	state, err := h.d.DB.LoadPin(ctx, user)
	if err != nil {
		return nil, err
	}
	wait := time.Until(state.LockUntil)
	if wait < 0 {
		wait = 0
	}
	unlocked := state.Hash == "" || !state.Enabled || h.grantOK(user, device, grant)
	bio := false
	if deviceOK(device) {
		bio, _ = h.d.DB.HasWebAuthnCred(ctx, user, device)
	}
	body := map[string]any{
		"id":       user,
		"name":     name,
		"pin":      state.Hash != "",
		"pin_on":   state.Enabled && state.Hash != "",
		"skip":     int(state.Skip / time.Second),
		"lock_for": lockSeconds(wait),
		"unlocked": unlocked,
		"bio":      bio,
	}
	if !unlocked {
		return body, nil
	}
	rows, err := h.d.DB.Cars(ctx, user)
	if err != nil {
		return nil, err
	}
	cars := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		model, _ := h.d.DB.Model(ctx, row.CarID)
		title, _ := h.d.DB.Title(ctx, row.CarID)
		cars = append(cars, map[string]any{"car_id": row.CarID, "model": model, "title": title})
	}
	body["cars"] = cars
	return body, nil
}

func (h *handlers) checkPin(ctx context.Context, user, device, pin string) (string, time.Time, time.Duration, int, bool, error) {
	state, err := h.d.DB.LoadPin(ctx, user)
	if err != nil {
		return "", time.Time{}, 0, 0, false, err
	}
	now := time.Now()
	if now.Before(state.LockUntil) {
		return "", time.Time{}, state.LockUntil.Sub(now), 0, false, nil
	}
	if state.Hash == "" || bcrypt.CompareHashAndPassword([]byte(state.Hash), []byte(pin)) != nil {
		wait := notePinFail(&state, now)
		if err := h.d.DB.SavePin(ctx, user, state); err != nil {
			return "", time.Time{}, 0, 0, false, err
		}
		left := 0
		if wait == 0 {
			left = 3 - state.Fails
		}
		return "", time.Time{}, wait, left, false, nil
	}
	state.Fails = 0
	state.Step = 0
	state.LockUntil = time.Time{}
	if err := h.d.DB.SavePin(ctx, user, state); err != nil {
		return "", time.Time{}, 0, 0, false, err
	}
	if state.Skip <= 0 {
		return "", time.Time{}, 0, 0, true, nil
	}
	until := now.Add(state.Skip)
	return h.signGrant(user, device, until), until, 0, 0, true, nil
}

func notePinFail(state *store.PinState, now time.Time) time.Duration {
	state.Fails++
	if state.Fails < 3 {
		return 0
	}
	wait := pinLockBase << state.Step
	if state.Step < 20 {
		state.Step++
	}
	state.Fails = 0
	state.LockUntil = now.Add(wait)
	return wait
}

func (h *handlers) grantOK(user, device, grant string) bool {
	gotUser, gotDevice, until, ok := h.openGrant(grant)
	return ok && gotUser == user && gotDevice == device && time.Now().Before(until)
}

func (h *handlers) signGrant(user, device string, until time.Time) string {
	key := h.grantKey(user)
	if !deviceOK(device) || key == "" {
		return ""
	}
	payload := user + "\n" + device + "\n" + strconv.FormatInt(until.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(payload))
	raw := payload + "\n" + hex.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func (h *handlers) openGrant(grant string) (string, string, time.Time, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(grant))
	if err != nil {
		return "", "", time.Time{}, false
	}
	parts := strings.Split(string(raw), "\n")
	if len(parts) != 4 {
		return "", "", time.Time{}, false
	}
	sec, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", "", time.Time{}, false
	}
	key := h.grantKey(parts[0])
	if key == "" {
		return "", "", time.Time{}, false
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(parts[0] + "\n" + parts[1] + "\n" + parts[2]))
	sum, err := hex.DecodeString(parts[3])
	if err != nil || !hmac.Equal(sum, mac.Sum(nil)) {
		return "", "", time.Time{}, false
	}
	return parts[0], parts[1], time.Unix(sec, 0), true
}

func pinCode(pin string) bool {
	if len(pin) != 4 {
		return false
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func deviceOK(device string) bool {
	if len(device) < 8 || len(device) > 64 {
		return false
	}
	for _, r := range device {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

func lockSeconds(wait time.Duration) int {
	if wait <= 0 {
		return 0
	}
	sec := int(wait.Seconds() + 0.999)
	if sec < 1 {
		return 1
	}
	return sec
}

func writeAppAuthErr(w http.ResponseWriter, err error) {
	kind := "unauthorized"
	if errors.Is(err, maxapp.ErrStale) {
		kind = "expired"
	}
	writeAppErr(w, kind)
}

func (h *handlers) grantKey(user string) string {
	if strings.HasPrefix(user, "telegram:") {
		return h.d.TelegramToken
	}
	if strings.HasPrefix(user, "web:") {
		secret := h.webSecret()
		if secret == "" {
			return ""
		}
		return "web-grant:" + secret
	}
	return h.d.MaxToken
}
