package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"q05/internal/bot"
)

func TestPinLocksAndThenDoubles(t *testing.T) {
	_, b, mux, _, mem := testApp(t, "bot-secret", "", "")
	_ = b
	if err := mem.RememberName(t.Context(), "42", "Анна"); err != nil {
		t.Fatal(err)
	}
	cookie := appCookie(t, mux)

	set := httptest.NewRequest(http.MethodPost, "/app/api/account/pin", strings.NewReader(`{"pin":"1234"}`))
	set.Header.Set("Content-Type", "application/json")
	set.AddCookie(cookie)
	got := httptest.NewRecorder()
	mux.ServeHTTP(got, set)
	if got.Code != http.StatusOK {
		t.Fatalf("set %d %s", got.Code, got.Body.String())
	}

	for i := 0; i < 2; i++ {
		wrong := postPin(t, mux, cookie, `{"pin":"0000","device":"device-1"}`)
		if wrong.Code != http.StatusOK || !strings.Contains(wrong.Body.String(), `"ok": false`) || strings.Contains(wrong.Body.String(), `"lock_for": 30`) {
			t.Fatalf("try %d %s", i, wrong.Body.String())
		}
	}
	locked := postPin(t, mux, cookie, `{"pin":"0000","device":"device-1"}`)
	if locked.Code != http.StatusOK || !strings.Contains(locked.Body.String(), `"lock_for": 30`) {
		t.Fatalf("lock %s", locked.Body.String())
	}
	during := postPin(t, mux, cookie, `{"pin":"1234","device":"device-1"}`)
	if !strings.Contains(during.Body.String(), `"ok": false`) || !strings.Contains(during.Body.String(), `"lock_for":`) {
		t.Fatalf("during %s", during.Body.String())
	}

	state, err := mem.LoadPin(t.Context(), "42")
	if err != nil {
		t.Fatal(err)
	}
	state.LockUntil = time.Now().Add(-time.Second)
	if err := mem.SavePin(t.Context(), "42", state); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = postPin(t, mux, cookie, `{"pin":"0000","device":"device-1"}`)
	}
	state, err = mem.LoadPin(t.Context(), "42")
	if err != nil {
		t.Fatal(err)
	}
	wait := time.Until(state.LockUntil)
	if wait < 59*time.Second || wait > 61*time.Second || state.Step != 2 {
		t.Fatalf("second lock %s step %d", wait, state.Step)
	}

	state.LockUntil = time.Time{}
	state.Fails = 0
	if err := mem.SavePin(t.Context(), "42", state); err != nil {
		t.Fatal(err)
	}
	ok := postPin(t, mux, cookie, `{"pin":"1234","device":"device-1"}`)
	if !strings.Contains(ok.Body.String(), `"ok": true`) || strings.Contains(ok.Body.String(), `"grant":"`) {
		t.Fatalf("open %s", ok.Body.String())
	}
	state, err = mem.LoadPin(t.Context(), "42")
	if err != nil || state.Step != 0 || state.Fails != 0 {
		t.Fatalf("%v %+v", err, state)
	}
}

func TestPinGrantSkipsTheNextAsk(t *testing.T) {
	_, _, mux, _, _ := testApp(t, "bot-secret", "", "")
	cookie := appCookie(t, mux)
	set := httptest.NewRequest(http.MethodPost, "/app/api/account/pin", strings.NewReader(`{"pin":"1234"}`))
	set.Header.Set("Content-Type", "application/json")
	set.AddCookie(cookie)
	mux.ServeHTTP(httptest.NewRecorder(), set)
	tune := httptest.NewRequest(http.MethodPost, "/app/api/account/settings", strings.NewReader(`{"skip":3600}`))
	tune.Header.Set("Content-Type", "application/json")
	tune.AddCookie(cookie)
	tuned := httptest.NewRecorder()
	mux.ServeHTTP(tuned, tune)
	if tuned.Code != http.StatusOK {
		t.Fatalf("skip %d %s", tuned.Code, tuned.Body.String())
	}
	opened := postPin(t, mux, cookie, `{"pin":"1234","device":"device-1"}`)
	var body struct {
		OK    bool   `json:"ok"`
		Grant string `json:"grant"`
	}
	if err := json.Unmarshal(opened.Body.Bytes(), &body); err != nil || !body.OK || body.Grant == "" {
		t.Fatalf("%v %s", err, opened.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/app/api/account", nil)
	req.AddCookie(cookie)
	req.Header.Set("X-Q05-Device", "device-1")
	req.Header.Set("X-Q05-Grant", body.Grant)
	view := httptest.NewRecorder()
	mux.ServeHTTP(view, req)
	if view.Code != http.StatusOK || !strings.Contains(view.Body.String(), `"unlocked": true`) {
		t.Fatalf("%s", view.Body.String())
	}
}

func TestReleaseDropsTheCar(t *testing.T) {
	_, b, mux, _, mem := testApp(t, "bot-secret", "", "")
	fp := strings.Repeat("ab", 32)
	carID, err := mem.Adopt(t.Context(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	cookie := appCookie(t, mux)
	req := httptest.NewRequest(http.MethodPost, "/app/api/account/release", strings.NewReader(`{"car_id":"`+carID+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	got := httptest.NewRecorder()
	mux.ServeHTTP(got, req)
	if got.Code != http.StatusOK {
		t.Fatalf("%d %s", got.Code, got.Body.String())
	}
	rows, err := mem.Cars(t.Context(), "42")
	if err != nil || len(rows) != 0 {
		t.Fatalf("%v %+v", err, rows)
	}
	text, buttons := b.Screen(t.Context(), "42", "", "")
	if text != bot.ScanCar || len(buttons) != 0 {
		t.Fatalf("%s %v", text, buttons)
	}
}

func TestRenameKeepsOnlyLettersAndDigits(t *testing.T) {
	_, _, mux, _, mem := testApp(t, "bot-secret", "", "")
	fp := strings.Repeat("ef", 32)
	carID, err := mem.Adopt(t.Context(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	cookie := appCookie(t, mux)

	bad := postRename(t, mux, cookie, `{"car_id":"`+carID+`","name":"B-216"}`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("symbol %d %s", bad.Code, bad.Body.String())
	}
	space := postRename(t, mux, cookie, `{"car_id":"`+carID+`","name":"B 216"}`)
	if space.Code != http.StatusBadRequest {
		t.Fatalf("space %d %s", space.Code, space.Body.String())
	}
	long := postRename(t, mux, cookie, `{"car_id":"`+carID+`","name":"абвгдежзикл"}`)
	if long.Code != http.StatusBadRequest {
		t.Fatalf("long %d %s", long.Code, long.Body.String())
	}
	good := postRename(t, mux, cookie, `{"car_id":"`+carID+`","name":"Ёлка216"}`)
	if good.Code != http.StatusOK {
		t.Fatalf("good %d %s", good.Code, good.Body.String())
	}
	title, err := mem.Title(t.Context(), carID)
	if err != nil || title != "Ёлка216" {
		t.Fatalf("%v %q", err, title)
	}
	other := postRename(t, mux, cookie, `{"car_id":"missing","name":"Норма"}`)
	if other.Code != http.StatusForbidden {
		t.Fatalf("owner %d %s", other.Code, other.Body.String())
	}
}
