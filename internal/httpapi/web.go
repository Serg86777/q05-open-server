package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"q05/internal/bot"
	"q05/internal/maxapp"
	"q05/internal/store"
	"q05/internal/webapp"
)

const webCookie = "q05_web_app"

func (h *handlers) webSecret() string {
	if h.d.BotToken != "" {
		return h.d.BotToken
	}
	return h.d.MaxToken
}

func (h *handlers) appWebRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("X-Q05-Platform") != "web" || h.d.DB == nil || h.webSecret() == "" {
		writeAppErr(w, "unauthorized")
		return
	}
	var body struct {
		PubKey string `json:"pubkey"`
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "ключ", http.StatusBadRequest)
		return
	}
	if _, err := webapp.ParsePubKey(strings.TrimSpace(body.PubKey)); err != nil {
		http.Error(w, "ключ", http.StatusBadRequest)
		return
	}
	now := time.Now()
	dev, err := h.d.DB.RegisterWebDevice(r.Context(), body.PubKey, now)
	if err != nil {
		if errors.Is(err, store.ErrWebPubKey) {
			http.Error(w, "ключ", http.StatusBadRequest)
			return
		}
		writeStoreErr(w, err)
		return
	}
	raw, exp := webapp.Session(h.webSecret(), dev.ID, now)
	maxAge := int(time.Until(exp).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     webCookie,
		Value:    raw,
		Path:     "/app",
		Expires:  exp,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	user := "web:" + dev.ID
	name, _ := h.d.DB.PersonName(r.Context(), user)
	if name == "" {
		name = "Web"
		_ = h.d.DB.RememberName(r.Context(), user, name)
	}
	writeJSON(w, map[string]any{"id": user, "name": name, "expires": exp.Unix()})
}

func (h *handlers) appWebChallenge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("X-Q05-Platform") != "web" || h.d.DB == nil || h.webSecret() == "" {
		writeAppErr(w, "unauthorized")
		return
	}
	deviceID, err := h.webDeviceFromCookie(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		http.Error(w, "challenge", http.StatusInternalServerError)
		return
	}
	challenge := hex.EncodeToString(nonce[:])
	exp := time.Now().Add(webapp.ChallengeTTL)
	if err := h.d.DB.SetWebChallenge(r.Context(), deviceID, challenge, exp); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"challenge": challenge, "expires": exp.Unix()})
}

func (h *handlers) appWebPair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	if !strings.HasPrefix(user, "web:") {
		writeAppErr(w, "unauthorized")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "код", http.StatusBadRequest)
		return
	}
	code := extractPairCode(body.Code)
	if code == "" {
		http.Error(w, "код", http.StatusBadRequest)
		return
	}
	if h.d.Fleet == nil || h.d.DB == nil {
		http.Error(w, "пара", http.StatusBadRequest)
		return
	}
	// APK QR is /pair/<fingerprint>; one-time enroll codes are optional.
	var carID string
	if strings.HasPrefix(code, store.SharePrefix) {
		db, ok := h.d.DB.(shareStore)
		if !ok {
			http.Error(w, "Общий доступ недоступен", http.StatusServiceUnavailable)
			return
		}
		carID, err = db.AcceptShare(r.Context(), user, code)
	} else if bot.IsFingerprint(code) {
		carID, err = h.d.DB.Adopt(r.Context(), code, user)
	} else {
		carID, err = h.d.Fleet.Claim(r.Context(), code, user)
	}
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"car_id": carID})
}

func extractPairCode(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if i := strings.Index(raw, "/pair/"); i >= 0 {
		raw = raw[i+len("/pair/"):]
	}
	if q := strings.IndexAny(raw, "?#"); q >= 0 {
		raw = raw[:q]
	}
	raw = strings.Trim(raw, "/")
	if raw == "" || len(raw) > 128 || strings.ContainsAny(raw, " \t\r\n") {
		return ""
	}
	return raw
}

func (h *handlers) webDeviceFromCookie(r *http.Request) (string, error) {
	cookie, err := r.Cookie(webCookie)
	if err != nil || cookie.Value == "" {
		return "", maxapp.ErrDenied
	}
	deviceID, err := webapp.User(h.webSecret(), cookie.Value, time.Now())
	if err != nil {
		if errors.Is(err, webapp.ErrStale) {
			return "", maxapp.ErrStale
		}
		return "", maxapp.ErrDenied
	}
	return deviceID, nil
}

func (h *handlers) webUser(r *http.Request) (string, error) {
	if h.d.DB == nil || h.webSecret() == "" {
		return "", maxapp.ErrDenied
	}
	deviceID, err := h.webDeviceFromCookie(r)
	if err != nil {
		return "", err
	}
	challenge := strings.TrimSpace(r.Header.Get("X-Q05-Web-Challenge"))
	sig := strings.TrimSpace(r.Header.Get("X-Q05-Web-Sig"))
	if challenge == "" || sig == "" {
		return "", maxapp.ErrDenied
	}
	dev, err := h.d.DB.WebDevice(r.Context(), deviceID)
	if err != nil {
		return "", maxapp.ErrDenied
	}
	now := time.Now()
	if dev.Challenge == "" || dev.Challenge != challenge || !dev.ChallengeExp.After(now) {
		return "", maxapp.ErrDenied
	}
	pub, err := webapp.ParsePubKey(dev.PubKey)
	if err != nil || !webapp.VerifyChallenge(pub, challenge, sig) {
		return "", maxapp.ErrDenied
	}
	_ = h.d.DB.TouchWebDevice(r.Context(), deviceID, now)
	return "web:" + deviceID, nil
}
