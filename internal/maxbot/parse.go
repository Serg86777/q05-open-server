package maxbot

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
)

func parseRoot(pemBytes []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("сертификат Минцифры")
	}
	return x509.ParseCertificate(block.Bytes)
}
