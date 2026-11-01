package vehicle

import (
	"errors"
	"fmt"
	"math"
)

// Air is one climate start. Celsius is what the person asked for.
// cmdOpenAir multiplies airTemperature by 0.1, clamps the result to
// 17.5…32.5 and stores (degrees − 17) × 2 for the climate unit.
// 23 therefore leaves as 230. A bare 23 becomes 2.3° and is lifted to 17.5.
type Air struct {
	Celsius  float64
	Fan      int
	Minutes  int
	Defrost  bool
	Purifier bool
}

func OpenAir(a Air) (map[string]any, error) {
	tenths := int(math.Round(a.Celsius * 10))
	if tenths < 175 || tenths > 325 || tenths%5 != 0 {
		return nil, errors.New("температура от 17.5 до 32.5, шаг полградуса")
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
	tenths := int(math.Round(celsius * 10))
	if tenths%10 == 0 {
		return fmt.Sprintf("Климат %d°", tenths/10)
	}
	return fmt.Sprintf("Климат %d.%d°", tenths/10, tenths%10)
}
