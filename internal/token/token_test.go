package token

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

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
	data := template("host", "9961")["data"].(map[string]any)
	clusters := data["mqttConnectionInfos"].([]any)
	if len(clusters) != 2 {
		t.Fatal(clusters)
	}
	for i, want := range []struct{ port, role string }{{"9961", "commands"}, {"9962", "data"}} {
		c := clusters[i].(map[string]any)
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
