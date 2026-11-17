package mqtt

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"q05/internal/protocol"
	"q05/internal/vehicle"
)

const (
	ProtocolCommands = "q05-commands"
	ProtocolData     = "q05-data"
	HandshakeWait    = 15 * time.Second
	FirstWait        = 20 * time.Second
	// The car keepalive is 360s and the sleep ping is 240s. This stays open
	// past both. Any packet, including PINGREQ, starts the window again.
	IdleWait  = 10 * time.Minute
	LinkGrace = 30 * time.Second
)

var ErrNotConfirmed = errors.New("ждёт подтверждения")

type Hooks struct {
	Allow     func(fp string) error
	OnAttach  func(*Session)
	OnDrop    func(*Session)
	OnPublish func(*Session, string, []byte) error
}

type Server struct {
	CommandTopic      string
	AllowFingerprints []string
	DBMode            bool
	Hooks             Hooks

	mu        sync.Mutex
	car       *Session
	dataCar   *Session
	byFP      map[string]*Session
	dataByFP  map[string]*Session
	messages  []Message
	lastReply *CommandReply
	left      map[string]time.Time
	known     map[string]bool
	printed   map[string]bool
}

func (s *Server) allows(fp string) bool {
	if len(s.AllowFingerprints) == 0 {
		return false
	}
	for _, allowed := range s.AllowFingerprints {
		if allowed == fp {
			return true
		}
	}
	return false
}

func (s *Server) Serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("accept: %v", err)
			continue
		}
		go s.handle(conn)
	}
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	fp := ""
	role := ProtocolCommands
	if tlsConn, ok := conn.(*tls.Conn); ok {
		_ = conn.SetDeadline(time.Now().Add(HandshakeWait))
		if err := tlsConn.Handshake(); err != nil {
			log.Printf("tls handshake: %v", err)
			return
		}
		_ = conn.SetDeadline(time.Time{})
		if tlsConn.ConnectionState().NegotiatedProtocol == ProtocolData {
			role = ProtocolData
		}
		got, err := peerFingerprint(tlsConn)
		if err != nil {
			got = ""
		}
		fp = got
		if fp != "" && s.DBMode && s.NoteFingerprint(fp) {
			log.Printf("new fingerprint %s", fp)
		} else if fp != "" && !s.DBMode {
			log.Printf("client fingerprint %s", fp)
		}
		if !s.DBMode && len(s.AllowFingerprints) > 0 && !s.allows(fp) {
			log.Printf("rejected client fingerprint %s", fp)
			return
		}
	}
	if s.DBMode && fp == "" {
		log.Printf("rejected connection without a client certificate")
		return
	}
	br := bufio.NewReader(conn)
	sess := &Session{Conn: conn, Topics: map[string]byte{}, NextID: 1, FP: fp, Role: role}
	wait := FirstWait
	for {
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		typ, flags, body, err := ReadPacket(br)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				sess.Logf("read: %v", err)
			}
			s.drop(sess)
			return
		}
		if err := s.dispatch(sess, typ, flags, body); err != nil {
			if !errors.Is(err, ErrNotConfirmed) {
				sess.Logf("packet %d: %v", typ, err)
			}
			s.drop(sess)
			return
		}
		if typ == Connect {
			wait = IdleWait
		}
	}
}

// NoteFingerprint reports the first time this process sees the fingerprint.
func (s *Server) NoteFingerprint(fp string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.printed == nil {
		s.printed = map[string]bool{}
	}
	if s.printed[fp] {
		return false
	}
	s.printed[fp] = true
	return true
}

