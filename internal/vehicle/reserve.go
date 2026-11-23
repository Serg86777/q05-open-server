package vehicle

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// AirPlan is one climate reservation. cmdReserveOpenAir reads
// orderStartTime as "%Y-%m-%d %H-%M-%S", repetitionCycle as comma-separated
// weekdays (Saturday is 7 and Sunday is 0), and strategyID.
// The saved airTemperature is later started as OpenAir, encoded in tenths.
// The command sends opration 2. status 1 adds the task and status 0 deletes
// it. Each run is 10 minutes.
type AirPlan struct {
	ID       string
	Time     string
	TimeZone string
	Weeks    string
	Celsius  float64
	Active   bool
}

var reserveTimeZone = time.FixedZone("GMT+8", 8*60*60)

func ReserveAir(plan AirPlan) (map[string]any, error) {
	tactic, err := reserveAirTactic(plan, time.Now())
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal([]map[string]any{tactic})
	if err != nil {
		return nil, err
	}
	return map[string]any{"bookingACTactics": string(data)}, nil
}

func reserveAirTactic(plan AirPlan, now time.Time) (map[string]any, error) {
	if plan.ID != "1" && plan.ID != "2" && plan.ID != "3" {
		return nil, errors.New("задача расписания")
	}
	hour, minute, ok := clock(plan.Time)
	if !ok {
		return nil, errors.New("время расписания")
	}
	location := time.Local
	if plan.TimeZone != "" {
		var err error
		location, err = time.LoadLocation(plan.TimeZone)
		if err != nil {
			return nil, errors.New("часовой пояс расписания")
		}
	}
	year, month, day := now.In(location).Date()
	start := time.Date(year, month, day, hour, minute, 0, 0, location).In(reserveTimeZone)
	y, m, d := start.Date()
	// Compare calendar dates without counting the hours in a local day.
	dayShift := int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).
		Sub(time.Date(year, month, day, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
	weeks, err := weekList(plan.Weeks, dayShift)
	if err != nil {
		return nil, err
	}
	temperature, err := airTemperature(plan.Celsius)
	if err != nil {
		return nil, err
	}
	status := 0
	if plan.Active {
		status = 1
	}
	return map[string]any{
		"orderStartTime":         start.Format("2006-01-02 15-04-05"),
		"repetitionCycle":        weeks,
		"strategyID":             "10000" + plan.ID,
		"opration":               2,
		"status":                 status,
		"airTemperature":         temperature,
		"airRunTime":             10,
		"airMode":                1,
		"airOption":              1,
		"airWind":                1,
		"airPurifierOpenOrClose": 0,
	}, nil
}

func ReservePhrase(plan AirPlan) string {
	if !plan.Active {
		return "Расписание " + plan.Time + " выключено"
	}
	return fmt.Sprintf("%s, %s", AirPhrase(plan.Celsius), plan.Time)
}

func clock(raw string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	hour, errH := strconv.Atoi(parts[0])
	minute, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

func weekList(raw string, dayShift int) (string, error) {
	seen := [8]bool{}
	var days []int
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		day, err := strconv.Atoi(part)
		if err != nil || day < 1 || day > 7 || seen[day] {
			return "", errors.New("дни недели")
		}
		seen[day] = true
		days = append(days, day)
	}
	if len(days) == 0 {
		return "", errors.New("выберите дни")
	}
	for i := 1; i < len(days); i++ {
		if days[i] < days[i-1] {
			return "", errors.New("дни недели")
		}
	}
	shifted := [8]bool{}
	for _, day := range days {
		shifted[(day-1+dayShift+7)%7+1] = true
	}
	out := make([]string, 0, len(days))
	for day := 1; day <= 7; day++ {
		if !shifted[day] {
			continue
		}
		code := day
		switch day {
		case 6:
			code = 7
		case 7:
			code = 0
		}
		out = append(out, strconv.Itoa(code))
	}
	return strings.Join(out, ","), nil
}
