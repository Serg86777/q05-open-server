package mqtt

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	Connect    = 1
	ConnAck    = 2
	Publish    = 3
	PubAck     = 4
	Subscribe  = 8
	SubAck     = 9
	PingReq    = 12
	PingResp   = 13
	Disconnect = 14
)

func ReadPacket(r *bufio.Reader) (byte, byte, []byte, error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, err
	}
	remain, err := readRemain(r)
	if err != nil {
		return 0, 0, nil, err
	}
	body := make([]byte, remain)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, 0, nil, err
	}
	return first >> 4, first & 0x0f, body, nil
}

func readRemain(r *bufio.Reader) (int, error) {
	mul := 1
	val := 0
	for i := 0; i < 4; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		val += int(b&0x7f) * mul
		if b&0x80 == 0 {
			return val, nil
		}
		mul *= 128
	}
	return 0, errors.New("bad remaining length")
}

func WritePacket(w io.Writer, typ, flags byte, body []byte) error {
	header := []byte{typ<<4 | flags}
	header = append(header, EncodeRemain(len(body))...)
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

func EncodeRemain(n int) []byte {
	out := make([]byte, 0, 4)
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		out = append(out, b)
		if n == 0 {
			return out
		}
	}
}

func ParseConnect(body []byte) (string, byte, string, error) {
	id, version, pass, _, err := parseConnect(body)
	return id, version, pass, err
}

func parseConnect(body []byte) (string, byte, string, uint16, error) {
	name, rest, err := MQTTString(body)
	if err != nil {
		return "", 0, "", 0, err
	}
	if name != "MQTT" && name != "MQIsdp" {
		return "", 0, "", 0, fmt.Errorf("protocol %s", name)
	}
	if len(rest) < 4 {
		return "", 0, "", 0, errors.New("short connect")
	}
	version := rest[0]
	flags := rest[1]
	keepAlive := binary.BigEndian.Uint16(rest[2:4])
	rest = rest[4:]
	if version >= 5 {
		rest, err = skipMQTTProps(rest)
		if err != nil {
			return "", version, "", 0, err
		}
	}
	id, rest, err := MQTTString(rest)
	if err != nil {
		return "", version, "", 0, err
	}
	if flags&0x04 != 0 {
		if version >= 5 {
			rest, err = skipMQTTProps(rest)
			if err != nil {
				return "", version, "", 0, err
			}
		}
		_, rest, err = MQTTString(rest)
		if err != nil {
			return "", version, "", 0, err
		}
		_, rest, err = MQTTString(rest)
		if err != nil {
			return "", version, "", 0, err
		}
	}
	if flags&0x80 != 0 {
		_, rest, err = MQTTString(rest)
		if err != nil {
			return "", version, "", 0, err
		}
	}
	pass := ""
	if flags&0x40 != 0 {
		pass, _, err = MQTTString(rest)
		if err != nil {
			return "", version, "", 0, err
		}
	}
	return id, version, pass, keepAlive, nil
}

func ParsePublish(flags byte, body []byte, version byte) (string, []byte, error) {
	topic, rest, err := MQTTString(body)
	if err != nil {
		return "", nil, err
	}
	if flags&0x06 != 0 {
		if len(rest) < 2 {
			return "", nil, errors.New("short publish")
		}
		rest = rest[2:]
	}
	if version >= 5 {
		rest, err = skipMQTTProps(rest)
		if err != nil {
			return "", nil, err
		}
	}
	return topic, rest, nil
}

func PacketID(body []byte, topic string) uint16 {
	off := 2 + len(topic)
	if len(body) < off+2 {
		return 0
	}
	return uint16(body[off])<<8 | uint16(body[off+1])
}

func ParseSubscribe(body []byte, version byte) ([]string, uint16, error) {
	if len(body) < 2 {
		return nil, 0, errors.New("short subscribe")
	}
	id := uint16(body[0])<<8 | uint16(body[1])
	rest := body[2:]
	if version >= 5 {
		var err error
		rest, err = skipMQTTProps(rest)
		if err != nil {
			return nil, 0, err
		}
	}
	var topics []string
	for len(rest) > 0 {
		topic, next, err := MQTTString(rest)
		if err != nil {
			return nil, 0, err
		}
		if len(next) < 1 {
			return nil, 0, errors.New("subscribe missing qos")
		}
		topics = append(topics, topic)
		rest = next[1:]
	}
	return topics, id, nil
}

func skipMQTTProps(b []byte) ([]byte, error) {
	n, rest, err := readVarInt(b)
	if err != nil {
		return nil, err
	}
	if len(rest) < n {
		return nil, errors.New("short mqtt properties")
	}
	return rest[n:], nil
}

func readVarInt(b []byte) (int, []byte, error) {
	mul := 1
	val := 0
	for i := 0; i < 4; i++ {
		if len(b) == 0 {
			return 0, nil, errors.New("short mqtt varint")
		}
		c := b[0]
		b = b[1:]
		val += int(c&0x7f) * mul
		if c&0x80 == 0 {
			return val, b, nil
		}
		mul *= 128
	}
	return 0, nil, errors.New("bad mqtt varint")
}

func MQTTString(b []byte) (string, []byte, error) {
	if len(b) < 2 {
		return "", nil, errors.New("short mqtt string")
	}
	n := int(b[0])<<8 | int(b[1])
	if len(b) < 2+n {
		return "", nil, errors.New("mqtt string overrun")
	}
	return string(b[2 : 2+n]), b[2+n:], nil
}

func EncodePublish(topic string, id uint16, payload []byte, version byte) []byte {
	out := AppendMQTTString(nil, topic)
	out = append(out, byte(id>>8), byte(id))
	if version >= 5 {
		out = append(out, 0x00)
	}
	return append(out, payload...)
}

func AppendMQTTString(dst []byte, s string) []byte {
	dst = append(dst, byte(len(s)>>8), byte(len(s)))
	return append(dst, s...)
}
