package bot

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"q05/internal/fleet"
	"q05/internal/maxbot"
	"q05/internal/store"
)

const (
	OpenApp  = "Необходимо воспользоваться мини-приложением."
	ScanCar  = "Чтобы добавить авто, отсканируйте код с экрана автомобиля."
	WaitCar  = "Авто добавлено. Ожидаю подключения машины к серверу."
	BoundCar = "Эта машина уже привязана к вам. Откройте мини-приложение."
)

// Client is the slice of the MAX API this bot uses.
// BotName is called on every QR open so the redirect follows a renamed bot.
type Client interface {
	BotName(ctx context.Context) (string, error)
	Next(ctx context.Context, marker int64) ([]maxbot.Event, int64, error)
	Show(ctx context.Context, chatID int64, messageID, callbackID string, view maxbot.View) (string, error)
}

type Bot struct {
	Fleet    *fleet.Service
	DB       store.Store
	MaxToken string
	MaxBot   string

	mu      sync.Mutex
	max     Client
	maxName string
	paired  map[string]string
	cards   map[int64]string
	pick    map[string]string
	waits   map[string]map[string]int64
}

func New(svc *fleet.Service, db store.Store, maxToken, maxBot string) *Bot {
	b := &Bot{
		Fleet:    svc,
		DB:       db,
		MaxToken: maxToken,
		MaxBot:   maxBot,
	}
	if svc != nil {
		svc.Announcer = b
	}
	return b
}

func (b *Bot) Start() {
	if b.MaxToken == "" || b.DB == nil {
		return
	}
	api, err := maxbot.Dial(b.MaxToken)
	if err != nil {
		log.Printf("max bot: %v", err)
		return
	}
	b.max = api
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	name, err := api.BotName(ctx)
	cancel()
	if err != nil {
		log.Printf("max bot name: %v", err)
	} else if clean, ok := maxbot.NormalizeName(name); ok {
		b.setBotName(clean)
		log.Printf("max bot https://max.ru/%s", clean)
	} else {
		log.Printf("max bot name rejected: %q", name)
	}
	go b.pollMax(api)
}

func (b *Bot) SetClient(c Client) {
	b.max = c
}

func (b *Bot) pollMax(api Client) {
	var marker int64
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		updates, next, err := api.Next(ctx, marker)
		cancel()
		if err != nil {
			log.Printf("max updates: %v", err)
			time.Sleep(time.Second)
			continue
		}
		marker = next
		for _, ev := range updates {
			replyCtx, replyCancel := context.WithTimeout(context.Background(), 20*time.Second)
			b.onMax(replyCtx, api, ev)
			replyCancel()
		}
	}
}

func (b *Bot) BotLink(ctx context.Context, code string) (string, bool) {
	name := b.currentBot(ctx)
	if name == "" {
		return "", false
	}
	link, err := maxbot.Link(name, code)
	if err != nil {
		return "", false
	}
	return link, true
}

func (b *Bot) currentBot(ctx context.Context) string {
	if b.max != nil {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		name, err := b.max.BotName(cctx)
		cancel()
		if err != nil {
			log.Printf("max bot name: %v", err)
		} else if clean, ok := maxbot.NormalizeName(name); ok {
			b.setBotName(clean)
			return clean
		} else {
			log.Printf("max bot name rejected: %q", name)
		}
	}
	if clean, ok := maxbot.NormalizeName(b.BotName()); ok {
		return clean
	}
	return ""
}

func (b *Bot) setBotName(name string) {
	b.mu.Lock()
	b.maxName = name
	b.mu.Unlock()
}

func (b *Bot) BotName() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.maxName != "" {
		return b.maxName
	}
	return b.MaxBot
}

func (b *Bot) OnMax(ctx context.Context, api Client, ev maxbot.Event) {
	b.onMax(ctx, api, ev)
}

func (b *Bot) onMax(ctx context.Context, api Client, ev maxbot.Event) {
	if ev.Kind == maxbot.KindRemoved {
		b.forgetCard(ev.ChatID, ev.MessageID)
		return
	}
	if ev.ChatID == 0 {
		log.Printf("max event without chat")
		return
	}
	headline := ""
	action := ""
	if ev.Kind == maxbot.KindStart && strings.TrimSpace(ev.Payload) != "" {
		headline = b.PairByStart(ctx, ev.UserID, ev.Payload)
	}
	if ev.Kind == maxbot.KindButton {
		action = ev.Payload
	}
	b.bindChat(maxbot.UserKey(ev.UserID), ev.ChatID)
	text, buttons := b.Screen(ctx, maxbot.UserKey(ev.UserID), headline, action)
	mid := ev.MessageID
	if mid == "" {
		mid = b.cardID(ev.ChatID)
	}
	newID, err := api.Show(ctx, ev.ChatID, mid, ev.CallbackID, maxbot.View{Text: text, Buttons: buttons})
	if err != nil {
		log.Printf("max show: %v", err)
		return
	}
	if newID != "" {
		b.rememberCard(ev.ChatID, newID)
	}
}

// Screen answers every chat message. Commands stay in the mini-app.
// headline is kept when the user just came through ?start= (pair / adopt).
func (b *Bot) Screen(ctx context.Context, user, headline, _ string) (string, []maxbot.Button) {
	if strings.TrimSpace(headline) != "" {
		return headline, nil
	}
	if user == "" || b.DB == nil {
		return ScanCar, nil
	}
	rows, err := b.DB.Cars(ctx, user)
	if err != nil || len(rows) == 0 {
		return ScanCar, nil
	}
	return OpenApp, nil
}

