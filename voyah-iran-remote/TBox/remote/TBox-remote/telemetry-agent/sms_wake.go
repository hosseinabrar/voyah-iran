package main

import (
	"context"
	"crypto/sha256"
	"log"
	"strings"
	"sync"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

const smsWakeDuration = 180 * time.Second

type smsWakeGrant struct {
	until         time.Time
	owner, number string
}

type smsWakeWindow struct {
	grants        map[string]*smsWakeGrant
	mu            sync.Mutex
	until         time.Time // monotonic deadline, never extended by polling
	owner, number string
	seen          map[[32]byte]time.Time
	notify        chan struct{}
	leaser        wakeLeaser
}

func wakePhrase(body string) bool {
	// Accept normal whitespace/Arabic yeh variants, not arbitrary substrings.
	body = strings.NewReplacer("ي", "ی", "ك", "ک", "\u200c", " ").Replace(body)
	return strings.Join(strings.Fields(body), " ") == "وویا بیدار شو"
}
func (s *service) receiveWakeSMS(sender, body, stamp string) bool {
	locationRequest := locationPhrase(body)
	if !wakePhrase(body) && !locationRequest {
		return false
	}
	number := t.WakeNumber(sender)
	if number == "" {
		return false
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	now := time.Now()
	owner := ""
	ambiguous := false
	choose := func(id string) {
		if owner != "" && owner != id {
			ambiguous = true
		}
		owner = id
	}
	expired := -1
	for i, d := range s.store.State.Devices {
		for _, v := range d.WakeNumbers {
			if v == number {
				if d.Active(now) {
					choose(d.ID)
				} else {
					expired = i
				}
				break
			}
		}
	}
	if ambiguous {
		log.Print("SMS wake ignored: ambiguous owner")
		return true
	}
	if owner == "" && expired >= 0 {
		if wakePhrase(body) {
			s.queueExpiredSMS(expired, number, now)
		}
		return true
	}
	if owner == "" {
		log.Print("SMS wake ignored: sender not authorized")
		return false
	}
	// Recognized control SMS never goes into the inbox, even with expired entitlement.
	if !s.remoteAllowed(now) {
		reason := "owner_notice"
		if s.integrityGuard && !applicationIntact() {
			reason = "integrity"
		} else if !s.store.Allowed(now) {
			reason = "subscription"
		} else if !s.presenceAllowed(now) {
			reason = "headunit_presence"
		}
		log.Print("SMS wake ignored: ", reason)
		return true
	}
	w := &s.smsWake
	if locationRequest {
		w = &s.locationWake
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.seen == nil {
		w.seen = map[[32]byte]time.Time{}
	}
	for k, at := range w.seen {
		if now.Sub(at) > 24*time.Hour {
			delete(w.seen, k)
		}
	}
	key := sha256.Sum256([]byte(number + "\x00" + stamp + "\x00" + body))
	if at, ok := w.seen[key]; ok && (stamp != "" || now.Sub(at) < 5*time.Second) {
		return true
	}
	if len(w.seen) >= 256 {
		var oldest [32]byte
		at := now
		for k, v := range w.seen {
			if v.Before(at) {
				oldest = k
				at = v
			}
		}
		delete(w.seen, oldest)
	}
	w.seen[key] = now
	if locationRequest {
		w.owner, w.number, w.until = owner, number, now.Add(smsWakeDuration)
	} else {
		if w.grants == nil {
			w.grants = map[string]*smsWakeGrant{}
		}
		w.grants[owner] = &smsWakeGrant{owner: owner, number: number, until: now.Add(smsWakeDuration)}
	}
	if locationRequest {
		s.queueSMSLocation(owner, number, now)
	}
	log.Print("SMS wake accepted: window=180s")
	select {
	case s.smsWake.notify <- struct{}{}:
	default:
	}
	return true
}

// Caller holds pairing store lock; order is always store -> window.
func (s *service) smsWakeRemainingLocked(now time.Time) int64 {
	s.smsWake.mu.Lock()
	defer s.smsWake.mu.Unlock()
	deadline := s.smsDeadlineLocked(now)
	if deadline.IsZero() {
		return 0
	}
	return deadline.Sub(now).Milliseconds()
}
func (s *service) wakeRemainingLocked(w *smsWakeWindow, now time.Time) int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !s.remoteAllowed(now) {
		w.until = time.Time{}
		return 0
	}
	authorized := false
	for _, d := range s.store.State.Devices {
		if d.ID == w.owner && d.Active(now) {
			for _, n := range d.WakeNumbers {
				if n == w.number {
					authorized = true
				}
			}
		}
	}
	if !authorized || !w.until.After(now) {
		w.until = time.Time{}
		return 0
	}
	return w.until.Sub(now).Milliseconds()
}
func (s *service) initSMSWake(ctx context.Context) {
	s.smsWake.notify = make(chan struct{}, 1)
	s.smsWake.leaser.run = activeWake.run
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-s.smsWake.notify:
			}
			s.store.Mu.Lock()
			remaining := max(s.smsWakeRemainingLocked(time.Now()), s.wakeRemainingLocked(&s.locationWake, time.Now()))
			s.store.Mu.Unlock()
			if remaining <= 0 {
				continue
			}
			seconds := int((remaining + 999) / 1000)
			if seconds > wakeLeaseSeconds {
				seconds = wakeLeaseSeconds
			}
			// Renew CPU, MCU and vehicle without needing an open phone/socket.
			// Each lease is bounded by the SMS deadline; existing active-app leases stay independent.
			s.smsWake.leaser.renewFor(time.Now(), seconds)
			snap := s.snapshot()
			if snap == nil {
				log.Printf("SMS wake remaining_ms=%d snapshot=missing", remaining)
			} else {
				log.Printf("SMS wake remaining_ms=%d can_age_ms=%d can_count=%d snapshot_age_ms=%d", remaining, time.Now().UnixMilli()-snap.LastCANAt, snap.CANMessages, time.Now().UnixMilli()-snap.ObservedAt)
			}
		}
	}()
}

// Caller holds both store and SMS-window locks. Prune each grant independently.
func (s *service) smsDeadlineLocked(now time.Time) time.Time {
	deadline := time.Time{}
	for id, g := range s.smsWake.grants {
		authorized := false
		matches := 0
		for _, d := range s.store.State.Devices {
			if !d.Active(now) {
				continue
			}
			for _, n := range d.WakeNumbers {
				if n == g.number {
					matches++
					if d.ID == id {
						authorized = true
					}
					break
				}
			}
		}
		if !s.remoteAllowed(now) || !authorized || matches != 1 || !g.until.After(now) {
			delete(s.smsWake.grants, id)
			continue
		}
		if g.until.After(deadline) {
			deadline = g.until
		}
	}
	return deadline
}

// Caller holds store lock. Each device must have its own unexpired SMS grant.
func (s *service) smsSessionAllowsLocked(device string, now time.Time) bool {
	s.smsWake.mu.Lock()
	defer s.smsWake.mu.Unlock()
	s.smsDeadlineLocked(now)
	_, allowed := s.smsWake.grants[device]
	return allowed
}

// A QR invitation opens only the pairing route, never ordinary device requests.
func (s *service) relayDeadline() time.Time {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	s.smsWake.mu.Lock()
	deadline := s.smsDeadlineLocked(time.Now())
	s.smsWake.mu.Unlock()
	if s.store.Allowed(time.Now()) {
		for _, inv := range s.store.State.Invitations {
			expiry := time.Unix(inv.Expires, 0)
			if expiry.After(time.Now()) && expiry.After(deadline) {
				deadline = expiry
			}
		}
	}
	return deadline
}