func peerFingerprint(conn *tls.Conn) (string, error) {
	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return "", errors.New("no client certificate")
	}
	sum := sha256.Sum256(state.PeerCertificates[0].Raw)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Server) dispatch(sess *Session, typ byte, flags byte, body []byte) error {
	switch typ {
	case Connect:
		id, version, _, err := ParseConnect(body)
		if err != nil {
			return err
		}
		if err := s.allow(sess.FP); err != nil {
			return err
		}
		sess.ID = id
		sess.Version = version
		s.attach(sess)
		sess.Logf("connect mqtt %d", version)
		ack := []byte{0x00, 0x00}
		if version >= 5 {
			ack = append(ack, 0x00)
		}
		return sess.Send(ConnAck, 0, ack)
	case Publish:
		topic, payload, err := ParsePublish(flags, body, sess.Version)
		if err != nil {
			return err
		}
		if err := s.onPublish(sess, topic, payload); err != nil {
			return err
		}
		if flags&0x06 != 0 {
			if len(body) < 2 {
				return errors.New("publish qos missing packet id")
			}
			id := PacketID(body, topic)
			ack := []byte{byte(id >> 8), byte(id)}
			if sess.Version >= 5 {
				// Reason code 0 and an empty property list. Two bytes alone are legal,
				// but this client's parser wants the MQTT 5 tail.
				ack = append(ack, 0x00, 0x00)
			}
			return sess.Send(PubAck, 0, ack)
		}
		return nil
	case Subscribe:
		topics, id, err := ParseSubscribe(body, sess.Version)
		if err != nil {
			return err
		}
		codes := make([]byte, len(topics))
		sess.Mu.Lock()
		for i, topic := range topics {
			sess.Topics[topic] = 1
			codes[i] = 1
		}
		sess.Mu.Unlock()
		for _, topic := range topics {
			sess.Logf("subscribe %s", topic)
		}
		ack := []byte{byte(id >> 8), byte(id)}
		if sess.Version >= 5 {
			ack = append(ack, 0x00)
		}
		ack = append(ack, codes...)
		return sess.Send(SubAck, 0, ack)
	case PingReq:
		return sess.Send(PingResp, 0, nil)
	case PubAck:
		// Client ACK for our QoS1 downlink (login reply, commands).
		return nil
	case Disconnect:
		s.drop(sess)
		return io.EOF
	default:
		sess.Logf("ignore mqtt type %d", typ)
		return nil
	}
}

func (s *Server) allow(fp string) error {
	if !s.DBMode {
		return nil
	}
	if s.Hooks.Allow != nil {
		return s.Hooks.Allow(fp)
	}
	return nil
}

func (s *Server) attach(sess *Session) {
	if s.DBMode {
		s.mu.Lock()
		if sess.FP == "" {
			s.mu.Unlock()
			return
		}
		if s.byFP == nil {
			s.byFP = map[string]*Session{}
		}
		sessions := s.byFP
		if sess.Role == ProtocolData {
			if s.dataByFP == nil {
				s.dataByFP = map[string]*Session{}
			}
			sessions = s.dataByFP
		}
		if old := sessions[sess.FP]; old != nil && old != sess && old.Conn != nil {
			_ = old.Conn.Close()
		}
		sessions[sess.FP] = sess
		if sess.Role != ProtocolData {
			delete(s.left, sess.FP)
		}
		if s.known == nil {
			s.known = map[string]bool{}
		}
		s.known[sess.FP] = true
		s.mu.Unlock()
		if s.Hooks.OnAttach != nil {
			s.Hooks.OnAttach(sess)
		}
		sess.Logf("car connected")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	slot := &s.car
	if sess.Role == ProtocolData {
		slot = &s.dataCar
	}
	if *slot != nil && *slot != sess && (*slot).Conn != nil {
		_ = (*slot).Conn.Close()
	}
	*slot = sess
	sess.Logf("car connected")
}

func (s *Server) drop(sess *Session) {
	s.mu.Lock()
	if s.DBMode {
		sessions := s.byFP
		if sess.Role == ProtocolData {
			sessions = s.dataByFP
		}
		if sessions[sess.FP] == sess {
			delete(sessions, sess.FP)
			if sess.Role != ProtocolData {
				if s.left == nil {
					s.left = map[string]time.Time{}
				}
				s.left[sess.FP] = time.Now()
			}
			s.mu.Unlock()
			if s.Hooks.OnDrop != nil {
				s.Hooks.OnDrop(sess)
			}
			sess.Logf("car disconnected")
			return
		}
		s.mu.Unlock()
		return
	}
	if s.dataCar == sess {
		s.dataCar = nil
	}
	if s.car == sess {
		s.car = nil
		sess.Logf("car disconnected")
	}
	s.mu.Unlock()
}

func (s *Server) onPublish(sess *Session, topic string, payload []byte) error {
	if s.DBMode {
		if s.Hooks.OnPublish != nil {
			return s.Hooks.OnPublish(sess, topic, payload)
		}
		return nil
	}
	return s.labPublish(sess, topic, payload)
}

func (s *Server) labPublish(sess *Session, topic string, payload []byte) error {
	var msg protocol.Message
	if json.Unmarshal(payload, &msg) != nil {
		s.remember(sess, topic, payload)
		return nil
	}
	if msg.Did != "" {
		sess.Mu.Lock()
		sess.DID = msg.Did
		sess.Mu.Unlock()
	}
	if msg.Login() {
		s.answerLogin(sess, topic, msg)
		s.remember(sess, topic, RedactLogin(payload))
		return nil
	}
	plain := payload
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
			sess.Logf("telemetry topic=%q mt=%s %s", topic, msg.Mt, plain)
			s.noteReply(plain)
		}
	}
	s.remember(sess, topic, plain)
	return nil
}

