package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/maxapp"
	"q05/internal/vehicle"
	"q05/web/miniapp"
)

func (h *handlers) appAuth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := h.d.MaxToken
	telegram := r.Header.Get("X-Q05-Platform") == "telegram"
	if telegram {
		token = h.d.TelegramToken
	}
	if token == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	who, err := maxapp.Parse(string(body), token, time.Now())
	if err != nil {
		kind := "unauthorized"
		if errors.Is(err, maxapp.ErrStale) {
			kind = "expired"
		}
		writeAppErr(w, kind)
		return
	}
	sessionToken := token
	if telegram {
		sessionToken = "telegram-session:" + token
	}
	raw, exp := maxapp.Session(sessionToken, who.User, who.At, time.Now())
	maxAge := int(time.Until(exp).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	cookieName := "q05_app"
	if telegram {
		cookieName = "q05_telegram_app"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    raw,
		Path:     "/app",
		Expires:  exp,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, map[string]any{"name": who.Name, "expires": exp.Unix()})
	user := who.User
	if telegram {
		user = "telegram:" + user
	}
	if h.d.DB != nil {
		if err := h.d.DB.RememberName(r.Context(), user, who.Name); err != nil {
			log.Printf("name: %v", err)
		}
	}
}

func (h *handlers) appWake(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		writeAppErr(w, "unauthorized")
		return
	}
	h.wakeAppCars(r.Context(), user)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) wakeAppCars(ctx context.Context, user string) {
	if h.d.Fleet != nil {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		h.d.Fleet.WakeOnAppLogin(ctx, user)
	}
}

func (h *handlers) appCars(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		kind := "unauthorized"
		if errors.Is(err, maxapp.ErrStale) {
			kind = "expired"
		}
		writeAppErr(w, kind)
		return
	}
	rows, err := h.d.Fleet.Cars(r.Context(), user)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	cars := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		car := h.appCar(r.Context(), user, row)
		carID, _ := row["car_id"].(string)
		minutes, until, err := h.d.DB.HoldSettings(r.Context(), carID, time.Now())
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		car["hold_minutes"] = minutes
		if !until.IsZero() {
			car["hold_until"] = until
		}
		actions, err := h.d.DB.Commands(r.Context(), carID, 50)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		recent := make([]map[string]any, 0, len(actions))
		for _, action := range actions {
			if action.ID != "" {
				recent = append(recent, map[string]any{"id": action.ID, "label": action.Label, "status": action.Status, "late": action.Late})
			}
		}
		car["recent_actions"] = recent
		cars = append(cars, car)
	}
	writeJSON(w, map[string]any{"cars": cars})
}

func (h *handlers) appCar(ctx context.Context, user string, row map[string]any) map[string]any {
	carID, _ := row["car_id"].(string)
	model, _ := h.d.DB.Model(ctx, carID)
	title, _ := h.d.DB.Title(ctx, carID)
	fp, _ := h.d.DB.Fingerprint(ctx, carID)
	online := h.d.Fleet.Online(fp)
	item := map[string]any{
		"car_id":   carID,
		"model":    model,
		"title":    title,
		"role":     row["role"],
		"phase":    "waiting",
		"online":   online,
		"commands": appCommands(model),
	}
	if online {
		item["phase"] = "online"
	}
	if vin := h.d.Fleet.CarVIN(fp); vin != "" {
		item["vin"] = vin
	}
	body, err := h.d.Fleet.State(ctx, user, carID)
	if err != nil {
		return item
	}
	updated, _ := body["updated_at"].(string)
	if eventAt, ok := body["event_received_at"].(string); ok && eventAt != "" {
		item["event_received_at"] = eventAt
	}
	if updated != "" {
		item["updated_at"] = updated
	}
	if !online && updated != "" {
		item["phase"] = "stale"
	}
	state, _ := body["state"].(map[string]any)
	for _, key := range []string{
		"soc", "range_km", "odometer_km", "outside_c", "cabin_c", "climate_set", "climate_fan", "climate_on", "defrost",
		"ignition_on", "shift_position",
		"seat_heat_driver", "seat_heat_passenger", "seat_vent_driver", "seat_vent_passenger",
		"trunk_open", "hood_open", "locked", "low_beam", "high_beam", "power_off", "aux_v", "pack_v", "lat", "lng", "gps_ok",
		"rear_defrost", "rear_left_seat_heat_code", "rear_right_seat_heat_code", "position_lamp", "front_fog_lamp", "rear_fog_lamp", "turn_left", "turn_right",
		"charging", "charge_kind", "charge_kw", "charge_min",
		"motors", "battery_extremes", "battery_voltages", "battery_temperatures", "alarms", "state_changed_at",
	} {
		if v, ok := state[key]; ok && v != nil {
			item[key] = v
		}
	}
	for _, key := range []string{"doors", "windows", "tyres_kpa", "tyre_warnings"} {
		if group, ok := state[key].(map[string]any); ok {
			item[key] = group
		}
	}
	return item
}

