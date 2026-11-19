package vehicle

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Commands for one model. Add a model by adding a key here.
// The names are the ones this B216 head already answered.
// LockDoor and OpenTrunk refuse unless the power gear is OFF or remote
// start is already active. DoorLockControl and ControlPTSCmd call the same
// lock and trunk helpers with the same values and do not read the gear.
// Value 1 opens the doors, 0 closes them. Value 2 opens the trunk, 1 closes it.
var catalog = map[string][]Command{
	"b216": b216Commands(),
}

func b216Commands() []Command {
	air, err := OpenAir(Air{Celsius: 23, Fan: 1, Minutes: 10})
	if err != nil {
		panic(err)
	}
	return []Command{
		// cmdOpenWindow reads only openWindDeg. 5…12 is a crack (CAN mode 3),
		// 98 and above is fully open (CAN mode 2). 13…97 is logged invalid.
		// WindowSlit is the same crack with no field.
		{Label: "Открыть окна", Code: "OpenWindow", Service: "BDC_Service", Params: map[string]any{"openWindDeg": 11}},
		{Label: "Проветрить окна", Code: "WindowSlit", Service: "BDC_Service"},
		{Label: "Закрыть окна", Code: "CloseWindow", Service: "BDC_Service"},
		{Label: "Открыть двери", Code: "UnlockDoor", Wire: "DoorLockControl", Service: "BDC_Service", Params: map[string]any{"driverDoorLockStatus": 1}},
		{Label: "Закрыть двери", Code: "LockDoor", Wire: "DoorLockControl", Service: "BDC_Service", Params: map[string]any{"driverDoorLockStatus": 0}},
		{Label: "Погудеть", Code: "RemoteSearchCar", Service: "BDC_Service", Params: map[string]any{"echoHornTimes": 1, "doubleTwinkleTimes": 1}},
		{Label: "Климат 23°", Code: "OpenAir", Service: "AC_Service", Params: air},
		{Label: "Выключить климат", Code: "CloseAir", Service: "AC_Service"},
		{Label: "Обогрев заднего стекла", Code: "RearDefrostCtl", Service: "BDC_Service"},
		{Label: "Открыть багажник", Code: "OpenTrunk", Wire: "ControlPTSCmd", Service: "BDC_Service", Params: map[string]any{"tBOXRemoteTrunk": 2}},
		{Label: "Закрыть багажник", Code: "CloseTrunk", Wire: "ControlPTSCmd", Service: "BDC_Service", Params: map[string]any{"tBOXRemoteTrunk": 1}},
		{Label: "Сиденья", Code: "SeatHeating", Service: "BDC_Service", Params: map[string]any{"SeatStatus": 1, "lfSeatStatus": 0, "rfSeatStatus": 0}},
		{Label: "Расписание климата", Code: "ReserveOpenAir", Service: "BDC_Service"},
	}
}

// aliases maps a value the car may send onto a catalog key.
// 135 is CAR_TYPE of this head in its Redis. The MQTT login does not send it
// unless the car puts it in carType. VIN is never a model.
var aliases = map[string]string{
	"135":  "b216",
	"b216": "b216",
}

// Command is one button for a model.
// Code is the button name. Wire is the command_code the car runs when it
// differs from Code. An empty Wire means the car runs Code.
type Command struct {
	Label   string
	Code    string
	Wire    string
	Service string
	Params  map[string]any
}

// CarCode is the command_code written into the payload.
func (c Command) CarCode() string {
	if c.Wire != "" {
		return c.Wire
	}
	return c.Code
}

// Commands returns the buttons for a model. An unknown model uses the
// only list we have, so the buttons stay on screen while the model is empty.
func Commands(model string) []Command {
	if cmds, ok := catalog[Canonical(model)]; ok {
		return cmds
	}
	return catalog["b216"]
}

// Find returns the command only when this model lists it.
func Find(model, code string) (Command, bool) {
	code = strings.TrimSpace(code)
	for _, cmd := range Commands(model) {
		if cmd.Code == code {
			return cmd, true
		}
	}
	return Command{}, false
}

// Canonical folds a model token onto a catalog key.
func Canonical(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if name, ok := aliases[raw]; ok {
		return name
	}
	if _, ok := catalog[raw]; ok {
		return raw
	}
	return ""
}

// Recognize reads a model from a login body or a telemetry object.
// It looks only at model, series, vehicleModel, project and carType.
func RecognizeRaw(raw []byte) string {
	var msg any
	if json.Unmarshal(raw, &msg) != nil {
		return ""
	}
	return recognize(msg)
}

func recognize(v any) string {
	switch body := v.(type) {
	case map[string]any:
		if name := token(body); name != "" {
			return name
		}
		for _, key := range []string{"b", "params"} {
			if name := recognize(body[key]); name != "" {
				return name
			}
		}
		if sers, ok := body["sers"].([]any); ok {
			for _, item := range sers {
				if name := recognize(item); name != "" {
					return name
				}
			}
		}
	case []any:
		for _, item := range body {
			if name := recognize(item); name != "" {
				return name
			}
		}
	}
	return ""
}

func token(fields map[string]any) string {
	for _, key := range []string{"model", "series", "vehicleModel", "project", "carType"} {
		if name := Canonical(flat(fields[key])); name != "" {
			return name
		}
	}
	return ""
}

func flat(v any) string {
	switch n := v.(type) {
	case string:
		return n
	case float64:
		if n == float64(int64(n)) {
			return strconv.FormatInt(int64(n), 10)
		}
	}
	return ""
}
