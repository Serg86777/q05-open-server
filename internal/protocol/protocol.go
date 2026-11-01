// Package protocol is the car frame and its cipher. It does not open sockets.
package protocol

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// LoginOK is the msg string the car compares after login. The bytes are 登陆成功.
const LoginOK = "\u767b\u9646\u6210\u529f"

type frame struct {
	Did  string `json:"did"`
	R    string `json:"r"`
	V    string `json:"v"`
	Mt   string `json:"mt"`
	E    int    `json:"e"`
	Z    string `json:"z"`
	Sers any    `json:"sers"`
}

type loginService struct {
	Msg  string    `json:"msg"`
	Data loginData `json:"data"`
}

type loginData struct {
	SessionKey string `json:"sessionKey"`
}

// Message is one MQTT JSON payload from the car.
type Message struct {
	Did  string          `json:"did"`
	R    string          `json:"r"`
	Mt   string          `json:"mt"`
	Z    string          `json:"z"`
	Sers json.RawMessage `json:"sers"`
	// Rs is the ciphertext on a command result. The car does not put that body in sers.
	Rs json.RawMessage `json:"rs"`
	// B is the login object. It carries the VIN, so callers must not log it.
	B json.RawMessage `json:"b"`
}

func NewSessionKey() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func LoginReply(did, reqID, sessionKey string) ([]byte, error) {
	if len(sessionKey) != 24 {
		return nil, fmt.Errorf("session key length %d", len(sessionKey))
	}
	if reqID == "" {
		reqID = "login"
	}
	msg := frame{
		Did:  did,
		R:    reqID,
		V:    "2.0.0",
		Mt:   "loginout",
		E:    0,
		Z:    "unzip",
		Sers: []loginService{{Msg: LoginOK, Data: loginData{SessionKey: sessionKey}}},
	}
	return json.Marshal(msg)
}

// CommandFrame wraps an already encrypted sers string. The car decrypts that
// string in place and then reads sers[0].command_code, so the plaintext must
// be the array itself.
func CommandFrame(did, reqID, ciphertext string) ([]byte, error) {
	msg := frame{
		Did:  did,
		R:    reqID,
		V:    "2.0.0",
		Mt:   "commands",
		E:    1,
		Z:    "unzip",
		Sers: ciphertext,
	}
	return json.Marshal(msg)
}

func Encrypt(plain []byte, sessionKey, ivSource string) (string, error) {
	raw, err := crypt(plain, sessionKey, ivSource, true)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func Decrypt(b64, sessionKey, ivSource, zip string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	plain, err := crypt(raw, sessionKey, ivSource, false)
	if err != nil {
		return nil, err
	}
	if zip == "gzip" {
		return gunzip(plain)
	}
	return plain, nil
}

func (m Message) Login() bool {
	return m.Mt == "loginout"
}

func (m Message) Cipher() (string, bool) {
	for _, raw := range []json.RawMessage{m.Sers, m.Rs} {
		if len(raw) == 0 || raw[0] != '"' {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) != nil || s == "" {
			continue
		}
		return s, true
	}
	return "", false
}

func crypt(in []byte, sessionKey, ivSource string, encrypt bool) ([]byte, error) {
	if len(sessionKey) != 24 {
		return nil, fmt.Errorf("session key length %d", len(sessionKey))
	}
	block, err := aes.NewCipher([]byte(sessionKey))
	if err != nil {
		return nil, err
	}
	iv := md5.Sum([]byte(ivSource))
	if encrypt {
		in = pkcs7Pad(in, aes.BlockSize)
		out := make([]byte, len(in))
		cipher.NewCBCEncrypter(block, iv[:]).CryptBlocks(out, in)
		return out, nil
	}
	if len(in) == 0 || len(in)%aes.BlockSize != 0 {
		return nil, errors.New("ciphertext length")
	}
	out := make([]byte, len(in))
	cipher.NewCBCDecrypter(block, iv[:]).CryptBlocks(out, in)
	return pkcs7Unpad(out, aes.BlockSize)
}

func pkcs7Pad(b []byte, n int) []byte {
	pad := n - len(b)%n
	return append(b, bytes.Repeat([]byte{byte(pad)}, pad)...)
}

func pkcs7Unpad(b []byte, n int) ([]byte, error) {
	if len(b) == 0 || len(b)%n != 0 {
		return nil, errors.New("bad padding")
	}
	pad := int(b[len(b)-1])
	if pad == 0 || pad > n || pad > len(b) {
		return nil, errors.New("bad padding")
	}
	for _, c := range b[len(b)-pad:] {
		if int(c) != pad {
			return nil, errors.New("bad padding")
		}
	}
	return b[:len(b)-pad], nil
}

func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
