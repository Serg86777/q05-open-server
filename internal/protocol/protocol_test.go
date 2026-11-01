package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLoginReply(t *testing.T) {
	key, err := NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	body, err := LoginReply("did-1", "req-1", key)
	if err != nil {
		t.Fatal(err)
	}
	var msg frame
	if err := json.Unmarshal(body, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Mt != "loginout" || msg.E != 0 || msg.R != "req-1" || msg.Did != "did-1" {
		t.Fatalf("%s", body)
	}
	raw, _ := json.Marshal(msg.Sers)
	if !strings.Contains(string(raw), LoginOK) || !strings.Contains(string(body), key) {
		t.Fatalf("%s", body)
	}
}

func TestResultCipherIsRs(t *testing.T) {
	key, err := NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := Encrypt([]byte(`[{"code":200,"command_code":"QueryVehicleInfo"}]`), key, "req-r")
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"did":"did-1","r":"req-r","v":"2.0.0","mt":"properties","e":1,"z":"unzip","rs":"` + enc + `"}`)
	var msg Message
	if err := json.Unmarshal(body, &msg); err != nil {
		t.Fatal(err)
	}
	gotEnc, ok := msg.Cipher()
	if !ok || gotEnc != enc {
		t.Fatal("rs ciphertext was not selected")
	}
	got, err := Decrypt(gotEnc, key, msg.R, "unzip")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"code":200`) {
		t.Fatalf("%s", got)
	}
}

func TestDecryptRejectsShortKey(t *testing.T) {
	if _, err := Encrypt([]byte("{}"), "short", "r"); err == nil {
		t.Fatal("expected key length error")
	}
}
