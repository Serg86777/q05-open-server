package vehicle

import (
	"errors"
	"fmt"
	"math"
)

// Air is one climate start. Celsius is what the person asked for.
// 32.5 represents Hi; 17.5 (Lo) cannot currently be sent.
type Air struct {
	Celsius  float64
	Fan      int
	Minutes  int
	Defrost  bool
	Purifier bool
}

func OpenAir(a Air) (map[string]any, error) {
	tenths, err := airTemperature(a.Celsius)
	if err != nil {
		return nil, err
	}
	if a.Fan < 1 || a.Fan > 8 {
		return nil, errors.New("обдув от 1 до 8")
	}
	if a.Minutes < 5 || a.Minutes > 30 {
		return nil, errors.New("время от 5 до 30 минут")
	}
	defrost, purifier := 0, 0
	if a.Defrost {
		defrost = 1
	}
	if a.Purifier {
		purifier = 1
	}
	return map[string]any{
		"airRunTime":             a.Minutes,
		"airOption":              0,
		"airTemperature":         tenths,
		"airWind":                a.Fan,
		"frontDefrostStatus":     defrost,
		"airPurifierOpenOrClose": purifier,
	}, nil
}

// AirPhrase is the text shown after a climate command. It uses the degrees
// the person chose, not the catalog button name.
func AirPhrase(celsius float64) string {
	if celsius == 32.5 {
		return "Климат Hi"
	}
	tenths := int(math.Round(celsius * 10))
	if tenths%10 == 0 {
		return fmt.Sprintf("Климат %d°", tenths/10)
	}
	return fmt.Sprintf("Климат %d.%d°", tenths/10, tenths%10)
}

func airTemperature(celsius float64) (int, error) {
	if math.IsNaN(celsius) || math.IsInf(celsius, 0) || celsius < 18 || celsius > 32.5 || math.Round(celsius*2) != celsius*2 {
		return 0, errors.New("температура от 18 до 32, шаг полградуса, или Hi")
	}
	return int(math.Round(celsius * 10)), nil
}
