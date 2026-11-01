package maxbot

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestRootFingerprint(t *testing.T) {
	cert, err := rootCertificate()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(cert.Raw)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), rootFingerprint) {
		t.Fatalf("%X", sum)
	}
	if cert.Subject.CommonName != "Russian Trusted Root CA" {
		t.Fatalf("%s", cert.Subject)
	}
}
