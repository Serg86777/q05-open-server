package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"q05/internal/mqtt"
	"q05/internal/protocol"
	"q05/internal/store"
	"q05/internal/vehicle"
)

var (
	ErrOffline  = errors.New("машина не на связи")
	ErrSend     = errors.New("не удалось отправить команду на авто")
	ErrNotOwner = errors.New("машина не привязана к этому человеку")
	ErrNoModel  = errors.New("модель машины не известна")
	ErrNoCommand = errors.New("этой команды у модели нет")
)

const (
	reportFresh  = 30 * time.Second
	sendBudget   = 30 * time.Second
	reportAskGap = time.Second
)

type Announcer interface {
	AnnouncePaired(fp string)
}

type trackMark struct {
	at       time.Time
	lat, lng float64
}

type Service struct {
	DB           store.Store
	MQTT         *mqtt.Server
	CommandTopic string
	Announcer    Announcer

	mu      sync.Mutex
	asked   map[string]time.Time
	trackAt map[string]trackMark
}

func New(db store.Store, srv *mqtt.Server, commandTopic string, ann Announcer) *Service {
	s := &Service{
		DB:           db,
		MQTT:         srv,
		CommandTopic: commandTopic,
		Announcer:    ann,
	}
	if srv != nil {
		srv.DBMode = true
		if commandTopic != "" {
			srv.CommandTopic = commandTopic
		}
		srv.Hooks = mqtt.Hooks{
			Allow:     s.Allow,
			OnAttach:  s.OnAttach,
			OnPublish: s.OnPublish,
		}
	}
	return s
}

func (s *Service) OnAttach(sess *mqtt.Session) {
	if sess == nil || sess.FP == "" || s.DB == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.MarkSeen(ctx, sess.FP); err != nil {
		log.Printf("remember car: %v", err)
	}
}

func (s *Service) OnPublish(sess *mqtt.Session, topic string, payload []byte) error {
	var msg protocol.Message
	if json.Unmarshal(payload, &msg) != nil {
		sess.Remember(topic, payload)
		return nil
	}
	if err := s.BindDID(sess, msg.Did); err != nil {
		return err
	}
	if model := vehicle.RecognizeRaw(payload); model != "" {
		s.noteModel(sess, model)
	}
	if msg.Login() {
		if vin := vinFromLogin(payload); vin != "" {
			sess.Mu.Lock()
			sess.VIN = vin
			sess.Mu.Unlock()
		}
		s.answerLogin(sess, topic, msg)
		sess.Remember(topic, mqtt.RedactLogin(payload))
		if s.Announcer != nil {
			s.Announcer.AnnouncePaired(sess.FP)
		}
		return nil
	}
	plain := payload
	if enc, ok := msg.Cipher(); ok {
		sess.Mu.Lock()
		key := sess.SessionKey
		sess.Mu.Unlock()
		if key == "" {
			log.Printf("encrypted publish before login on %s", topic)
		} else if got, err := protocol.Decrypt(enc, key, msg.R, msg.Z); err != nil {
			log.Printf("decrypt %s: %v", topic, err)
		} else {
			plain = got
			log.Printf("telemetry mt=%s %s", msg.Mt, plain)
			sess.NoteReply(plain)
			s.noteReport(sess, plain)
			if model := vehicle.RecognizeRaw(plain); model != "" {
				s.noteModel(sess, model)
			}
		}
	}
	sess.Remember(topic, plain)
	return nil
}

