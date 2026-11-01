// Emulated head unit for the phone app. It accepts the same SSH session the
// installer uses (root, empty password) and answers install, fingerprint and
// restore without a board on 192.168.100.1.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:2222", "ssh listen address")
	certPath := flag.String("cert", "certs/stand-car.crt", "client certificate whose fingerprint the board reports")
	flag.Parse()

	fp, err := certFingerprint(*certPath)
	if err != nil {
		log.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		log.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		NoClientAuth: true,
		PasswordCallback: func(meta ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if meta.User() == "root" {
				return nil, nil
			}
			return nil, errors.New("denied")
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(fp)
	log.Printf("tbox ssh %s", ln.Addr())
	board := &board{fp: fp}
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			continue
		}
		go board.serve(conn, cfg)
	}
}

type board struct {
	mu        sync.Mutex
	fp        string
	installed bool
	files     map[string][]byte
}

func (b *board) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	sc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		log.Printf("handshake: %v", err)
		return
	}
	defer sc.Close()
	go ssh.DiscardRequests(reqs)
	for ch := range chans {
		if ch.ChannelType() != "session" {
			_ = ch.Reject(ssh.UnknownChannelType, "unknown")
			continue
		}
		channel, reqs, err := ch.Accept()
		if err != nil {
			log.Printf("channel: %v", err)
			continue
		}
		go b.session(channel, reqs)
	}
}

func (b *board) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	for req := range reqs {
		if req.Type != "exec" {
			_ = req.Reply(false, nil)
			continue
		}
		var body struct{ Command string }
		if err := ssh.Unmarshal(req.Payload, &body); err != nil {
			_ = req.Reply(false, nil)
			return
		}
		_ = req.Reply(true, nil)
		code := b.exec(body.Command, ch, ch)
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{uint32(code)}))
		return
	}
}

func (b *board) exec(command string, stdin io.Reader, stdout io.Writer) int {
	switch {
	case strings.Contains(command, "base64 -d >"):
		return b.upload(command, stdin, stdout)
	case strings.Contains(command, "q05-link install"):
		b.mu.Lock()
		b.installed = true
		b.mu.Unlock()
		log.Printf("install")
		fmt.Fprintln(stdout, "cloud client was not running")
		fmt.Fprintln(stdout, "installed")
		return 0
	case strings.Contains(command, "q05-link fingerprint"):
		fmt.Fprintln(stdout, b.fp)
		return 0
	case strings.Contains(command, "q05-link restore"):
		log.Printf("restore")
		fmt.Fprintln(stdout, "cloud client was not running")
		fmt.Fprintln(stdout, "restored")
		return 0
	default:
		fmt.Fprintf(stdout, "unknown command\n")
		log.Printf("unknown command")
		return 127
	}
}

func (b *board) upload(command string, stdin io.Reader, stdout io.Writer) int {
	path := ""
	if i := strings.LastIndex(command, ">"); i >= 0 {
		path = strings.TrimSpace(command[i+1:])
	}
	if path == "" || strings.Contains(path, "..") {
		fmt.Fprintln(stdout, "bad path")
		return 1
	}
	raw, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintln(stdout, "read failed")
		return 1
	}
	raw = bytes.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	decoded := make([]byte, base64.StdEncoding.DecodedLen(len(raw)))
	n, err := base64.StdEncoding.Decode(decoded, raw)
	if err != nil {
		fmt.Fprintln(stdout, "bad upload")
		return 1
	}
	b.mu.Lock()
	if b.files == nil {
		b.files = map[string][]byte{}
	}
	b.files[path] = append([]byte(nil), decoded[:n]...)
	b.mu.Unlock()
	log.Printf("upload %s (%d bytes)", path, n)
	return 0
}

func certFingerprint(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	rest := raw
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return "", errors.New("no certificate")
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		sum := sha256.Sum256(block.Bytes)
		return hex.EncodeToString(sum[:]), nil
	}
}