func appCommands(model string) []map[string]string {
	cmds := vehicle.Commands(model)
	out := make([]map[string]string, 0, len(cmds))
	for _, cmd := range cmds {
		out = append(out, map[string]string{"code": cmd.Code, "label": cmd.Label})
	}
	return out
}

func (h *handlers) appRefresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		kind := "unauthorized"
		if errors.Is(err, maxapp.ErrStale) {
			kind = "expired"
		}
		writeAppErr(w, kind)
		return
	}
	var body struct {
		CarID string `json:"car_id"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.CarID) == "" {
		http.Error(w, "машина", http.StatusBadRequest)
		return
	}
	sent, err := h.d.Fleet.AskReport(r.Context(), user, strings.TrimSpace(body.CarID))
	if errors.Is(err, fleet.ErrOffline) {
		writeJSON(w, map[string]any{"sent": false})
		return
	}
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"sent": sent})
}

func (h *handlers) appCommand(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := h.appUser(r)
	if err != nil {
		kind := "unauthorized"
		if errors.Is(err, maxapp.ErrStale) {
			kind = "expired"
		}
		writeAppErr(w, kind)
		return
	}
	var body struct {
		CarID string `json:"car_id"`
		Code  string `json:"code"`
		Air   *struct {
			Celsius  float64 `json:"celsius"`
			Fan      int     `json:"fan"`
			Minutes  int     `json:"minutes"`
			Defrost  bool    `json:"defrost"`
			Purifier bool    `json:"purifier"`
		} `json:"air"`
		RearDefrost        *bool `json:"rear_defrost"`
		RearDefrostMinutes *int  `json:"rear_defrost_minutes"`
		Seat               *struct {
			LeftHeat  int    `json:"left_heat"`
			RightHeat int    `json:"right_heat"`
			LeftVent  int    `json:"left_vent"`
			RightVent int    `json:"right_vent"`
			Mode      string `json:"mode"`
		} `json:"seat"`
		Reserve *struct {
			ID       string  `json:"task_id"`
			Time     string  `json:"time"`
			TimeZone string  `json:"time_zone"`
			Weeks    string  `json:"weeks"`
			Celsius  float64 `json:"celsius"`
			Active   bool    `json:"active"`
		} `json:"reserve"`
	}
	if err := readJSON(r, &body); err != nil {
		http.Error(w, "команда", http.StatusBadRequest)
		return
	}
	cmd, err := h.d.Fleet.OwnerCommand(r.Context(), user, body.CarID, body.Code)
	if err != nil {
		if errors.Is(err, fleet.ErrNotOwner) || errors.Is(err, fleet.ErrOffline) {
			writeStoreErr(w, err)
			return
		}
		http.Error(w, bot.PublicErr(err), http.StatusBadRequest)
		return
	}
	params := cmd.Params
	label := cmd.Label
	var requests []vehicle.Request
	switch cmd.Code {
	case "OpenAir":
		if body.Air == nil {
			break
		}
		params, err = vehicle.OpenAir(vehicle.Air{
			Celsius:  body.Air.Celsius,
			Fan:      body.Air.Fan,
			Minutes:  body.Air.Minutes,
			Defrost:  body.Air.Defrost,
			Purifier: body.Air.Purifier,
		})
		if err == nil {
			label = vehicle.AirPhrase(body.Air.Celsius)
		}
	case "RearDefrostCtl":
		if body.RearDefrost == nil {
			http.Error(w, "обогрев заднего стекла", http.StatusBadRequest)
			return
		}
		openOrClose := 0
		if *body.RearDefrost {
			openOrClose = 1
		}
		minutes := 10
		if body.RearDefrostMinutes != nil {
			minutes = *body.RearDefrostMinutes
		}
		if minutes < 5 || minutes > 30 {
			http.Error(w, "время обогрева должно быть от 5 до 30 минут", http.StatusBadRequest)
			return
		}
		params = map[string]any{"openOrClose": openOrClose, "runtime": minutes}
	case "SeatHeating":
		if body.Seat == nil {
			http.Error(w, "сиденья", http.StatusBadRequest)
			return
		}
		mode, modeErr := seatMode(body.Seat.Mode)
		if modeErr != nil {
			http.Error(w, modeErr.Error(), http.StatusBadRequest)
			return
		}
		seat := vehicle.Seat{
			LeftHeat:  body.Seat.LeftHeat,
			RightHeat: body.Seat.RightHeat,
			LeftVent:  body.Seat.LeftVent,
			RightVent: body.Seat.RightVent,
			Mode:      mode,
		}
		params, err = vehicle.SeatCommand(seat)
		label = vehicle.SeatPhrase(seat)
		if err == nil {
			other := 2
			if params["SeatStatus"] == 2 {
				other = 1
			}
			var off map[string]any
			off, err = vehicle.SeatCommand(vehicle.Seat{Mode: other})
			if err == nil {
				requests = append(requests, vehicle.Request{
					Service: cmd.Service,
					Code:    cmd.CarCode(),
					Params:  off,
					Confirm: true,
				})
			}
		}
	case "ReserveOpenAir":
		if body.Reserve == nil {
			http.Error(w, "расписание", http.StatusBadRequest)
			return
		}
		params, err = vehicle.ReserveAir(vehicle.AirPlan{
			ID: body.Reserve.ID, Time: body.Reserve.Time, TimeZone: body.Reserve.TimeZone, Weeks: body.Reserve.Weeks,
			Celsius: body.Reserve.Celsius, Active: body.Reserve.Active,
		})
		label = "Расписание климата"
	}
	if err != nil {
		if errors.Is(err, fleet.ErrReplyTimeout) || errors.Is(err, fleet.ErrCommandRejected) || errors.Is(err, fleet.ErrSend) {
			writeAppCommandErr(w, err)
		} else {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}
	requests = append(requests, vehicle.Request{
		Service: cmd.Service,
		Code:    cmd.CarCode(),
		Params:  params,
		Confirm: true,
	})
	_, err = h.d.Fleet.CommandAction(r.Context(), user, body.CarID, cmd.Code, label, requests)
	if err != nil {
		writeAppCommandErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func writeAppCommandErr(w http.ResponseWriter, err error) {
	status := ""
	switch {
	case errors.Is(err, fleet.ErrReplyTimeout):
		status = "unknown"
	case errors.Is(err, fleet.ErrCommandRejected):
		status = "rejected"
	case errors.Is(err, fleet.ErrSend):
		status = "send_failed"
	}
	if status == "" {
		writeStoreErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	body := map[string]any{"status": status, "error": err.Error()}
	var rejected *fleet.CommandRejectedError
	if errors.As(err, &rejected) {
		body["code"] = rejected.Code
		body["message"] = rejected.Message
	}
	_ = json.NewEncoder(w).Encode(body)
}

func seatMode(raw string) (int, error) {
	switch raw {
	case "":
		return 0, nil
	case "heat":
		return 1, nil
	case "vent":
		return 2, nil
	default:
		return 0, errors.New("режим сиденья")
	}
}

func (h *handlers) appUser(r *http.Request) (string, error) {
	platform := r.Header.Get("X-Q05-Platform")
	if platform == "web" {
		return h.webUser(r)
	}
	telegram := platform == "telegram"
	token, name := h.d.MaxToken, "q05_app"
	if telegram {
		token, name = h.d.TelegramToken, "q05_telegram_app"
		if token != "" {
			token = "telegram-session:" + token
		}
	}
	cookie, err := r.Cookie(name)
	if err != nil || cookie.Value == "" {
		return "", maxapp.ErrDenied
	}
	user, err := maxapp.User(token, cookie.Value, time.Now())
	if err != nil {
		return "", err
	}
	if telegram {
		user = "telegram:" + user
	}
	return user, nil
}

func writeAppErr(w http.ResponseWriter, kind string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": kind})
}

func appFiles() http.Handler {
	sub, err := fs.Sub(miniapp.Dist, "dist")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "app", http.StatusNotFound)
		})
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		http.StripPrefix("/app/", files).ServeHTTP(w, r)
	})
}
