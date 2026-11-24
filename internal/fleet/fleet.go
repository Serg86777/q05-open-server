package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	ErrOffline         = errors.New("машина не на связи")
	ErrSend            = errors.New("не удалось отправить команду на авто")
	ErrReplyTimeout    = errors.New("машина не ответила на команду; результат неизвестен")
	ErrCommandRejected = errors.New("cmdRejected")
	ErrNotOwner        = errors.New("машина не привязана к этому человеку")
	ErrNoModel         = errors.New("модель машины не известна")
	ErrNoCommand       = errors.New("этой команды у модели нет")
	ErrClimateOff      = errors.New("включите климат для управления сиденьями")
)

type CommandRejectedError struct {
	Code    int
	Message string
}

func (e *CommandRejectedError) Error() string {
	message := ""
	switch e.Code {
	case 1000:
		message = "Неизвестная ошибка"
	case 1015:
		message = "Уже находится в этом состоянии"
	case 1024:
		message = "Тайм-аут ответа контроллера"
	case 1032:
		message = "Режим питания не OFF"
	case 1036:
		message = "Автомобиль не в режиме удалённого запуска"
	}
	if message != "" {
		return fmt.Sprintf("cmdRejected (%d): %s", e.Code, message)
	}
	if e.Code != 0 {
		return fmt.Sprintf("cmdRejected (%d)", e.Code)
	}
	return ErrCommandRejected.Error()
}

func (e *CommandRejectedError) Unwrap() error { return ErrCommandRejected }

const (
	reportFresh   = 30 * time.Second
	sendBudget    = 30 * time.Second
	replyBudget   = 30 * time.Second
	reportAskGap  = time.Second
	holdAskWait   = 5 * time.Second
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

	mu               sync.Mutex
	asked            map[string]time.Time
	trackAt          map[string]trackMark
	commandGates     map[string]chan struct{}
	uncertainReplies map[string]map[string]bool
	recoveryErr      error
}

func New(db store.Store, srv *mqtt.Server, commandTopic string, ann Announcer) *Service {
	s := &Service{
		DB:           db,
		MQTT:         srv,
		CommandTopic: commandTopic,
		Announcer:    ann,
	}
	if db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		s.recoveryErr = db.RecoverCommandActions(ctx)
		cancel()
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
		sess.Logf("remember car: %v", err)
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
	decoded := false
	if enc, ok := msg.Cipher(); ok {
		sess.Mu.Lock()
		key := sess.SessionKey
		sess.Mu.Unlock()
		if key == "" {
			sess.Logf("encrypted publish before login on %s", topic)
		} else if got, err := protocol.Decrypt(enc, key, msg.R, msg.Z); err != nil {
			sess.Logf("decrypt %s: %v", topic, err)
		} else {
			plain = got
			decoded = true
		}
	} else if len(msg.Sers) > 0 && msg.Sers[0] == '[' {
		plain, decoded = msg.Sers, true
	} else if len(msg.Rs) > 0 && msg.Rs[0] == '[' {
		plain, decoded = msg.Rs, true
	}
	if decoded {
		sess.Logf("telemetry topic=%q mt=%s %s", topic, msg.Mt, plain)
		if msg.Mt == "events" && json.Valid(plain) && s.DB != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			err := s.DB.SaveEventReceived(ctx, sess.FP, time.Now().UTC())
			cancel()
			if err != nil {
				sess.Logf("event receipt: %v", err)
			}
		}
		if err := s.noteCommandReplies(sess, plain); err != nil {
			sess.Logf("save command reply: %v", err)
			return err
		}
		sess.NoteReply(plain)
		s.noteReport(sess, plain)
		if model := vehicle.RecognizeRaw(plain); model != "" {
			s.noteModel(sess, model)
		}
	}
	sess.Remember(topic, plain)
	return nil
}

func (s *Service) noteCommandReplies(sess *mqtt.Session, plain []byte) error {
	sess.Mu.Lock()
	carID := sess.CarID
	sess.Mu.Unlock()
	if carID == "" || s.DB == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, reply := range mqtt.ParseReplies(plain) {
		if reply.ServiceReqID == "" {
			continue
		}
		status := "rejected"
		if reply.Success {
			status = "confirmed"
		}
		if err := s.DB.ResolveCommandSend(ctx, carID, reply.Command, reply.ServiceReqID, status); err != nil {
			return err
		}
	}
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
		sess.Logf("model: %v", err)
		return
	}
	sess.Logf("car model %s", model)
}

