package vehicle

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
)

func TestDiagnosticsExamples(t *testing.T) {
	p := []byte(`[{"params":{"driveMotorData":"AQEDPU4gTiA8AHgnEA==","maxMinValue":"ARUNBQECDQIBAzgBCDY=","nevChargeSystemTemperatureDtoList":"AQEAFDc3ODc3Nzc2Njc3NjY3Nzc3Nzc3","alarmData":"AgAAIAAAAAAA"}}]`)
	state := Project([][]byte{p})
	m := state["motors"].([]any)[0].(map[string]any)
	if m["controller_c"] != 21 || m["rpm"] != 0 || m["torque_nm"] != float64(0) {
		t.Fatalf("motor: %#v", m)
	}
	e := state["battery_extremes"].(map[string]any)
	if e["max_voltage_v"] != 3.333 || e["min_temp_c"] != 14 {
		t.Fatalf("extremes: %#v", e)
	}
	temps := state["battery_temperatures"].([]any)[0].(map[string]any)["sensors_c"].([]int)
	if len(temps) != 20 || temps[2] != 16 {
		t.Fatalf("temperatures: %v", temps)
	}
	a := state["alarms"].(map[string]any)
	if a["mask"] != uint32(0x2000) {
		t.Fatalf("alarm: %#v", a)
	}
}
func TestDiagnosticsSavedTelemetry(t *testing.T) {
	raw, err := os.ReadFile("../../telemetry/properties.json")
	if err != nil {
		t.Fatal(err)
	}
	var data any
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	// Fixture uses the same nested service format accepted by Project.
	state := Project([][]byte{raw})
	if _, ok := state["battery_voltages"]; !ok {
		t.Fatalf("voltage absent: %#v", state)
	}
}
func TestDiagnosticsMultipleAndInvalid(t *testing.T) {
	motor := []byte{2, 1, 3, 61, 78, 32, 78, 32, 60, 0, 120, 39, 16, 2, 4, 40, 78, 32, 78, 32, 40, 0, 100, 39, 16}
	voltage := []byte{2, 1, 0, 10, 39, 16, 0, 2, 0, 1, 1, 13, 1, 2, 0, 20, 39, 16, 0, 1, 0, 1, 1, 13, 2}
	temp := []byte{2, 1, 0, 2, 40, 41, 2, 0, 1, 42}
	enc := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	raw, _ := json.Marshal([]any{map[string]any{"params": map[string]any{"driveMotorData": enc(motor), "nevChargeSystemVoltageDtoList": enc(voltage), "nevChargeSystemTemperatureDtoList": enc(temp)}}})
	state := Project([][]byte{raw, []byte(`[{"params":{"driveMotorData":"!","nevChargeSystemVoltageDtoList":"AQE=","maxMinValue":"AQ==","alarmData":"AQ=="}}]`)})
	for _, key := range []string{"motors", "battery_voltages", "battery_temperatures"} {
		if len(state[key].([]any)) != 2 {
			t.Fatalf("%s: %#v", key, state[key])
		}
	}
	if _, ok := state["battery_extremes"]; ok {
		t.Fatal("accepted truncated extremes")
	}
	if _, ok := state["alarms"]; ok {
		t.Fatal("accepted truncated alarm")
	}
	for _, b := range [][]byte{nil, {1}, {0, 1}} {
		if _, ok := motors(b); ok {
			t.Fatalf("accepted %v", b)
		}
	}
	if a, ok := alarms([]byte{2, 0, 0, 0, 1, 1, 0, 0, 0, 42}); !ok || a.(map[string]any)["codes_unparsed"] != true {
		t.Fatalf("unknown codes: %#v", a)
	}
}
