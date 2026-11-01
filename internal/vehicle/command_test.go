package vehicle

import (
	"encoding/json"
	"strings"
	"testing"

	"q05/internal/protocol"
)

func TestBuildQuery(t *testing.T) {
	body, err := Build("car-did", Request{Code: "QueryVehicleInfo"})
	if err != nil {
		t.Fatal(err)
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	if env.Sers[0].CommandCode != "QueryVehicleInfo" || env.Sers[0].ServiceCode != "BDC_Service" {
		t.Fatalf("%s", body)
	}
}

func TestActuatorNeedsConfirm(t *testing.T) {
	if _, err := Build("car-did", Request{Code: "OpenTrunk"}); err == nil {
		t.Fatal("expected confirm requirement")
	}
}

func TestTrunkCommandsNeedConfirm(t *testing.T) {
	for _, code := range []string{"OpenTrunk", "CloseTrunk"} {
		body, err := Build("did-1", Request{Code: code, Confirm: true})
		if err != nil {
			t.Fatal(err)
		}
		var env envelope
		if err := json.Unmarshal(body, &env); err != nil {
			t.Fatal(err)
		}
		if len(env.Sers) != 1 || env.Sers[0].CommandCode != "ControlPTSCmd" || env.Sers[0].ServiceCode != "BDC_Service" {
			t.Fatalf("%s", body)
		}
		want := float64(2)
		if code == "CloseTrunk" {
			want = 1
		}
		if env.Sers[0].Params["tBOXRemoteTrunk"] != want {
			t.Fatalf("params %v", env.Sers[0].Params)
		}
	}
}

func TestOpenAirCarriesTemperature(t *testing.T) {
	body, err := Build("did-1", Request{
		Code:    "OpenAir",
		Confirm: true,
		Params:  map[string]any{"airTemperature": 23, "airRunTime": 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	if env.Sers[0].ServiceCode != "AC_Service" || env.Sers[0].Params["airTemperature"] != float64(23) {
		t.Fatalf("%s", body)
	}
}

func TestCommandRoundTrip(t *testing.T) {
	key, err := protocol.NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Build("did-1", Request{Code: "QueryVehicleInfo", Did: "did-1"})
	if err != nil {
		t.Fatal(err)
	}
	body, err := Wire("did-1", "req-9", key, plain)
	if err != nil {
		t.Fatal(err)
	}
	var msg protocol.Message
	if err := json.Unmarshal(body, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Mt != "commands" || msg.R != "req-9" {
		t.Fatalf("%s", body)
	}
	enc, ok := msg.Cipher()
	if !ok {
		t.Fatalf("sers is not ciphertext: %s", body)
	}
	got, err := protocol.Decrypt(enc, key, msg.R, "unzip")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"command_code":"QueryVehicleInfo"`) {
		t.Fatalf("%s", got)
	}
	var sers []service
	if err := json.Unmarshal(got, &sers); err != nil {
		t.Fatal(err)
	}
	if sers[0].CommandCode != "QueryVehicleInfo" {
		t.Fatalf("%s", got)
	}
}

func TestDashboardProjectsState(t *testing.T) {
	raw := []byte(`[{"service_code":"car_condition","params":{"soc":60,"totalOdometer":5144,"remainedPowerMile":234,"lat":55.1,"lng":37.2,"driverDoor":1,"passengerDoor":0,"trunk":0,"lfTyrePressure":207,"environmentalTemp":121,"totalVoltage":3671,"batteryVoltage":141,"airStatus":1,"airConditioningSetTemperature":230,"airConditioningHairRatings":3,"vin":"SECRET","isInValidGps":0}}]`)
	dash := Project([][]byte{raw})
	if dash["soc"] != 60 || dash["odometer_km"] != 514 || dash["range_km"] != 234 || dash["climate_set"] != 23.0 || dash["climate_fan"] != 3 || dash["climate_on"] != true {
		t.Fatalf("%v", dash)
	}
	if dash["outside_c"] != 12.1 || dash["pack_v"] != 367.1 || dash["aux_v"] != 14.1 {
		t.Fatalf("scale %v", dash)
	}
	if _, ok := dash["vin"]; ok {
		t.Fatal("vin leaked")
	}
	doors := dash["doors"].(map[string]any)
	if doors["driver"] != true || doors["passenger"] != false {
		t.Fatalf("%v", doors)
	}
	if dash["trunk_open"] != false || dash["gps_ok"] != true {
		t.Fatalf("%v", dash)
	}
}

func TestLockFollowsTheLatchNotTheDoor(t *testing.T) {
	open := Project([][]byte{[]byte(`{"params":{"driverDoor":0,"passengerDoor":0,"driverDoorLock":1,"passengerDoorLock":0,"leftRearDoorLock":0,"rightRearDoorLock":0}}`)})
	doors := open["doors"].(map[string]any)
	if doors["driver"] != false || open["locked"] != false {
		t.Fatalf("closed doors stayed unlocked: %v", open)
	}
	shut := Project([][]byte{[]byte(`{"params":{"driverDoor":1,"driverDoorLock":0,"passengerDoorLock":0}}`)})
	if shut["locked"] != true || shut["doors"].(map[string]any)["driver"] != true {
		t.Fatalf("open door stayed locked: %v", shut)
	}
}
