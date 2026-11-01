package vehicle

import "encoding/json"

// Project folds decrypted telemetry payloads into the fields the page shows.
// Door value 1 is open. A VIN in the raw report is not copied out.
func Project(payloads [][]byte) map[string]any {
	params := map[string]any{}
	for _, raw := range payloads {
		mergeParams(params, raw)
	}
	out := map[string]any{}
	putInt(out, "soc", params, "soc")
	putInt(out, "range_km", params, "remainedPowerMile")
	if v, ok := number(params, "totalOdometer"); ok && v >= 0 {
		out["odometer_km"] = int(v) / 10
	}
	putInt(out, "speed", params, "vehicleSpeed")
	putInt(out, "heading", params, "heading")
	if v, ok := number(params, "environmentalTemp"); ok {
		if v >= 60 {
			v = v / 10
		}
		out["outside_c"] = round1(v)
	}
	if v, ok := number(params, "floatTemperature"); ok && v > -40 && v < 80 {
		out["cabin_c"] = round1(v)
	}
	if v, ok := number(params, "airConditioningSetTemperature"); ok {
		if v >= 160 && v <= 320 {
			v = v / 10
		}
		if v >= 16 && v <= 32 {
			out["climate_set"] = round1(v)
		}
	}
	if v, ok := number(params, "airConditioningHairRatings"); ok && v >= 1 && v <= 8 {
		out["climate_fan"] = int(v)
	}
	if v, ok := number(params, "airStatus"); ok {
		out["climate_on"] = v != 0
	}
	if v, ok := number(params, "totalVoltage"); ok {
		if v >= 1000 {
			v = v / 10
		}
		out["pack_v"] = round1(v)
	}
	if v, ok := number(params, "batteryVoltage"); ok {
		if v >= 50 {
			v = v / 10
		}
		out["aux_v"] = round1(v)
	}
	if v, ok := number(params, "powerStatusFeedBack"); ok {
		out["power_off"] = v == 0
	}
	if v, ok := number(params, "isInValidGps"); ok {
		out["gps_ok"] = v == 0
	}
	lat, latOK := number(params, "lat")
	lng, lngOK := number(params, "lng")
	if latOK && lngOK && lat != 0 && lng != 0 {
		out["lat"] = lat
		out["lng"] = lng
	}
	out["doors"] = map[string]any{
		"driver":     onOrNil(params, "driverDoor"),
		"passenger":  onOrNil(params, "passengerDoor"),
		"rear_left":  onOrNil(params, "leftRearDoor"),
		"rear_right": onOrNil(params, "rightRearDoor"),
	}
	out["windows"] = map[string]any{
		"driver":     intOrNil(params, "leftAnteriorWindowDegree"),
		"passenger":  intOrNil(params, "rightAnteriorWindowDegree"),
		"rear_left":  intOrNil(params, "leftRearWindowDegree"),
		"rear_right": intOrNil(params, "rightRearWindowDegree"),
	}
	out["tyres_kpa"] = map[string]any{
		"fl": intOrNil(params, "lfTyrePressure"),
		"fr": intOrNil(params, "rfTyrePressure"),
		"rl": intOrNil(params, "lrTyrePressure"),
		"rr": intOrNil(params, "rrTyrePressure"),
	}
	if v, ok := isOn(params, "trunk"); ok {
		out["trunk_open"] = v
	}
	putLock(out, params)
	if hood, ok := isOn(params, "hood"); ok {
		out["hood_open"] = hood
	} else if hood, ok := isOn(params, "hoodStatus"); ok {
		out["hood_open"] = hood
	}
	if v, ok := isOn(params, "lowBeam"); ok {
		out["low_beam"] = v
	}
	if v, ok := isOn(params, "highBeam"); ok {
		out["high_beam"] = v
	}
	if v, ok := isOn(params, "frontDefrostStatus"); ok {
		out["defrost"] = v
	}
	putSeat(out, "seat_heat_driver", "seat_vent_driver", params, "driverSeatHeatStatus", "driverSeatAirStatus")
	putSeat(out, "seat_heat_passenger", "seat_vent_passenger", params, "passengerSeatHeatStatus", "passengerSeatAirStatus")
	fillCharge(out, params)
	return out
}

// Useful reports whether a projection carries any reading.
// Empty door, window, and tyre groups do not count.
func Useful(state map[string]any) bool {
	for _, value := range state {
		group, ok := value.(map[string]any)
		if !ok {
			return true
		}
		for _, inner := range group {
			if inner != nil {
				return true
			}
		}
	}
	return false
}

func mergeParams(dst map[string]any, raw []byte) {
	var msg any
	if json.Unmarshal(raw, &msg) != nil {
		return
	}
	switch body := msg.(type) {
	case []any:
		for _, item := range body {
			takeParams(dst, item)
		}
	case map[string]any:
		if sers, ok := body["sers"].([]any); ok {
			for _, item := range sers {
				takeParams(dst, item)
			}
			return
		}
		takeParams(dst, body)
	}
}

func takeParams(dst map[string]any, item any) {
	row, ok := item.(map[string]any)
	if !ok {
		return
	}
	params, ok := row["params"].(map[string]any)
	if !ok {
		return
	}
	for key, value := range params {
		dst[key] = value
	}
}

func number(params map[string]any, key string) (float64, bool) {
	value, ok := params[key]
	if !ok || value == nil {
		return 0, false
	}
	switch n := value.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func putLock(out map[string]any, params map[string]any) {
	keys := []string{"driverDoorLock", "passengerDoorLock", "leftRearDoorLock", "rightRearDoorLock"}
	seen, unlocked := false, false
	for _, key := range keys {
		v, ok := number(params, key)
		if !ok || v < 0 || v > 1 {
			continue
		}
		seen = true
		if v == 1 {
			unlocked = true
		}
	}
	if seen {
		out["locked"] = !unlocked
	}
}

func putSeat(out map[string]any, heatKey, ventKey string, params map[string]any, heatField, ventField string) {
	heat, heatOK := number(params, heatField)
	vent, ventOK := number(params, ventField)
	if !heatOK && !ventOK {
		return
	}
	heatLevel, ventLevel := 0, 0
	if heatOK && heat >= 1 && heat <= 3 {
		heatLevel = int(heat)
	}
	if ventOK && vent >= 1 && vent <= 3 {
		ventLevel = int(vent)
	}
	out[heatKey] = heatLevel
	out[ventKey] = ventLevel
}

func putInt(out map[string]any, name string, params map[string]any, key string) {
	if v, ok := number(params, key); ok {
		out[name] = int(v)
	}
}

func intOrNil(params map[string]any, key string) any {
	v, ok := number(params, key)
	if !ok {
		return nil
	}
	return int(v)
}

func isOn(params map[string]any, key string) (bool, bool) {
	v, ok := number(params, key)
	if !ok {
		return false, false
	}
	return v == 1, true
}

func onOrNil(params map[string]any, key string) any {
	v, ok := isOn(params, key)
	if !ok {
		return nil
	}
	return v
}

func round1(v float64) float64 {
	if v < 0 {
		return float64(int(v*10-0.5)) / 10
	}
	return float64(int(v*10+0.5)) / 10
}
