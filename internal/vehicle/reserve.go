package vehicle

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// AirPlan is one climate reservation. cmdReserveOpenAir reads
// orderStartTime as "%Y-%m-%d %H-%M-%S", repetitionCycle as comma-separated
// weekdays (Saturday is 7 and Sunday is 0), and strategyID.
// The saved airTemperature is later started as OpenAir, encoded in tenths.
// The command sends opration 2. status 1 adds the task and status 0 deletes
// it. Each run is 10 minutes.
type AirPlan struct {
	ID      string
	Time    string
	Weeks   string
	Celsius float64
	Active  bool
}

func ReserveAir(plan AirPlan) (map[string]any, error) {
	tactic, err := reserveAirTactic(plan)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal([]map[string]any{tactic})
	if err != nil {
		return nil, err
	}
	return map[string]any{"bookingACTactics": string(data)}, nil
}

func reserveAirTactic(plan AirPlan) (map[string]any, error) {
	if plan.ID != "1" && plan.ID != "2" && plan.ID != "3" {
		return nil, errors.New("задача расписания")
	}
	hour, minute, ok := clock(plan.Time)
	if !ok {
		return nil, errors.New("время расписания")
	}
	weeks, err := weekList(plan.Weeks)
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
		"orderStartTime":         fmt.Sprintf("%s %02d-%02d-00", time.Now().Format(time.DateOnly), hour, minute),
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

func weekList(raw string) (string, error) {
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
	out := make([]string, len(days))
	for i, day := range days {
		switch day {
		case 6:
			day = 7
		case 7:
			day = 0
		}
		out[i] = strconv.Itoa(day)
	}
	return strings.Join(out, ","), nil
}
