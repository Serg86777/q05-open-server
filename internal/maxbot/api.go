package maxbot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	maxbot "github.com/max-messenger/max-bot-api-client-go/v2"
	"github.com/max-messenger/max-bot-api-client-go/v2/model"
)

// Kind selects what the bot should do with one update.
type Kind int

const (
	// KindStart is a deeplink open. Payload is the start value.
	KindStart Kind = iota
	// KindButton is an inline button press.
	KindButton
	// KindRemoved means the user deleted a message.
	KindRemoved
)

// Event is one update the car bot reacts to.
type Event struct {
	Kind       Kind
	ChatID     int64
	UserID     int64
	Payload    string
	CallbackID string
	MessageID  string
}

// API is the official MAX client with the Минцифры root trusted.
type API struct {
	api *maxbot.Api
}

func Dial(token string) (*API, error) {
	httpClient, err := trustedClient()
	if err != nil {
		return nil, err
	}
	api, err := maxbot.NewApi(token, maxbot.WithHTTPClient(httpClient), maxbot.WithPollingTimeout(30*time.Second))
	if err != nil {
		return nil, err
	}
	return &API{api: api}, nil
}

func (a *API) BotName(ctx context.Context) (string, error) {
	info, err := a.api.Bots.GetMyInfo(ctx)
	if err != nil {
		return "", err
	}
	return info.Username, nil
}

func (a *API) Next(ctx context.Context, marker int64) ([]Event, int64, error) {
	updates, next, err := a.api.Subscriptions.GetUpdates(ctx, marker)
	if err != nil {
		return nil, marker, err
	}
	out := make([]Event, 0, len(updates))
	for _, u := range updates {
		switch u.UpdateType {
		case model.UpdateBotStarted:
			out = append(out, Event{Kind: KindStart, ChatID: u.ChatID, UserID: startUser(u), Payload: u.Payload})
		case model.UpdateMessageCallback:
			cb := u.GetCallback()
			userID := cb.User.UserID
			if userID == 0 {
				userID = startUser(u)
			}
			out = append(out, Event{
				Kind:       KindButton,
				ChatID:     u.ChatID,
				UserID:     userID,
				Payload:    cb.Payload,
				CallbackID: cb.CallbackID,
				MessageID:  u.MessageID,
			})
		case model.UpdateMessageRemoved:
			out = append(out, Event{Kind: KindRemoved, ChatID: u.ChatID, UserID: u.UserID, MessageID: u.MessageID})
		}
	}
	return out, next, nil
}

// Show edits the chat's one message, or sends a new one when that message is gone.
func (a *API) Show(ctx context.Context, chatID int64, messageID, callbackID string, view View) (string, error) {
	return Open(ctx, a, chatID, messageID, callbackID, view)
}

func (a *API) Edit(ctx context.Context, messageID string, view View) error {
	_, err := a.api.Messages.EditMessage(ctx, messageID, draft(0, view).MessageBody())
	return gone(err)
}

func (a *API) Answer(ctx context.Context, callbackID string, view View) error {
	body := draft(0, view).MessageBody()
	_, err := a.api.Messages.AnswerOnCallback(ctx, callbackID, model.CallbackAnswer{Message: &body})
	return gone(err)
}

func (a *API) Send(ctx context.Context, chatID int64, view View) (string, error) {
	res, err := a.api.Messages.Send(ctx, draft(chatID, view))
	if err != nil {
		return "", err
	}
	return res.Message.Body.Mid, nil
}

func draft(chatID int64, view View) *maxbot.Message {
	msg := maxbot.NewMessage().SetChat(chatID).SetText(view.Text)
	if len(view.Buttons) == 0 {
		return msg
	}
	kb := model.NewKeyboard()
	n := 0
	for _, button := range view.Buttons {
		if button.Text == "" || button.Data == "" {
			continue
		}
		kb.AddRow().AddCallBack(button.Text, button.Data)
		n++
	}
	if n == 0 {
		return msg
	}
	return msg.AddKeyboard(kb)
}

func gone(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *maxbot.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.IsAttachmentNotReady() {
		return err
	}
	code := strings.ToLower(apiErr.Code + " " + apiErr.Message)
	if strings.Contains(code, "limit") || strings.Contains(code, "too.many") || strings.Contains(code, "rate") {
		return err
	}
	return fmt.Errorf("%w: %s", ErrGone, apiErr.Error())
}

func startUser(u model.Update) int64 {
	if u.User != nil && u.User.UserID != 0 {
		return u.User.UserID
	}
	if u.UserID != 0 {
		return u.UserID
	}
	return 0
}

// UserKey is the MAX user id stored with the car.
func UserKey(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}
