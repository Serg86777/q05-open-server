package mqtt

import (
	"encoding/json"
	"log"
	"net"
	"sync"
	"time"
)

type Message struct {
	At      time.Time `json:"at"`
	Topic   string    `json:"topic"`
	Payload string    `json:"payload"`
	From    string    `json:"from"`
}

type CommandReply struct {
	At      time.Time `json:"at"`
	Code    int       `json:"code"`
	Success bool      `json:"success"`
	Command string    `json:"command"`
	Msg     string    `json:"msg"`
}

type Session struct {
	ID         string
	Version    byte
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
	log.Printf("publish %s (%d bytes)", topic, len(payload))
}

func (s *Session) NoteReply(plain []byte) {
	reply := ParseReply(plain)
	if reply == nil {
		return
	}
	s.Mu.Lock()
	s.LastReply = reply
	s.Mu.Unlock()
}

func ParseReply(plain []byte) *CommandReply {
	var rows []struct {
		Code        int    `json:"code"`
		Success     bool   `json:"success"`
		CommandCode string `json:"command_code"`
		Msg         string `json:"msg"`
	}
	if json.Unmarshal(plain, &rows) != nil || len(rows) == 0 || rows[0].CommandCode == "" {
		return nil
	}
	return &CommandReply{
		At:      time.Now().UTC(),
		Code:    rows[0].Code,
		Success: rows[0].Success,
		Command: rows[0].CommandCode,
		Msg:     rows[0].Msg,
	}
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
