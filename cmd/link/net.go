package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const wtnetworkPath = "/usr/bin/wtnetwork"

// Profile names and the copies wtnetwork writes after it reads them.
var apnKeys = []string{
	"privateAPN-apnName-cmb",
	"internetAPN-apnName-cmb",
	"privateAPN-apnName",
	"internetAPN-apnName",
}

// The China APN path returns before reading Redis when the operator call
// fails. These two instructions force that call's result byte to 0 and skip
// the error return, so profile 2 reads privateAPN-apnName-cmb and profile 1
// reads internetAPN-apnName-cmb.
var (
	wtnetworkOld = []byte{
		0x0b, 0x6c, 0x00, 0x94, 0xe4, 0x33, 0x40, 0x39, 0xf4, 0x03, 0x00, 0x2a, 0x00, 0x01, 0x00, 0xf0,
		0x00, 0x34, 0x1c, 0x91, 0x02, 0x01, 0x00, 0xf0, 0x42, 0x30, 0x34, 0x91, 0x03, 0x01, 0x00, 0xf0,
		0x63, 0x74, 0x34, 0x91, 0xa1, 0x1e, 0x80, 0x52, 0xe5, 0x03, 0x14, 0x2a, 0x00, 0xec, 0xff, 0x97,
		0xb4, 0x01, 0x00, 0x34, 0x00, 0x00, 0x80, 0x12,
	}
	wtnetworkNew = []byte{
		0x0b, 0x6c, 0x00, 0x94, 0xff, 0x33, 0x00, 0x39, 0xf4, 0x03, 0x00, 0x2a, 0x00, 0x01, 0x00, 0xf0,
		0x00, 0x34, 0x1c, 0x91, 0x02, 0x01, 0x00, 0xf0, 0x42, 0x30, 0x34, 0x91, 0x03, 0x01, 0x00, 0xf0,
		0x63, 0x74, 0x34, 0x91, 0xa1, 0x1e, 0x80, 0x52, 0xe5, 0x03, 0x14, 0x2a, 0x00, 0xec, 0xff, 0x97,
		0x0d, 0x00, 0x00, 0x14, 0x00, 0x00, 0x80, 0x12,
	}
)

func activateNet(dir, apn string) error {
	if err := checkAPN(apn); err != nil {
		return err
	}
	raw, err := os.ReadFile(wtnetworkPath)
	if err != nil {
		return err
	}
	patched, err := patchWtnetwork(raw)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, patched) {
		if err := backupWtnetwork(dir, raw); err != nil {
			return err
		}
	}
	if err := writeAPN(dir, apn); err != nil {
		return err
	}
	if !bytes.Equal(raw, patched) {
		if err := placeWtnetwork(dir, patched); err != nil {
			return err
		}
	}
	if err := signalWtnetwork(); err != nil {
		return err
	}
	fmt.Println("network activation done")
	return nil
}

func checkAPN(apn string) error {
	if len(apn) < 1 || len(apn) > 49 {
		return fmt.Errorf("apn length must be 1..49")
	}
	for _, r := range apn {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-'
		if !ok {
			return fmt.Errorf("apn has a character outside letters, digits, dot and hyphen")
		}
	}
	return nil
}

func patchWtnetwork(raw []byte) ([]byte, error) {
	oldN := bytes.Count(raw, wtnetworkOld)
	newN := bytes.Count(raw, wtnetworkNew)
	if oldN == 1 && newN == 0 {
		return bytes.Replace(raw, wtnetworkOld, wtnetworkNew, 1), nil
	}
	if oldN == 0 && newN == 1 {
		return raw, nil
	}
	return nil, fmt.Errorf("wtnetwork APN check not found once (stock %d, patched %d)", oldN, newN)
}

func writeAPN(dir, apn string) error {
	c, err := dialAPN()
	if err != nil {
		return err
	}
	defer c.Close()
	if err := rememberAPN(dir, c); err != nil {
		return err
	}
	for _, key := range []string{"privateAPN-apnName-cmb", "internetAPN-apnName-cmb"} {
		if _, err := c.call("SET", key, apn); err != nil {
			return err
		}
	}
	fmt.Println("apn stored")
	return nil
}

