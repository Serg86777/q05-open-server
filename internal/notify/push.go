package notify

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"q05/internal/store"
)

type Push struct{ Public, Private, Origin string }

func Decode(raw json.RawMessage) (webpush.Subscription, error) {
	var s webpush.Subscription
	bad := errors.New("Недопустимая push-подписка")
	if len(raw) > 8192 || json.Unmarshal(raw, &s) != nil {
		return s, bad
	}
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || u.Path == "" {
		return s, bad
	}
	switch strings.ToLower(u.Hostname()) {
	case "web.push.apple.com", "fcm.googleapis.com", "updates.push.services.mozilla.com", "push.services.mozilla.com":
	default:
		return s, bad
	}
	pub, err := base64.RawURLEncoding.DecodeString(s.Keys.P256dh)
	if err != nil || len(pub) != 65 || pub[0] != 4 {
		return s, bad
	}
	auth, err := base64.RawURLEncoding.DecodeString(s.Keys.Auth)
	if err != nil || len(auth) != 16 {
		return s, bad
	}
	return s, nil
}

func (p Push) Run(ctx context.Context, db *store.PG, online func(string) bool) {
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		watches, err := db.OnlinePushWatches(ctx)
		if err != nil {
			log.Print("push watches: ", err)
			continue
		}
		for _, w := range watches {
			if !online(w.Fingerprint) {
				continue
			}
			raw, err := db.LeaseOnlinePush(ctx, w)
			if err != nil || len(raw) == 0 {
				continue
			}
			sub, err := Decode(raw)
			if err != nil {
				continue
			}
			resp, err := webpush.SendNotificationWithContext(ctx, []byte(`{"title":"Q05 снова в сети","body":"Автомобиль подключился к серверу.","url":"/app/"}`), &sub,
				&webpush.Options{HTTPClient: client, VAPIDPublicKey: p.Public, VAPIDPrivateKey: p.Private, Subscriber: p.Origin, TTL: 600})
			if err != nil {
				log.Print("online push: delivery failed")
				continue
			}
			resp.Body.Close()
			switch {
			case resp.StatusCode >= 200 && resp.StatusCode < 300,
				resp.StatusCode == http.StatusGone, resp.StatusCode == http.StatusNotFound:
				if err := db.FinishOnlinePush(ctx, w); err != nil {
					log.Print("online push: finish failed")
				}
			default:
				log.Printf("online push: HTTP %d", resp.StatusCode)
			}
		}
	}
}
