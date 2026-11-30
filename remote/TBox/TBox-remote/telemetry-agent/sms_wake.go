package main

import (
	"context"
	"crypto/sha256"
	"log"
	"strings"
	"sync"
	"time"
	t "voyah/remote/internal/telemetry"
)

const smsWakeDuration = 180 * time.Second

type smsWakeWindow struct {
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
	expired := -1
	for i, d := range s.store.State.Devices {
		for _, v := range d.WakeNumbers {
			if v == number {
				if !d.Active(now) {
					expired = i
					break
				}
				owner = d.ID
				break
			}
		}
		if owner != "" {
			break
		}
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
		log.Print("SMS wake ignored: entitlement inactive")
		return true
	}
	w := &s.smsWake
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
	w.owner, w.number, w.until = owner, number, now.Add(smsWakeDuration)
	if locationRequest {
		s.queueSMSLocation(owner, number, now)
	}
	log.Print("SMS wake accepted: window=180s")
	select {
	case w.notify <- struct{}{}:
	default:
	}
	return true
}

// Caller holds pairing store lock; order is always store -> window.
func (s *service) smsWakeRemainingLocked(now time.Time) int64 {
	w := &s.smsWake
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
			remaining := s.smsWakeRemainingLocked(time.Now())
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
