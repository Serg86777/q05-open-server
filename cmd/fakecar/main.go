// Fake car for the local stand. It speaks MQTT with its own certificate and
// stays connected so a pair code can be claimed without the vehicle.
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"os"
	"sync"
	"time"

	"q05/internal/protocol"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9961", "mqtt address")
	caPath := flag.String("ca", "certs/ca.crt", "CA that signed the server")
	certPath := flag.String("cert", "certs/stand-car.crt", "stand client certificate")
	keyPath := flag.String("key", "certs/stand-car.key", "stand client key")
	did := flag.String("did", "stand-1", "device id of this stand car")
	vin := flag.String("vin", "LS4STAND0EMUL001", "vin reported at login")
	name := flag.String("server-name", "192.168.100.110", "name on the broker certificate")
	flag.Parse()

	if err := ensureCert(*certPath, *keyPath); err != nil {
		log.Fatal(err)
	}
	fp, err := fileFP(*certPath)
	if err != nil {
		log.Fatal(err)
	}
	cert, err := tls.LoadX509KeyPair(*certPath, *keyPath)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(fp)
	for {
		err = runCar(*addr, *caPath, *certPath, *keyPath, *name, *did, *vin, cert)
		if err != nil {
			log.Printf("stand: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
	}
}

func runCar(addr, caPath, _, _, serverName, did, vin string, cert tls.Certificate) error {
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return fmt.Errorf("ca")
	}
	conn, err := tls.Dial("tcp", addr, &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		ServerName:   serverName,
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		return err
	}
	defer conn.Close()
	var write sync.Mutex
	send := func(typ, flags byte, body []byte) error {
		write.Lock()
		defer write.Unlock()
		return writePacket(conn, typ, flags, body)
	}
	if err := send(1, 0, connectBody("stand-car")); err != nil {
		return err
	}
	br := bufio.NewReader(conn)
	if err := expect(br, 2); err != nil {
		return err
	}
	sub := []byte{0x00, 0x01, 0x00}
	sub = appendMQTTString(sub, "login/down")
	sub = append(sub, 1)
	sub = appendMQTTString(sub, "$vdp/40001")
	sub = append(sub, 1)
	if err := send(8, 2, sub); err != nil {
		return err
	}
	if err := expect(br, 9); err != nil {
		return err
	}
	login, _ := json.Marshal(map[string]any{
		"did": did, "r": "stand-login", "v": "2.0.0", "mt": "loginout", "e": 0, "z": "unzip",
		"b": map[string]any{"model": "b216", "vin": vin},
	})
	if err := send(3, 0, publishBody("login/up", login)); err != nil {
		return err
	}
	key, err := waitSessionKey(conn, br, send)
	if err != nil {
		return err
	}
	plain := []byte(`[{"service_code":"BDC_Service","params":{"soc":61,"remainedPowerMile":240,"totalOdometer":10}}]`)
	enc, err := protocol.Encrypt(plain, key, "stand-tel")
	if err != nil {
		return err
	}
	tel, _ := json.Marshal(map[string]any{
		"did": did, "r": "stand-tel", "v": "2.0.0", "mt": "properties", "e": 1, "z": "unzip", "sers": enc,
	})
	if err := send(3, 0, publishBody("properties/up", tel)); err != nil {
		return err
	}
	log.Printf("stand car online")
	go func() {
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for range tick.C {
			if err := send(12, 0, nil); err != nil {
				return
			}
		}
	}()
	for {
		typ, flags, body, err := readPacket(br)
		if err != nil {
			return err
		}
		if typ == 3 && flags&0x06 != 0 {
			if len(body) >= 2 {
				_ = send(4, 0, []byte{0x00, 0x00})
			}
		}
		if typ != 3 {
			continue
		}
		payload := publishPayload(body, flags&0x06 != 0)
		var msg protocol.Message
		if json.Unmarshal(payload, &msg) != nil {
			continue
		}
		enc, ok := msg.Cipher()
		if !ok {
			continue
		}
		got, err := protocol.Decrypt(enc, key, msg.R, msg.Z)
		if err != nil {
			log.Printf("command decrypt: %v", err)
			continue
		}
		log.Printf("command %s", got)
	}
}

