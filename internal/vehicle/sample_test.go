package vehicle

import "testing"

func TestChargeSample(t *testing.T) {
	raw := []byte(`{"params":{"batteryChargeStatus":1,"acChargeGunConnectionState":1,"chargeVoltageVal":220,"chargeCurrentVal":16,"chargDeltMins":40}}`)
	sample := ReadSample(raw)
	if sample.Charging == nil || !*sample.Charging || sample.Kind != "AC" || sample.PowerKW == nil || *sample.PowerKW < 3 {
		t.Fatalf("%+v", sample)
	}
	if sample.Minutes == nil || *sample.Minutes != 40 {
		t.Fatalf("%+v", sample)
	}
	idle := ReadSample([]byte(`{"params":{"batteryChargeStatus":0,"acChargeStatus":0,"chargDeltMins":8191,"dcacRealPower":20}}`))
	if idle.Charging == nil || *idle.Charging {
		t.Fatalf("%+v", idle)
	}
	door := ReadSample([]byte(`{"params":{"driverDoor":1}}`))
	if door.Charging != nil {
		t.Fatal(door.Charging)
	}
}

func TestChargeMinutesLimit(t *testing.T) {
	for _, tc := range []struct {
		minutes float64
		valid   bool
	}{
		{720, true},
		{1440, true},
		{1441, false},
		{8191, false},
	} {
		_, valid := chargeMinutes(map[string]any{"chargDeltMins": tc.minutes})
		if valid != tc.valid {
			t.Errorf("chargeMinutes(%v): valid = %v, want %v", tc.minutes, valid, tc.valid)
		}
	}
}
