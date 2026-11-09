package config

import (
	"testing"

	"q05/internal/issue"
)

func TestBuildDefaultsAndConfigPrecedence(t *testing.T) {
	oldHost, oldGate := BuildHost, issue.Gate
	BuildHost, issue.Gate = "build.example", "build-gate"
	t.Cleanup(func() { BuildHost, issue.Gate = oldHost, oldGate })
	defaults := Config{}
	FillIssue(&defaults)
	if defaults.PublicURL != "https://build.example" || defaults.IssueGate != "build-gate" {
		t.Fatalf("build defaults: %+v", defaults)
	}
	explicit := Config{PublicURL: "https://override.example/path", IssueGate: "override-gate"}
	FillIssue(&explicit)
	if explicit.PublicURL != "https://override.example/path" || explicit.IssueGate != "override-gate" {
		t.Fatalf("config overrides: %+v", explicit)
	}
}