func (s *Service) BindDID(sess *mqtt.Session, did string) error {
	if did == "" {
		return nil
	}
	sess.Mu.Lock()
	known := sess.DID
	sess.Mu.Unlock()
	if known == did {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	carID, err := s.DB.Touch(ctx, sess.FP, did)
	if err != nil {
		return err
	}
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	if sess.DID != "" && sess.DID != did {
		return store.ErrDID
	}
	sess.DID = did
	sess.CarID = carID
	return nil
}

func (s *Service) noteModel(sess *mqtt.Session, model string) {
	if model == "" {
		return
	}
	sess.Mu.Lock()
	carID := sess.CarID
	sess.Mu.Unlock()
	if carID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.SetModel(ctx, carID, model); err != nil {
		log.Printf("model: %v", err)
		return
	}
	log.Printf("car model %s", model)
}

func (s *Service) answerLogin(sess *mqtt.Session, topic string, msg protocol.Message) {
	key, err := protocol.NewSessionKey()
	if err != nil {
		log.Printf("session key: %v", err)
		return
	}
	body, err := protocol.LoginReply(msg.Did, msg.R, key)
	if err != nil {
		log.Printf("login reply: %v", err)
		return
	}
	sess.Mu.Lock()
	sess.SessionKey = key
	sess.Mu.Unlock()
	for _, dest := range mqtt.ReplyTopics(sess, topic) {
		if err := s.MQTT.PublishTo(sess, dest, body); err != nil {
			log.Printf("login reply %s: %v", dest, err)
		}
	}
}

func vinFromLogin(payload []byte) string {
	var body struct {
		B struct {
			VIN string `json:"vin"`
		} `json:"b"`
	}
	if json.Unmarshal(payload, &body) != nil {
		return ""
	}
	vin := strings.TrimSpace(body.B.VIN)
	if vin == "" || len(vin) > 32 || strings.ContainsAny(vin, "\r\n\t") {
		return ""
	}
	return vin
}

func (s *Service) Claim(ctx context.Context, code, user string) (string, error) {
	carID, _, err := s.DB.Pair(ctx, code, user)
	return carID, err
}

func (s *Service) noteReport(sess *mqtt.Session, plain []byte) {
	if s.DB == nil || sess == nil {
		return
	}
	next := vehicle.Project([][]byte{plain})
	if !vehicle.Useful(next) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.SaveReport(ctx, sess.FP, next, time.Now().UTC()); err != nil {
		log.Printf("report: %v", err)
	}
	s.Observe(sess, plain)
}

func (s *Service) Command(ctx context.Context, user, carID string, req vehicle.Request) (map[string]any, error) {
	deadline := time.NewTimer(sendBudget)
	defer deadline.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	var (
		sess *mqtt.Session
		did  string
		key  string
	)
	for {
		var err error
		sess, did, key, err = s.OwnedSession(ctx, user, carID)
		if err != nil && !errors.Is(err, ErrOffline) {
			return nil, err
		}
		if err == nil && key != "" {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ErrSend
		case <-deadline.C:
			return nil, ErrSend
		case <-tick.C:
		}
	}
	req.Did = ""
	plain, err := vehicle.Build(did, req)
	if err != nil {
		return nil, err
	}
	reqID, err := vehicle.RandomID()
	if err != nil {
		return nil, err
	}
	body, err := vehicle.Wire(did, reqID, key, plain)
	if err != nil {
		return nil, err
	}
	topics, err := mqtt.TopicsOf(sess, s.CommandTopic, vehicle.ReadOnly(req.Code))
	if err != nil {
		return nil, err
	}
	for _, topic := range topics {
		if err := s.MQTT.PublishTo(sess, topic, body); err != nil {
			return nil, err
		}
	}
	return map[string]any{"car_id": carID, "topics": topics, "request": reqID}, nil
}

// AskReport publishes the state query once, without waiting for the car to
// appear. A live socket is enough, including a car that has stopped reports
// in sleep. A missing socket cannot be reached.
func (s *Service) AskReport(ctx context.Context, user, carID string) (bool, error) {
	sess, did, key, err := s.OwnedSession(ctx, user, carID)
	if err != nil {
		return false, err
	}
	if did == "" || key == "" {
		return false, ErrOffline
	}
	if !s.markAsk(carID) {
		return false, nil
	}
	plain, err := vehicle.Build(did, vehicle.Request{Code: "QueryVehicleInfo"})
	if err != nil {
		s.clearAsk(carID)
		return false, err
	}
	reqID, err := vehicle.RandomID()
	if err != nil {
		s.clearAsk(carID)
		return false, err
	}
	body, err := vehicle.Wire(did, reqID, key, plain)
	if err != nil {
		s.clearAsk(carID)
		return false, err
	}
	topics, err := mqtt.TopicsOf(sess, s.CommandTopic, true)
	if err != nil {
		s.clearAsk(carID)
		return false, err
	}
	for _, topic := range topics {
		if err := s.MQTT.PublishTo(sess, topic, body); err != nil {
			s.clearAsk(carID)
			return false, ErrSend
		}
	}
	return true, nil
}

func (s *Service) markAsk(carID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked == nil {
		s.asked = map[string]time.Time{}
	}
	if time.Since(s.asked[carID]) < reportAskGap {
		return false
	}
	s.asked[carID] = time.Now()
	return true
}

func (s *Service) clearAsk(carID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.asked, carID)
}

func (s *Service) State(ctx context.Context, user, carID string) (map[string]any, error) {
	ok, err := s.DB.Owns(ctx, user, carID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotOwner
	}
	fp, err := s.DB.Fingerprint(ctx, carID)
	if err != nil {
		return nil, err
	}
	state, at, err := s.DB.Report(ctx, carID)
	if err != nil {
		return nil, err
	}
	if live := s.liveReport(fp); live != nil {
		state = overlayReport(state, live)
	}
	if state == nil {
		state = vehicle.Project(nil)
	}
	body := map[string]any{
		"car_id": carID,
		"online": !at.IsZero() && time.Since(at) < reportFresh,
		"state":  state,
	}
	if !at.IsZero() {
		body["updated_at"] = at.UTC().Format(time.RFC3339)
	}
	return body, nil
}

