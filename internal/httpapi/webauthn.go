package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"golang.org/x/crypto/bcrypt"

	"q05/internal/store"
)

type waSession struct {
	kind   string
	data   webauthn.SessionData
	expiry time.Time
}

type waUser struct {
	id   string
	name string
	creds []webauthn.Credential
}

func (u *waUser) WebAuthnID() []byte          { return []byte(u.id) }
func (u *waUser) WebAuthnName() string        { return u.name }
func (u *waUser) WebAuthnDisplayName() string { return u.name }
func (u *waUser) WebAuthnCredentials() []webauthn.Credential {
	return u.creds
}

func (h *handlers) ensureWebAuthn() (*webauthn.WebAuthn, error) {
	h.waOnce.Do(func() {
		origin := strings.TrimSpace(h.d.PublicURL)
		if origin == "" {
			h.waErr = errWebAuthnConfig
			return
		}
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Hostname() != "localhost") {
			h.waErr = errWebAuthnConfig
			return
		}
		rpID := u.Hostname()
		h.wa, h.waErr = webauthn.New(&webauthn.Config{
			RPID:                 rpID,
			RPDisplayName:        "Q05",
			RPOrigins:            []string{strings.TrimRight(origin, "/")},
			EncodeUserIDAsString: true,
		})
	})
	return h.wa, h.waErr
}

var errWebAuthnConfig = errString("биометрия")

type errString string

func (e errString) Error() string { return string(e) }

func (h *handlers) requireWebPlatform(r *http.Request) bool {
	return r.Header.Get("X-Q05-Platform") == "web"
}

