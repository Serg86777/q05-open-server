package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"q05/internal/issue"
)

// ensureIssued fetches the board certificate and the local listener certificate
// once. A key that is already on disk is kept, so a second run does not change
// the fingerprint.
func ensureIssued(dir string, cfg conf) error {
	if cfg.IssuePort == 0 {
		cfg.IssuePort = 8443
	}
	if err := ensureOne(dir, cfg, "car", "client"); err != nil {
		return err
	}
	return ensureOne(dir, cfg, "link", "link")
}

func ensureOne(dir string, cfg conf, name, use string) error {
	certPath := filepath.Join(dir, name+".crt")
	keyPath := filepath.Join(dir, name+".key")
	if fileExists(certPath) && fileExists(keyPath) {
		return nil
	}
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return err
	}
	csr, err := issue.NewCSR(key)
	if err != nil {
		return err
	}
	cert, err := requestCert(dir, cfg, use, csr)
	if err != nil {
		return err
	}
	return os.WriteFile(certPath, cert, 0644)
}

func loadOrCreateKey(path string) (*rsa.PrivateKey, error) {
	if raw, err := os.ReadFile(path); err == nil {
		block, _ := pem.Decode(raw)
		if block == nil {
			return nil, fmt.Errorf("%s is not a key", filepath.Base(path))
		}
		key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		return key, nil
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		return nil, err
	}
	return key, nil
}

func requestCert(dir string, cfg conf, use string, csr []byte) ([]byte, error) {
	caPEM, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		return nil, err
	}
	tlsCfg, err := trustServer(caPEM)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(issue.Request{Board: issue.Gate, CSR: string(csr), Use: use})
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("https://%s:%d/v1/issue", cfg.Host, cfg.IssuePort)
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: tlsCfg}}
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<15))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("issue %s: %d", use, resp.StatusCode)
	}
	var out issue.Response
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(out.Cert))
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("issue %s: no certificate", use)
	}
	return []byte(out.Cert), nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
