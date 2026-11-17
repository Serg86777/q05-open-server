package main

import (
	"crypto/tls"
	"crypto/x509"
	"log"
	"net/http"
	"os"

	"q05/internal/config"
	"q05/internal/issue"
	"q05/internal/token"
)

func startIssue(cfg config.Config, serverCert tls.Certificate) {
	certPEM, err := os.ReadFile(cfg.CACert)
	if err != nil {
		log.Printf("issue off: %v", err)
		return
	}
	keyPEM, err := os.ReadFile(cfg.CAKey)
	if err != nil {
		log.Printf("issue off: %v", err)
		return
	}
	ca, key, err := issue.ParseCA(certPEM, keyPEM)
	if err != nil {
		log.Printf("issue off: %v", err)
		return
	}
	clientCAs := x509.NewCertPool()
	if !clientCAs.AppendCertsFromPEM(certPEM) {
		log.Printf("issue off: invalid CA certificate")
		return
	}
	ln, err := tls.Listen("tcp", cfg.IssueListen, &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		MinVersion:   tls.VersionTLS12,
		ClientCAs:    clientCAs,
		ClientAuth:   tls.VerifyClientCertIfGiven,
	})
	if err != nil {
		log.Printf("issue off: %v", err)
		return
	}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/issue", issue.Handler(cfg.IssueGate, ca, key))
	mux.Handle("/v1/getCanSetting", requireClientCertificate(token.CanSettingHandler("bigdatasettings")))
	log.Printf("issue %s", cfg.IssueListen)
	go func() {
		if err := http.Serve(ln, mux); err != nil {
			log.Printf("issue: %v", err)
		}
	}()
}

func requireClientCertificate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
			http.Error(w, "client certificate required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
