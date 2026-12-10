package notify

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestSubscriptionDestination(t *testing.T) {
	pub := make([]byte, 65)
	pub[0] = 4
	for endpoint, ok := range map[string]bool{
		"https://web.push.apple.com/Q05":              true,
		"https://fcm.googleapis.com/fcm/send/test":    true,
		"https://127.0.0.1:443/test":                  false,
		"https://web.push.apple.com@127.0.0.1/test":   false,
		"https://web.push.apple.com.example.org/test": false,
		"http://fcm.googleapis.com/test":              false,
	} {
		raw, _ := json.Marshal(map[string]any{"endpoint": endpoint, "keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(pub),
			"auth":   base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
		}})
		_, err := Decode(raw)
		if (err == nil) != ok {
			t.Errorf("%s: unexpected error %v", endpoint, err)
		}
	}
}
