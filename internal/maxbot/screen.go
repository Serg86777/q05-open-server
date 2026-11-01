package maxbot

import (
	"context"
	"errors"
)

const textLimit = 4000

// ErrGone means the message cannot be edited, so the caller sends a new one.
var ErrGone = errors.New("сообщение уже нельзя обновить")

// Button is one inline button. Data comes back as the callback payload.
type Button struct {
	Text string
	Data string
}

// View is the single message the bot keeps on screen.
type View struct {
	Text    string
	Buttons []Button
}

// ScreenSink edits the current message, answers a button by editing it, or sends a new one.
type ScreenSink interface {
	Edit(ctx context.Context, messageID string, view View) error
	Answer(ctx context.Context, callbackID string, view View) error
	Send(ctx context.Context, chatID int64, view View) (messageID string, err error)
}

// Open keeps one message. A button press edits that message. A failed edit,
// including when the user deleted it, sends a new message and returns its id.
func Open(ctx context.Context, sink ScreenSink, chatID int64, messageID, callbackID string, view View) (string, error) {
	view.Text = clip(view.Text)
	if callbackID != "" {
		err := sink.Answer(ctx, callbackID, view)
		if err == nil {
			return messageID, nil
		}
		if !errors.Is(err, ErrGone) {
			return messageID, err
		}
		return sink.Send(ctx, chatID, view)
	}
	if messageID != "" {
		err := sink.Edit(ctx, messageID, view)
		if err == nil {
			return messageID, nil
		}
		if !errors.Is(err, ErrGone) {
			return messageID, err
		}
	}
	return sink.Send(ctx, chatID, view)
}

func clip(text string) string {
	chars := []rune(text)
	if len(chars) <= textLimit {
		return text
	}
	return string(chars[:textLimit])
}