func (h *handlers) appWebAuthnRegisterBegin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireWebPlatform(r) {
		http.Error(w, "биометрия", http.StatusForbidden)
		return
	}
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	device := r.Header.Get("X-Q05-Device")
	if !deviceOK(device) {
		http.Error(w, "устройство", http.StatusBadRequest)
		return
	}
	var body struct {
		Pin string `json:"pin"`
	}
	_ = readJSON(r, &body)
	state, err := h.d.DB.LoadPin(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !state.Enabled || state.Hash == "" {
		http.Error(w, "пароль", http.StatusConflict)
		return
	}
	if !h.grantOK(user, device, r.Header.Get("X-Q05-Grant")) {
		if !pinCode(body.Pin) || bcrypt.CompareHashAndPassword([]byte(state.Hash), []byte(body.Pin)) != nil {
			writeAppErr(w, "unauthorized")
			return
		}
	}
	wa, err := h.ensureWebAuthn()
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	who, err := h.waUser(r.Context(), user, device)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	resident := false
	creation, session, err := wa.BeginRegistration(who,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			AuthenticatorAttachment: protocol.Platform,
			ResidentKey:             protocol.ResidentKeyRequirementPreferred,
			RequireResidentKey:      &resident,
			UserVerification:        protocol.VerificationRequired,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	h.putWASession(user, device, "reg", *session)
	writeJSON(w, creation)
}

func (h *handlers) appWebAuthnRegisterFinish(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireWebPlatform(r) {
		http.Error(w, "биометрия", http.StatusForbidden)
		return
	}
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	device := r.Header.Get("X-Q05-Device")
	if !deviceOK(device) {
		http.Error(w, "устройство", http.StatusBadRequest)
		return
	}
	// Finish is bound to the short-lived register session from begin (PIN or grant already checked).
	if _, ok := h.waSess.Load(user + "\x00" + device + "\x00" + "reg"); !ok {
		writeAppErr(w, "unauthorized")
		return
	}
	wa, err := h.ensureWebAuthn()
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	session, ok := h.takeWASession(user, device, "reg")
	if !ok {
		http.Error(w, "сессия", http.StatusBadRequest)
		return
	}
	who, err := h.waUser(r.Context(), user, device)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	cred, err := wa.FinishRegistration(who, session, r)
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	if err := h.d.DB.SaveWebAuthnCred(r.Context(), store.WebAuthnCred{
		UserID: user,
		Device: device,
		CredID: base64.RawURLEncoding.EncodeToString(cred.ID),
		Data:   raw,
	}); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (h *handlers) appWebAuthnLoginBegin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireWebPlatform(r) {
		http.Error(w, "биометрия", http.StatusForbidden)
		return
	}
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	device := r.Header.Get("X-Q05-Device")
	if !deviceOK(device) {
		http.Error(w, "устройство", http.StatusBadRequest)
		return
	}
	state, err := h.d.DB.LoadPin(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !state.Enabled || state.Hash == "" {
		http.Error(w, "пароль", http.StatusConflict)
		return
	}
	if now := time.Now(); now.Before(state.LockUntil) {
		writeJSON(w, map[string]any{"ok": false, "lock_for": lockSeconds(state.LockUntil.Sub(now))})
		return
	}
	wa, err := h.ensureWebAuthn()
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	who, err := h.waUser(r.Context(), user, device)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if len(who.creds) == 0 {
		http.Error(w, "биометрия", http.StatusNotFound)
		return
	}
	assertion, session, err := wa.BeginLogin(who,
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	h.putWASession(user, device, "login", *session)
	writeJSON(w, assertion)
}

func (h *handlers) appWebAuthnLoginFinish(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireWebPlatform(r) {
		http.Error(w, "биометрия", http.StatusForbidden)
		return
	}
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	device := r.Header.Get("X-Q05-Device")
	if !deviceOK(device) {
		http.Error(w, "устройство", http.StatusBadRequest)
		return
	}
	wa, err := h.ensureWebAuthn()
	if err != nil {
		http.Error(w, "биометрия", http.StatusBadRequest)
		return
	}
	session, ok := h.takeWASession(user, device, "login")
	if !ok {
		http.Error(w, "сессия", http.StatusBadRequest)
		return
	}
	who, err := h.waUser(r.Context(), user, device)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if _, err := wa.FinishLogin(who, session, r); err != nil {
		http.Error(w, "биометрия", http.StatusUnauthorized)
		return
	}
	state, err := h.d.DB.LoadPin(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !state.Enabled || state.Hash == "" {
		http.Error(w, "пароль", http.StatusConflict)
		return
	}
	now := time.Now()
	if now.Before(state.LockUntil) {
		writeJSON(w, map[string]any{"ok": false, "lock_for": lockSeconds(state.LockUntil.Sub(now))})
		return
	}
	grant, until := "", time.Time{}
	if state.Skip > 0 {
		until = now.Add(state.Skip)
		grant = h.signGrant(user, device, until)
	}
	body := map[string]any{"ok": true, "grant": grant}
	if !until.IsZero() {
		body["until"] = until.Unix()
	}
	writeJSON(w, body)
}

func (h *handlers) appWebAuthnDelete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.requireWebPlatform(r) {
		http.Error(w, "биометрия", http.StatusForbidden)
		return
	}
	user, err := h.appUser(r)
	if err != nil {
		writeAppAuthErr(w, err)
		return
	}
	device := r.Header.Get("X-Q05-Device")
	if !deviceOK(device) {
		http.Error(w, "устройство", http.StatusBadRequest)
		return
	}
	if err := h.d.DB.DeleteWebAuthnCreds(r.Context(), user, device); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (h *handlers) waUser(ctx context.Context, user, device string) (*waUser, error) {
	name, err := h.d.DB.PersonName(ctx, user)
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = user
	}
	rows, err := h.d.DB.WebAuthnCreds(ctx, user, device)
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		var cred webauthn.Credential
		if json.Unmarshal(row.Data, &cred) != nil || len(cred.ID) == 0 {
			continue
		}
		creds = append(creds, cred)
	}
	return &waUser{id: user, name: name, creds: creds}, nil
}

func (h *handlers) putWASession(user, device, kind string, data webauthn.SessionData) {
	h.waSess.Store(user+"\x00"+device+"\x00"+kind, waSession{
		kind:   kind,
		data:   data,
		expiry: time.Now().Add(2 * time.Minute),
	})
}

func (h *handlers) takeWASession(user, device, kind string) (webauthn.SessionData, bool) {
	key := user + "\x00" + device + "\x00" + kind
	raw, ok := h.waSess.LoadAndDelete(key)
	if !ok {
		return webauthn.SessionData{}, false
	}
	sess, ok := raw.(waSession)
	if !ok || sess.kind != kind || time.Now().After(sess.expiry) {
		return webauthn.SessionData{}, false
	}
	return sess.data, true
}
