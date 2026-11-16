package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// []string{"172.16.13.0/24", "172.16.11.0/24"}
var firewallSubnets = []string{"172.16.11.26/32"}

func firewallDisabledPath(dir string) string { return filepath.Join(dir, "firewall.disabled") }

func firewallRule(action, subnet string) (bool, error) {
	args := []string{action, "FORWARD"}
	if action == "-I" {
		args = append(args, "1")
	}
	args = append(args, "-s", subnet, "-o", "ccmni+", "-j", "DROP")
	out, err := exec.Command("iptables", args...).CombinedOutput()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	diagnostic := strings.TrimSpace(string(out))
	if action == "-C" && errors.As(err, &exit) && exit.ExitCode() == 1 &&
		(diagnostic == "" || diagnostic == "iptables: Bad rule (does a matching rule exist in that chain?).") {
		return false, nil
	}
	return false, fmt.Errorf("iptables %s %s: %w: %s", action, subnet, err, strings.TrimSpace(string(out)))
}

func ensureFirewall() error {
	for _, subnet := range firewallSubnets {
		exists, err := firewallRule("-C", subnet)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := firewallRule("-I", subnet); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeFirewall() error {
	for _, subnet := range firewallSubnets {
		for {
			exists, err := firewallRule("-C", subnet)
			if err != nil {
				return err
			}
			if !exists {
				break
			}
			if _, err := firewallRule("-D", subnet); err != nil {
				return err
			}
		}
	}
	return nil
}

func startupFirewall(dir string) error {
	_, err := os.Stat(firewallDisabledPath(dir))
	if err == nil {
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	return ensureFirewall()
}

func setFirewall(dir, action string) error {
	switch action {
	case "enable":
		if err := ensureFirewall(); err != nil {
			return err
		}
		if err := os.Remove(firewallDisabledPath(dir)); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Println("Правила включены; автодобавление включено")
	case "disable":
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		if err := os.WriteFile(firewallDisabledPath(dir), []byte("disabled\n"), 0600); err != nil {
			return err
		}
		if err := removeFirewall(); err != nil {
			return err
		}
		fmt.Println("Правила удалены; автодобавление выключено")
	case "remove":
		if err := removeFirewall(); err != nil {
			return err
		}
		fmt.Println("Правила удалены")
	default:
		return fmt.Errorf("use firewall --enable, --disable or --remove")
	}
	return nil
}
