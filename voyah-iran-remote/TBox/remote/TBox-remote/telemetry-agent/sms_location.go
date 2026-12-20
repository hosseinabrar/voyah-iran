package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// One outstanding reply per authorized number, bounded by the six-number
// pairing limit. No internet, headunit, inbox or outbox dependency.
type smsLocationRequests struct {
	mu      sync.Mutex
	sendMu  sync.Mutex
	pending map[string]bool
}

func locationPhrase(body string) bool {
	return strings.TrimSpace(strings.NewReplacer("ي", "ی", "ك", "ک").Replace(body)) == "لوکیشن"
}
func (s *service) locationSMSAuthorized(owner, number string) bool {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	if !s.remoteAllowed(time.Now()) {
		return false
	}
	for _, d := range s.store.State.Devices {
		if d.ID == owner && d.Active(time.Now()) {
			for _, n := range d.WakeNumbers {
				if n == number {
					return true
				}
			}
		}
	}
	return false
}

// Called after authorization and SMS dedup, with store and wake locks held.
func (s *service) queueSMSLocation(owner, number string, requested time.Time) {
	w := &s.smsLocation
	w.mu.Lock()
	if w.pending == nil {
		w.pending = make(map[string]bool)
	}
	if w.pending[number] || len(w.pending) >= 6 {
		w.mu.Unlock()
		return
	}
	w.pending[number] = true
	w.mu.Unlock()
	go func() {
		defer func() { w.mu.Lock(); delete(w.pending, number); w.mu.Unlock() }()
		ctx := s.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		wait, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		p := s.awaitSMSLocation(wait, requested)
		// Serialize offline replies so simultaneous owner requests do not compete
		// for the modem's single send slot. Recheck revocation after waiting.
		w.sendMu.Lock()
		defer w.sendMu.Unlock()
		if ctx.Err() != nil || !s.locationSMSAuthorized(owner, number) || s.smsSend == nil {
			return
		}
		body := "موقعیت تازه خودرو دریافت نشد. دوباره تلاش کنید."
		if p != nil {
			body = fmt.Sprintf("موقعیت خودرو\nhttps://maps.google.com/?q=%.6f,%.6f", p.Latitude, p.Longitude)
		}
		send, stop := context.WithTimeout(ctx, 15*time.Second)
		defer stop()
		// Submit once only: an OEM timeout is not proof that the modem did not send.
		if err := s.smsSend(send, number, body); err != nil {
			log.Print("Offline location SMS submission failed")
		} else {
			log.Print("Offline location SMS submitted")
			if p != nil {
				s.store.Mu.Lock()
				if err := s.store.RecordAccess(owner, time.Now()); err != nil {
					log.Print("SMS access timestamp save failed")
				}
				s.store.Mu.Unlock()
			}
		}
	}()
}
func (s *service) awaitSMSLocation(ctx context.Context, requested time.Time) *vehicleLocation {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		s.security.mu.Lock()
		var p *vehicleLocation
		if s.security.location != nil {
			value := *s.security.location
			p = &value
		}
		s.security.mu.Unlock()
		now := time.Now().UnixMilli()
		// Require a new OEM fix after the request, not the old parked coordinate.
		if p != nil && p.At >= requested.UnixMilli() && p.At <= now && now-p.At <= 15000 && validOEMLocation(*p, now) {
			return p
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
