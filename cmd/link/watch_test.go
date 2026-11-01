package main

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestWatchRestartsAQuietClientOncePerWindow(t *testing.T) {
	var n int
	start := time.Now()
	w := newLinkWatch(func() error {
		n++
		return nil
	})
	w.last = start

	w.kickIfStale(start.Add(mqttSilentLimit - time.Second))
	if n != 0 {
		t.Fatalf("restarted after %s", mqttSilentLimit-time.Second)
	}
	w.kickIfStale(start.Add(mqttSilentLimit))
	if n != 1 {
		t.Fatalf("restarts %d", n)
	}
	w.kickIfStale(start.Add(2*mqttSilentLimit - time.Second))
	if n != 1 {
		t.Fatalf("restarted again inside the window: %d", n)
	}
	w.kickIfStale(start.Add(2 * mqttSilentLimit))
	if n != 2 {
		t.Fatalf("restarts %d", n)
	}
}

func TestWatchTrafficAndANewSessionHoldTheRestart(t *testing.T) {
	var n int
	start := time.Now()
	w := newLinkWatch(func() error {
		n++
		return nil
	})
	w.last = start
	w.touch(start.Add(7 * time.Minute))
	w.kickIfStale(start.Add(mqttSilentLimit))
	if n != 0 {
		t.Fatal("traffic was ignored")
	}

	w.last = start.Add(-time.Hour)
	w.begin(start)
	w.kickIfStale(start.Add(time.Minute))
	if n != 0 {
		t.Fatal("a new session was ignored")
	}
}

func TestMeterCountsAReadOnly(t *testing.T) {
	left, right := net.Pipe()
	t.Cleanup(func() {
		left.Close()
		right.Close()
	})
	w := newLinkWatch(func() error { return nil })
	w.last = time.Time{}
	meter := w.meter(left)

	go func() { _, _ = io.Copy(io.Discard, right) }()
	if _, err := meter.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if !w.last.IsZero() {
		t.Fatal("a write counted as traffic")
	}

	done := make(chan struct{})
	go func() {
		_, _ = right.Write([]byte("x"))
		close(done)
	}()
	buf := make([]byte, 1)
	if _, err := meter.Read(buf); err != nil {
		t.Fatal(err)
	}
	<-done
	if w.last.IsZero() {
		t.Fatal("a read did not count as traffic")
	}
}
