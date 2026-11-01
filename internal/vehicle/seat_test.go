package vehicle

import "testing"

func TestSeatCommandEncodesHeatAndVent(t *testing.T) {
	params, err := SeatCommand(Seat{LeftHeat: 2, RightVent: 0, Mode: 1})
	if err != nil {
		t.Fatal(err)
	}
	if params["SeatStatus"] != 1 || params["lfSeatStatus"] != 2 || params["rfSeatStatus"] != 0 {
		t.Fatalf("%v", params)
	}
	vent, err := SeatCommand(Seat{RightVent: 1, Mode: 2})
	if err != nil {
		t.Fatal(err)
	}
	if vent["SeatStatus"] != 2 || vent["lfSeatStatus"] != 0 || vent["rfSeatStatus"] != 1 {
		t.Fatalf("%v", vent)
	}
	off, err := SeatCommand(Seat{Mode: 2})
	if err != nil || off["SeatStatus"] != 2 || off["lfSeatStatus"] != 0 || off["rfSeatStatus"] != 0 {
		t.Fatalf("%v %v", off, err)
	}
	if _, err := SeatCommand(Seat{LeftHeat: 2, LeftVent: 1}); err == nil {
		t.Fatal("heat and vent on one seat")
	}
	if _, err := SeatCommand(Seat{LeftHeat: 2, RightVent: 1}); err == nil {
		t.Fatal("heat and vent in one frame")
	}
}

func TestSeatLevelsComeFromTheReport(t *testing.T) {
	out := Project([][]byte{[]byte(`{"params":{"driverSeatHeatStatus":2,"passengerSeatAirStatus":3,"driverSeatAirStatus":0,"passengerSeatHeatStatus":0}}`)})
	if out["seat_heat_driver"] != 2 || out["seat_vent_driver"] != 0 || out["seat_heat_passenger"] != 0 || out["seat_vent_passenger"] != 3 {
		t.Fatalf("%v", out)
	}
	off := Project([][]byte{[]byte(`{"params":{"driverSeatHeatStatus":6,"driverSeatAirStatus":6}}`)})
	if off["seat_heat_driver"] != 0 || off["seat_vent_driver"] != 0 {
		t.Fatalf("%v", off)
	}
}

func TestReserveAirUsesTheScheduleFields(t *testing.T) {
	params, err := ReserveAir(AirPlan{ID: "1", Time: "7:45", Weeks: "1,2,3,4,5", Celsius: 20, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if params["orderStartTime"] != "2024-01-01 07-45-00" || params["repetitionCycle"] != "1,2,3,4,5" || params["airTemperature"] != 200 || params["airRunTime"] != 10 || params["strategyID"] != "1" || params["opration"] != 2 || params["status"] != 1 || params["airMode"] != 1 || params["airOption"] != 1 {
		t.Fatalf("%v", params)
	}
	sunday, err := ReserveAir(AirPlan{ID: "1", Time: "07:45", Weeks: "1,7", Celsius: 20})
	if err != nil || sunday["repetitionCycle"] != "1,0" {
		t.Fatalf("%v %v", sunday, err)
	}
	if _, err := ReserveAir(AirPlan{ID: "1", Time: "07:45", Weeks: "8", Celsius: 20}); err == nil {
		t.Fatal("weekday 8")
	}
}
