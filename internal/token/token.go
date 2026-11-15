// Package token answers the HTTP calls made by the vehicle before MQTT.
package token

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

func topic(kind string, pubs, subs []string) map[string]any {
	return map[string]any{"msgType": kind, "pubTopics": pubs, "subTopics": subs}
}

func template(host, dataHost, port string) map[string]any {
	cluster := func(name, brokerHost, brokerPort string, apnType int, groups []any) map[string]any {
		return map[string]any{"clusterName": name, "apnType": apnType,
			"clusterInfos": []any{map[string]any{"apnType": apnType, "authType": 1, "brokerUrl": brokerHost, "brokerPort": brokerPort, "qos": 1, "timeOutInterval": 60, "heartTimeInterval": 60}},
			"topicInfos":   groups}
	}
	login := topic("loginout", []string{"login/up"}, []string{"login/down"})
	commands := []any{login, topic("commands", []string{"cmd/up"}, []string{"$vdp/40001"}),
		topic("properties", []string{"q05/properties/report", "q05/properties/get/res", "q05/properties/set/res"}, []string{"prop/down", "properties/down"}),
		topic("events", []string{"events/up"}, []string{"events/down"}),
		topic("msg", []string{"msg/up"}, []string{"msg/down"}),
		topic("strategy", []string{"q05/strategy/report"}, []string{"strategy/down"})}
	data := []any{login, topic("data", []string{"data/up"}, []string{"data/down"})}
	clusters := []any{cluster("commands", host, port, 0, commands)}
	if dataHost != "" {
		clusters = append(clusters, cluster("data", dataHost, "9962", 1, data))
	}
	return map[string]any{"code": 0, "data": map[string]any{"mqttConnectionInfos": clusters}}
}

// Handler serves the token calls locally, without logging vehicle identity.
func Handler(brokerURL, brokerPort string) http.Handler {
	return HandlerWithDataHost(brokerURL, "", brokerPort)
}

func HandlerWithDataHost(brokerURL, dataURL, brokerPort string) http.Handler {
	tmpl := template(brokerURL, dataURL, brokerPort)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body.Close()
		}
		path := r.URL.Path
		var body any = tmpl
		isToken := !strings.Contains(path, "ConnConf") && !strings.Contains(path, "templet") && !strings.Contains(path, "config")
		if isToken {
			body = map[string]any{"code": 0, "data": map[string]any{"access_token": "local-access-token", "service_status": "active", "authToken": "local-mqtt-pass", "msg": "ok"}}
		}
		w.Header().Set("Content-Type", "application/json")
		response, err := json.Marshal(body)
		if err != nil {
			log.Printf("vehicle http response method=%s path=%q status=500 error=%v", r.Method, r.URL.Path, err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		logged := response
		if isToken {
			logged = []byte(`{"code":0,"data":{"access_token":"[redacted]","service_status":"active","authToken":"[redacted]","msg":"ok"}}`)
		}
		log.Printf("vehicle http response method=%s path=%q status=200 body=%s", r.Method, r.URL.Path, logged)
		_, _ = w.Write(append(response, '\n'))
	})
}