func revertNet(dir string) error {
	current, err := os.ReadFile(wtnetworkPath)
	if err != nil {
		return err
	}
	stock, err := os.ReadFile(filepath.Join(dir, "stock", "wtnetwork"))
	if err != nil {
		return fmt.Errorf("original wtnetwork backup is missing")
	}
	if err := validateWtnetworkPair(current, stock); err != nil {
		return err
	}
	raw, err := os.ReadFile(apnSnapshotPath(dir))
	if err != nil {
		return fmt.Errorf("original APN backup is missing")
	}
	entries, err := decodeAPNSnapshot(raw)
	if err != nil {
		return err
	}
	if err := restoreWtnetworkFile(dir, stock); err != nil {
		return err
	}
	if err := restoreAPN(entries); err != nil {
		return err
	}
	fmt.Println("network restore done")
	return nil
}

func validateWtnetworkPair(current, stock []byte) error {
	curOld := bytes.Count(current, wtnetworkOld)
	curNew := bytes.Count(current, wtnetworkNew)
	if !((curOld == 1 && curNew == 0) || (curOld == 0 && curNew == 1)) {
		return fmt.Errorf("wtnetwork APN check not found once (stock %d, patched %d)", curOld, curNew)
	}
	if bytes.Count(stock, wtnetworkOld) != 1 || bytes.Count(stock, wtnetworkNew) != 0 {
		return fmt.Errorf("saved wtnetwork is not the original")
	}
	return nil
}

type apnEntry struct {
	Key   string `json:"key"`
	Set   bool   `json:"set"`
	Value string `json:"value"`
}

func apnSnapshotPath(dir string) string {
	return filepath.Join(dir, "stock", "apn.json")
}

func encodeAPNSnapshot(entries []apnEntry) ([]byte, error) {
	if err := checkAPNEntries(entries); err != nil {
		return nil, err
	}
	return json.Marshal(entries)
}

