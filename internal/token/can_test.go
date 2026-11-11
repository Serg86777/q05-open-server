package token

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanSetting(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range map[string]string{"123.xml": "<ok/>", "error.xml": "<error/>"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	h := CanSettingHandler(dir)
	for _, tc := range []struct {
		body, want string
		status     int
	}{
		{`{"confTimestamp":"123","tuid":"id","forceUpdate":true,"deviceTime":"now","sign":"s"}`, "<ok/>", 200},
		{`{"confTimestamp":"999"}`, "<error/>", 200},
		{`{"confTimestamp":"../secret"}`, "<error/>", 200},
		{`{`, "invalid JSON\n", 400},
		{`{} {}`, "invalid JSON\n", 400},
	} {
		r := httptest.NewRequest(http.MethodPost, "/getCanSetting", strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || w.Body.String() != tc.want {
			t.Errorf("%s: %d %q", tc.body, w.Code, w.Body.String())
		}
		if tc.status == 200 && !strings.HasPrefix(w.Header().Get("Content-Type"), "application/xml") {
			t.Error(w.Header())
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/getCanSetting", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal(w.Code)
	}
}