func (s *Server) answerLogin(sess *Session, topic string, msg protocol.Message) {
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
	sess.Mu.Lock()
	sess.SessionKey = key
	if msg.Did != "" {
		sess.DID = msg.Did
	}
	sess.Mu.Unlock()
	topics := ReplyTopics(sess, topic)
	for _, dest := range topics {
		if err := s.PublishTo(sess, dest, body); err != nil {
			sess.Logf("login reply %s: %v", dest, err)
		}
	}
	sess.Logf("login ok replies=%d", len(topics))
}

func ReplyTopics(sess *Session, inboundTopic string) []string {
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	out := make([]string, 0, 1)
	for topic := range sess.Topics {
		if isLoginTopic(topic) {
			out = append(out, topic)
		}
	}
	if len(out) > 0 {
		return out
	}
	if inboundTopic != "" {
		return []string{inboundTopic}
	}
	return nil
}

func isLoginTopic(topic string) bool {
	return strings.Contains(strings.ToLower(topic), "login")
}

func (s *Server) remember(sess *Session, topic string, payload []byte) {
	text := string(payload)
	s.mu.Lock()
	s.messages = append(s.messages, Message{At: time.Now().UTC(), Topic: topic, Payload: text, From: sess.ID})
	if len(s.messages) > 50 {
		s.messages = s.messages[len(s.messages)-50:]
	}
	s.mu.Unlock()
	sess.Logf("publish %s (%d bytes)", topic, len(payload))
}

func (s *Server) noteReply(plain []byte) {
	reply := ParseReply(plain)
	if reply == nil {
		return
	}
	s.mu.Lock()
	s.lastReply = reply
	s.mu.Unlock()
}

func (s *Server) PublishTo(sess *Session, topic string, payload []byte) error {
	if sess == nil {
		return errors.New("car is not connected")
	}
	sess.Mu.Lock()
	id := sess.NextID
	sess.NextID++
	if sess.NextID == 0 {
		sess.NextID = 1
	}
	version := sess.Version
	sess.Mu.Unlock()
	body := EncodePublish(topic, id, payload, version)
	return sess.Send(Publish, 0x02, body)
}

func (s *Server) PublishLab(topic string, payload []byte) error {
	s.mu.Lock()
	sess := s.car
	s.mu.Unlock()
	return s.PublishTo(sess, topic, payload)
}

func (s *Server) SendCommand(req vehicle.Request) (map[string]any, error) {
	s.mu.Lock()
	sess := s.car
	s.mu.Unlock()
	if sess == nil {
		return nil, errors.New("car is not connected")
	}
	sess.Mu.Lock()
	did, key := sess.DID, sess.SessionKey
	sess.Mu.Unlock()
	plain, err := vehicle.Build(did, req)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errors.New("car has not completed login")
	}
	reqID, err := vehicle.RandomID()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Did) != "" {
		did = strings.TrimSpace(req.Did)
	}
	body, err := vehicle.Wire(did, reqID, key, plain)
	if err != nil {
		return nil, err
	}
	topics, err := s.CommandTopics(sess, vehicle.ReadOnly(req.Code))
	if err != nil {
		return nil, err
	}
	for _, topic := range topics {
		if err := s.PublishTo(sess, topic, body); err != nil {
			return nil, err
		}
		sess.Logf("command sent request=%q topic=%q body=%s", reqID, topic, plain)
	}
	return map[string]any{"topics": topics, "request": reqID}, nil
}

func (s *Server) CommandTopics(sess *Session, fanout bool) ([]string, error) {
	if sess == nil {
		s.mu.Lock()
		sess = s.car
		s.mu.Unlock()
	}
	return TopicsOf(sess, s.CommandTopic, fanout)
}

