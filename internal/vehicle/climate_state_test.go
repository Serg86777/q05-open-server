package vehicle

import (
	"fmt"
	"testing"
)

func TestClimateAndTyreTelemetry(t *testing.T) {
	state := Project([][]byte{[]byte(`{"params":{"environmentalTemp":60,"vehicleTemperature":120,"lfTyrePressure":180,"rfTyrePressure":172,"lrTyrePressure":170,"rrTyrePressure":200}}`)})
	if state["outside_c"] != -10.0 || state["cabin_c"] != 20.0 {
		t.Fatal(state)
	}
	tyres := state["tyres_kpa"].(map[string]any)
	for key, want := range map[string]float64{"fl": 243, "fr": 232.2, "rl": 229.5, "rr": 270} {
		if tyres[key] != want {
			t.Fatalf("%s: %v", key, tyres[key])
		}
	}
	invalid := Project([][]byte{[]byte(`{"params":{"lfTyrePressure":255,"rfTyrePressure":255}}`)})
	if got := invalid["tyres_kpa"].(map[string]any); got["fl"] != nil || got["fr"] != nil {
		t.Fatalf("invalid TPMS 0xFF treated as pressure: %v", got)
	}
	for raw, want := range map[int]any{0: 17.5, 1: 18.0, 17: 26.0, 29: 32.0, 30: 32.5, 31: nil} {
		state := Project([][]byte{[]byte(fmt.Sprintf(`{"params":{"airStatus":0,"airConditioningSetTemperature":%d,"floatTemperature":17}}`, raw))})
		if got, exists := state["climate_set"]; !exists || got != want {
			t.Fatalf("%d: %v", raw, state)
		}
	}
	fallback := Project([][]byte{[]byte(`{"params":{"floatTemperature":17}}`)})
	if fallback["climate_set"] != 26.0 || fallback["cabin_c"] != nil {
		t.Fatal(fallback)
	}
	missing := Project(nil)
	if _, ok := missing["climate_set"]; ok || missing["tyres_kpa"].(map[string]any)["fl"] != nil {
		t.Fatal(missing)
	}
}

func TestBodyTelemetryAndIncrementalWindows(t *testing.T) {
	state := Project([][]byte{
		[]byte(`[{"service_code":"car_condition","params":{"leftAnteriorWindowDegree":0,"rightAnteriorWindowDegree":20,"lfPressureWarning":0,"rfPressureWarning":2,"rearDefrosterSwitch":1,"positionLamp":1,"frontFoglamp":0,"rearFoglamp":2,"turnLndicatorLeft":1,"turnLndicatorRight":0,"leftBackSeatHeatStatus":3}}]`),
		[]byte(`[{"service_code":"BDC_Service","params":{"diverWindow":12}}]`),
	})
	windows := state["windows"].(map[string]any)
	if windows["driver"] != 12 || windows["passenger"] != 20 || windows["rear_left"] != nil {
		t.Fatalf("windows: %v", windows)
	}
	warnings := state["tyre_warnings"].(map[string]any)
	if warnings["fl"] != 0 || warnings["fr"] != 2 || warnings["rl"] != nil {
		t.Fatalf("warnings: %v", warnings)
	}
	if state["rear_defrost"] != true || state["position_lamp"] != true || state["front_fog_lamp"] != false || state["turn_left"] != true || state["turn_right"] != false || state["rear_left_seat_heat_code"] != 3 {
		t.Fatalf("body: %v", state)
	}
	if _, ok := state["rear_fog_lamp"]; ok {
		t.Fatalf("unknown lamp value treated as valid: %v", state)
	}
	full := Project([][]byte{[]byte(`{"params":{"diverWindow":5,"leftAnteriorWindowDegree":20}}`)})
	if full["windows"].(map[string]any)["driver"] != 20 {
		t.Fatalf("full report precedence: %v", full)
	}
}

func TestIgnitionAndRawShiftPosition(t *testing.T) {
	for _, tc := range []struct {
		raw  int
		want any
	}{{1, true}, {2, false}, {3, nil}} {
		state := Project([][]byte{[]byte(fmt.Sprintf(`{"params":{"carStatus":%d,"shiftPosition":9}}`, tc.raw))})
		if state["ignition_on"] != tc.want || state["shift_position"] != float64(9) {
			t.Fatalf("status %d: %v", tc.raw, state)
		}
	}
	missing := Project(nil)
	if _, ok := missing["ignition_on"]; ok {
		t.Fatal(missing)
	}
}

func TestClimateRunningWithBlowerAndZeroAirStatus(t *testing.T) {
	on := Project([][]byte{[]byte(`{"params":{"airStatus":0,"airConditioningHairRatings":1}}`)})
	if on["climate_on"] != true {
		t.Fatalf("active blower must expose climate off: %v", on)
	}
	off := Project([][]byte{[]byte(`{"params":{"airStatus":0,"airConditioningHairRatings":0}}`)})
	if off["climate_on"] != false {
		t.Fatalf("zero status and stopped blower must show climate off: %v", off)
	}
}
