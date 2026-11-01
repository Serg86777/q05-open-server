package bot

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"q05/internal/fleet"
	"q05/internal/maxbot"
	"q05/internal/mqtt"
	"q05/internal/protocol"
	"q05/internal/store"
)

type stubMax struct {
	name string
	err  error
}

func (s stubMax) BotName(context.Context) (string, error) { return s.name, s.err }
func (s stubMax) Next(context.Context, int64) ([]maxbot.Event, int64, error) {
	return nil, 0, nil
}
func (s stubMax) Show(context.Context, int64, string, string, maxbot.View) (string, error) {
	return "m", nil
}

func testBot(t *testing.T, maxBot string) (*Bot, *fleet.Service, *mqtt.Server, *store.Memory) {
	t.Helper()
	mem := store.NewMemory()
	srv := &mqtt.Server{CommandTopic: "$vdp/40001", DBMode: true}
	svc := fleet.New(mem, srv, "$vdp/40001", nil)
	b := New(svc, mem, "", maxBot)
	return b, svc, srv, mem
}

func TestQRKeepsLastNameWhenMaxIsDown(t *testing.T) {
	b, _, _, mem := testBot(t, "q05car")
	b.SetClient(stubMax{err: io.EOF})
	_, code, err := mem.Enroll(context.Background(), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	link, ok := b.BotLink(context.Background(), code)
	if !ok || link != "https://max.ru/q05car?start="+code {
		t.Fatalf("%v %s", ok, link)
	}
}

func TestPairByStart(t *testing.T) {
	b, _, _, mem := testBot(t, "")
	ctx := context.Background()
	fp := strings.Repeat("cd", 32)
	_, code, err := mem.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.PairByStart(ctx, 42, code); got != WaitCar {
		t.Fatalf("%s", got)
	}
	if got := b.PairByStart(ctx, 42, code); got != BoundCar {
		t.Fatalf("%s", got)
	}
	if got := b.PairByStart(ctx, 99, code); got != "Ключ уже использован." {
		t.Fatalf("%s", got)
	}
	if got := b.PairByStart(ctx, 42, ""); got != "Открой код на экране машины." {
		t.Fatalf("%s", got)
	}
	ok, err := mem.Confirmed(ctx, fp)
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
}

func TestFingerprintAdoptViaStart(t *testing.T) {
	b, _, _, mem := testBot(t, "")
	fp := strings.Repeat("ab", 32)
	ok, err := mem.Confirmed(context.Background(), fp)
	if err != nil || ok {
		t.Fatalf("fingerprint stored before confirm: %v %v", ok, err)
	}
	if got := b.PairByStart(context.Background(), 42, fp); got != WaitCar {
		t.Fatalf("%s", got)
	}
	ok, err = mem.Confirmed(context.Background(), fp)
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if got := b.PairByStart(context.Background(), 77, fp); got != "Эта машина уже привязана к другому человеку." {
		t.Fatalf("%s", got)
	}
}

type recMax struct {
	stubMax
	mids []string
	cbs  []string
	text []string
}

func (r *recMax) Show(_ context.Context, _ int64, messageID, callbackID string, view maxbot.View) (string, error) {
	r.mids = append(r.mids, messageID)
	r.cbs = append(r.cbs, callbackID)
	r.text = append(r.text, view.Text)
	if len(view.Buttons) != 0 {
		return "", errors.New("button")
	}
	return "mid-1", nil
}

func TestCardStaysOneMessage(t *testing.T) {
	b, _, srv, mem := testBot(t, "")
	ctx := context.Background()
	fp := strings.Repeat("cd", 32)
	_, code, err := mem.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	srv.ForceOnline(&mqtt.Session{FP: fp, Messages: []mqtt.Message{{Payload: `{"params":{"soc":41,"remainedPowerMile":180}}`}}})
	rec := &recMax{}
	b.OnMax(ctx, rec, maxbot.Event{Kind: maxbot.KindStart, ChatID: 9, UserID: 42, Payload: code})
	if len(rec.mids) != 1 || rec.mids[0] != "" || rec.text[0] != WaitCar {
		t.Fatalf("%v %v", rec.mids, rec.text)
	}
	b.OnMax(ctx, rec, maxbot.Event{Kind: maxbot.KindButton, ChatID: 9, UserID: 42, Payload: "state", CallbackID: "cb"})
	if rec.mids[1] != "mid-1" || rec.cbs[1] != "cb" {
		t.Fatalf("%v %v", rec.mids, rec.cbs)
	}
	b.OnMax(ctx, rec, maxbot.Event{Kind: maxbot.KindRemoved, ChatID: 9, MessageID: "mid-1"})
	if b.CardID(9) != "" {
		t.Fatal(b.CardID(9))
	}
	b.OnMax(ctx, rec, maxbot.Event{Kind: maxbot.KindButton, ChatID: 9, UserID: 42, Payload: "state", CallbackID: "cb2"})
	if rec.mids[2] != "" {
		t.Fatalf("%v", rec.mids)
	}
}

func TestAnnounceShowsVIN(t *testing.T) {
	b, _, srv, mem := testBot(t, "")
	ctx := context.Background()
	fp := strings.Repeat("ab", 32)
	if _, err := mem.Adopt(ctx, fp, "42"); err != nil {
		t.Fatal(err)
	}
	srv.ForceOnline(&mqtt.Session{FP: fp, VIN: "LS4STAND0EMUL001"})
	b.Watch(fp, "42")
	b.BindChat("42", 9)
	b.RememberCard(9, "mid")
	rec := &recMax{}
	b.SetClient(rec)
	b.AnnouncePaired(fp)
	if len(rec.text) != 1 || !strings.Contains(rec.text[0], "Автомобиль успешно привязан.") || !strings.Contains(rec.text[0], "VIN LS4STAND0EMUL001") {
		t.Fatalf("%v", rec.text)
	}
}

func TestBotRepliesWithoutControls(t *testing.T) {
	b, _, _, mem := testBot(t, "")
	ctx := context.Background()
	fpA := strings.Repeat("11", 32)
	carA, codeA, err := mem.Enroll(ctx, fpA)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mem.Pair(ctx, codeA, "42"); err != nil {
		t.Fatal(err)
	}
	if err := mem.SetModel(ctx, carA, "b216"); err != nil {
		t.Fatal(err)
	}
	text, buttons := b.Screen(ctx, "42", "", "ask:"+carA+":OpenTrunk")
	if text != OpenApp || len(buttons) != 0 {
		t.Fatalf("%s %v", text, buttons)
	}
	text, buttons = b.Screen(ctx, "42", "", "go:"+carA+":UnlockDoor")
	if text != OpenApp || strings.Contains(text, "Команда ушла") || len(buttons) != 0 {
		t.Fatalf("%s %v", text, buttons)
	}
	text, buttons = b.Screen(ctx, "99", "", "")
	if text != ScanCar || len(buttons) != 0 {
		t.Fatalf("%s %v", text, buttons)
	}
}

func TestOwnerCommandIsSent(t *testing.T) {
	b, _, srv, mem := testBot(t, "")
	ctx := context.Background()
	fp := strings.Repeat("33", 32)
	carID, code, err := mem.Enroll(ctx, fp)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mem.Pair(ctx, code, "42"); err != nil {
		t.Fatal(err)
	}
	if err := mem.SetModel(ctx, carID, "b216"); err != nil {
		t.Fatal(err)
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, right)
		close(done)
	}()
	key, err := protocol.NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	srv.ForceOnline(&mqtt.Session{
		FP:         fp,
		Conn:       left,
		Topics:     map[string]byte{"$vdp/40001": 0},
		DID:        "stand-1",
		SessionKey: key,
	})
	text, buttons := b.Screen(ctx, "42", "", "go:"+carID+":UnlockDoor")
	left.Close()
	<-done
	if text != OpenApp || len(buttons) != 0 {
		t.Fatalf("%s %v", text, buttons)
	}
}