func waitSessionKey(conn net.Conn, br *bufio.Reader, send func(byte, byte, []byte) error) (string, error) {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer conn.SetReadDeadline(time.Time{})
	for {
		typ, flags, body, err := readPacket(br)
		if err != nil {
			return "", err
		}
		if typ == 3 && flags&0x06 != 0 {
			_ = send(4, 0, []byte{0x00, 0x00})
		}
		if typ != 3 {
			continue
		}
		var msg struct {
			Sers []struct {
				Data struct {
					SessionKey string `json:"sessionKey"`
				} `json:"data"`
			} `json:"sers"`
		}
		if json.Unmarshal(publishPayload(body, flags&0x06 != 0), &msg) != nil || len(msg.Sers) == 0 {
			continue
		}
		if len(msg.Sers[0].Data.SessionKey) == 24 {
			return msg.Sers[0].Data.SessionKey, nil
		}
	}
}

func connectBody(id string) []byte {
	body := appendMQTTString(nil, "MQTT")
	body = append(body, 5, 0x02, 0x00, 60, 0x00)
	return appendMQTTString(body, id)
}

func publishBody(topic string, payload []byte) []byte {
	body := appendMQTTString(nil, topic)
	body = append(body, 0x00)
	return append(body, payload...)
}

func publishPayload(body []byte, qos bool) []byte {
	_, rest, err := mqttString(body)
	if err != nil {
		return nil
	}
	if qos {
		if len(rest) < 2 {
			return nil
		}
		rest = rest[2:]
	}
	if len(rest) == 0 {
		return nil
	}
	return rest[1:]
}

func expect(br *bufio.Reader, want byte) error {
	typ, _, _, err := readPacket(br)
	if err != nil {
		return err
	}
	if typ != want {
		return fmt.Errorf("packet %d, wanted %d", typ, want)
	}
	return nil
}

func ensureCert(certPath, keyPath string) error {
	if _, err := os.Stat(certPath); err == nil {
		return nil
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "q05-stand-car"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(3650 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	if err := writePEM(certPath, "CERTIFICATE", der); err != nil {
		return err
	}
	return writePEM(keyPath, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))
}

func writePEM(path, kind string, der []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return pem.Encode(f, &pem.Block{Type: kind, Bytes: der})
}

func fileFP(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return "", fmt.Errorf("no certificate")
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:]), nil
}

func readPacket(r *bufio.Reader) (byte, byte, []byte, error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, err
	}
	mul := 1
	remain := 0
	for i := 0; i < 4; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, 0, nil, err
		}
		remain += int(b&0x7f) * mul
		if b&0x80 == 0 {
			break
		}
		mul *= 128
		if i == 3 {
			return 0, 0, nil, fmt.Errorf("bad remaining length")
		}
	}
	body := make([]byte, remain)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, 0, nil, err
	}
	return first >> 4, first & 0x0f, body, nil
}

func writePacket(w io.Writer, typ, flags byte, body []byte) error {
	header := []byte{typ<<4 | flags}
	n := len(body)
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		header = append(header, b)
		if n == 0 {
			break
		}
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

func appendMQTTString(dst []byte, s string) []byte {
	dst = append(dst, byte(len(s)>>8), byte(len(s)))
	return append(dst, s...)
}

func mqttString(b []byte) (string, []byte, error) {
	if len(b) < 2 {
		return "", nil, fmt.Errorf("short")
	}
	n := int(b[0])<<8 | int(b[1])
	if len(b) < 2+n {
		return "", nil, fmt.Errorf("overrun")
	}
	return string(b[2 : 2+n]), b[2+n:], nil
}
