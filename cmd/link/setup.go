package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const unitName = "q05-link.service"

const unitText = `[Unit]
Description=Q05 localhost forward
After=network-online.target wttbox.service

[Service]
Type=simple
ExecStart=/tbox/oemdata/q05/q05-link run
Restart=always
RestartSec=2
KillMode=process
MemoryMax=32M

[Install]
WantedBy=multi-user.target
`

func install(dir, host string, tokenPort, mqttPort, issuePort int, caPath string) error {
	if host == "" || strings.Contains(host, " ") {
		return fmt.Errorf("host is empty")
	}
	if issuePort == 0 {
		issuePort = 8443
	}
	cfg := conf{Host: host, TokenPort: tokenPort, MQTTPort: mqttPort, IssuePort: issuePort}
	if err := writeConf(dir, cfg); err != nil {
		return err
	}
	ca, err := os.ReadFile(caPath)
	if err != nil {
		return err
	}
	fmt.Println("сохраняю CA")
	if err := os.WriteFile(filepath.Join(dir, "ca.crt"), ca, 0644); err != nil {
		return err
	}
	fmt.Println("выпускаю сертификаты на диск")
	if err := ensureIssued(dir, cfg); err != nil {
		return err
	}
	pass, err := redisPassword("/usr/bin/redis.conf")
	if err != nil {
		return err
	}
	fmt.Println("включаю test mode (ENVIRON + CA в Redis)")
	if err := installRedis(dir, "127.0.0.1:6379", pass, ca); err != nil {
		return err
	}
	fmt.Println("ставлю клиент")
	if err := placeClient(dir, "/usr/bin/wttspClient", filepath.Join(dir, "stock", "wttspClient")); err != nil {
		return err
	}
	fmt.Println("запускаю сервис")
	if err := enableService(dir); err != nil {
		fmt.Println("boot hook:", err.Error())
		if err := startNow(); err != nil {
			return err
		}
		fmt.Println("forwarder started without a boot hook")
	}
	if err := signalCloudClient(); err != nil {
		return err
	}
	fmt.Println("готово")
	return nil
}

func startNow() error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command("nohup", bin, "run")
	return cmd.Start()
}

func restore(dir string) error {
	fmt.Println("останавливаю сервис")
	_ = exec.Command("systemctl", "disable", "--now", unitName).Run()
	pass, err := redisPassword("/usr/bin/redis.conf")
	if err != nil {
		return err
	}
	fmt.Println("возвращаю ENVIRON")
	if err := restoreRedis(dir, "127.0.0.1:6379", pass); err != nil {
		return err
	}
	if err := signalCloudClient(); err != nil {
		return err
	}
	fmt.Println("готово")
	return nil
}

// installRedis flips ENVIRON to test and puts our CA into the root slots so
// wttspClient trusts link.crt on 127.0.0.1. Client identity stays on disk
// (car.crt/car.key for q05-link upstream); Redis CLIENT_CERT/KEY are not
// rewritten. TEST_CLIENT_* get a copy of the factory client only so the
// head unit has something to load in test mode — the local listener does
// not verify it.
func installRedis(dir, addr, password string, ca []byte) error {
	c, err := dialRedis(addr, password)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := backupOnce(c, dir); err != nil {
		return err
	}
	pem := string(ca)
	for _, key := range []string{"TEST_ROOT_CERT", "ROOT_CERT", "ROOT_CERT_RU"} {
		if _, err := c.call("SET", key, pem); err != nil {
			return err
		}
	}
	if err := ensureTestClient(c); err != nil {
		return err
	}
	_, err = c.call("SET", "ENVIRON", "test")
	return err
}

func ensureTestClient(c *redisClient) error {
	if val, err := c.call("GET", "TEST_CLIENT_CERT"); err != nil {
		return err
	} else if val != "" {
		return nil
	}
	cert, err := c.call("GET", "CLIENT_CERT")
	if err != nil {
		return err
	}
	key, err := c.call("GET", "CLIENT_KEY")
	if err != nil {
		return err
	}
	if cert == "" || key == "" {
		return fmt.Errorf("factory CLIENT_CERT/KEY missing")
	}
	if _, err := c.call("SET", "TEST_CLIENT_CERT", cert); err != nil {
		return err
	}
	_, err = c.call("SET", "TEST_CLIENT_KEY", key)
	return err
}

