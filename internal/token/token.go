// Package token answers the three HTTP calls the car makes before MQTT.
// Request bodies can carry the vehicle identity, so they are not logged.
package token

import (
	"encoding/json"
	"net/http"
	"strings"
)

func template(brokerURL, brokerPort string) map[string]any {
	return map[string]any{
		"code": 0,
		"data": map[string]any{
			"mqttConnectionInfos": []any{
				map[string]any{
					"clusterName": "local",
					"apnType":     0,
					"clusterInfos": []any{
						map[string]any{
							// 1 is the firmware's mutual-TLS flag. 0 makes it
							// open the session and skip the client certificate.
							"authType":          1,
							"brokerUrl":         brokerURL,
							"brokerPort":        brokerPort,
							"qos":               1,
							// Factory sleep ping is ~240s and MQTT keepalive ~360s.
							// 30/30 made the head unit send DISCONNECT about every
							// 90s and reconnect, which also hid the silence watchdog.
							"timeOutInterval":   120,
							"heartTimeInterval": 240,
						},
					},
					"topicInfos": []any{
						topic("loginout", "login/up", "login/down"),
						topic("commands", "cmd/up", "$vdp/40001"),
						topic("property", "prop/up", "prop/down"),
						topic("properties", "properties/up", "properties/down"),
						topic("events", "events/up", "events/down"),
						topic("msg", "msg/up", "msg/down"),
						topic("data", "data/up", "data/down"),
						topic("strategy", "strategy/up", "strategy/down"),
					},
				},
			},
		},
	}
}

func topic(kind, pub, sub string) map[string]any {
	return map[string]any{
		"msgType":   kind,
		"pubTopics": []string{pub},
		"subTopics": []string{sub},
	}
}

// Handler serves getAuthToken, getAccessToken and getConnConf.
// brokerURL is what the car will look up. On this firmware a literal address
// is rewritten to 127.0.0.1 of the board, which is what the onboard link forwards.
func Handler(brokerURL, brokerPort string) http.Handler {
	tmpl := template(brokerURL, brokerPort)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body.Close()
		}
		path := r.URL.Path
		var body any = tmpl
		if !strings.Contains(path, "ConnConf") && !strings.Contains(path, "templet") && !strings.Contains(path, "config") {
			body = map[string]any{
				"code": 0,
				"data": map[string]any{
					"access_token":   "local-access-token",
					"service_status": "active",
					"authToken":      "local-mqtt-pass",
					"msg":            "ok",
				},
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	})
}
