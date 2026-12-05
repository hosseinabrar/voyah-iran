package main

import (
	"context"
	"net"
	"os"
	"strings"
	"time"
)

// Do not recover panics into potentially inconsistent state. systemd restarts
// the whole process and its children; permissions and persistent state survive.
// A locked state machine must not keep emitting a false healthy heartbeat.
func (s *service) runWatchdog(ctx context.Context) {
	s.watchdog(ctx, 5*time.Second)
}
func (s *service) watchdog(ctx context.Context, interval time.Duration) {
	address := os.Getenv("NOTIFY_SOCKET")
	if address == "" {
		return
	}
	if strings.HasPrefix(address, "@") {
		address = "\x00" + address[1:]
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !s.store.Mu.TryLock() {
			continue
		}
		s.store.Mu.Unlock()
		c, err := net.DialTimeout("unixgram", address, time.Second)
		if err != nil {
			continue
		}
		c.SetWriteDeadline(time.Now().Add(time.Second))
		c.Write([]byte("WATCHDOG=1"))
		c.Close()
	}
}
