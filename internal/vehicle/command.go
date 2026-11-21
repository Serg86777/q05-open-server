// Package vehicle knows which command the car will run and how to read a
// telemetry report. It does not keep a connection.
package vehicle

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"q05/internal/protocol"
)

type envelope struct {
	Sers []service `json:"sers"`
}

type service struct {
	CommandCode  string         `json:"command_code"`
	ServiceCode  string         `json:"service_code,omitempty"`
	ServiceReqID string         `json:"service_req_id,omitempty"`
	Params       map[string]any `json:"params,omitempty"`
}

const RemoteWakeUp = "RemoteWakeUp"

func (s service) MarshalJSON() ([]byte, error) {
	type fields service
	if s.CommandCode != RemoteWakeUp || len(s.Params) != 0 {
		return json.Marshal(fields(s))
	}
	return json.Marshal(struct {
		fields
		Params map[string]any `json:"params"`
	}{fields(s), map[string]any{}})
}

// Request is one button or API call. Confirm is required for anything that
// can move the car. QueryVehicleInfo does not need it.
type Request struct {
	Service string         `json:"service"`
	Code    string         `json:"code"`
	Params  map[string]any `json:"params"`
	Confirm bool           `json:"confirm"`
	Did     string         `json:"did"`
}

var readOnly = map[string]bool{
	"QueryVehicleInfo": true,
}

func ReadOnly(code string) bool {
	return readOnly[strings.TrimSpace(code)]
}

func Build(did string, req Request) ([]byte, error) {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return nil, fmt.Errorf("code is empty")
	}
	if !ReadOnly(code) && !req.Confirm {
		return nil, fmt.Errorf("%s moves the car; repeat the request with confirm true", code)
	}
	serviceName := strings.TrimSpace(req.Service)
	if cmd, ok := Find("", code); ok {
		if cmd.Wire != "" {
			code = cmd.Wire
		}
		if len(req.Params) == 0 && len(cmd.Params) > 0 {
			req.Params = cmd.Params
		}
		if serviceName == "" {
			serviceName = cmd.Service
		}
	}
	if serviceName == "" {
		serviceName = defaultService(code)
	}
	if strings.TrimSpace(req.Did) != "" {
		did = strings.TrimSpace(req.Did)
	}
	if did == "" {
		return nil, fmt.Errorf("did is empty; wait until the car publishes, or pass did")
	}
	reqID, err := RandomID()
	if err != nil {
		return nil, err
	}
	env := envelope{
		Sers: []service{{
			CommandCode:  code,
			ServiceCode:  serviceName,
			ServiceReqID: reqID,
			Params:       req.Params,
		}},
	}
	return json.Marshal(env)
}

// Wire encrypts only the sers array. The car decrypts that field in place.
func Wire(did, reqID, sessionKey string, plain []byte) ([]byte, error) {
	if reqID == "" {
		var err error
		reqID, err = RandomID()
		if err != nil {
			return nil, err
		}
	}
	var env envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(env.Sers)
	if err != nil {
		return nil, err
	}
	enc, err := protocol.Encrypt(raw, sessionKey, reqID)
	if err != nil {
		return nil, err
	}
	return protocol.CommandFrame(did, reqID, enc)
}

func defaultService(code string) string {
	switch code {
	case "OpenAir", "CloseAir":
		return "AC_Service"
	case RemoteWakeUp:
		return "RemoteWakeUpService"
	default:
		return "BDC_Service"
	}
}

func RandomID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
