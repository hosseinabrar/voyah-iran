package sms

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestStalledPDUReleasesFallback(t *testing.T) {
	b := NewBus(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started := time.Now()
	b.pduSessionCommand(ctx, func(c context.Context) *exec.Cmd {
		return exec.CommandContext(c, "sh", "-c", `printf '{"ready":true}\n'; exec sleep 10`)
	}, 80*time.Millisecond, 10*time.Millisecond)
	if time.Since(started) > time.Second {
		t.Fatal("stalled child was not stopped")
	}
	b.mu.Lock()
	ready := b.pduReady
	b.mu.Unlock()
	if ready {
		t.Fatal("fallback remained disabled")
	}
}
func TestPDUHeartbeatDoesNotRequireIncomingSMS(t *testing.T) {
	b := NewBus(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	started := time.Now()
	b.pduSessionCommand(ctx, func(c context.Context) *exec.Cmd {
		return exec.CommandContext(c, "sh", "-c", `while :; do printf '{"alive":true}\n'; sleep 0.02; done`)
	}, 100*time.Millisecond, 10*time.Millisecond)
	if time.Since(started) < 200*time.Millisecond {
		t.Fatal("healthy idle receiver restarted")
	}
}
