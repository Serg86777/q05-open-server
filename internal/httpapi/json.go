package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/store"
)

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func readJSON(r *http.Request, dest any) error {
	defer r.Body.Close()
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(dest)
}

func writeStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrBadCode):
		http.Error(w, err.Error(), http.StatusGone)
	case errors.Is(err, fleet.ErrNotOwner):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, fleet.ErrOffline), errors.Is(err, fleet.ErrSend), errors.Is(err, fleet.ErrReplyTimeout), errors.Is(err, fleet.ErrCommandRejected), errors.Is(err, fleet.ErrClimateOff), errors.Is(err, store.ErrDID), errors.Is(err, store.ErrTaken):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, bot.PublicErr(err), http.StatusBadRequest)
	}
}

func html(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func page(w http.ResponseWriter, title, text string, form bool) {
	io.WriteString(w, "<!doctype html><meta charset=utf-8><title>"+html(title)+"</title><body style=\"font-family:sans-serif;background:#0c1218;color:#fff;padding:32px\"><h1>"+html(title)+"</h1><p>"+html(text)+"</p>")
	if form {
		io.WriteString(w, "<form method=post><input name=max_user_id required placeholder=\"id в Максе\" style=\"padding:12px\"><button style=\"padding:12px\">Привязать</button></form>")
	}
}
