package httpapi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"q05/internal/fleet"
	"q05/internal/mqtt"
	"q05/internal/store"
)

func TestWebRegisterChallengeAndAPI(t *testing.T) {
	db := store.NewMemory()
	svc := fleet.New(db, &mqtt.Server{}, "", nil)
	mux := http.NewServeMux()
	Register(mux, Deps{DB: db, Fleet: svc, BotToken: "bot-secret", MaxToken: "max-secret"})

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pubkey := base64.StdEncoding.EncodeToString(spki)

	reg := httptest.NewRequest(http.MethodPost, "/app/web/register", strings.NewReader(`{"pubkey":"`+pubkey+`"}`))
	reg.Header.Set("Content-Type", "application/json")
	reg.Header.Set("X-Q05-Platform", "web")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, reg)
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	cookie := rec.Result().Cookies()[0]
	if cookie.Name != "q05_web_app" || !cookie.HttpOnly {
		t.Fatal(cookie)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil || !strings.HasPrefix(session.ID, "web:") {
		t.Fatal(session, err)
	}

	chalReq := httptest.NewRequest(http.MethodPost, "/app/web/challenge", nil)
	chalReq.Header.Set("X-Q05-Platform", "web")
	chalReq.AddCookie(cookie)
	chalRec := httptest.NewRecorder()
	mux.ServeHTTP(chalRec, chalReq)
	if chalRec.Code != 200 {
		t.Fatal(chalRec.Code, chalRec.Body)
	}
	var chal struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(chalRec.Body.Bytes(), &chal); err != nil || chal.Challenge == "" {
		t.Fatal(chalRec.Body.String())
	}
	sum := sha256.Sum256([]byte(chal.Challenge))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	rb, sb := r.Bytes(), s.Bytes()
	copy(sig[32-len(rb):32], rb)
	copy(sig[64-len(sb):64], sb)
	sigB64 := base64.StdEncoding.EncodeToString(sig)

	cars := httptest.NewRequest(http.MethodGet, "/app/api/cars", nil)
	cars.Header.Set("X-Q05-Platform", "web")
	cars.Header.Set("X-Q05-Web-Challenge", chal.Challenge)
	cars.Header.Set("X-Q05-Web-Sig", sigB64)
	cars.AddCookie(cookie)
	carsRec := httptest.NewRecorder()
	mux.ServeHTTP(carsRec, cars)
	if carsRec.Code != 200 {
		t.Fatal(carsRec.Code, carsRec.Body)
	}

	stolen := httptest.NewRequest(http.MethodGet, "/app/api/cars", nil)
	stolen.Header.Set("X-Q05-Platform", "web")
	stolen.AddCookie(cookie)
	stolenRec := httptest.NewRecorder()
	mux.ServeHTTP(stolenRec, stolen)
	if stolenRec.Code != 401 {
		t.Fatal("cookie without proof must fail", stolenRec.Code)
	}

	fp := strings.Repeat("cd", 32)
	pair := httptest.NewRequest(http.MethodPost, "/app/web/pair", strings.NewReader(`{"code":"https://example.test/pair/`+fp+`"}`))
	pair.Header.Set("Content-Type", "application/json")
	pair.Header.Set("X-Q05-Platform", "web")
	pair.Header.Set("X-Q05-Web-Challenge", chal.Challenge)
	pair.Header.Set("X-Q05-Web-Sig", sigB64)
	pair.AddCookie(cookie)
	pairRec := httptest.NewRecorder()
	mux.ServeHTTP(pairRec, pair)
	if pairRec.Code != 200 {
		t.Fatal(pairRec.Code, pairRec.Body)
	}
	owns, err := db.Owns(t.Context(), session.ID, mustJSONField(t, pairRec.Body.Bytes(), "car_id"))
	if err != nil || !owns {
		t.Fatal(owns, err)
	}

	_, code, err := db.Enroll(t.Context(), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	enrollPair := httptest.NewRequest(http.MethodPost, "/app/web/pair", strings.NewReader(`{"code":"https://example.test/pair/`+code+`"}`))
	enrollPair.Header.Set("Content-Type", "application/json")
	enrollPair.Header.Set("X-Q05-Platform", "web")
	enrollPair.Header.Set("X-Q05-Web-Challenge", chal.Challenge)
	enrollPair.Header.Set("X-Q05-Web-Sig", sigB64)
	enrollPair.AddCookie(cookie)
	enrollRec := httptest.NewRecorder()
	mux.ServeHTTP(enrollRec, enrollPair)
	if enrollRec.Code != 200 {
		t.Fatal(enrollRec.Code, enrollRec.Body)
	}
}

func TestWebAuthDoesNotBreakMax(t *testing.T) {
	db := store.NewMemory()
	svc := fleet.New(db, &mqtt.Server{}, "", nil)
	mux := http.NewServeMux()
	Register(mux, Deps{DB: db, Fleet: svc, MaxToken: "max-secret", TelegramToken: "tg-secret", BotToken: "bot"})
	raw := appLaunch("max-secret", "42", "Max", time.Now())
	req := httptest.NewRequest(http.MethodPost, "/app/auth", strings.NewReader(raw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	cookie := rec.Result().Cookies()[0]
	if cookie.Name != "q05_app" {
		t.Fatal(cookie.Name)
	}
	cars := httptest.NewRequest(http.MethodGet, "/app/api/cars", nil)
	cars.AddCookie(cookie)
	carsRec := httptest.NewRecorder()
	mux.ServeHTTP(carsRec, cars)
	if carsRec.Code != 200 {
		t.Fatal(carsRec.Code, carsRec.Body)
	}
}

func mustJSONField(t *testing.T, raw []byte, key string) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	return body[key]
}

func TestWebGrantKeyIsolation(t *testing.T) {
	h := &handlers{d: Deps{MaxToken: "same", TelegramToken: "same", BotToken: "bot"}}
	device := "device_web01"
	until := time.Now().Add(time.Minute)
	maxGrant := h.signGrant("42", device, until)
	webGrant := h.signGrant("web:abcd", device, until)
	if h.grantOK("web:abcd", device, maxGrant) || h.grantOK("42", device, webGrant) {
		t.Fatal("web grant crossed with max")
	}
	if !h.grantOK("web:abcd", device, webGrant) {
		t.Fatal("web grant rejected")
	}
}
