package token

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
