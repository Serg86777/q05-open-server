package config

import (
	"encoding/json"
	"os"
	"strings"

	"q05/internal/issue"
)

// BuildHost is set by the server build and used when public_url is omitted.
var BuildHost string

type Config struct {
	PushPublic        string   `json:"push_public"`
	PushPrivate       string   `json:"push_private"`
	Listen            string   `json:"listen"`
	HTTP              string   `json:"http"`
	ServerCert        string   `json:"server_cert"`
	ServerKey         string   `json:"server_key"`
	ClientCA          string   `json:"client_ca"`
	AllowFingerprints []string `json:"allow_fingerprints"`
	CommandTopic      string   `json:"command_topic"`
	TokenListen       string   `json:"token_listen"`
	BrokerURL         string   `json:"broker_url"`
	BrokerPort        string   `json:"broker_port"`
	DatabaseURL       string   `json:"database_url"`
	PublicURL         string   `json:"public_url"`
	BotToken          string   `json:"bot_token"` // secret for /v1 calls, not the MAX token
	MaxToken          string   `json:"max_token"` // MAX platform token
	TelegramToken     string   `json:"telegram_token"`
	TelegramBot       string   `json:"telegram_bot"`
	MaxBot            string   `json:"max_bot"` // username, until MAX answers with the current one
	CACert            string   `json:"ca_cert"`
	CAKey             string   `json:"ca_key"`
	IssueListen       string   `json:"issue_listen"`
	IssueGate         string   `json:"issue_gate"`
}

func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	err = json.Unmarshal(b, &cfg)
	return cfg, err
}

// ApplyRuntimeEnv lets the container listen on all interfaces and reach the
// database by its compose name without rewriting the secret config file.
func ApplyRuntimeEnv(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("Q05_HTTP")); v != "" {
		cfg.HTTP = v
	}
	if v := strings.TrimSpace(os.Getenv("Q05_DATABASE_URL")); v != "" {
		cfg.DatabaseURL = v
	}
}

func FillIssue(cfg *Config) {
	if strings.TrimSpace(cfg.PublicURL) == "" && BuildHost != "" {
		cfg.PublicURL = "https://" + BuildHost
	}
	if cfg.CACert == "" {
		cfg.CACert = "certs/ca.crt"
	}
	if cfg.CAKey == "" {
		cfg.CAKey = "certs/ca.key"
	}
	if cfg.IssueListen == "" {
		cfg.IssueListen = ":8443"
	}
	if cfg.IssueGate == "" {
		cfg.IssueGate = issue.Gate
	}
}

func (c Config) Allows(fp string) bool {
	if len(c.AllowFingerprints) == 0 {
		return false
	}
	for _, allowed := range c.AllowFingerprints {
		if allowed == fp {
			return true
		}
	}
	return false
}
