package vehicle

import "encoding/json"

// Project folds decrypted telemetry payloads into the fields the page shows.
// Door value 1 is open. A VIN in the raw report is not copied out.
func Project(payloads [][]byte) map[string]any {
	params := map[string]any{}
	out := map[string]any{}
	for _, raw := range payloads {
		message := map[string]any{}
		mergeParams(message, raw)
		// Incremental BDC reports use the shorter names; full reports also
		// include Degree fields, which take precedence within that report.
		for degree, short := range map[string]string{
			"leftAnteriorWindowDegree": "diverWindow", "rightAnteriorWindowDegree": "passengerWindow",
			"leftRearWindowDegree": "leftRearWindow", "rightRearWindowDegree": "rightRearWindow",
		} {
			if _, ok := number(message, degree); !ok {
				if v, ok := number(message, short); ok && v >= 0 && v <= 100 {
					message[degree] = v
				}
			}
		}
		decodeDiagnostics(out, message)
		for key, value := range message {
			params[key] = value
		}
	}
	putInt(out, "soc", params, "soc")
	putInt(out, "range_km", params, "remainedPowerMile")
	if v, ok := number(params, "totalOdometer"); ok && v >= 0 {
		out["odometer_km"] = int(v) / 10
	}
	putInt(out, "speed", params, "vehicleSpeed")
	putInt(out, "heading", params, "heading")
	if v, ok := number(params, "shiftPosition"); ok {
		out["shift_position"] = v
	}
	if v, ok := number(params, "carStatus"); ok {
		out["ignition_on"] = nil
		if v == 1 || v == 2 {
			out["ignition_on"] = v == 1
		}
	}
	if v, ok := number(params, "environmentalTemp"); ok {
		out["outside_c"] = round1((v - 80) / 2)
	}
	if v, ok := number(params, "vehicleTemperature"); ok {
		out["cabin_c"] = round1((v - 80) / 2)
	}
	v, ok := number(params, "airConditioningSetTemperature")
	if !ok {
		v, ok = number(params, "floatTemperature")
	}
	if ok {
		// 17.5 and 32.5 are API sentinels for Lo and Hi.
		out["climate_set"] = nil
		if v >= 0 && v <= 30 && v == float64(int(v)) {
			out["climate_set"] = 17.5 + v/2
		}
	}
	fan, hasFan := number(params, "airConditioningHairRatings")
	runningFan := hasFan && fan >= 1 && fan <= 8 && fan == float64(int(fan))
	if runningFan {
		out["climate_fan"] = int(fan)
	}
	if status, ok := number(params, "airStatus"); ok {
		// Q05 can report airStatus=0 while the HVAC blower is running.
		out["climate_on"] = status != 0 || runningFan
	} else if runningFan {
		out["climate_on"] = true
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
		"fl": tyreKPa(params, "lfTyrePressure"),
		"fr": tyreKPa(params, "rfTyrePressure"),
		"rl": tyreKPa(params, "lrTyrePressure"),
		"rr": tyreKPa(params, "rrTyrePressure"),
	}
	out["tyre_warnings"] = map[string]any{
		"fl": intOrNil(params, "lfPressureWarning"), "fr": intOrNil(params, "rfPressureWarning"),
		"rl": intOrNil(params, "lrPressureWarning"), "rr": intOrNil(params, "rrPressureWarning"),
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
	for name, field := range map[string]string{
		"rear_defrost": "rearDefrosterSwitch", "position_lamp": "positionLamp",
		"front_fog_lamp": "frontFoglamp", "rear_fog_lamp": "rearFoglamp",
		"turn_left": "turnLndicatorLeft", "turn_right": "turnLndicatorRight",
	} {
		if v, ok := number(params, field); ok && (v == 0 || v == 1) {
			out[name] = v == 1
		}
	}
	putInt(out, "rear_left_seat_heat_code", params, "leftBackSeatHeatStatus")
	putInt(out, "rear_right_seat_heat_code", params, "rightBackSeatHeatStatus")
	putSeat(out, "seat_heat_driver", "seat_vent_driver", params, "driverSeatHeatStatus", "driverSeatAirStatus")
	putSeat(out, "seat_heat_passenger", "seat_vent_passenger", params, "passengerSeatHeatStatus", "passengerSeatAirStatus")
	fillCharge(out, params)
	return out
}

func tyreKPa(params map[string]any, key string) any {
	// Raw TPMS units → kPa (factor from vehicle mapping). 0xFF is OEM invalid.
	if v, ok := number(params, key); ok && v >= 0 && v < 255 {
		return round1(v * 1.35)
	}
	return nil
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
