package main

import (
	"crypto/tls"
	"log"
	"net/http"
	"os"

	"q05/internal/config"
	"q05/internal/issue"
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
	ln, err := tls.Listen("tcp", cfg.IssueListen, &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		log.Printf("issue off: %v", err)
		return
	}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/issue", issue.Handler(cfg.IssueGate, ca, key))
	log.Printf("issue %s", cfg.IssueListen)
	go func() {
		if err := http.Serve(ln, mux); err != nil {
			log.Printf("issue: %v", err)
		}
	}()
}
