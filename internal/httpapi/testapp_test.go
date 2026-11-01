package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/maxapp"
	"q05/internal/mqtt"
	"q05/internal/store"
)

func testApp(t *testing.T, maxToken, publicURL, botToken string) (*fleet.Service, *bot.Bot, *http.ServeMux, *mqtt.Server, *store.Memory) {
	t.Helper()
	mem := store.NewMemory()
	srv := &mqtt.Server{CommandTopic: "$vdp/40001"}
	svc := fleet.New(mem, srv, "$vdp/40001", nil)
	b := bot.New(svc, mem, maxToken, "")
	mux := http.NewServeMux()
	Register(mux, Deps{
		Fleet:     svc,
		Bot:       b,
		DB:        mem,
		PublicURL: publicURL,
		BotToken:  botToken,
		MaxToken:  maxToken,
	})
	return svc, b, mux, srv, mem
}

func appCookie(t *testing.T, mux *http.ServeMux) *http.Cookie {
	t.Helper()
	raw := appLaunch("bot-secret", "42", "Анна", time.Now().Add(-time.Minute))
	req := httptest.NewRequest(http.MethodPost, "/app/auth", strings.NewReader(raw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()[0]
}

func appLaunch(token, id, name string, at time.Time) string {
	values := url.Values{
		"auth_date": {strconv.FormatInt(at.Unix(), 10)},
		"user":      {`{"id":` + id + `,"first_name":"` + name + `"}`},
	}
	pairs := make([]string, 0, len(values))
	for key, vals := range values {
		for _, v := range vals {
			pairs = append(pairs, key+"="+v)
		}
	}
	sort.Strings(pairs)
	macKey := hmac.New(sha256.New, []byte("WebAppData"))
	macKey.Write([]byte(token))
	mac := hmac.New(sha256.New, macKey.Sum(nil))
	mac.Write([]byte(strings.Join(pairs, "\n")))
	values.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	raw := values.Encode()
	if _, err := maxapp.Parse(raw, token, at.Add(time.Second)); err != nil {
		panic(err)
	}
	return raw
}

func mustCar(t *testing.T, mem *store.Memory, user, fp string) string {
	t.Helper()
	rows, err := mem.Cars(t.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Fingerprint == fp {
			return row.CarID
		}
	}
	t.Fatalf("missing %s", fp)
	return ""
}

func refreshSent(t *testing.T, rec *httptest.ResponseRecorder) bool {
	t.Helper()
	var body struct {
		Sent bool `json:"sent"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Sent
}

func postRefresh(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, carID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/app/api/refresh", strings.NewReader(`{"car_id":"`+carID+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func postPin(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/app/api/account/unlock", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func postRename(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/app/api/account/rename", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}
