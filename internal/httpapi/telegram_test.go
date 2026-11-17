package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/mqtt"
	"q05/internal/store"
	"q05/internal/telegrambot"
)

func TestTelegramAuthIsolation(t *testing.T) {
	db := store.NewMemory()
	svc := fleet.New(db, &mqtt.Server{}, "", nil)
	fp := strings.Repeat("ab", 32)
	car, err := db.Adopt(t.Context(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkSeen(t.Context(), fp); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, Deps{DB: db, Fleet: svc, MaxToken: "max-secret", TelegramToken: "tg-secret"})
	auth := func(token string, when time.Time) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/app/auth", strings.NewReader(appLaunch(token, "42", "T", when)))
		req.Header.Set("X-Q05-Platform", "telegram")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	rec := auth("tg-secret", time.Now())
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	cookie := rec.Result().Cookies()[0]
	if cookie.Name != "q05_telegram_app" {
		t.Fatal(cookie)
	}
	req := httptest.NewRequest("GET", "/app/api/cars", nil)
	req.Header.Set("X-Q05-Platform", "telegram")
	req.AddCookie(cookie)
	cars := httptest.NewRecorder()
	mux.ServeHTTP(cars, req)
	if cars.Code != 200 || strings.Contains(cars.Body.String(), car) {
		t.Fatal(cars.Code, cars.Body)
	}
	req = httptest.NewRequest("GET", "/app/api/cars", nil)
	req.AddCookie(cookie)
	denied := httptest.NewRecorder()
	mux.ServeHTTP(denied, req)
	if denied.Code != 401 {
		t.Fatal(denied.Code)
	}
	if got := auth("max-secret", time.Now()); got.Code != 401 {
		t.Fatal(got.Code)
	}
	if got := auth("tg-secret", time.Now().Add(-11*time.Minute)); got.Code != 401 {
		t.Fatal(got.Code)
	}
}

func TestPairPageBothPlatforms(t *testing.T) {
	db := store.NewMemory()
	svc := fleet.New(db, &mqtt.Server{}, "", nil)
	core := bot.New(svc, db, "", "maxbot")
	tg := telegrambot.New(core, "token", "testbot", "https://example.com")
	_, code, err := db.Enroll(t.Context(), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, Deps{DB: db, Fleet: svc, Bot: core, TelegramBot: tg})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/pair/"+code, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "https://max.ru/") || !strings.Contains(rec.Body.String(), "https://t.me/") {
		t.Fatal(rec.Code, rec.Body)
	}
}

func TestTelegramPINGrantIsolation(t *testing.T) {
	h := &handlers{d: Deps{MaxToken: "same-secret", TelegramToken: "same-secret"}}
	device := "device_1234"
	grant := h.signGrant("42", device, time.Now().Add(time.Minute))
	if !h.grantOK("42", device, grant) || h.grantOK("telegram:42", device, grant) {
		t.Fatal("MAX grant crossed identities")
	}
	tgGrant := h.signGrant("telegram:42", device, time.Now().Add(time.Minute))
	if !h.grantOK("telegram:42", device, tgGrant) || h.grantOK("42", device, tgGrant) {
		t.Fatal("Telegram grant crossed identities")
	}
}
