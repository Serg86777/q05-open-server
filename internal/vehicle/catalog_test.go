package vehicle

import "testing"

func TestRecognizeIgnoresVIN(t *testing.T) {
	raw := []byte(`{"b":{"vin":"LS4B216SECRET0001","model":"B216"}}`)
	if got := RecognizeRaw(raw); got != "b216" {
		t.Fatalf("%s", got)
	}
	if got := RecognizeRaw([]byte(`{"b":{"vin":"LS4B216SECRET0001"}}`)); got != "" {
		t.Fatalf("vin became a model: %s", got)
	}
}

func TestRecognizeCarType135(t *testing.T) {
	if got := RecognizeRaw([]byte(`{"b":{"carType":135}}`)); got != "b216" {
		t.Fatalf("%s", got)
	}
}

func TestB216CommandsAreTheKnownOnes(t *testing.T) {
	got := map[string]bool{}
	for _, cmd := range Commands("b216") {
		got[cmd.Code] = true
		if cmd.Label == "" || cmd.Service == "" {
			t.Fatalf("%+v", cmd)
		}
	}
	for _, code := range []string{"OpenWindow", "WindowSlit", "CloseWindow", "UnlockDoor", "LockDoor", "RemoteSearchCar", "OpenAir", "CloseAir", "OpenTrunk", "CloseTrunk"} {
		if !got[code] {
			t.Fatalf("missing %s", code)
		}
	}
	if _, ok := Find("b216", "DoorLockControl"); ok {
		t.Fatal("lock wire name is a button code")
	}
	if _, ok := Find("b216", "ControlPTSCmd"); ok {
		t.Fatal("trunk wire name is a button code")
	}
	if _, ok := Find("", "OpenTrunk"); !ok {
		t.Fatal("unknown model hides the buttons")
	}
	if _, ok := Find("other", "UnlockDoor"); !ok {
		t.Fatal("unknown model hides the buttons")
	}
	if _, ok := Find("", "DoorLockControl"); ok {
		t.Fatal("lock wire name is a button code")
	}
}

func TestLockAndTrunkUseTheFactoryCommand(t *testing.T) {
	cases := []struct {
		code  string
		wire  string
		key   string
		value float64
	}{
		{"UnlockDoor", "DoorLockControl", "driverDoorLockStatus", 1},
		{"LockDoor", "DoorLockControl", "driverDoorLockStatus", 0},
		{"OpenTrunk", "ControlPTSCmd", "tBOXRemoteTrunk", 2},
		{"CloseTrunk", "ControlPTSCmd", "tBOXRemoteTrunk", 1},
	}
	for _, tc := range cases {
		cmd, ok := Find("b216", tc.code)
		if !ok || cmd.CarCode() != tc.wire {
			t.Fatalf("%s → %+v", tc.code, cmd)
		}
		if cmd.Params[tc.key] != tc.value && cmd.Params[tc.key] != int(tc.value) {
			t.Fatalf("%s params %v", tc.code, cmd.Params)
		}
	}
	open, ok := Find("b216", "OpenWindow")
	if !ok || open.Params["openWindDeg"] != 100 {
		t.Fatalf("full open %+v", open)
	}
	slit, ok := Find("b216", "WindowSlit")
	if !ok || slit.CarCode() != "WindowSlit" || len(slit.Params) != 0 {
		t.Fatalf("vent %+v", slit)
	}
	air, ok := Find("b216", "OpenAir")
	if !ok || air.CarCode() != "OpenAir" || air.Service != "AC_Service" {
		t.Fatalf("%+v", air)
	}
}