func restoreRedis(dir, addr, password string) error {
	stock := filepath.Join(dir, "stock")
	environ, err := os.ReadFile(filepath.Join(stock, "ENVIRON"))
	if err != nil {
		return fmt.Errorf("no stock backup")
	}
	c, err := dialRedis(addr, password)
	if err != nil {
		return err
	}
	defer c.Close()
	for _, key := range []string{"ROOT_CERT", "ROOT_CERT_RU"} {
		b, err := os.ReadFile(filepath.Join(stock, key))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if _, err := c.call("SET", key, string(b)); err != nil {
			return err
		}
	}
	if _, err := c.call("SET", "ENVIRON", strings.TrimSpace(string(environ))); err != nil {
		return err
	}
	for _, key := range []string{"TEST_CLIENT_CERT", "TEST_CLIENT_KEY", "TEST_ROOT_CERT"} {
		if _, err := c.call("DEL", key); err != nil {
			return err
		}
	}
	return nil
}

func backupOnce(c *redisClient, dir string) error {
	stock := filepath.Join(dir, "stock")
	if _, err := os.Stat(filepath.Join(stock, "ENVIRON")); err == nil {
		return nil
	}
	if err := os.MkdirAll(stock, 0700); err != nil {
		return err
	}
	for _, key := range []string{"ENVIRON", "ROOT_CERT", "ROOT_CERT_RU"} {
		val, err := c.call("GET", key)
		if err != nil {
			return err
		}
		if val == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(stock, key), []byte(val), 0600); err != nil {
			return err
		}
	}
	return nil
}

func redisPassword(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		key, val, ok := strings.Cut(trim, " ")
		if ok && key == "requirepass" && val != "" && !strings.HasPrefix(val, "#") {
			return val, nil
		}
	}
	return "", fmt.Errorf("requirepass not found")
}

func enableService(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, unitName), []byte(unitText), 0644); err != nil {
		return err
	}
	unitPath := "/etc/systemd/system/" + unitName
	if err := os.WriteFile(unitPath, []byte(unitText), 0644); err != nil {
		return err
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("daemon-reload: %s", out)
	}
	if out, err := exec.Command("systemctl", "enable", unitName).CombinedOutput(); err != nil {
		return fmt.Errorf("enable: %s", out)
	}
	if out, err := exec.Command("systemctl", "restart", unitName).CombinedOutput(); err != nil {
		return fmt.Errorf("restart: %s", out)
	}
	fmt.Println("service enabled")
	return nil
}

// placeClient installs the factory client that can reach the local forwarder.
// The original is kept once. A package without that file leaves the client alone.
func placeClient(dir, live, stock string) error {
	src := filepath.Join(dir, "wttspClient")
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if _, err := os.Stat(stock); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(stock), 0700); err != nil {
			return err
		}
		if err := copyFile(live, stock, 0755); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return copyFile(src, live, 0755)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	// A running program cannot be truncated in place. Write beside it, then rename.
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func signalCloudClient() error {
	stopped, err := killNamed("wttspClient")
	if err != nil {
		return err
	}
	if !stopped {
		fmt.Println("cloud client was not running")
		return nil
	}
	fmt.Println("cloud client restarted by its monitor")
	return nil
}

// killNamed stops every process of that name. The board monitor is what
// starts it again. False means nothing with that name was running.
func killNamed(name string) (bool, error) {
	out, _ := exec.Command("pidof", name).Output()
	pids := strings.Fields(strings.TrimSpace(string(out)))
	if len(pids) == 0 {
		return false, nil
	}
	if err := exec.Command("kill", pids...).Run(); err != nil {
		return false, err
	}
	return true, nil
}
