package mqtt

import (
	"bufio"
	"net"
	"testing"

	"q05/internal/protocol"
)

func TestRoleSessionsReplaceAndDropIndependently(t *testing.T) {
	for _, db := range []bool{false, true} {
		for _, dataFirst := range []bool{false, true} {
			s := &Server{DBMode: db}
			mk := func(role string) *Session {
				a, b := net.Pipe()
				t.Cleanup(func() {
					a.Close()
					b.Close()
				})
				return &Session{FP: "car", Role: role, Conn: a, Topics: map[string]byte{}, SessionKey: "123456789012345678901234"}
			}
			cmd, data := mk(ProtocolCommands), mk(ProtocolData)
			if dataFirst {
				s.attach(data)
				s.attach(cmd)
			} else {
				s.attach(cmd)
				s.attach(data)
			}
			check := func(wantCmd, wantData *Session) {
				t.Helper()
				if db {
					if s.byFP["car"] != wantCmd || s.dataByFP["car"] != wantData {
						t.Fatal("incorrect sessions")
					}
				} else if s.car != wantCmd || s.dataCar != wantData {
					t.Fatal("incorrect lab sessions")
				}
			}
			check(cmd, data)
			replacement := mk(ProtocolData)
			s.attach(replacement)
			s.drop(data)
			check(cmd, replacement)
			s.drop(replacement)
			check(cmd, nil)
			replacementCmd := mk(ProtocolCommands)
			s.attach(replacementCmd)
			s.drop(cmd)
			check(replacementCmd, nil)
			s.drop(replacementCmd)
			check(nil, nil)
		}
	}
}

func TestLabLoginAndEncryptionAreSessionScoped(t *testing.T) {
	s := &Server{}
	mk := func(role string) (*Session, net.Conn) {
		a, b := net.Pipe()
		t.Cleanup(func() {
			a.Close()
			b.Close()
		})
		return &Session{Role: role, Conn: a, Topics: map[string]byte{"login/down": 1}, Version: 5, NextID: 1}, b
	}
	cmd, cmdClient := mk(ProtocolCommands)
	data, dataClient := mk(ProtocolData)
	s.attach(cmd)
	s.attach(data)
	login := func(sess *Session, client net.Conn) {
		t.Helper()
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.answerLogin(sess, "login/up", protocol.Message{Did: "car", R: "id"})
		}()
		if typ, _, _, err := ReadPacket(bufio.NewReader(client)); err != nil || typ != Publish {
			t.Fatalf("login: %d %v", typ, err)
		}
		<-done
	}
	login(cmd, cmdClient)
	login(data, dataClient)
	if cmd.SessionKey == "" || data.SessionKey == "" || cmd.SessionKey == data.SessionKey {
		t.Fatal("keys not independent")
	}
	for _, sess := range []*Session{cmd, data} {
		cipher, err := protocol.Encrypt([]byte(`[ {"command_code":"Test","code":200} ]`), sess.SessionKey, "req")
		if err != nil {
			t.Fatal(err)
		}
		payload := []byte(`{"mt":"data","r":"req","z":"unzip","sers":"` + cipher + `"}`)
		if err := s.labPublish(sess, "data/up", payload); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.messages) != 2 || s.lastReply == nil {
		t.Fatal("session payloads were not decrypted")
	}
}

func TestDataAloneIsNotCommandReady(t *testing.T) {
	s := &Server{DBMode: true}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	data := &Session{FP: "car", Role: ProtocolData, Conn: a, SessionKey: "123456789012345678901234"}
	s.attach(data)
	if s.Online("car") || s.SessionByFP("car") != nil {
		t.Fatal("data channel exposed as commands")
	}
	c, d := net.Pipe()
	defer c.Close()
	defer d.Close()
	cmd := &Session{FP: "car", Role: ProtocolCommands, Conn: c}
	s.attach(cmd)
	if s.Online("car") {
		t.Fatal("commands channel is not logged in")
	}
	cmd.Mu.Lock()
	cmd.SessionKey = "123456789012345678901234"
	cmd.Mu.Unlock()
	if !s.Online("car") {
		t.Fatal("commands channel should be ready")
	}
	s.drop(cmd)
	if s.Online("car") || s.dataByFP["car"] != data {
		t.Fatal("commands drop affected data")
	}
}
