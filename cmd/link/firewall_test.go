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
-C) if ! grep -Fxq "$4" "$state"; then echo "iptables: Bad rule (does a matching rule exist in that chain?)." >&2; exit 1; fi ;;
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
	if len(strings.Fields(string(b))) != 1 {
		t.Fatalf("expected one rule: %q", b)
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
	if err != nil || len(strings.Fields(string(b))) != 1 {
		t.Fatalf("rules after restart: %q, %v", b, err)
	}
}

func TestFirewallCheckReportsOtherErrors(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\necho 'iptables: Permission denied' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "iptables"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := firewallRule("-C", firewallSubnets[0]); err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("expected permission error, got %v", err)
	}
}
