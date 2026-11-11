package token

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// CanSettingHandler serves the unmodified configuration for the requested version.
func CanSettingHandler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			ConfTimestamp string `json:"confTimestamp"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		name := "error.xml"
		// Never allow the supplied version to escape the configuration directory.
		if req.ConfTimestamp != "" && req.ConfTimestamp != "." && req.ConfTimestamp != ".." && !strings.ContainsAny(req.ConfTimestamp, "/\\\x00") {
			name = req.ConfTimestamp + ".xml"
		}
		body, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) && name != "error.xml" {
			body, err = os.ReadFile(filepath.Join(dir, "error.xml"))
		}
		if err != nil {
			http.Error(w, "configuration unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write(body)
	})
}

// IsCanSetting identifies the factory endpoint, including prefixed paths.
func IsCanSetting(path string) bool {
	return path == "/getCanSetting" || strings.HasSuffix(path, "/getCanSetting")
}
