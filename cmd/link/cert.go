package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
)

func clientFingerprint() (string, error) {
	if raw, err := os.ReadFile(filepath.Join(defaultDir, "car.crt")); err == nil {
		return fingerprintPEM(raw)
	}
	pass, err := redisPassword("/usr/bin/redis.conf")
	if err != nil {
		return "", err
	}
	c, err := dialRedis("127.0.0.1:6379", pass)
	if err != nil {
		return "", err
	}
	defer c.Close()
	val, err := c.call("GET", "TEST_CLIENT_CERT")
	if err != nil {
		return "", err
	}
	if val == "" {
		val, err = c.call("GET", "CLIENT_CERT")
		if err != nil {
			return "", err
		}
	}
	if val == "" {
		return "", fmt.Errorf("client certificate is empty")
	}
	return fingerprintPEM([]byte(val))
}

func fingerprintPEM(raw []byte) (string, error) {
	rest := raw
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return "", fmt.Errorf("no certificate")
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		sum := sha256.Sum256(block.Bytes)
		return hex.EncodeToString(sum[:]), nil
	}
}
