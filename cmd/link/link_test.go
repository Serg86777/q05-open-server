package main

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"os"
)

func TestConfRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := conf{Host: "car.example", TokenPort: 8000, MQTTPort: 9961, IssuePort: 8443}
	if err := writeConf(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := readConf(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%+v", got)
	}
}

func TestTokenStaysOnTheBoard(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	caServer := httptest.NewTLSServer(http.NotFoundHandler())
	defer caServer.Close()
	dir := t.TempDir()
	ca, caKey := newCA(t)
	writePair(t, dir, "car", ca, caKey, nil, x509.ExtKeyUsageClientAuth)
	if err := os.WriteFile(filepath.Join(dir, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caServer.Certificate().Raw}), 0644); err != nil {
		t.Fatal(err)
	}
	handler, err := boardToken(dir, conf{}, true)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	resp, err := http.Post("http://"+ln.Addr().String()+"/getConnConf", "application/json", strings.NewReader(`{"b":{"vin":"SECRET"}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || strings.Contains(string(body), "SECRET") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	var parsed struct {
		Data struct {
			Infos []struct {
				Cluster []struct {
					URL  string `json:"brokerUrl"`
					Port string `json:"brokerPort"`
				} `json:"clusterInfos"`
			} `json:"mqttConnectionInfos"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Data.Infos) != 2 || len(parsed.Data.Infos[0].Cluster) != 1 || len(parsed.Data.Infos[1].Cluster) != 1 {
		t.Fatalf("clusters: %+v", parsed.Data.Infos)
	}
	got := parsed.Data.Infos[0].Cluster[0]
	if got.URL != boardBrokerURL || got.Port != boardBrokerPort {
		t.Fatalf("%+v", got)
	}
	data := parsed.Data.Infos[1].Cluster[0]
	if data.URL != "127.0.0.2" || data.Port != "9962" {
		t.Fatalf("data cluster: %+v", data)
	}
	disabled, err := boardToken(dir, conf{}, false)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	disabled.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/getConnConf", nil))
	parsed.Data.Infos = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil || len(parsed.Data.Infos) != 1 {
		t.Fatalf("disabled data clusters: %+v, error: %v", parsed.Data.Infos, err)
	}

	tokenResp, err := http.Post("http://"+ln.Addr().String()+"/getAccessToken", "application/json", strings.NewReader(`{"b":{"vin":"SECRET"}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer tokenResp.Body.Close()
	tokenBody, err := io.ReadAll(tokenResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var access struct {
		Data struct {
			Status string `json:"service_status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(tokenBody, &access); err != nil {
		t.Fatal(err)
	}
	if access.Data.Status != "active" || strings.Contains(string(tokenBody), "SECRET") {
		t.Fatalf("%s", tokenBody)
	}
}

func TestCanSettingProxy(t *testing.T) {
	body := `{"tuid":"test","confTimestamp":"123","forceUpdate":true,"deviceTime":"now","sign":"sig"}`
	dir := t.TempDir()
	ca, caKey := newCA(t)
	writePair(t, dir, "car", ca, caKey, nil, x509.ExtKeyUsageClientAuth)
	writeCert(t, filepath.Join(dir, "ca.crt"), ca.Raw)
	serverCert, serverKey := mintPair(t, ca, caKey, nil, x509.ExtKeyUsageServerAuth)
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
			t.Error("client certificate was not verified")
		}
		got, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/v1/getCanSetting?x=1" || string(got) != body {
			t.Errorf("request: %s %s %s", r.Method, r.URL.RequestURI(), got)
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("<config/>"))
	}))
	upstream.TLS = &tls.Config{Certificates: []tls.Certificate{mustPair(t, serverCert, serverKey)}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	upstream.StartTLS()
	host, portString, err := net.SplitHostPort(upstream.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatal(err)
	}
	h, err := boardToken(dir, conf{Host: host, IssuePort: port}, false)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/getCanSetting?x=1", strings.NewReader(body)))
	if w.Code != http.StatusCreated || w.Body.String() != "<config/>" || w.Header().Get("Content-Type") != "application/xml" {
		t.Fatalf("%d %s %v", w.Code, w.Body.String(), w.Header())
	}
	upstream.Close()
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/getCanSetting", strings.NewReader(body)))
	if w.Code != http.StatusBadGateway {
		t.Fatal(w.Code)
	}
}

