package vehicle

import (
	"encoding/json"
	"testing"
	"time"
)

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
	now := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	params, err := reserveAirTactic(AirPlan{ID: "1", Time: "7:45", TimeZone: "Asia/Bishkek", Weeks: "1,2,3,4,5", Celsius: 20, Active: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if start := params["orderStartTime"]; start != "2026-11-19 09-45-00" {
		t.Fatalf("orderStartTime = %v", start)
	}
	if params["repetitionCycle"] != "1,2,3,4,5" || params["airTemperature"] != 200 || params["airRunTime"] != 10 || params["strategyID"] != "100001" || params["opration"] != 2 || params["status"] != 1 || params["airMode"] != 1 || params["airOption"] != 1 {
		t.Fatalf("%v", params)
	}
	weekend, err := reserveAirTactic(AirPlan{ID: "2", Time: "07:45", TimeZone: "Asia/Bishkek", Weeks: "1,6,7", Celsius: 20}, now)
	if err != nil || weekend["repetitionCycle"] != "1,7,0" || weekend["strategyID"] != "100002" {
		t.Fatalf("%v %v", weekend, err)
	}
	if _, err := reserveAirTactic(AirPlan{ID: "1", Time: "07:45", TimeZone: "Asia/Bishkek", Weeks: "8", Celsius: 20}, now); err == nil {
		t.Fatal("weekday 8")
	}
	for value, expected := range map[float64]int{18: 180, 23.5: 235, 32: 320, 32.5: 325} {
		got, err := reserveAirTactic(AirPlan{ID: "1", Time: "07:45", TimeZone: "Asia/Bishkek", Weeks: "1", Celsius: value}, now)
		if err != nil || got["airTemperature"] != expected {
			t.Fatalf("%v: %v %v", value, got, err)
		}
	}
	for _, value := range []float64{17.5, 23.2, 33} {
		if _, err := reserveAirTactic(AirPlan{ID: "1", Time: "07:45", TimeZone: "Asia/Bishkek", Weeks: "1", Celsius: value}, now); err == nil {
			t.Fatalf("accepted %v", value)
		}
	}
}

func TestReserveAirShiftsWeekdaysAcrossMidnight(t *testing.T) {
	now := time.Date(2026, 11, 19, 18, 30, 0, 0, time.UTC)
	plan := AirPlan{ID: "1", Time: "23:30", TimeZone: "Asia/Bishkek", Weeks: "5,6,7", Celsius: 20}
	params, err := reserveAirTactic(plan, now)
	if err != nil || params["orderStartTime"] != "2026-11-21 01-30-00" || params["repetitionCycle"] != "1,7,0" {
		t.Fatalf("%v %v", params, err)
	}
	plan.Time, plan.TimeZone, plan.Weeks = "00:30", "Asia/Tokyo", "1"
	params, err = reserveAirTactic(plan, now)
	if err != nil || params["orderStartTime"] != "2026-11-19 23-30-00" || params["repetitionCycle"] != "0" {
		t.Fatalf("%v %v", params, err)
	}
}

func TestReserveAirWrapsOneTactic(t *testing.T) {
	plan := AirPlan{ID: "3", Time: "17:55", Weeks: "1,2,3,4,5", Celsius: 25}
	params, err := ReserveAir(plan)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := params["bookingACTactics"].(string)
	if !ok || len(params) != 1 {
		t.Fatalf("%v", params)
	}
	var tactics []map[string]any
	if err := json.Unmarshal([]byte(raw), &tactics); err != nil {
		t.Fatal(err)
	}
	if len(tactics) != 1 || tactics[0]["strategyID"] != "100003" || tactics[0]["airTemperature"] != float64(250) || tactics[0]["status"] != float64(0) {
		t.Fatalf("%v", tactics)
	}
}
