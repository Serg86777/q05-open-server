// Package issue signs a certificate for one board.
// The board creates the key and sends only a request. The CA key stays here.
package issue

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"time"
)

// Gate is the POST field a board sends. It stops a scanner that only opens the port.
// Change before production. Server issue_gate must match this value
// (or override via config; the board binary always sends this constant).
const Gate = "CHANGE_ME_ISSUE_GATE"

// LinkIPs are the only names a local listener certificate may carry.
var LinkIPs = []net.IP{
	net.IPv4(0, 0, 0, 0),
	net.IPv4(127, 0, 0, 1),
	net.IPv4(192, 168, 100, 110),
}

// Request is the body of POST /v1/issue.
type Request struct {
	Board string `json:"board"`
	CSR   string `json:"csr"`
	Use   string `json:"use"`
}

// Response is the signed certificate and nothing else.
type Response struct {
	Cert string `json:"cert"`
}

// ParseCA reads the CA certificate and its private key.
func ParseCA(certPEM, keyPEM []byte) (*x509.Certificate, crypto.Signer, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, nil, errors.New("ca certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, err
	}
	key, err := parseKey(keyPEM)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func parseKey(raw []byte) (crypto.Signer, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("ca key")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(crypto.Signer)
	if !ok {
		return nil, errors.New("ca key")
	}
	return key, nil
}

// NewCSR builds a request for key. The server chooses the certificate fields.
func NewCSR(key *rsa.PrivateKey) ([]byte, error) {
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), nil
}

// Sign returns a PEM certificate for a verified request.
// use "client" is the certificate the board presents upstream.
// use "link" is the certificate for the board's own localhost listener.
func Sign(ca *x509.Certificate, caKey crypto.Signer, csrPEM []byte, use string) ([]byte, error) {
	block, _ := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return nil, errors.New("csr")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(825 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	switch use {
	case "client":
		sum := sha256.Sum256(csr.RawSubjectPublicKeyInfo)
		tpl.Subject = pkix.Name{CommonName: hex.EncodeToString(sum[:8])}
		tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	case "link":
		tpl.Subject = pkix.Name{CommonName: "q05-link"}
		tpl.KeyUsage |= x509.KeyUsageKeyEncipherment
		tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tpl.IPAddresses = append([]net.IP(nil), LinkIPs...)
	default:
		return nil, errors.New("use")
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca, csr.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// Handler serves POST /v1/issue. A wrong board value answers as if the path did not exist.
func Handler(gate string, ca *x509.Certificate, caKey crypto.Signer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || gate == "" {
			http.NotFound(w, r)
			return
		}
		var body Request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<15)).Decode(&body); err != nil {
			http.Error(w, "заявка", http.StatusBadRequest)
			return
		}
		if subtle.ConstantTimeCompare([]byte(body.Board), []byte(gate)) != 1 {
			http.NotFound(w, r)
			return
		}
		cert, err := Sign(ca, caKey, []byte(body.CSR), body.Use)
		if err != nil {
			http.Error(w, "заявка", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Response{Cert: string(cert)})
	})
}