func TopicsOf(sess *Session, commandTopic string, fanout bool) ([]string, error) {
	if sess == nil {
		return nil, errors.New("car is not connected")
	}
	sess.Mu.Lock()
	all := make([]string, 0, len(sess.Topics))
	for topic := range sess.Topics {
		all = append(all, topic)
	}
	sess.Mu.Unlock()
	if len(all) == 0 {
		return nil, errors.New("car has not subscribed")
	}
	var named []string
	for _, topic := range all {
		if IsCommandTopic(commandTopic, topic) {
			named = append(named, topic)
		}
	}
	if len(named) == 1 {
		return named, nil
	}
	if len(named) > 1 {
		if fanout {
			return named, nil
		}
		return nil, fmt.Errorf("several command topics: %s", strings.Join(named, ", "))
	}
	if len(all) == 1 || fanout {
		return all, nil
	}
	return nil, fmt.Errorf("subscribed topics have no command topic: %s", strings.Join(all, ", "))
}

func IsCommandTopic(commandTopic, topic string) bool {
	if commandTopic != "" && topic == commandTopic {
		return true
	}
	low := strings.ToLower(topic)
	return strings.Contains(low, "command") || strings.Contains(low, "cmd") || strings.HasPrefix(topic, "$vdp/")
}

func (s *Server) Dashboard() map[string]any {
	s.mu.Lock()
	payloads := make([][]byte, len(s.messages))
	for i, msg := range s.messages {
		payloads[i] = []byte(msg.Payload)
	}
	s.mu.Unlock()
	return vehicle.Project(payloads)
}

func (s *Server) Status() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	connected := s.car != nil
	id := ""
	did := ""
	loggedIn := false
	topics := []string{}
	if s.car != nil {
		id = s.car.ID
		s.car.Mu.Lock()
		loggedIn = s.car.SessionKey != ""
		did = s.car.DID
		for topic := range s.car.Topics {
			topics = append(topics, topic)
		}
		s.car.Mu.Unlock()
	}
	return map[string]any{
		"connected": connected,
		"logged_in": loggedIn,
		"client_id": id,
		"did":       did,
		"topics":    topics,
		"recent":    append([]Message(nil), s.messages...),
	}
}

func (s *Server) Result() *CommandReply {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastReply == nil {
		return nil
	}
	copy := *s.lastReply
	return &copy
}

// NoteReply records a lab-mode command reply (tests / lab path).
func (s *Server) NoteReply(plain []byte) {
	s.noteReply(plain)
}

func (s *Server) SessionByFP(fp string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byFP[fp]
}

func (s *Server) Online(fp string) bool {
	s.mu.Lock()
	sess := s.byFP[fp]
	s.mu.Unlock()
	if sess == nil {
		return false
	}
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	return sess.SessionKey != ""
}

// Linked is a live socket, or one that closed less than LinkGrace ago.
// It does not look at the age of the last telemetry report.
func (s *Server) Linked(fp string) bool {
	if fp == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byFP[fp] != nil {
		return true
	}
	at, ok := s.left[fp]
	return ok && time.Since(at) < LinkGrace
}

func (s *Server) KnownFP(fp string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.known[fp]
}

func (s *Server) MarkKnown(fp string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known == nil {
		s.known = map[string]bool{}
	}
	s.known[fp] = true
}

// ForceOnline installs a session as the live car for this fingerprint (tests).
func (s *Server) ForceOnline(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.DBMode {
		if s.byFP == nil {
			s.byFP = map[string]*Session{}
		}
		s.byFP[sess.FP] = sess
		delete(s.left, sess.FP)
		if s.known == nil {
			s.known = map[string]bool{}
		}
		s.known[sess.FP] = true
		return
	}
	s.car = sess
}

// ForceOffline removes a live session and records left time (tests).
func (s *Server) ForceOffline(sess *Session) {
	s.drop(sess)
}

// SetLeftAt records when a fingerprint left (tests for link grace).
func (s *Server) SetLeftAt(fp string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.left == nil {
		s.left = map[string]time.Time{}
	}
	s.left[fp] = at
}

// LabCar returns the lab-mode single session (tests).
func (s *Server) LabCar() *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.car
}

// SetLabCar sets the lab car session (tests).
func (s *Server) SetLabCar(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.car = sess
}

func LoadClientCAs(path string) (*x509.CertPool, error) {
	if path == "" {
		return nil, nil
	}
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, errors.New("client CA has no certificates")
	}
	return pool, nil
}

// Handle is exposed for pipe-based MQTT tests.
func (s *Server) Handle(conn net.Conn) {
	s.handle(conn)
}
