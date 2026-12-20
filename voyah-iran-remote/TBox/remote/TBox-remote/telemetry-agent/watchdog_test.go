package main

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestWatchdogStopsForBlockedState(tst *testing.T) {
	path := filepath.Join(tst.TempDir(), "notify")
	c, e := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if e != nil {
		tst.Fatal(e)
	}
	defer c.Close()
	tst.Setenv("NOTIFY_SOCKET", path)
	s := &service{store: &t.Store{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.watchdog(ctx, 10*time.Millisecond)
	buf := make([]byte, 64)
	c.SetReadDeadline(time.Now().Add(time.Second))
	n, _, e := c.ReadFromUnix(buf)
	if e != nil || string(buf[:n]) != "WATCHDOG=1" {
		tst.Fatalf("heartbeat: %q %v", buf[:n], e)
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	// Drain a heartbeat already in flight before checking a blocked interval.
	c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	for {
		if _, _, e = c.ReadFromUnix(buf); e != nil {
			break
		}
	}
	c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, _, e = c.ReadFromUnix(buf); e == nil {
		tst.Fatal("false healthy heartbeat while state locked")
	}
}

func TestSchedulerProgressWatchdog(tst *testing.T) {
	now := time.Now()
	last := int64(4)
	lastAt := now
	if schedulerProgressStalled(4, &last, &lastAt, now.Add(29*time.Second), 30*time.Second) {
		tst.Fatal("scheduler reported stalled too early")
	}
	if !schedulerProgressStalled(4, &last, &lastAt, now.Add(31*time.Second), 30*time.Second) {
		tst.Fatal("stalled scheduler continued to look healthy")
	}
	if schedulerProgressStalled(5, &last, &lastAt, now.Add(32*time.Second), 30*time.Second) {
		tst.Fatal("scheduler progress did not restore heartbeat eligibility")
	}
}