func decodeAPNSnapshot(raw []byte) ([]apnEntry, error) {
	var entries []apnEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	if err := checkAPNEntries(entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func checkAPNEntries(entries []apnEntry) error {
	seen := map[string]bool{}
	for _, entry := range entries {
		known := false
		for _, key := range apnKeys {
			if entry.Key == key {
				known = true
				break
			}
		}
		if !known || seen[entry.Key] {
			return fmt.Errorf("apn snapshot is invalid")
		}
		seen[entry.Key] = true
	}
	if len(seen) != len(apnKeys) {
		return fmt.Errorf("apn snapshot is incomplete")
	}
	return nil
}

func dialAPN() (*redisClient, error) {
	pass, err := redisPassword("/usr/bin/redis.conf")
	if err != nil {
		return nil, err
	}
	return dialRedisDB("127.0.0.1:6379", pass, "2")
}

func rememberAPN(dir string, c *redisClient) error {
	path := apnSnapshotPath(dir)
	if raw, err := os.ReadFile(path); err == nil {
		_, err := decodeAPNSnapshot(raw)
		return err
	}
	entries := make([]apnEntry, 0, len(apnKeys))
	for _, key := range apnKeys {
		value, ok, err := c.get(key)
		if err != nil {
			return err
		}
		entries = append(entries, apnEntry{Key: key, Set: ok, Value: value})
	}
	raw, err := encodeAPNSnapshot(entries)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}

func restoreAPN(entries []apnEntry) error {
	c, err := dialAPN()
	if err != nil {
		return err
	}
	defer c.Close()
	for _, entry := range entries {
		if !entry.Set {
			if _, err := c.call("DEL", entry.Key); err != nil {
				return err
			}
			continue
		}
		if _, err := c.call("SET", entry.Key, entry.Value); err != nil {
			return err
		}
	}
	fmt.Println("apn restored")
	return nil
}

func restoreWtnetworkFile(dir string, stock []byte) error {
	if wtnetworkMounted() {
		if err := signalWtnetwork(); err != nil {
			return err
		}
		if out, err := exec.Command("umount", wtnetworkPath).CombinedOutput(); err != nil {
			return fmt.Errorf("umount wtnetwork: %s", bytes.TrimSpace(out))
		}
	}
	removeWtnetworkUnit()
	if err := placeOriginal(stock); err != nil {
		return err
	}
	dropStagedWtnetwork(dir)
	return signalWtnetwork()
}

func wtnetworkMounted() bool {
	raw, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == wtnetworkPath {
			return true
		}
	}
	return false
}

func removeWtnetworkUnit() {
	const name = "q05-wtnetwork.service"
	_ = exec.Command("systemctl", "disable", "--now", name).Run()
	_ = os.Remove("/etc/systemd/system/" + name)
	_ = os.Remove("/etc/systemd/system/multi-user.target.wants/" + name)
	_ = exec.Command("systemctl", "daemon-reload").Run()
}

func placeOriginal(raw []byte) error {
	stagedBin := wtnetworkPath + ".q05"
	if err := os.WriteFile(stagedBin, raw, 0755); err != nil {
		return err
	}
	if err := os.Rename(stagedBin, wtnetworkPath); err != nil {
		_ = os.Remove(stagedBin)
		return err
	}
	fmt.Println("wtnetwork restored")
	return nil
}

func dropStagedWtnetwork(dir string) {
	staged := filepath.Join(dir, "wtnetwork")
	stagedInfo, err := os.Stat(staged)
	if err != nil {
		return
	}
	currentInfo, err := os.Stat(wtnetworkPath)
	if err == nil && os.SameFile(stagedInfo, currentInfo) {
		return
	}
	_ = os.Remove(staged)
}

func backupWtnetwork(dir string, raw []byte) error {
	stock := filepath.Join(dir, "stock", "wtnetwork")
	if _, err := os.Stat(stock); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(stock), 0700); err != nil {
		return err
	}
	return os.WriteFile(stock, raw, 0755)
}

func placeWtnetwork(dir string, patched []byte) error {
	stagedBin := wtnetworkPath + ".q05"
	if err := os.WriteFile(stagedBin, patched, 0755); err == nil {
		if err := os.Rename(stagedBin, wtnetworkPath); err != nil {
			_ = os.Remove(stagedBin)
			return err
		}
		fmt.Println("wtnetwork updated")
		return nil
	}
	_ = os.Remove(stagedBin)
	staged := filepath.Join(dir, "wtnetwork")
	if err := os.WriteFile(staged, patched, 0755); err != nil {
		return err
	}
	if out, err := exec.Command("mount", "--bind", staged, wtnetworkPath).CombinedOutput(); err != nil {
		return fmt.Errorf("mount wtnetwork: %s", out)
	}
	unit := fmt.Sprintf(`[Unit]
Description=Keep the Redis APN patch on wtnetwork
DefaultDependencies=no
Before=wttbox.service
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/mount --bind %s %s
[Install]
WantedBy=multi-user.target
`, staged, wtnetworkPath)
	const name = "q05-wtnetwork.service"
	if err := os.WriteFile("/etc/systemd/system/"+name, []byte(unit), 0644); err != nil {
		return err
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("daemon-reload: %s", out)
	}
	if out, err := exec.Command("systemctl", "enable", name).CombinedOutput(); err != nil {
		return fmt.Errorf("enable wtnetwork mount: %s", out)
	}
	fmt.Println("wtnetwork mounted from oemdata")
	return nil
}

func signalWtnetwork() error {
	out, err := exec.Command("pidof", "wtnetwork").Output()
	if err != nil {
		fmt.Println("wtnetwork was not running")
		return nil
	}
	pid := strings.Fields(strings.TrimSpace(string(out)))
	if len(pid) == 0 {
		return nil
	}
	if err := exec.Command("kill", pid...).Run(); err != nil {
		return err
	}
	fmt.Println("wtnetwork restarted by its monitor")
	return nil
}
