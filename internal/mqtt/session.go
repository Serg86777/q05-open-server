package mqtt

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"sync"
	"time"
)

// Logf adds the MQTT client ID (TUID when supplied by the vehicle), DID and
// channel to session logs. DID is empty until the vehicle identifies itself.
func (s *Session) Logf(format string, args ...any) {
	s.Mu.Lock()
	did, id, role := s.DID, s.ID, s.Role
	s.Mu.Unlock()
	log.Printf("did=%q mqtt_client_id=%q channel=%q %s", did, id, role, fmt.Sprintf(format, args...))
}

type Message struct {
	At      time.Time `json:"at"`
	Topic   string    `json:"topic"`
	Payload string    `json:"payload"`
	From    string    `json:"from"`
}

type CommandReply struct {
	At           time.Time `json:"at"`
	Code         int       `json:"code"`
	Success      bool      `json:"success"`
	Command      string    `json:"command"`
	Msg          string    `json:"msg"`
	ServiceReqID string    `json:"service_req_id,omitempty"`
}

type Session struct {
	Role       string
	ID         string
	Version    byte
	keepAlive  uint16
	Conn       net.Conn
	Topics     map[string]byte
	Mu         sync.Mutex
	Write      sync.Mutex
	NextID     uint16
	FP         string
	DID        string
	CarID      string
	SessionKey string
	VIN        string
	Messages   []Message
	LastReply  *CommandReply
	waitCode   string
	waitID     string
	waitIDLess bool
	waitReply  chan CommandReply
}

func (s *Session) Send(typ, flags byte, body []byte) error {
	s.Write.Lock()
	defer s.Write.Unlock()
	return WritePacket(s.Conn, typ, flags, body)
}

func (s *Session) Remember(topic string, payload []byte) {
	s.Mu.Lock()
	s.Messages = append(s.Messages, Message{At: time.Now().UTC(), Topic: topic, Payload: string(payload), From: s.ID})
	if len(s.Messages) > 50 {
		s.Messages = s.Messages[len(s.Messages)-50:]
	}
	s.Mu.Unlock()
	s.Logf("publish %s (%d bytes)", topic, len(payload))
}

func (s *Session) NoteReply(plain []byte) {
	for _, reply := range ParseReplies(plain) {
		s.Mu.Lock()
		s.LastReply = &reply
		if s.waitReply != nil && s.waitCode == reply.Command && ((reply.ServiceReqID != "" && reply.ServiceReqID == s.waitID) || (reply.ServiceReqID == "" && s.waitIDLess)) {
			select {
			case s.waitReply <- reply:
			default:
			}
		}
		s.Mu.Unlock()
	}
}

// WaitForReply registers before publishing so a fast response cannot be missed.
func (s *Session) WaitForReply(code, id string, allowIDLess bool) (<-chan CommandReply, func()) {
	s.Mu.Lock()
	ch := make(chan CommandReply, 1)
	s.waitCode, s.waitReply = code, ch
	s.waitID, s.waitIDLess = id, allowIDLess
	s.Mu.Unlock()
	return ch, func() {
		s.Mu.Lock()
		if s.waitReply == ch {
			s.waitReply, s.waitCode, s.waitID = nil, "", ""
		}
		s.Mu.Unlock()
	}
}

func ParseReply(plain []byte) *CommandReply {
	replies := ParseReplies(plain)
	if len(replies) == 0 {
		return nil
	}
	return &replies[0]
}

func ParseReplies(plain []byte) []CommandReply {
	var rows []struct {
		Code         *int   `json:"code"`
		Success      *bool  `json:"success"`
		CommandCode  string `json:"command_code"`
		StrategyCode string `json:"strategy_code"`
		Msg          string `json:"msg"`
		ServiceReqID string `json:"service_req_id"`
	}
	if json.Unmarshal(plain, &rows) != nil {
		return nil
	}
	var replies []CommandReply
	for _, row := range rows {
		if row.CommandCode == "" && row.StrategyCode == "ReserveOpenAir" && row.ServiceReqID != "" {
			row.CommandCode = row.StrategyCode
		}
		if row.CommandCode == "" || (row.Code == nil && row.Success == nil) {
			continue
		}
		reply := CommandReply{
			At:           time.Now().UTC(),
			Command:      row.CommandCode,
			Msg:          row.Msg,
			ServiceReqID: row.ServiceReqID,
		}
		if row.Code != nil {
			reply.Code = *row.Code
			reply.Success = *row.Code == 200
		}
		if row.Success != nil {
			reply.Success = *row.Success
		}
		replies = append(replies, reply)
	}
	return replies
}

func RedactLogin(payload []byte) []byte {
	var m map[string]json.RawMessage
	if json.Unmarshal(payload, &m) != nil {
		return []byte(`{"mt":"loginout"}`)
	}
	if _, ok := m["b"]; ok {
		m["b"] = json.RawMessage(`{"omitted":true}`)
	}
	out, err := json.Marshal(m)
	if err != nil {
		return []byte(`{"mt":"loginout"}`)
	}
	return out
}
