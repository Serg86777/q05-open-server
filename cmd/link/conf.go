package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultDir = "/tbox/oemdata/q05"

type conf struct {
	Host      string
	TokenPort int
	MQTTPort  int
	IssuePort int
}

func readConf(dir string) (conf, error) {
	f, err := os.Open(filepath.Join(dir, "link.conf"))
	if err != nil {
		return conf{}, err
	}
	defer f.Close()
	cfg := conf{TokenPort: 8000, MQTTPort: 9961, IssuePort: 8443}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, " ")
		if !ok {
			return conf{}, fmt.Errorf("bad config line")
		}
		switch key {
		case "host":
			cfg.Host = val
		case "token_port":
			cfg.TokenPort, err = strconv.Atoi(val)
		case "mqtt_port":
			cfg.MQTTPort, err = strconv.Atoi(val)
		case "issue_port":
			cfg.IssuePort, err = strconv.Atoi(val)
		}
		if err != nil {
			return conf{}, err
		}
	}
	if cfg.Host == "" {
		return conf{}, fmt.Errorf("host is empty")
	}
	return cfg, sc.Err()
}

func writeConf(dir string, cfg conf) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	body := fmt.Sprintf("host %s\ntoken_port %d\nmqtt_port %d\nissue_port %d\n", cfg.Host, cfg.TokenPort, cfg.MQTTPort, cfg.IssuePort)
	return os.WriteFile(filepath.Join(dir, "link.conf"), []byte(body), 0644)
}
