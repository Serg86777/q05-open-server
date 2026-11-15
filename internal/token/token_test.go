package token

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestLogsVehicleResponsesWithoutTokens(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	h := Handler("board.example", "9961")
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/getConnConf?vin=secret", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/getAccessToken", nil))
	got := logs.String()
	for _, want := range []string{"/getConnConf", "q05/properties/report", "/getAccessToken", "[redacted]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("log missing %q: %s", want, got)
		}
	}
	for _, secret := range []string{"secret", "local-access-token", "local-mqtt-pass"} {
		if strings.Contains(got, secret) {
			t.Fatalf("log contains %q: %s", secret, got)
		}
	}
}

func TestTemplateUsesBrokerFromConfig(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/getConnConf", nil)
	rec := httptest.NewRecorder()
	Handler("board.example", "9961").ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Infos []struct {
				Cluster []struct {
					Auth int    `json:"authType"`
					URL  string `json:"brokerUrl"`
					Port string `json:"brokerPort"`
				} `json:"clusterInfos"`
			} `json:"mqttConnectionInfos"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	got := body.Data.Infos[0].Cluster[0]
	if body.Code != 0 || got.Auth != 1 || got.URL != "board.example" || got.Port != "9961" {
		t.Fatalf("%s", rec.Body.Bytes())
	}
}

func TestSeparateClustersAndRoutes(t *testing.T) {
	data := template("host", "host", "9961")["data"].(map[string]any)
	clusters := data["mqttConnectionInfos"].([]any)
	if len(clusters) != 2 {
		t.Fatal(clusters)
	}
	for i, want := range []struct {
		port, role string
		apnType    int
	}{{"9961", "commands", 0}, {"9962", "data", 1}} {
		c := clusters[i].(map[string]any)
		if c["apnType"] != want.apnType {
			t.Fatalf("%s apnType = %v, want %d", want.role, c["apnType"], want.apnType)
		}
		info := c["clusterInfos"].([]any)[0].(map[string]any)
		if info["apnType"] != want.apnType {
			t.Fatalf("%s clusterInfo apnType = %v, want %d", want.role, info["apnType"], want.apnType)
		}
		if info["timeOutInterval"] != 60 || info["heartTimeInterval"] != 60 {
			t.Fatalf("%s intervals: %v", want.role, info)
		}
		if c["clusterInfos"].([]any)[0].(map[string]any)["brokerPort"] != want.port {
			t.Fatal(c)
		}
		groups := map[string]map[string]any{}
		for _, v := range c["topicInfos"].([]any) {
			g := v.(map[string]any)
			groups[g["msgType"].(string)] = g
		}
		if groups[want.role] == nil || groups["loginout"] == nil || groups["property"] != nil {
			t.Fatal(groups)
		}
		other := "data"
		if want.role == "data" {
			other = "commands"
		}
		if groups[other] != nil {
			t.Fatal(groups)
		}
		if want.role == "commands" {
			if !reflect.DeepEqual(groups["properties"]["pubTopics"], []string{"q05/properties/report", "q05/properties/get/res", "q05/properties/set/res"}) || !reflect.DeepEqual(groups["properties"]["subTopics"], []string{"prop/down", "properties/down"}) {
				t.Fatal(groups)
			}
			if !reflect.DeepEqual(groups["strategy"]["pubTopics"], []string{"q05/strategy/report"}) {
				t.Fatal(groups)
			}
		}
	}
}

func TestTokenPathIsNotTheTemplate(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/getAccessToken", nil)
	rec := httptest.NewRecorder()
	Handler("board.example", "9961").ServeHTTP(rec, req)
	if rec.Body.Len() == 0 || rec.Body.String() == "" {
		t.Fatal("empty")
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	data := body["data"].(map[string]any)
	if data["service_status"] != "active" {
		t.Fatalf("%s", rec.Body.Bytes())
	}
}
