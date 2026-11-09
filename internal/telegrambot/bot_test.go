package telegrambot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/mqtt"
	"q05/internal/store"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStartPairsAndShowsApp(t *testing.T) {
	db := store.NewMemory()
	svc := fleet.New(db, &mqtt.Server{}, "", nil)
	core := bot.New(svc, db, "", "")
	b := New(core, "token", "testbot", "https://example.com")
	fp := strings.Repeat("ab", 32)
	var sent map[string]any
	b.client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{}}`)), Header: make(http.Header)}, nil
	})}
	raw := `{"update_id":1,"message":{"text":"/start ` + fp + `","chat":{"id":42,"type":"private"},"from":{"id":42}}}`
	var u update
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	b.handle(context.Background(), u)
	rows, err := db.Cars(context.Background(), "telegram:42")
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if _, ok := sent["reply_markup"]; !ok {
		t.Fatal(sent)
	}
	if link, ok := b.Link(fp); !ok || !strings.HasPrefix(link, "https://t.me/testbot?start=") {
		t.Fatal(link, ok)
	}
}
