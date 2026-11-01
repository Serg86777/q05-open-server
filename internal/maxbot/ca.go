package maxbot

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

//go:embed russian_trusted_root_ca.pem
var rootCAPEM []byte

// Russian Trusted Root CA, SHA-256 of the certificate DER.
const rootFingerprint = "D26D2D0231B7C39F92CC738512BA54103519E4405D68B5BD703E9788CA8ECF31"

func trustedClient() (*http.Client, error) {
	block, err := rootCertificate()
	if err != nil {
		return nil, err
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	pool.AddCert(block)
	return &http.Client{
		Timeout: 90 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:    pool,
				MinVersion: tls.VersionTLS12,
			},
		},
	}, nil
}

func rootCertificate() (*x509.Certificate, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(rootCAPEM) {
		return nil, errors.New("сертификат Минцифры")
	}
	// Parse again so the fingerprint is of this exact file, not of a name in the pool.
	cert, err := parseRoot(rootCAPEM)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(cert.Raw)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), rootFingerprint) {
		return nil, errors.New("отпечаток сертификата Минцифры не совпал")
	}
	return cert, nil
}
