package config

import "testing"

func TestApplyRuntimeEnvOverridesFile(t *testing.T) {
	t.Setenv("Q05_HTTP", "0.0.0.0:9962")
	t.Setenv("Q05_DATABASE_URL", "postgres://db:5432/q05")
	cfg := Config{HTTP: "127.0.0.1:9962", DatabaseURL: "postgres://127.0.0.1:5432/q05"}
	ApplyRuntimeEnv(&cfg)
	if cfg.HTTP != "0.0.0.0:9962" || cfg.DatabaseURL != "postgres://db:5432/q05" {
		t.Fatalf("%+v", cfg)
	}
}

func TestApplyRuntimeEnvKeepsFile(t *testing.T) {
	t.Setenv("Q05_HTTP", "")
	t.Setenv("Q05_DATABASE_URL", "  ")
	cfg := Config{HTTP: "127.0.0.1:9962", DatabaseURL: "postgres://127.0.0.1:5432/q05"}
	ApplyRuntimeEnv(&cfg)
	if cfg.HTTP != "127.0.0.1:9962" || cfg.DatabaseURL != "postgres://127.0.0.1:5432/q05" {
		t.Fatalf("%+v", cfg)
	}
}