func TestBridgeToBackend(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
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
	left, right := net.Pipe()
	go bridge(forward{name: "test", dial: backend.Addr().String()}, right)
	if _, err := left.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(left, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "pong" || <-got != "ping" {
		t.Fatalf("%q", buf)
	}
}

func TestInstallAndRestoreRedis(t *testing.T) {
	srv := fakeRedis(t, map[string]string{
		"ENVIRON":      "produce",
		"ROOT_CERT":    "factory-root",
		"ROOT_CERT_RU": "factory-ru",
		"CLIENT_CERT":  "cert",
		"CLIENT_KEY":   "key",
		"serverHost":   "apngw.changan.com.cn",
		"serverPort":   "9961",
	})
	defer srv.ln.Close()
	dir := t.TempDir()
	if err := installRedis(dir, srv.ln.Addr().String(), "secret", []byte("local-ca")); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	if srv.db["ENVIRON"] != "test" || srv.db["ROOT_CERT"] != "local-ca" || srv.db["ROOT_CERT_RU"] != "local-ca" || srv.db["TEST_ROOT_CERT"] != "local-ca" {
		t.Fatalf("roots %v", srv.db)
	}
	if srv.db["CLIENT_KEY"] != "key" || srv.db["CLIENT_CERT"] != "cert" {
		t.Fatalf("factory client rewritten: %v", srv.db)
	}
	if srv.db["TEST_CLIENT_CERT"] != "cert" || srv.db["TEST_CLIENT_KEY"] != "key" {
		t.Fatalf("test client %v", srv.db)
	}
	srv.mu.Unlock()
	if err := restoreRedis(dir, srv.ln.Addr().String(), "secret"); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.db["ENVIRON"] != "produce" || srv.db["ROOT_CERT"] != "factory-root" || srv.db["ROOT_CERT_RU"] != "factory-ru" {
		t.Fatalf("%v", srv.db)
	}
	if _, ok := srv.db["TEST_CLIENT_KEY"]; ok {
		t.Fatal("test key remained")
	}
	b, err := os.ReadFile(filepath.Join(dir, "stock", "ENVIRON"))
	if err != nil || string(b) != "produce" {
		t.Fatalf("backup %q %v", b, err)
	}
}

func TestPlaceClientKeepsTheOriginal(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "live")
	stock := filepath.Join(dir, "stock", "wttspClient")
	if err := os.WriteFile(live, []byte("factory"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wttspClient"), []byte("marked"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := placeClient(dir, live, stock); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(live, []byte("changed"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wttspClient"), []byte("marked-again"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := placeClient(dir, live, stock); err != nil {
		t.Fatal(err)
	}
	gotLive, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	gotStock, err := os.ReadFile(stock)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotLive) != "marked-again" || string(gotStock) != "factory" {
		t.Fatalf("live %q stock %q", gotLive, gotStock)
	}
}

func TestPasswordSkipsComment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "redis.conf")
	body := "# requirepass foobared\n  requirepass real-secret\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := redisPassword(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "real-secret" {
		t.Fatalf("%q", got)
	}
}

type fake struct {
	ln net.Listener
	mu sync.Mutex
	db map[string]string
}

func fakeRedis(t *testing.T, db map[string]string) *fake {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{ln: ln, db: db}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *fake) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		args, err := readRESP(r)
		if err != nil {
			return
		}
		f.mu.Lock()
		reply := f.exec(args)
		f.mu.Unlock()
		_, _ = conn.Write([]byte(reply))
	}
}

func (f *fake) exec(args []string) string {
	switch strings.ToUpper(args[0]) {
	case "AUTH", "SELECT":
		return "+OK\r\n"
	case "GET":
		val, ok := f.db[args[1]]
		if !ok {
			return "$-1\r\n"
		}
		return bulk(val)
	case "SET":
		f.db[args[1]] = args[2]
		return "+OK\r\n"
	case "DEL":
		delete(f.db, args[1])
		return ":1\r\n"
	default:
		return "-ERR\r\n"
	}
}

func bulk(s string) string {
	return "$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n"
}

func readRESP(r *bufio.Reader) ([]string, error) {
	head, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(head[1:]))
	if err != nil {
		return nil, err
	}
	args := make([]string, n)
	for i := 0; i < n; i++ {
		sizeLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, err := strconv.Atoi(strings.TrimSpace(sizeLine[1:]))
		if err != nil {
			return nil, err
		}
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args[i] = string(buf[:size])
	}
	return args, nil
}
