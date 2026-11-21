package mqtt

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"q05/internal/protocol"
)

func TestConnectIdleWait(t *testing.T) {
	for _, tc := range []struct {
		keepAlive uint16
		want      time.Duration
	}{
		{0, 10 * time.Minute},
		{240, 6 * time.Minute},
		{360, 9 * time.Minute},
		{1, 1500 * time.Millisecond},
	} {
		body := AppendMQTTString(nil, "MQTT")
		body = append(body, 4, 2, byte(tc.keepAlive>>8), byte(tc.keepAlive))
		body = AppendMQTTString(body, "car")
		_, _, _, keepAlive, err := parseConnect(body)
		if err != nil {
			t.Fatal(err)
		}
		if got := connectIdleWait(keepAlive); got != tc.want {
			t.Errorf("Keep Alive %d: got %s, want %s", tc.keepAlive, got, tc.want)
		}
	}
}

func TestEncodePublishMQTT5InsertsPropertyLength(t *testing.T) {
	payload := []byte(`{"mt":"loginout"}`)
	v5 := EncodePublish("login/down", 7, payload, 5)
	topic, rest, err := MQTTString(v5)
	if err != nil {
		t.Fatal(err)
	}
	if topic != "login/down" || len(rest) < 3 {
		t.Fatalf("%x", v5)
	}
	if rest[0] != 0 || rest[1] != 7 || rest[2] != 0x00 {
		t.Fatalf("packet id or properties: %x", rest[:3])
	}
	if string(rest[3:]) != string(payload) {
		t.Fatalf("payload %s", rest[3:])
	}
	v3 := EncodePublish("login/down", 7, payload, 4)
	if _, got, err := ParsePublish(0x02, v3, 4); err != nil || string(got) != string(payload) {
		t.Fatalf("v3 %v %s", err, got)
	}
}

func TestMQTT5LoginReplyFrame(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	h := &Server{CommandTopic: "$vdp/40001"}
	go h.Handle(server)

	incoming := make(chan [3]any, 8)
	go func() {
		br := bufio.NewReader(client)
		for {
			typ, flags, body, err := ReadPacket(br)
			if err != nil {
				close(incoming)
				return
			}
			incoming <- [3]any{typ, flags, append([]byte(nil), body...)}
		}
	}()

	connect := AppendMQTTString(nil, "MQTT")
	connect = append(connect, 5, 0x02, 0x00, 0x00, 0x00)
	connect = AppendMQTTString(connect, "car")
	if err := WritePacket(client, Connect, 0, connect); err != nil {
		t.Fatal(err)
	}
	if pkt := recvPkt(t, incoming); pkt[0].(byte) != ConnAck {
		t.Fatalf("connack %#v", pkt)
	}

	sub := []byte{0x00, 0x01, 0x00}
	for _, topic := range []string{"login/down", "$vdp/40001", "prop/down", "events/down"} {
		sub = AppendMQTTString(sub, topic)
		sub = append(sub, 1)
	}
	if err := WritePacket(client, Subscribe, 0x02, sub); err != nil {
		t.Fatal(err)
	}
	if pkt := recvPkt(t, incoming); pkt[0].(byte) != SubAck {
		t.Fatalf("suback %#v", pkt)
	}

	login := []byte(`{"did":"device-x","r":"req-z","v":"2.0.0","mt":"loginout","e":0,"z":"unzip","b":{"vin":"SECRET-VIN"}}`)
	if err := WritePacket(client, Publish, 0x02, EncodePublish("login/up", 7, login, 5)); err != nil {
		t.Fatal(err)
	}

	var reply, ack []byte
	var replyFlags byte
	publishes := 0
	for i := 0; i < 2; i++ {
		pkt := recvPkt(t, incoming)
		switch pkt[0].(byte) {
		case Publish:
			publishes++
			replyFlags = pkt[1].(byte)
			reply = pkt[2].([]byte)
		case PubAck:
			ack = pkt[2].([]byte)
		default:
			t.Fatalf("unexpected %d", pkt[0].(byte))
		}
	}
	if publishes != 1 {
		t.Fatalf("login reply fanout %d", publishes)
	}
	if replyFlags&0x06 == 0 {
		t.Fatal("login reply qos")
	}
	topic, payload, err := ParsePublish(replyFlags, reply, 5)
	if err != nil {
		t.Fatal(err)
	}
	if topic != "login/down" {
		t.Fatalf("reply topic %s", topic)
	}
	if !strings.Contains(string(payload), protocol.LoginOK) {
		t.Fatalf("missing login result: %s", payload)
	}
	var msg struct {
		Mt   string `json:"mt"`
		Sers []struct {
			Data struct {
				SessionKey string `json:"sessionKey"`
			} `json:"data"`
		} `json:"sers"`
	}
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Mt != "loginout" || len(msg.Sers) != 1 || len(msg.Sers[0].Data.SessionKey) != 24 {
		t.Fatalf("%s", payload)
	}
	if len(ack) != 4 || ack[0] != 0 || ack[1] != 7 || ack[2] != 0 || ack[3] != 0 {
		t.Fatalf("puback %x", ack)
	}

	st := h.Status()
	recent := st["recent"].([]Message)
	for _, item := range recent {
		if strings.Contains(item.Payload, "SECRET-VIN") {
			t.Fatal("vin stored")
		}
	}
	_ = client.Close()
}