func (s *Service) liveReport(fp string) map[string]any {
	if fp == "" {
		return nil
	}
	sess := s.MQTT.SessionByFP(fp)
	if sess == nil {
		return nil
	}
	sess.Mu.Lock()
	payloads := make([][]byte, len(sess.Messages))
	for i, msg := range sess.Messages {
		payloads[i] = []byte(msg.Payload)
	}
	sess.Mu.Unlock()
	state := vehicle.Project(payloads)
	if !vehicle.Useful(state) {
		return nil
	}
	return state
}

func overlayReport(base, patch map[string]any) map[string]any {
	if base == nil {
		base = map[string]any{}
	}
	for key, value := range patch {
		group, ok := value.(map[string]any)
		if !ok {
			base[key] = value
			continue
		}
		dst, _ := base[key].(map[string]any)
		if dst == nil {
			dst = map[string]any{}
		}
		for innerKey, inner := range group {
			if inner != nil {
				dst[innerKey] = inner
			}
		}
		base[key] = dst
	}
	return base
}

func (s *Service) Result(ctx context.Context, user, carID string) (any, error) {
	sess, _, _, err := s.OwnedSession(ctx, user, carID)
	if err == ErrOffline {
		return map[string]any{"car_id": carID, "online": false}, nil
	}
	if err != nil {
		return nil, err
	}
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	if sess.LastReply == nil {
		return map[string]any{"car_id": carID, "online": true}, nil
	}
	copy := *sess.LastReply
	return &copy, nil
}

func (s *Service) Cars(ctx context.Context, user string) ([]map[string]any, error) {
	rows, err := s.DB.Cars(ctx, user)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if !s.Listed(ctx, row.Fingerprint) {
			continue
		}
		out = append(out, map[string]any{
			"car_id": row.CarID,
			"role":   row.Role,
			"online": s.MQTT.Online(row.Fingerprint),
		})
	}
	return out, nil
}

// Listed is true once the car has been on the link. A paired fingerprint
// that has never connected stays out of every list.
func (s *Service) Listed(ctx context.Context, fp string) bool {
	if fp == "" {
		return false
	}
	if s.MQTT.Online(fp) || s.MQTT.KnownFP(fp) {
		return true
	}
	if s.DB == nil {
		return false
	}
	seen, err := s.DB.Seen(ctx, fp)
	return err != nil || seen
}

func (s *Service) OwnedSession(ctx context.Context, user, carID string) (*mqtt.Session, string, string, error) {
	ok, err := s.DB.Owns(ctx, user, carID)
	if err != nil {
		return nil, "", "", err
	}
	if !ok {
		return nil, "", "", ErrNotOwner
	}
	fp, err := s.DB.Fingerprint(ctx, carID)
	if err != nil {
		return nil, "", "", err
	}
	sess := s.MQTT.SessionByFP(fp)
	if sess == nil {
		return nil, "", "", ErrOffline
	}
	sess.Mu.Lock()
	did, key := sess.DID, sess.SessionKey
	sess.Mu.Unlock()
	return sess, did, key, nil
}

func (s *Service) Allow(fp string) error {
	ok, err := s.carConfirmed(fp)
	if err != nil {
		return err
	}
	if !ok {
		log.Printf("mqtt dropped until the bot confirms")
		return mqtt.ErrNotConfirmed
	}
	return nil
}

func (s *Service) carConfirmed(fp string) (bool, error) {
	if fp == "" || s.DB == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.DB.Confirmed(ctx, fp)
}

func (s *Service) OwnerCommand(ctx context.Context, user, carID, code string) (vehicle.Command, error) {
	ok, err := s.DB.Owns(ctx, user, carID)
	if err != nil {
		return vehicle.Command{}, err
	}
	if !ok {
		return vehicle.Command{}, ErrNotOwner
	}
	model, err := s.DB.Model(ctx, carID)
	if err != nil {
		return vehicle.Command{}, err
	}
	cmd, ok := vehicle.Find(model, code)
	if !ok {
		return vehicle.Command{}, ErrNoCommand
	}
	return cmd, nil
}

func (s *Service) CarVIN(fp string) string {
	sess := s.MQTT.SessionByFP(fp)
	if sess == nil {
		return ""
	}
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	return sess.VIN
}

func (s *Service) Online(fp string) bool {
	return s.MQTT.Online(fp)
}

func (s *Service) Linked(fp string) bool {
	return s.MQTT.Linked(fp)
}
