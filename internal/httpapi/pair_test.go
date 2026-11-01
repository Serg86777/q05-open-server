package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"q05/internal/maxbot"
)

type stubMax struct {
	name string
}

func (s stubMax) BotName(context.Context) (string, error) { return s.name, nil }
func (s stubMax) Next(context.Context, int64) ([]maxbot.Event, int64, error) {
	return nil, 0, nil
}
func (s stubMax) Show(context.Context, int64, string, string, maxbot.View) (string, error) {
	return "m", nil
}

func TestQRRedirectsToCurrentBot(t *testing.T) {
	_, b, mux, _, _ := testApp(t, "", "http://example.test", "secret")
	b.MaxBot = "oldbot"
	b.SetClient(stubMax{name: "q05car"})

	req := httptest.NewRequest(http.MethodPost, "/v1/enroll", strings.NewReader(`{"fingerprint":"`+strings.Repeat("ab", 32)+`"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var enrolled struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &enrolled); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimPrefix(enrolled.URL, "http://example.test")
	if !strings.HasPrefix(path, "/pair/") {
		t.Fatalf("%s", enrolled.URL)
	}

	req = httptest.NewRequest(http.MethodGet, path, nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	code := strings.TrimPrefix(path, "/pair/")
	want := "https://max.ru/q05car?start=" + code
	if rec.Header().Get("Location") != want {
		t.Fatalf("%s", rec.Header().Get("Location"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s", rec.Header().Get("Cache-Control"))
	}
	if got := b.BotName(); got != "q05car" {
		t.Fatalf("stored %s", got)
	}
}

func TestFingerprintQRRedirectsBeforeTheCarConnects(t *testing.T) {
	_, b, mux, _, mem := testApp(t, "", "http://example.test", "")
	b.MaxBot = "oldbot"
	b.SetClient(stubMax{name: "q05car"})
	fp := strings.Repeat("ab", 32)
	req := httptest.NewRequest(http.MethodGet, "/pair/"+fp, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Location") != "https://max.ru/q05car?start="+fp {
		t.Fatalf("%s", rec.Header().Get("Location"))
	}
	ok, err := mem.Confirmed(context.Background(), fp)
	if err != nil || ok {
		t.Fatalf("fingerprint stored before confirm: %v %v", ok, err)
	}
}

func TestPairPageWithoutBotStaysAForm(t *testing.T) {
	_, _, mux, _, mem := testApp(t, "", "", "")
	_, code, err := mem.Enroll(context.Background(), strings.Repeat("ef", 32))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/pair/"+code, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "max_user_id") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
