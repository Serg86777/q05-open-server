// Package token answers the HTTP calls made by the vehicle before MQTT.
package token

import (
	"encoding/json"
	"net/http"
	"strings"
)

func topic(kind string, pubs, subs []string) map[string]any {
	return map[string]any{"msgType": kind, "pubTopics": pubs, "subTopics": subs}
}

func template(host, port string) map[string]any {
	cluster := func(name, brokerPort string, groups []any) map[string]any {
		return map[string]any{"clusterName": name, "apnType": 0,
			"clusterInfos": []any{map[string]any{"authType": 1, "brokerUrl": host, "brokerPort": brokerPort, "qos": 1, "timeOutInterval": 120, "heartTimeInterval": 240}},
			"topicInfos":   groups}
	}
	login := topic("loginout", []string{"login/up"}, []string{"login/down"})
	commands := []any{login, topic("commands", []string{"cmd/up"}, []string{"$vdp/40001"}),
		topic("properties", []string{"q05/properties/report", "q05/properties/get/res", "q05/properties/set/res"}, []string{"prop/down", "properties/down"}),
		topic("events", []string{"events/up"}, []string{"events/down"}),
		topic("msg", []string{"msg/up"}, []string{"msg/down"}),
		topic("strategy", []string{"q05/strategy/report"}, []string{"strategy/down"})}
	data := []any{login, topic("data", []string{"data/up"}, []string{"data/down"})}
	return map[string]any{"code": 0, "data": map[string]any{"mqttConnectionInfos": []any{cluster("commands", port, commands), cluster("data", "9962", data)}}}
}

// Handler serves the token calls locally, without logging vehicle identity.
func Handler(brokerURL, brokerPort string) http.Handler {
	tmpl := template(brokerURL, brokerPort)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body.Close()
		}
		path := r.URL.Path
		var body any = tmpl
		if !strings.Contains(path, "ConnConf") && !strings.Contains(path, "templet") && !strings.Contains(path, "config") {
			body = map[string]any{"code": 0, "data": map[string]any{"access_token": "local-access-token", "service_status": "active", "authToken": "local-mqtt-pass", "msg": "ok"}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	})
}
