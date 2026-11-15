package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMQTTPresentsTheUpstreamCertificate(t *testing.T) {
	dir := t.TempDir()
	ca, caKey := newCA(t)
	writePair(t, dir, "link", ca, caKey, []net.IP{net.ParseIP("127.0.0.1")}, x509.ExtKeyUsageServerAuth)
	writePair(t, dir, "car", ca, caKey, nil, x509.ExtKeyUsageClientAuth)
	writeCert(t, filepath.Join(dir, "ca.crt"), ca.Raw)

	backendCert, backendKey := mintPair(t, ca, caKey, []net.IP{net.ParseIP("127.0.0.1")}, x509.ExtKeyUsageServerAuth)
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	backend := tls.NewListener(mustListen(t), &tls.Config{
		Certificates: []tls.Certificate{mustPair(t, backendCert, backendKey)},
		ClientAuth:   tls.RequireAnyClientCert,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"q05-commands", "q05-data"},
	})
	defer backend.Close()
	got := make(chan string, 1)
	go func() {
		conn, err := backend.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4)
		_, _ = io.ReadFull(conn, buf)
		_, _ = conn.Write([]byte("pong"))
		got <- string(buf)
	}()

	serverCfg, err := listenerTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", serverCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	clientCfg, err := upstreamTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		bridgeUpstream(forward{name: "mqtt", dial: backend.Addr().String(), protocol: "q05-data"}, clientCfg, conn)
	}()

	conn, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "pong" || <-got != "ping" {
		t.Fatalf("%q", buf)
	}
}

func TestPlainDataListenerUsesTLSUpstream(t *testing.T) {
	dir := t.TempDir()
	ca, caKey := newCA(t)
	writePair(t, dir, "car", ca, caKey, nil, x509.ExtKeyUsageClientAuth)
	writeCert(t, filepath.Join(dir, "ca.crt"), ca.Raw)
	cert, key := mintPair(t, ca, caKey, nil, x509.ExtKeyUsageServerAuth)
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	backend := tls.NewListener(mustListen(t), &tls.Config{
		Certificates: []tls.Certificate{mustPair(t, cert, key)},
		ClientAuth:   tls.RequireAndVerifyClientCert, ClientCAs: pool,
		MinVersion: tls.VersionTLS12, NextProtos: []string{"q05-data"},
	})
	defer backend.Close()
	result := make(chan error, 1)
	go func() {
		conn, err := backend.Accept()
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, 4)
		if _, err = io.ReadFull(conn, buf); err == nil && string(buf) == "ping" {
			_, err = conn.Write([]byte("pong"))
		} else if err == nil {
			err = io.ErrUnexpectedEOF
		}
		result <- err
	}()
	job := forward{name: "mqtt-data", listen: "127.0.0.1:0", dial: backend.Addr().String(), protocol: "q05-data", plain: true}
	ln, err := mqttListener(dir, job)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg, err := upstreamTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		if conn, err := ln.Accept(); err == nil {
			bridgeUpstream(job, cfg, conn)
		}
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "pong" {
		t.Fatalf("response %q", buf)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func TestBridgeRejectsServerWithoutALPN(t *testing.T) {
	dir := t.TempDir()
	ca, caKey := newCA(t)
	writePair(t, dir, "car", ca, caKey, nil, x509.ExtKeyUsageClientAuth)
	writeCert(t, filepath.Join(dir, "ca.crt"), ca.Raw)
	cert, key := mintPair(t, ca, caKey, nil, x509.ExtKeyUsageServerAuth)
	backend := tls.NewListener(mustListen(t), &tls.Config{Certificates: []tls.Certificate{mustPair(t, cert, key)}})
	defer backend.Close()
	result := make(chan int, 1)
	go func() {
		conn, err := backend.Accept()
		if err != nil {
			result <- -1
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		buf := make([]byte, 1)
		n, _ := conn.Read(buf)
		result <- n
	}()
	cfg, err := upstreamTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	local, peer := net.Pipe()
	defer peer.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		bridgeUpstream(forward{name: "mqtt", dial: backend.Addr().String(), protocol: "q05-data"}, cfg, local)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("bridge did not reject server")
	}
	if n := <-result; n != 0 {
		t.Fatalf("forwarded %d bytes", n)
	}
}

func mustListen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func mustPair(t *testing.T, certDER []byte, key *rsa.PrivateKey) tls.Certificate {
	t.Helper()
	pair, err := tls.X509KeyPair(pemEncode("CERTIFICATE", certDER), pemEncode("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key)))
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

func newCA(t *testing.T) (*x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "q05-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func writePair(t *testing.T, dir, name string, ca *x509.Certificate, caKey *rsa.PrivateKey, ips []net.IP, use x509.ExtKeyUsage) {
	t.Helper()
	der, key := mintPair(t, ca, caKey, ips, use)
	writeCert(t, filepath.Join(dir, name+".crt"), der)
	if err := os.WriteFile(filepath.Join(dir, name+".key"), pemEncode("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key)), 0600); err != nil {
		t.Fatal(err)
	}
}

func writeCert(t *testing.T, path string, der []byte) {
	t.Helper()
	if err := os.WriteFile(path, pemEncode("CERTIFICATE", der), 0644); err != nil {
		t.Fatal(err)
	}
}

func mintPair(t *testing.T, ca *x509.Certificate, caKey *rsa.PrivateKey, ips []net.IP, use x509.ExtKeyUsage) ([]byte, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{use},
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return der, key
}

func pemEncode(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}
