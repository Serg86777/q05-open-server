package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirewallLifecycle(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "iptables")
	script := `#!/bin/sh
set -eu
state="$FIREWALL_TEST_STATE"
case "$1" in
-C) grep -Fxq "$4" "$state" ;;
-I) echo "$5" >> "$state" ;;
-D) grep -Fxv "$4" "$state" > "$state.tmp" || true; mv "$state.tmp" "$state" ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "rules")
	if err := os.WriteFile(state, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIREWALL_TEST_STATE", state)
	if err := startupFirewall(dir); err != nil {
		t.Fatal(err)
	}
	if err := startupFirewall(dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Fields(string(b))) != 2 {
		t.Fatalf("expected two rules: %q", b)
	}
	if err := setFirewall(dir, "disable"); err != nil {
		t.Fatal(err)
	}
	if err := startupFirewall(dir); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(state)
	if err != nil || len(b) != 0 {
		t.Fatalf("rules after disable: %q, %v", b, err)
	}
	if err := setFirewall(dir, "enable"); err != nil {
		t.Fatal(err)
	}
	if err := setFirewall(dir, "remove"); err != nil {
		t.Fatal(err)
	}
	if err := startupFirewall(dir); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(state)
	if err != nil || len(strings.Fields(string(b))) != 2 {
		t.Fatalf("rules after restart: %q, %v", b, err)
	}
}
