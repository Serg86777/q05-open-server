package httpapi

import (
	"net/http"
	"sync"

	"github.com/go-webauthn/webauthn/webauthn"
)

func Register(mux *http.ServeMux, d Deps) {
	h := &handlers{d: d}
	mux.HandleFunc("GET /", homePage)
	mux.HandleFunc("GET /pair/{code}", h.pairPage)
	mux.HandleFunc("POST /pair/{code}", h.pairPage)
	mux.HandleFunc("POST /v1/enroll", h.enroll)
	mux.HandleFunc("POST /v1/pair", h.botAuth(h.pairAPI))
	mux.HandleFunc("GET /v1/cars", h.botAuth(h.carsAPI))
	mux.HandleFunc("GET /v1/state", h.botAuth(h.stateAPI))
	mux.HandleFunc("GET /v1/result", h.botAuth(h.resultAPI))
	mux.HandleFunc("POST /v1/command", h.botAuth(h.commandAPI))
	mux.HandleFunc("POST /app/auth", h.appAuth)
	mux.HandleFunc("POST /app/web/register", h.appWebRegister)
	mux.HandleFunc("POST /app/web/challenge", h.appWebChallenge)
	mux.HandleFunc("POST /app/web/pair", h.appWebPair)
	mux.HandleFunc("POST /app/api/wake", h.appWake)
	mux.HandleFunc("GET /app/api/cars", h.appCars)
	mux.HandleFunc("POST /app/api/refresh", h.appRefresh)
	mux.HandleFunc("POST /app/api/hold", h.appHold)
	mux.HandleFunc("DELETE /app/api/hold", h.appHold)
	mux.HandleFunc("GET /app/api/account", h.appAccount)
	mux.HandleFunc("POST /app/api/account/unlock", h.appUnlock)
	mux.HandleFunc("POST /app/api/account/pin", h.appSetPin)
	mux.HandleFunc("POST /app/api/account/settings", h.appPinSettings)
	mux.HandleFunc("POST /app/api/account/webauthn/register/begin", h.appWebAuthnRegisterBegin)
	mux.HandleFunc("POST /app/api/account/webauthn/register/finish", h.appWebAuthnRegisterFinish)
	mux.HandleFunc("POST /app/api/account/webauthn/login/begin", h.appWebAuthnLoginBegin)
	mux.HandleFunc("POST /app/api/account/webauthn/login/finish", h.appWebAuthnLoginFinish)
	mux.HandleFunc("DELETE /app/api/account/webauthn", h.appWebAuthnDelete)
	mux.HandleFunc("GET /app/api/push", h.appPush)
	mux.HandleFunc("POST /app/api/push", h.appPush)
	mux.HandleFunc("DELETE /app/api/push", h.appPush)
	mux.HandleFunc("POST /app/api/push/online", h.appPush)
	mux.HandleFunc("POST /app/api/account/share", h.appShare)
	mux.HandleFunc("DELETE /app/api/account/share", h.appShare)
	mux.HandleFunc("POST /app/api/account/release", h.appRelease)
	mux.HandleFunc("POST /app/api/account/rename", h.appRename)
	mux.HandleFunc("GET /app/api/journal", h.appJournal)
	mux.HandleFunc("POST /app/api/command", h.appCommand)
	mux.Handle("GET /app/", appFiles())
	mux.HandleFunc("GET /app", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/app/", http.StatusFound)
	})
}

type handlers struct {
	d      Deps
	waOnce sync.Once
	wa     *webauthn.WebAuthn
	waErr  error
	waSess sync.Map
}