func TestCommandTopicMatchesVDP(t *testing.T) {
	h := &Server{CommandTopic: "$vdp/40001"}
	h.SetLabCar(&Session{Topics: map[string]byte{
		"login/down":      1,
		"$vdp/40001":      1,
		"prop/down":       1,
		"events/down":     1,
		"properties/down": 1,
	}})
	topics, err := h.CommandTopics(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(topics) != 1 || topics[0] != "$vdp/40001" {
		t.Fatalf("%v", topics)
	}
}

func TestConnectPasswordIsRead(t *testing.T) {
	body := AppendMQTTString(nil, "MQTT")
	body = append(body, 4, 0xC2, 0, 0)
	body = AppendMQTTString(body, "car")
	body = AppendMQTTString(body, "user")
	body = AppendMQTTString(body, "secret")
	id, version, pass, err := ParseConnect(body)
	if err != nil || id != "car" || version != 4 || pass != "secret" {
		t.Fatalf("%s %d %s %v", id, version, pass, err)
	}
}

func TestFingerprintIsLoggedOnce(t *testing.T) {
	h := &Server{}
	fp := strings.Repeat("ab", 32)
	if !h.NoteFingerprint(fp) || h.NoteFingerprint(fp) {
		t.Fatal("repeat")
	}
	other := strings.Repeat("cd", 32)
	if !h.NoteFingerprint(other) {
		t.Fatal("other")
	}
}

func TestRemain(t *testing.T) {
	if got := EncodeRemain(128); len(got) != 2 || got[0] != 0x80 || got[1] != 0x01 {
		t.Fatalf("%v", got)
	}
}

func TestNoteReplyKeepsCommand(t *testing.T) {
	h := &Server{}
	h.NoteReply([]byte(`[{"code":1032,"success":false,"command_code":"OpenTrunk","msg":"off"}]`))
	got := h.Result()
	if got == nil || got.Code != 1032 || got.Success || got.Command != "OpenTrunk" || got.Msg != "off" {
		t.Fatalf("%+v", got)
	}
	h.NoteReply([]byte(`[{"service_code":"BDC_Service","params":{"soc":1}}]`))
	if again := h.Result(); again.Command != "OpenTrunk" {
		t.Fatalf("%+v", again)
	}
}

func recvPkt(t *testing.T, incoming <-chan [3]any) [3]any {
	t.Helper()
	select {
	case pkt, ok := <-incoming:
		if !ok {
			t.Fatal(io.EOF)
		}
		return pkt
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
		return [3]any{}
	}
}
