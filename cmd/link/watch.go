package main

import (
	"errors"
	"log"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// mqttSilentLimit is how long the cloud client may go without sending
// before it is restarted. The car keepalive is 360s, so five minutes of
// quiet is still a healthy session. Eight minutes is past one missed ping
// and inside the ten minutes a stuck client is otherwise left alone.
const mqttSilentLimit = 8 * time.Minute

type linkWatch struct {
	mu      sync.Mutex
	last    time.Time
	kicked  time.Time
	restart func() error
}

func newLinkWatch(restart func() error) *linkWatch {
	return &linkWatch{last: time.Now(), restart: restart}
}

func (w *linkWatch) loop() {
	log.Printf("mqtt watchdog %s", mqttSilentLimit)
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for now := range tick.C {
		w.kickIfStale(now)
		w.kickIfMissing(now)
	}
}

// begin records a new local session. A reconnect attempt counts even when
// the first MQTT packet has not arrived yet.
func (w *linkWatch) begin(now time.Time) {
	w.touch(now)
}

func (w *linkWatch) touch(now time.Time) {
	w.mu.Lock()
	w.last = now
	w.mu.Unlock()
}

func (w *linkWatch) meter(conn net.Conn) net.Conn {
	return readMeter{Conn: conn, watch: w}
}

func (w *linkWatch) kickIfStale(now time.Time) {
	w.mu.Lock()
	idle := now.Sub(w.last)
	if idle < mqttSilentLimit || (!w.kicked.IsZero() && now.Sub(w.kicked) < mqttSilentLimit) {
		w.mu.Unlock()
		return
	}
	w.kicked = now
	w.mu.Unlock()
	log.Printf("mqtt silent for %s, restarting cloud client", idle.Round(time.Second))
	if err := w.restart(); err != nil {
		log.Printf("cloud client restart: %v", err)
	}
}

// kickIfMissing restarts when the process is gone even if the last local
// MQTT bytes were recent (for example the bridge closed cleanly).
func (w *linkWatch) kickIfMissing(now time.Time) {
	if cloudClientRunning() {
		return
	}
	w.mu.Lock()
	if !w.kicked.IsZero() && now.Sub(w.kicked) < mqttSilentLimit {
		w.mu.Unlock()
		return
	}
	w.kicked = now
	w.mu.Unlock()
	log.Printf("cloud client missing, restarting")
	if err := w.restart(); err != nil {
		log.Printf("cloud client restart: %v", err)
	}
}

// readMeter counts bytes the cloud client sends. A write towards that
// client can succeed into a dead socket, so it is not a sign of life.
type readMeter struct {
	net.Conn
	watch *linkWatch
}

func (m readMeter) Read(p []byte) (int, error) {
	n, err := m.Conn.Read(p)
	if n > 0 {
		m.watch.touch(time.Now())
	}
	return n, err
}

func cloudClientRunning() bool {
	out, _ := exec.Command("pidof", "wttspClient").Output()
	return len(strings.Fields(strings.TrimSpace(string(out)))) > 0
}

func restartCloudClient() error {
	stopped, err := killNamed("wttspClient")
	if err != nil {
		return err
	}
	if stopped {
		log.Printf("cloud client restarted by its monitor")
		return nil
	}
	cmd := exec.Command("/usr/bin/wttspClient")
	if err := cmd.Start(); err != nil {
		return errors.New("wttspClient is not running")
	}
	_ = cmd.Process.Release()
	log.Printf("cloud client started")
	return nil
}