func (b *Bot) watch(fp, user string) {
	if fp == "" || user == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.waits == nil {
		b.waits = map[string]map[string]int64{}
	}
	if b.waits[fp] == nil {
		b.waits[fp] = map[string]int64{}
	}
	if _, ok := b.waits[fp][user]; !ok {
		b.waits[fp][user] = 0
	}
}

func (b *Bot) bindChat(user string, chat int64) {
	if user == "" || chat == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, users := range b.waits {
		if _, ok := users[user]; ok {
			users[user] = chat
		}
	}
}

func (b *Bot) AnnouncePaired(fp string) {
	if b.max == nil || fp == "" {
		return
	}
	b.mu.Lock()
	users := b.waits[fp]
	delete(b.waits, fp)
	copied := make(map[string]int64, len(users))
	for user, chat := range users {
		copied[user] = chat
	}
	vin := ""
	if b.Fleet != nil {
		vin = b.Fleet.CarVIN(fp)
	}
	b.mu.Unlock()
	if len(copied) == 0 {
		return
	}
	for _, chat := range copied {
		if chat == 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		text := "Автомобиль успешно привязан."
		if vin != "" {
			text += " VIN " + vin
		}
		mid := b.cardID(chat)
		newID, err := b.max.Show(ctx, chat, mid, "", maxbot.View{Text: text})
		cancel()
		if err != nil {
			log.Printf("max paired notice: %v", err)
			continue
		}
		if newID != "" {
			b.rememberCard(chat, newID)
		}
	}
}

func (b *Bot) cardID(chatID int64) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cards[chatID]
}

func (b *Bot) CardID(chatID int64) string {
	return b.cardID(chatID)
}

func (b *Bot) rememberCard(chatID int64, messageID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cards == nil {
		b.cards = map[int64]string{}
	}
	b.cards[chatID] = messageID
}

func (b *Bot) RememberCard(chatID int64, messageID string) {
	b.rememberCard(chatID, messageID)
}

func (b *Bot) forgetCard(chatID int64, messageID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if messageID == "" || b.cards[chatID] == messageID {
		delete(b.cards, chatID)
	}
}

func (b *Bot) PairByStart(ctx context.Context, userID int64, payload string) string {
	return b.PairByUser(ctx, maxbot.UserKey(userID), payload)
}

func (b *Bot) PairByUser(ctx context.Context, user, payload string) string {
	payload = strings.ToLower(strings.TrimSpace(payload))
	if user == "" {
		return "Не вижу, кто открыл бота."
	}
	if IsFingerprint(payload) {
		carID, err := b.DB.Adopt(ctx, payload, user)
		if err != nil {
			if errors.Is(err, store.ErrTaken) {
				return "Эта машина уже привязана к другому человеку."
			}
			return PublicErr(err)
		}
		b.pickCar(user, carID)
		b.watch(payload, user)
		return WaitCar
	}
	if !maxbot.ValidPayload(payload) {
		return "Открой код на экране машины."
	}
	if prev, ok := b.pairedUser(payload); ok && prev == user {
		return BoundCar
	}
	carID, err := b.Fleet.Claim(ctx, payload, user)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrBadCode):
			if prev, ok := b.pairedUser(payload); ok && prev != user {
				return "Ключ уже использован."
			}
			return "Ключ недействителен. Покажи новый код на экране."
		case errors.Is(err, fleet.ErrOffline):
			return "Машина не на связи. Ключ ещё действует: открой код снова, когда она будет онлайн."
		default:
			return PublicErr(err)
		}
	}
	b.rememberPair(payload, user)
	b.pickCar(user, carID)
	if fp, err := b.DB.Fingerprint(ctx, carID); err == nil {
		b.watch(fp, user)
	}
	return WaitCar
}

func (b *Bot) rememberPair(code, user string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.paired == nil {
		b.paired = map[string]string{}
	}
	if len(b.paired) > 256 {
		b.paired = map[string]string{}
	}
	b.paired[code] = user
}

func (b *Bot) pairedUser(code string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	user, ok := b.paired[code]
	return user, ok
}

func (b *Bot) pickCar(user, carID string) {
	if user == "" || carID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pick == nil {
		b.pick = map[string]string{}
	}
	b.pick[user] = carID
}

func (b *Bot) Watch(fp, user string) {
	b.watch(fp, user)
}

func (b *Bot) BindChat(user string, chat int64) {
	b.bindChat(user, chat)
}

func IsFingerprint(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func PublicErr(err error) string {
	switch {
	case errors.Is(err, store.ErrBadCode), errors.Is(err, fleet.ErrOffline), errors.Is(err, fleet.ErrSend), errors.Is(err, fleet.ErrReplyTimeout), errors.Is(err, fleet.ErrCommandRejected), errors.Is(err, fleet.ErrClimateOff), errors.Is(err, fleet.ErrNotOwner), errors.Is(err, store.ErrDID), errors.Is(err, store.ErrTaken), errors.Is(err, store.ErrTitle), errors.Is(err, fleet.ErrNoModel), errors.Is(err, fleet.ErrNoCommand):
		return err.Error()
	case err.Error() == "отпечаток" || err.Error() == "человек":
		return err.Error()
	default:
		return "ошибка"
	}
}
