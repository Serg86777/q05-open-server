package vehicle

// Sample is one decrypted report, with only the fields that message carried.
type Sample struct {
	SOC        *float64
	OdometerKm *float64
	Speed      *float64
	Lat        *float64
	Lng        *float64
	Charging   *bool
	Kind       string
	PowerKW    *float64
	Minutes    *int
}

// ReadSample reads a single telemetry payload. Absent charge fields leave
// Charging nil so a door report does not close a charge session.
func ReadSample(raw []byte) Sample {
	params := map[string]any{}
	mergeParams(params, raw)
	var sample Sample
	if v, ok := number(params, "soc"); ok {
		sample.SOC = &v
	}
	if v, ok := number(params, "totalOdometer"); ok && v >= 0 {
		km := float64(int(v) / 10)
		sample.OdometerKm = &km
	}
	if v, ok := number(params, "vehicleSpeed"); ok && v >= 0 && v < 300 {
		sample.Speed = &v
	}
	lat, latOK := number(params, "lat")
	lng, lngOK := number(params, "lng")
	if latOK && lngOK && lat != 0 && lng != 0 {
		sample.Lat = &lat
		sample.Lng = &lng
	}
	if on, known := chargeState(params); known {
		sample.Charging = &on
		sample.Kind = chargeKind(params)
		if kw, ok := chargePower(params); ok {
			sample.PowerKW = &kw
		}
		if mins, ok := chargeMinutes(params); ok {
			sample.Minutes = &mins
		}
	}
	return sample
}

func fillCharge(out, params map[string]any) {
	on, known := chargeState(params)
	if !known {
		return
	}
	out["charging"] = on
	if !on {
		return
	}
	if kind := chargeKind(params); kind != "" {
		out["charge_kind"] = kind
	}
	if kw, ok := chargePower(params); ok {
		out["charge_kw"] = round1(kw)
	}
	if mins, ok := chargeMinutes(params); ok {
		out["charge_min"] = mins
	}
}

func chargeState(params map[string]any) (bool, bool) {
	known := false
	on := false
	if v, ok := number(params, "batteryChargeStatus"); ok {
		known = true
		on = v == 1
	}
	if v, ok := number(params, "acChargeStatus"); ok {
		known = true
		if v == 1 {
			on = true
		}
	}
	if gun, ok := number(params, "dcChargeGunConnectionState"); ok && gun == 1 {
		if pack, packOK := number(params, "batteryChargeStatus"); packOK && pack == 1 {
			known = true
			on = true
		}
	}
	return on, known
}

func chargeKind(params map[string]any) string {
	if v, ok := number(params, "dcChargeGunConnectionState"); ok && v == 1 {
		return "DC"
	}
	if v, ok := number(params, "acChargeGunConnectionState"); ok && v == 1 {
		return "AC"
	}
	if v, ok := number(params, "acChargeStatus"); ok && v == 1 {
		return "AC"
	}
	return ""
}

func chargePower(params map[string]any) (float64, bool) {
	volts, voltsOK := number(params, "chargeVoltageVal")
	amps, ampsOK := number(params, "chargeCurrentVal")
	if voltsOK && ampsOK && volts >= 100 && volts <= 1000 && amps > 0 && amps <= 400 {
		return volts * amps / 1000, true
	}
	power, ok := number(params, "dcacRealPower")
	if !ok || power < 0.5 || power > 350 {
		return 0, false
	}
	return power, true
}

func chargeMinutes(params map[string]any) (int, bool) {
	mins, ok := number(params, "chargDeltMins")
	if !ok || mins < 1 || mins > 1440 {
		return 0, false
	}
	return int(mins), true
}
