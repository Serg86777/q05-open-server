package httpapi

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"q05/internal/fleet"
	"q05/internal/mqtt"
	"q05/internal/protocol"
)

func TestCommandRejectionIncludesVehicleError(t *testing.T) {
	rec := httptest.NewRecorder()
	writeAppCommandErr(rec, &fleet.CommandRejectedError{Code: 1032, Message: "电源挡位不为OFF挡"})
	var body struct {
		Status  string `json:"status"`
		Error   string `json:"error"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusConflict || body.Status != "rejected" || body.Code != 1032 || body.Message != "电源挡位不为OFF挡" || body.Error != "cmdRejected (1032): Режим питания не OFF" {
		t.Fatalf("response: %d %+v", rec.Code, body)
	}
}

func TestMiniAppAuthThenCars(t *testing.T) {
	_, _, mux, _, mem := testApp(t, "bot-secret", "", "")
	fp := strings.Repeat("ab", 32)
	if _, err := mem.Adopt(t.Context(), fp, "42"); err != nil {
		t.Fatal(err)
	}
	if err := mem.MarkSeen(t.Context(), fp); err != nil {
		t.Fatal(err)
	}
	quiet := strings.Repeat("cd", 32)
	if _, err := mem.Adopt(t.Context(), quiet, "42"); err != nil {
		t.Fatal(err)
	}
	if err := mem.SetModel(t.Context(), mustCar(t, mem, "42", fp), "b216"); err != nil {
		t.Fatal(err)
	}

	raw := appLaunch("bot-secret", "42", "Анна", time.Now().Add(-time.Minute))
	req := httptest.NewRequest(http.MethodPost, "/app/auth", strings.NewReader(raw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "q05_app" || !cookies[0].HttpOnly || cookies[0].MaxAge <= 0 || cookies[0].MaxAge > 600 {
		t.Fatalf("%+v", cookies)
	}
	if !strings.Contains(rec.Body.String(), "Анна") {
		t.Fatalf("%s", rec.Body.String())
	}

	cars := httptest.NewRequest(http.MethodGet, "/app/api/cars", nil)
	cars.AddCookie(cookies[0])
	got := httptest.NewRecorder()
	mux.ServeHTTP(got, cars)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "b216") || !strings.Contains(got.Body.String(), "Открыть окна") || strings.Contains(got.Body.String(), fp) || strings.Contains(got.Body.String(), quiet) {
		t.Fatalf("%d %s", got.Code, got.Body.String())
	}
	cmd := httptest.NewRequest(http.MethodPost, "/app/api/command", strings.NewReader(`{"car_id":"`+mustCar(t, mem, "42", fp)+`","code":"OpenWindow"}`))
	cmd.AddCookie(cookies[0])
	sent := httptest.NewRecorder()
	mux.ServeHTTP(sent, cmd)
	if sent.Code != http.StatusConflict {
		t.Fatalf("offline command %d %s", sent.Code, sent.Body.String())
	}
	bad := httptest.NewRequest(http.MethodPost, "/app/api/command", strings.NewReader(`{"car_id":"`+mustCar(t, mem, "42", fp)+`","code":"DoorLockControl"}`))
	bad.AddCookie(cookies[0])
	denied := httptest.NewRecorder()
	mux.ServeHTTP(denied, bad)
	if denied.Code != http.StatusBadRequest {
		t.Fatalf("hidden command %d %s", denied.Code, denied.Body.String())
	}
	cold := httptest.NewRequest(http.MethodPost, "/app/api/command", strings.NewReader(`{"car_id":"`+mustCar(t, mem, "42", fp)+`","code":"OpenAir","air":{"celsius":23,"fan":1,"minutes":10}}`))
	cold.Header.Set("Content-Type", "application/json")
	cold.AddCookie(cookies[0])
	low := httptest.NewRecorder()
	mux.ServeHTTP(low, cold)
	if low.Code != http.StatusConflict {
		t.Fatalf("scaled climate while offline %d %s", low.Code, low.Body.String())
	}
	hot := httptest.NewRequest(http.MethodPost, "/app/api/command", strings.NewReader(`{"car_id":"`+mustCar(t, mem, "42", fp)+`","code":"OpenAir","air":{"celsius":10,"fan":1,"minutes":10}}`))
	hot.AddCookie(cookies[0])
	rejected := httptest.NewRecorder()
	mux.ServeHTTP(rejected, hot)
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("low temperature %d %s", rejected.Code, rejected.Body.String())
	}

	page := httptest.NewRequest(http.MethodGet, "/app/", nil)
	view := httptest.NewRecorder()
	mux.ServeHTTP(view, page)
	if view.Code != http.StatusOK || !strings.Contains(view.Body.String(), `id="root"`) {
		t.Fatalf("%d %s", view.Code, view.Body.String())
	}
}

func TestMiniAppRejectsStaleLaunch(t *testing.T) {
	_, _, mux, _, _ := testApp(t, "bot-secret", "", "")
	raw := appLaunch("bot-secret", "42", "Анна", time.Now().Add(-11*time.Minute))
	req := httptest.NewRequest(http.MethodPost, "/app/auth", strings.NewReader(raw))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "expired") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestMiniAppWakeWakesConnectedCar(t *testing.T) {
	_, _, mux, srv, mem := testApp(t, "bot-secret", "", "")
	fp := strings.Repeat("ab", 32)
	if _, err := mem.Adopt(t.Context(), fp, "42"); err != nil {
		t.Fatal(err)
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	key, err := protocol.NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	srv.ForceOnline(&mqtt.Session{
		FP: fp, Conn: left, Topics: map[string]byte{"$vdp/40001": 1},
		NextID: 1, Version: 5, DID: "stand-1", SessionKey: key,
	})
	unauthenticated := httptest.NewRecorder()
	mux.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodPost, "/app/api/wake", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous wake status: %d", unauthenticated.Code)
	}

	cookie := appCookie(t, mux)
	reader := bufio.NewReader(right)
	req := httptest.NewRequest(http.MethodPost, "/app/api/wake", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("wake status: %d", rec.Code)
	}
	if err := right.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	typ, flags, body, err := mqtt.ReadPacket(reader)
	if err != nil || typ != mqtt.Publish {
		t.Fatalf("packet type %d: %v", typ, err)
	}
	topic, payload, err := mqtt.ParsePublish(flags, body, 5)
	if err != nil || topic != "$vdp/40001" {
		t.Fatalf("topic %q: %v", topic, err)
	}
	var msg protocol.Message
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatal(err)
	}
	enc, ok := msg.Cipher()
	if !ok {
		t.Fatalf("missing ciphertext: %s", payload)
	}
	plain, err := protocol.Decrypt(enc, key, msg.R, msg.Z)
	if err != nil {
		t.Fatal(err)
	}
	var services []struct {
		Service string          `json:"service_code"`
		Command string          `json:"command_code"`
		ID      string          `json:"service_req_id"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(plain, &services); err != nil {
		t.Fatal(err)
	}
	if len(services) != 1 || services[0].Service != "RemoteWakeUpService" || services[0].Command != "RemoteWakeUp" ||
		services[0].ID == "" || string(services[0].Params) != "{}" {
		t.Fatalf("unexpected command: %s", plain)
	}
}

func TestMiniAppRefreshAsksAQuietCar(t *testing.T) {
	svc, _, mux, srv, mem := testApp(t, "bot-secret", "", "")
	_ = svc
	fp := strings.Repeat("ab", 32)
	carID, err := mem.Adopt(t.Context(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	cookie := appCookie(t, mux)

	start := time.Now()
	asleep := postRefresh(t, mux, cookie, carID)
	if time.Since(start) > time.Second {
		t.Fatal("refresh waited for a missing socket")
	}
	if asleep.Code != http.StatusOK || refreshSent(t, asleep) {
		t.Fatalf("asleep %d %s", asleep.Code, asleep.Body.String())
	}

	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	key, err := protocol.NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	srv.ForceOnline(&mqtt.Session{
		FP:         fp,
		Conn:       left,
		Topics:     map[string]byte{"$vdp/40001": 1},
		NextID:     1,
		Version:    5,
		DID:        "stand-1",
		SessionKey: key,
	})
	got := make(chan string, 1)
	go func() {
		_ = right.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, flags, body, err := mqtt.ReadPacket(bufio.NewReader(right))
		if err != nil {
			got <- err.Error()
			return
		}
		_, payload, err := mqtt.ParsePublish(flags, body, 5)
		if err != nil {
			got <- err.Error()
			return
		}
		var msg protocol.Message
		if json.Unmarshal(payload, &msg) != nil {
			got <- string(payload)
			return
		}
		enc, ok := msg.Cipher()
		if !ok {
			got <- string(payload)
			return
		}
		plain, err := protocol.Decrypt(enc, key, msg.R, msg.Z)
		if err != nil {
			got <- err.Error()
			return
		}
		got <- string(plain)
	}()
	live := postRefresh(t, mux, cookie, carID)
	if live.Code != http.StatusOK || !refreshSent(t, live) {
		t.Fatalf("live %d %s", live.Code, live.Body.String())
	}
	plain := <-got
	if !strings.Contains(plain, `"command_code":"QueryVehicleInfo"`) {
		t.Fatalf("%s", plain)
	}
	again := postRefresh(t, mux, cookie, carID)
	if again.Code != http.StatusOK || refreshSent(t, again) {
		t.Fatalf("repeat %d %s", again.Code, again.Body.String())
	}
}

func TestMiniAppCarsNeedSession(t *testing.T) {
	_, _, mux, _, _ := testApp(t, "bot-secret", "", "")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app/api/cars", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("%d", rec.Code)
	}
}

func TestPresenceFollowsActiveMQTTSession(t *testing.T) {
	svc, _, _, srv, mem := testApp(t, "bot-secret", "", "")
	fp := strings.Repeat("cd", 32)
	carID, err := mem.Adopt(t.Context(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	if err := mem.SaveReport(t.Context(), fp, map[string]any{"soc": 10.0, "alarms": map[string]any{"level": 2, "mask": 8192}, "motors": []any{map[string]any{"number": 1}}, "rear_defrost": true, "position_lamp": false, "ignition_on": false, "shift_position": 9, "tyre_warnings": map[string]any{"fl": 2}, "windows": map[string]any{"driver": 20}}, time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	eventAt := time.Now().UTC().Truncate(time.Second)
	if err := mem.SaveEventReceived(t.Context(), fp, eventAt); err != nil {
		t.Fatal(err)
	}
	h := &handlers{d: Deps{Fleet: svc, DB: mem, MaxToken: "bot-secret"}}
	row := map[string]any{"car_id": carID}
	quiet := h.appCar(t.Context(), "42", row)
	if quiet["event_received_at"] != eventAt.Format(time.RFC3339) {
		t.Fatalf("missing event receipt: %+v", quiet)
	}
	if quiet["alarms"] == nil || quiet["motors"] == nil {
		t.Fatalf("missing diagnostics: %+v", quiet)
	}
	if quiet["rear_defrost"] != true || quiet["position_lamp"] != false || quiet["tyre_warnings"].(map[string]any)["fl"] != float64(2) || quiet["windows"].(map[string]any)["driver"] != float64(20) {
		t.Fatalf("missing body telemetry: %+v", quiet)
	}
	if quiet["ignition_on"] != false || quiet["shift_position"] != float64(9) {
		t.Fatalf("missing ignition or shift position: %+v", quiet)
	}
	if quiet["phase"] != "stale" || quiet["online"] != false {
		t.Fatalf("old report %+v", quiet)
	}

	live := &mqtt.Session{FP: fp}
	srv.ForceOnline(live)
	pending := h.appCar(t.Context(), "42", row)
	if pending["phase"] != "stale" || pending["online"] != false {
		t.Fatalf("before MQTT login: %+v", pending)
	}

	live.Mu.Lock()
	live.SessionKey = "123456789012345678901234"
	live.Mu.Unlock()
	shown := h.appCar(t.Context(), "42", row)
	if shown["phase"] != "online" || shown["online"] != true {
		t.Fatalf("connected %+v", shown)
	}
	if shown["updated_at"] == nil || shown["updated_at"] != quiet["updated_at"] {
		t.Fatalf("report time missing while connected: %+v", shown)
	}

	srv.ForceOffline(live)
	gone := h.appCar(t.Context(), "42", row)
	if gone["phase"] != "stale" || gone["online"] != false {
		t.Fatalf("disconnected %+v", gone)
	}
}
