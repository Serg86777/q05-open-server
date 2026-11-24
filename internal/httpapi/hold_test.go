package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiniAppHold(t *testing.T) {
	_, _, mux, _, db := testApp(t, "bot-secret", "", "")
	fp := strings.Repeat("ab", 32)
	carID, err := db.Adopt(t.Context(), fp, "42")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkSeen(t.Context(), fp); err != nil {
		t.Fatal(err)
	}
	cookie := appCookie(t, mux)
	request := func(method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(cookie)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, res.Code, res.Body)
		}
		return res.Body.String()
	}

	hold := "/app/api/hold"
	cars := "/app/api/cars"
	for _, duration := range []string{"0", "1.5"} {
		request("POST", hold, fmt.Sprintf(`{"car_id":%q,"minutes":%s}`, carID, duration), http.StatusBadRequest)
	}
	request("POST", hold, `{"car_id":"other","minutes":5}`, http.StatusForbidden)
	saved := request("POST", hold, fmt.Sprintf(`{"car_id":%q,"minutes":5}`, carID), http.StatusOK)
	list := request("GET", cars, "", http.StatusOK)
	if !strings.Contains(saved, `"hold_minutes": 5`) || !strings.Contains(list, `"hold_minutes": 5`) || strings.Contains(list, `"hold_until"`) {
		t.Fatal("offline car did not save the setting without activating it")
	}
	unlimited := request("POST", hold, fmt.Sprintf(`{"car_id":%q,"minutes":-1}`, carID), http.StatusOK)
	list = request("GET", cars, "", http.StatusOK)
	if !strings.Contains(unlimited, `"hold_minutes": -1`) || !strings.Contains(list, `"hold_minutes": -1`) {
		t.Fatal("unlimited hold setting was not saved")
	}
	request("POST", hold, fmt.Sprintf(`{"car_id":%q,"minutes":90}`, carID), http.StatusOK)
	request("DELETE", hold+"?car_id="+carID, "", http.StatusNoContent)
	if list := request("GET", cars, "", http.StatusOK); !strings.Contains(list, `"hold_minutes": 0`) || strings.Contains(list, `"hold_until"`) {
		t.Fatal("hold setting is still enabled")
	}
}
