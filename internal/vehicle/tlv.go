package vehicle

import (
	"encoding/base64"
	"encoding/binary"
)

// decodeDiagnostics accepts only complete records; unknown alarm code widths are
// deliberately left uninterpreted.
func decodeDiagnostics(out, params map[string]any) {
	for key, decode := range map[string]func([]byte) (any, bool){
		"driveMotorData": motors, "maxMinValue": extremes,
		"nevChargeSystemVoltageDtoList": voltages, "nevChargeSystemTemperatureDtoList": temperatures,
		"alarmData": alarms,
	} {
		s, ok := params[key].(string)
		if !ok || s == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			continue
		}
		if v, ok := decode(b); ok {
			out[map[string]string{"driveMotorData": "motors", "maxMinValue": "battery_extremes", "nevChargeSystemVoltageDtoList": "battery_voltages", "nevChargeSystemTemperatureDtoList": "battery_temperatures", "alarmData": "alarms"}[key]] = v
		}
	}
}
func u16(b []byte) int { return int(binary.BigEndian.Uint16(b)) }
func motors(b []byte) (any, bool) {
	if len(b) < 1 || len(b) != 1+int(b[0])*12 {
		return nil, false
	}
	rows := make([]any, 0, int(b[0]))
	for i := 1; i < len(b); i += 12 {
		r := b[i : i+12]
		rows = append(rows, map[string]any{"number": r[0], "state": r[1], "controller_c": int(r[2]) - 40, "rpm": u16(r[3:]) - 20000, "torque_nm": float64(u16(r[5:]))/10 - 2000, "motor_c": int(r[7]) - 40, "voltage_v": float64(u16(r[8:])) / 10, "current_a": float64(u16(r[10:]))/10 - 1000})
	}
	return rows, true
}
func extremes(b []byte) (any, bool) {
	if len(b) != 14 {
		return nil, false
	}
	return map[string]any{"max_voltage_subsystem": b[0], "max_voltage_cell": b[1], "max_voltage_v": float64(u16(b[2:])) / 1000, "min_voltage_subsystem": b[4], "min_voltage_cell": b[5], "min_voltage_v": float64(u16(b[6:])) / 1000, "max_temp_subsystem": b[8], "max_temp_sensor": b[9], "max_temp_c": int(b[10]) - 40, "min_temp_subsystem": b[11], "min_temp_sensor": b[12], "min_temp_c": int(b[13]) - 40}, true
}
func voltages(b []byte) (any, bool) {
	if len(b) < 1 {
		return nil, false
	}
	count := int(b[0])
	b = b[1:]
	rows := make([]any, 0, count)
	for i := 0; i < count; i++ {
		if len(b) < 10 {
			return nil, false
		}
		n := int(b[9])
		if len(b) < 10+2*n {
			return nil, false
		}
		values := make([]float64, n)
		for j := range values {
			values[j] = float64(u16(b[10+j*2:])) / 1000
		}
		rows = append(rows, map[string]any{"number": b[0], "voltage_v": float64(u16(b[1:])) / 10, "current_a": float64(u16(b[3:]))/10 - 1000, "total_cells": u16(b[5:]), "first_cell": u16(b[7:]), "cells_v": values})
		b = b[10+2*n:]
	}
	return rows, len(b) == 0
}
func temperatures(b []byte) (any, bool) {
	if len(b) < 1 {
		return nil, false
	}
	count := int(b[0])
	b = b[1:]
	rows := make([]any, 0, count)
	for i := 0; i < count; i++ {
		if len(b) < 3 {
			return nil, false
		}
		n := u16(b[1:])
		if len(b) < 3+n {
			return nil, false
		}
		values := make([]int, n)
		for j := range values {
			values[j] = int(b[3+j]) - 40
		}
		rows = append(rows, map[string]any{"number": b[0], "sensors_c": values})
		b = b[3+n:]
	}
	return rows, len(b) == 0
}
func alarms(b []byte) (any, bool) {
	if len(b) < 9 {
		return nil, false
	} // A nonzero count makes subsequent group boundaries unknown.
	for _, v := range b[5:9] {
		if v != 0 {
			return map[string]any{"level": b[0], "mask": binary.BigEndian.Uint32(b[1:5]), "codes_unparsed": true}, true
		}
	}
	if len(b) != 9 {
		return nil, false
	}
	return map[string]any{"level": b[0], "mask": binary.BigEndian.Uint32(b[1:5]), "codes_unparsed": false}, true
}
