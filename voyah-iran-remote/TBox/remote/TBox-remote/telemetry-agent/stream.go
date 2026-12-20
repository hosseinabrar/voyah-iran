package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func (s *service) runStreams(ctx context.Context) {
	for ctx.Err() == nil {
		deadline := s.relayDeadline()
		if deadline.IsZero() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		sessionCtx, cancel := context.WithDeadline(ctx, deadline)
		s.store.Mu.Lock()
		token := s.store.State.RelayToken
		s.store.Mu.Unlock()
		url := "wss://" + strings.TrimPrefix(s.relay, "https://") + "/v2/stream/agent"
		dialer := websocket.Dialer{HandshakeTimeout: 8 * time.Second}
		c, _, err := dialer.DialContext(sessionCtx, url, http.Header{"Authorization": []string{"Bearer " + token}})
		if err == nil {
			s.serveStream(sessionCtx, c)
		} else {
			log.Printf("Remote stream unavailable: %v", err)
		}
		cancel()
		// Keep retrying inside the original SMS lease. A failed socket must not
		// require another SMS while the three-minute authorization is alive.
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
func (s *service) serveStream(ctx context.Context, c *websocket.Conn) {
	defer c.Close()
	done := make(chan struct{})
	var responding atomic.Bool
	defer close(done)
	// The relay is intentionally quiet when no phone request is pending. Send
	// protocol-level pings so a short carrier/NAT interruption is detected
	// promptly, and extend the read deadline when the peer answers.
	c.SetPongHandler(func(string) error {
		return c.SetReadDeadline(time.Now().Add(20 * time.Second))
	})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				if err := c.WriteControl(websocket.PingMessage, nil, time.Now().Add(2*time.Second)); err != nil {
					c.Close()
					return
				}
			}
		}
	}()
	// The hard deadline must not wait for the state mutex held by an OEM command.
	go func() {
		select {
		case <-ctx.Done():
			c.Close()
		case <-done:
		}
	}()
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				c.Close()
				return
			case <-done:
				return
			case <-ticker.C:
				deadline := s.relayDeadline()
				if deadline.IsZero() && !responding.Load() {
					c.Close()
					return
				}
			}
		}
	}()
	c.SetReadLimit(32768)
	for ctx.Err() == nil {
		c.SetReadDeadline(time.Now().Add(20 * time.Second))
		var q t.Envelope
		if c.ReadJSON(&q) != nil {
			return
		}
		responding.Store(true)
		reply, err := s.handle(q)
		if err != nil {
			responding.Store(false)
			continue
		}
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if c.WriteJSON(reply) != nil {
			return
		}
		responding.Store(false)
	}
}
