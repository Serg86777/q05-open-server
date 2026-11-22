// Package telegrambot implements the Telegram bot's private chat and pairing flow.
package telegrambot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"q05/internal/bot"
	"q05/internal/maxbot"
)

type Bot struct {
	Token, PublicURL string
	core             *bot.Bot
	client           *http.Client
	mu               sync.RWMutex
	name             string
}

func New(core *bot.Bot, token, name, publicURL string) *Bot {
	return &Bot{core: core, Token: token, name: strings.TrimPrefix(name, "@"), PublicURL: strings.TrimRight(publicURL, "/"), client: &http.Client{Timeout: 40 * time.Second}}
}

func (b *Bot) Link(code string) (string, bool) {
	b.mu.RLock()
	name := b.name
	b.mu.RUnlock()
	if b.Token == "" || len(code) > 64 || !maxbot.ValidPayload(code) {
		return "", false
	}
	name, ok := maxbot.NormalizeName(name)
	if !ok {
		return "", false
	}
	return "https://t.me/" + name + "?start=" + url.QueryEscape(code), true
}

func (b *Bot) Start() {
	if b.Token == "" || b.core == nil {
		return
	}
	go b.poll()
}

func (b *Bot) call(ctx context.Context, method string, data any, result any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+b.Token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return errors.New("telegram request failed")
	}
	defer resp.Body.Close()
	var envelope struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&envelope); err != nil || !envelope.OK {
		return fmt.Errorf("telegram %s failed (HTTP %d)", method, resp.StatusCode)
	}
	if result != nil {
		return json.Unmarshal(envelope.Result, result)
	}
	return nil
}

type update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		From struct {
			ID int64 `json:"id"`
		} `json:"from"`
	} `json:"message"`
}

func (b *Bot) poll() {
	ctx := context.Background()
	var nextNameCheck time.Time
	var offset int64
	for {
		b.mu.RLock()
		name := b.name
		b.mu.RUnlock()
		if name == "" && time.Now().After(nextNameCheck) {
			var me struct {
				Username string `json:"username"`
			}
			if err := b.call(ctx, "getMe", map[string]any{}, &me); err == nil {
				if name, ok := maxbot.NormalizeName(me.Username); ok {
					b.mu.Lock()
					b.name = name
					b.mu.Unlock()
				}
			}
			nextNameCheck = time.Now().Add(time.Minute)
		}
		var updates []update
		err := b.call(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": 30, "allowed_updates": []string{"message"}}, &updates)
		if err != nil {
			log.Printf("telegram updates: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}
		for _, u := range updates {
			offset = u.ID + 1
			b.handle(ctx, u)
		}
	}
}
func (b *Bot) handle(ctx context.Context, u update) {
	m := u.Message
	if m == nil || m.Chat.Type != "private" || m.From.ID <= 0 {
		return
	}
	user := "telegram:" + strconv.FormatInt(m.From.ID, 10)
	headline := ""
	fields := strings.Fields(m.Text)
	if len(fields) > 1 && (fields[0] == "/start" || strings.HasPrefix(fields[0], "/start@")) {
		headline = b.core.PairByUser(ctx, user, fields[1])
	}
	text, _ := b.core.Screen(ctx, user, headline, "")
	payload := map[string]any{"chat_id": m.Chat.ID, "text": text}
	if strings.HasPrefix(b.PublicURL, "https://") {
		payload["reply_markup"] = map[string]any{"inline_keyboard": [][]any{{map[string]any{"text": "Открыть приложение", "web_app": map[string]string{"url": b.PublicURL + "/app/?platform=telegram"}}}}}
	}
	if err := b.call(ctx, "sendMessage", payload, nil); err != nil {
		log.Printf("telegram send: %v", err)
	}
}
