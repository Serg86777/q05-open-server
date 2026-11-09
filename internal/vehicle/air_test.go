package vehicle

import "testing"

func TestOpenAirSendsTenthsOfADegree(t *testing.T) {
	params, err := OpenAir(Air{Celsius: 23, Fan: 1, Minutes: 10})
	if err != nil {
		t.Fatal(err)
	}
	if params["airTemperature"] != 230 {
		t.Fatalf("23° left as %v", params["airTemperature"])
	}
	half, err := OpenAir(Air{Celsius: 23.5, Fan: 8, Minutes: 30, Defrost: true, Purifier: true})
	if err != nil {
		t.Fatal(err)
	}
	if half["airTemperature"] != 235 || half["airWind"] != 8 || half["airRunTime"] != 30 || half["frontDefrostStatus"] != 1 || half["airPurifierOpenOrClose"] != 1 {
		t.Fatalf("%v", half)
	}
	low, err := OpenAir(Air{Celsius: 18, Fan: 1, Minutes: 10})
	if err != nil || low["airTemperature"] != 180 {
		t.Fatalf("%v %v", low, err)
	}
	if _, err := OpenAir(Air{Celsius: 16, Fan: 1, Minutes: 10}); err == nil {
		t.Fatal("accepted a temperature the head clamps away")
	}
	if _, err := OpenAir(Air{Celsius: 17.5, Fan: 1, Minutes: 10}); err == nil {
		t.Fatal("accepted Lo")
	}
	for value, expected := range map[float64]int{32: 320, 32.5: 325} {
		got, err := OpenAir(Air{Celsius: value, Fan: 1, Minutes: 10})
		if err != nil || got["airTemperature"] != expected {
			t.Fatalf("%v: %v %v", value, got, err)
		}
	}
	if _, err := OpenAir(Air{Celsius: 23.2, Fan: 1, Minutes: 10}); err == nil {
		t.Fatal("accepted a step the panel does not have")
	}
	if _, err := OpenAir(Air{Celsius: 23, Fan: 0, Minutes: 10}); err == nil {
		t.Fatal("accepted fan 0")
	}
}

func TestCatalogClimateUsesTheSameScale(t *testing.T) {
	cmd, ok := Find("b216", "OpenAir")
	if !ok {
		t.Fatal("missing climate")
	}
	if cmd.Params["airTemperature"] != 230 {
		t.Fatalf("button still sends %v", cmd.Params["airTemperature"])
	}
	if AirPhrase(23) != "Климат 23°" || AirPhrase(23.5) != "Климат 23.5°" {
		t.Fatalf("phrase %q %q", AirPhrase(23), AirPhrase(23.5))
	}
}
