package webapp

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"math/big"
)

// ParsePubKey decodes a browser-exported ECDSA P-256 SPKI public key (base64).
func ParsePubKey(spkiB64 string) (*ecdsa.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(spkiB64)
	if err != nil {
		return nil, ErrDenied
	}
	pub, err := x509.ParsePKIXPublicKey(raw)
	if err != nil {
		return nil, ErrDenied
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, ErrDenied
	}
	return ec, nil
}

// VerifyChallenge checks a WebCrypto ECDSA P-1363 signature over the challenge.
func VerifyChallenge(pub *ecdsa.PublicKey, challenge, sigB64 string) bool {
	if pub == nil || challenge == "" || sigB64 == "" {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != 64 {
		return false
	}
	sum := sha256.Sum256([]byte(challenge))
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	return ecdsa.Verify(pub, sum[:], r, s)
}