func (s *Service) answerLogin(sess *mqtt.Session, topic string, msg protocol.Message) {
	key, err := protocol.NewSessionKey()
	if err != nil {
		sess.Logf("session key: %v", err)
		return
	}
	body, err := protocol.LoginReply(msg.Did, msg.R, key)
	if err != nil {
		sess.Logf("login reply: %v", err)
		return
	}
	replied := false
	for _, dest := range mqtt.ReplyTopics(sess, topic) {
		if err := s.MQTT.PublishTo(sess, dest, body); err != nil {
			sess.Logf("login reply %s: %v", dest, err)
		} else {
			replied = true
		}
	}
	if !replied {
		return
	}
	sess.Mu.Lock()
	firstLogin := sess.SessionKey == ""
	carID := sess.CarID
	sess.SessionKey = key
	sess.Mu.Unlock()
	if firstLogin && carID != "" && s.MQTT.SessionByFP(sess.FP) == sess {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.activateHold(ctx, carID); err != nil {
			sess.Logf("activate vehicle hold: %v", err)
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
		sess.Logf("report: %v", err)
	}
	s.Observe(sess, plain)
}

func (s *Service) Command(ctx context.Context, user, carID string, req vehicle.Request) (map[string]any, error) {
	return s.CommandAction(ctx, user, carID, req.Code, req.Code, []vehicle.Request{req})
}

func (s *Service) CommandAction(ctx context.Context, user, carID, code, label string, requests []vehicle.Request) (map[string]any, error) {
	if len(requests) == 0 {
		return nil, ErrSend
	}
	if s.recoveryErr != nil {
		return nil, s.recoveryErr
	}
	if _, _, _, err := s.OwnedSession(ctx, user, carID); err != nil && !errors.Is(err, ErrOffline) {
		return nil, err
	}
	name, err := s.DB.PersonName(ctx, user)
	if err != nil {
		return nil, err
	}
	id, err := s.DB.CreateAction(ctx, store.CommandLog{CarID: carID, UserID: user, Name: name, Code: code, Label: label, Expected: len(requests)})
	if err != nil {
		return nil, err
	}
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.DB.FinishCommandAction(finishCtx, id); err != nil {
			log.Printf("finish command action: %v", err)
		}
	}()
	var result map[string]any
	for _, req := range requests {
		result, err = s.command(ctx, user, carID, id, req)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Service) command(ctx context.Context, user, carID, actionID string, req vehicle.Request) (map[string]any, error) {
	// Check ownership before creating or waiting on the per-car gate.
	if _, _, _, err := s.OwnedSession(ctx, user, carID); err != nil && !errors.Is(err, ErrOffline) {
		return nil, err
	}
	gate := s.commandGate(carID)
	select {
	case gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ErrSend
	}
	defer func() { <-gate }()
	if ctx.Err() != nil {
		return nil, ErrSend
	}
	if req.Code == "SeatHeating" {
		state, _, err := s.DB.Report(ctx, carID)
		if err != nil {
			return nil, err
		}
		if on, ok := state["climate_on"].(bool); !ok || !on {
			return nil, ErrClimateOff
		}
	}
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
			log.Printf("command send timeout user_id=%q car_id=%q command=%q wait=%s", user, carID, req.Code, sendBudget)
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
	// Build can translate a button alias into the command code used on the wire.
	var built struct {
		Sers []struct {
			CommandCode  string `json:"command_code"`
			ServiceReqID string `json:"service_req_id"`
		} `json:"sers"`
	}
	if err := json.Unmarshal(plain, &built); err != nil || len(built.Sers) == 0 {
		return nil, ErrSend
	}
	command := built.Sers[0].CommandCode
	allowIDLess, err := s.DB.BeginCommandSend(ctx, actionID, carID, command, built.Sers[0].ServiceReqID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	// Automatic wake-ups can produce replies while a manual wake-up is pending.
	allowIDLess = allowIDLess && command != vehicle.RemoteWakeUp && !s.uncertainReplies[carID][command]
	s.mu.Unlock()
	replies, stop := sess.WaitForReply(command, built.Sers[0].ServiceReqID, allowIDLess)
	defer stop()
	for _, topic := range topics {
		if err := s.MQTT.PublishTo(sess, topic, body); err != nil {
			sess.Logf("command send failed user_id=%q request=%q topic=%q error=%v", user, reqID, topic, err)
			s.markUncertain(carID, command)
			s.unknownSend(built.Sers[0].ServiceReqID)
			return nil, ErrReplyTimeout
		}
		sess.Logf("command sent user_id=%q request=%q topic=%q body=%s", user, reqID, topic, plain)
	}
	// Keep the gate even if the HTTP client disconnects: the car still runs the command.
	timer := time.NewTimer(replyBudget)
	defer timer.Stop()
	select {
	case reply := <-replies:
		status := "rejected"
		if reply.Success {
			status = "confirmed"
		}
		persistCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := s.DB.ResolveCommandSend(persistCtx, carID, command, built.Sers[0].ServiceReqID, status)
		cancel()
		if err != nil {
			s.markUncertain(carID, command)
			s.unknownSend(built.Sers[0].ServiceReqID)
			return nil, err
		}
		sess.Logf("command reply user_id=%q request=%q command=%q success=%t code=%d msg=%q", user, reqID, reply.Command, reply.Success, reply.Code, reply.Msg)
		if !reply.Success {
			return nil, &CommandRejectedError{Code: reply.Code, Message: reply.Msg}
		}
		return map[string]any{"car_id": carID, "topics": topics, "request": reqID}, nil
	case <-timer.C:
		s.markUncertain(carID, command)
		s.unknownSend(built.Sers[0].ServiceReqID)
		sess.Logf("command reply timeout user_id=%q request=%q command=%q wait=%s", user, reqID, built.Sers[0].CommandCode, replyBudget)
		return nil, ErrReplyTimeout
	}
}

func (s *Service) unknownSend(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.UnknownCommandSend(ctx, id); err != nil {
		log.Printf("save command timeout: %v", err)
	}
}

func (s *Service) commandGate(carID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.commandGates == nil {
		s.commandGates = make(map[string]chan struct{})
	}
	gate := s.commandGates[carID]
	if gate == nil {
		gate = make(chan struct{}, 1)
		s.commandGates[carID] = gate
	}
	return gate
}

func (s *Service) markUncertain(carID, command string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uncertainReplies == nil {
		s.uncertainReplies = make(map[string]map[string]bool)
	}
	if s.uncertainReplies[carID] == nil {
		s.uncertainReplies[carID] = make(map[string]bool)
	}
	s.uncertainReplies[carID][command] = true
}

// AskReport publishes the state query once, without waiting for the car to
// appear. A live socket is enough, including a car that has stopped reports
// in sleep. A missing socket cannot be reached.
func (s *Service) AskReport(ctx context.Context, user, carID string) (bool, error) {
	return s.askReport(ctx, user, carID, false)
}

func (s *Service) askReport(ctx context.Context, user, carID string, scheduled bool) (bool, error) {
	sess, did, key, err := s.OwnedSession(ctx, user, carID)
	if err != nil {
		return false, err
	}
	if did == "" || key == "" {
		return false, ErrOffline
	}
	gate := s.commandGate(carID)
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	default:
		return false, nil
	}
	if !s.markAsk(carID, scheduled) {
		return false, nil
	}
	plain, err := vehicle.Build(did, vehicle.Request{Code: "QueryVehicleInfo"})
	if err != nil {
		s.clearAsk(carID)
		return false, err
	}
	var built struct {
		Sers []struct {
			CommandCode  string `json:"command_code"`
			ServiceReqID string `json:"service_req_id"`
		} `json:"sers"`
	}
	if err := json.Unmarshal(plain, &built); err != nil || len(built.Sers) == 0 {
		s.clearAsk(carID)
		if err != nil {
			return false, err
		}
		return false, ErrSend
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
	command := built.Sers[0].CommandCode
	serviceReq := built.Sers[0].ServiceReqID
	var replies <-chan mqtt.CommandReply
	var stop func()
	if scheduled {
		replies, stop = sess.WaitForReply(command, serviceReq, true)
		defer stop()
	}
	for _, topic := range topics {
		if !scheduled {
			// Manual refresh is fire-and-forget; ACK may arrive uncorrelated.
			if err := s.DB.MarkCommandAmbiguous(ctx, carID, command); err != nil {
				s.clearAsk(carID)
				return false, err
			}
			s.markUncertain(carID, command)
		}
		if err := ctx.Err(); err != nil {
			s.clearAsk(carID)
			return false, err
		}
		if err := s.MQTT.PublishTo(sess, topic, body); err != nil {
			s.clearAsk(carID)
			return false, ErrSend
		}
		sess.Logf("command sent user_id=%q request=%q topic=%q body=%s", user, reqID, topic, plain)
	}
	// Keep the per-car gate until the hold query settles so real commands wait
	// instead of racing into TBOX "busy" (1021).
	if scheduled && replies != nil {
		timer := time.NewTimer(holdAskWait)
		defer timer.Stop()
		select {
		case <-replies:
		case <-timer.C:
			s.markUncertain(carID, command)
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	return true, nil
}

func (s *Service) markAsk(carID string, scheduled bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked == nil {
		s.asked = map[string]time.Time{}
	}
	if !scheduled && time.Since(s.asked[carID]) < reportAskGap {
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
	state, at, err := s.DB.Report(ctx, carID)
	if err != nil {
		return nil, err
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
	eventAt, err := s.DB.EventReceived(ctx, carID)
	if err != nil {
		return nil, err
	}
	if !eventAt.IsZero() {
		body["event_received_at"] = eventAt.UTC().Format(time.RFC3339)
	}
	return body, nil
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
