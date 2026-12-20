package sms

import (
	"bufio"
	"context"
	"encoding/json"
	"log"
	"os/exec"
	"sync/atomic"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/oem"
)

// OEM SDK raw PDU bypasses the VT modem's lossy UCS-2 text decoder. The
// isolated helper verifies its SDK ABI before readiness; other firmware keeps
// the existing OEM D-Bus receive path. Sending always stays on the OEM bus.
func (b *Bus) runPDU(ctx context.Context) {
	for ctx.Err() == nil {
		b.pduSession(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
func (b *Bus) pduSession(ctx context.Context) {
	b.pduSessionCommand(ctx, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "/data/vi-remote/bin/r5", "r04")
	}, 30*time.Second, 5*time.Second)
}
func (b *Bus) pduSessionCommand(ctx context.Context, command func(context.Context) *exec.Cmd, lease, interval time.Duration) {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := command(child)
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if cmd.Start() != nil {
		return
	}
	defer func() {
		b.mu.Lock()
		wasReady := b.pduReady
		b.pduReady = false
		b.mu.Unlock()
		if wasReady && ctx.Err() == nil {
			log.Print("SMS receiver lost source=PDU")
		}
		cancel()
		stdout.Close()
		cmd.Wait()
	}()
	var last atomic.Pointer[time.Time]
	now := time.Now()
	last.Store(&now)
	address := oem.Address()
	generation := oem.ModemGeneration()
	monitorDone := make(chan struct{})
	defer func() { cancel(); <-monitorDone }()
	go func() {
		defer close(monitorDone)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-child.Done():
				return
			case <-ticker.C:
				if time.Since(*last.Load()) > lease || oem.Address() != address || oem.ModemGeneration() != generation {
					b.mu.Lock()
					b.pduReady = false
					b.mu.Unlock()
					log.Print("SMS receiver lease expired; reconnecting")
					cancel()
					stdout.Close()
					return
				}
			}
		}
	}()
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), 65536)
	for scanner.Scan() {
		if child.Err() != nil {
			break
		}
		var event struct {
			Alive  bool   `json:"alive"`
			Ready  bool   `json:"ready"`
			Sender string `json:"sender"`
			Body   string `json:"body"`
			Stamp  string `json:"stamp"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		if event.Ready || event.Alive {
			now := time.Now()
			last.Store(&now)
			b.mu.Lock()
			wasReady := b.pduReady
			b.pduReady = true
			b.mu.Unlock()
			if !wasReady {
				log.Print("SMS receiver connected source=PDU")
			}
			continue
		}
		if event.Sender != "" {
			if err := b.store.Receive(event.Sender, event.Body, event.Stamp); err != nil {
				log.Print("SMS receive persistence failed source=PDU")
			}
		}
	}
}
