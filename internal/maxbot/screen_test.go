package maxbot

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type memSink struct {
	editErr   error
	answerErr error
	edits     int
	answers   int
	sends     int
	last      View
}

func (m *memSink) Edit(_ context.Context, _ string, view View) error {
	m.edits++
	m.last = view
	return m.editErr
}

func (m *memSink) Answer(_ context.Context, _ string, view View) error {
	m.answers++
	m.last = view
	return m.answerErr
}

func (m *memSink) Send(_ context.Context, _ int64, view View) (string, error) {
	m.sends++
	m.last = view
	return "new", nil
}

func TestOpenEditsTheSameMessage(t *testing.T) {
	sink := &memSink{}
	id, err := Open(context.Background(), sink, 7, "mid-1", "", View{Text: "На связи", Buttons: []Button{{Text: "Обновить", Data: "state"}}})
	if err != nil {
		t.Fatal(err)
	}
	if id != "mid-1" || sink.edits != 1 || sink.sends != 0 {
		t.Fatalf("id %s edits %d sends %d", id, sink.edits, sink.sends)
	}
}

func TestOpenSendsAgainWhenEditIsGone(t *testing.T) {
	sink := &memSink{editErr: ErrGone}
	id, err := Open(context.Background(), sink, 7, "mid-1", "", View{Text: "На связи"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "new" || sink.sends != 1 {
		t.Fatalf("id %s sends %d", id, sink.sends)
	}
}

func TestOpenAnswersButtonInPlace(t *testing.T) {
	sink := &memSink{}
	id, err := Open(context.Background(), sink, 7, "mid-1", "cb", View{Text: "На связи"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "mid-1" || sink.answers != 1 || sink.sends != 0 {
		t.Fatalf("id %s answers %d sends %d", id, sink.answers, sink.sends)
	}
}

func TestOpenSendsWhenButtonMessageIsGone(t *testing.T) {
	sink := &memSink{answerErr: ErrGone}
	id, err := Open(context.Background(), sink, 7, "mid-1", "cb", View{Text: "На связи"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "new" || sink.sends != 1 {
		t.Fatalf("id %s sends %d", id, sink.sends)
	}
}

func TestOpenDoesNotSendOnOtherEditError(t *testing.T) {
	sink := &memSink{editErr: errors.New("timeout")}
	_, err := Open(context.Background(), sink, 7, "mid-1", "", View{Text: "На связи"})
	if err == nil || sink.sends != 0 {
		t.Fatalf("err %v sends %d", err, sink.sends)
	}
}

func TestButtonsAreOnePerRow(t *testing.T) {
	raw, err := json.Marshal(draft(1, View{Text: "машина", Buttons: []Button{
		{Text: "Окна", Data: "a"},
		{Text: "Двери", Data: "b"},
		{Text: "Багажник", Data: "c"},
	}}).MessageBody())
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Attachments []struct {
			Payload struct {
				Buttons [][]struct {
					Text string `json:"text"`
				} `json:"buttons"`
			} `json:"payload"`
		} `json:"attachments"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	rows := body.Attachments[0].Payload.Buttons
	if len(rows) != 3 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, row := range rows {
		if len(row) != 1 {
			t.Fatalf("%d buttons in a row", len(row))
		}
	}
}
