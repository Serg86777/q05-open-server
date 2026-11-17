package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"q05/internal/store"
)

func TestCommandStatusVisibleOnlyToOwner(t *testing.T) {
	_, _, mux, _, db := testApp(t, "bot-secret", "", "")
	ctx := t.Context()
	car, err := db.Adopt(ctx, strings.Repeat("ab", 32), "42")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.MarkSeen(ctx, strings.Repeat("ab", 32)); err != nil {
		t.Fatal(err)
	}
	other, err := db.Adopt(ctx, strings.Repeat("cd", 32), "77")
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.CreateAction(ctx, store.CommandLog{CarID: car, UserID: "42", Code: "lock", Label: "Закрыть", Expected: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.BeginCommandSend(ctx, id, car, "Lock", "id"); err != nil {
		t.Fatal(err)
	}
	if err = db.UnknownCommandSend(ctx, "id"); err != nil {
		t.Fatal(err)
	}
	cookie := appCookie(t, mux)
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	rec := get("/app/api/cars")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status": "unknown"`) {
		t.Fatalf("cars: %d %s", rec.Code, rec.Body.String())
	}
	rec = get("/app/api/journal?part=commands&car_id=" + car)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status": "unknown"`) {
		t.Fatalf("journal: %d %s", rec.Code, rec.Body.String())
	}
	rec = get("/app/api/journal?part=commands&car_id=" + other)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("other owner: %d %s", rec.Code, rec.Body.String())
	}
}
