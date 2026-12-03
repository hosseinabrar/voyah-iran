package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
	t "voyah/remote/internal/telemetry"
)

// All fields are protected by store.Mu. Authorization is held on the TBox, not
// by the UI's completed flag. Startup alone does not require a notice receipt.
// Acknowledgement proves cooperation by the provisioned app, NOT human perception
// or integrity of a rooted/hooked headunit process.
type ownerNotice struct {
	challenge, digest string
	session           string
	reminder, closed  bool
	ready             bool
	readyAt           time.Time
	approved          bool
	lastBeat          time.Time
	visible           time.Duration
}

func (s *service) noticeDevices() []t.Device {
	out := make([]t.Device, 0, len(s.store.State.Devices))
	for _, d := range s.store.State.Devices {
		d.Key = ""
		d.LastExpiryReplyAt = 0
		out = append(out, d)
	}
	return out
}
func (s *service) updateNotice(now time.Time) {
	roster := s.noticeDevices()
	for i := range roster {
		roster[i].LastAccessAt = 0
	} // Activity is not an authorization/roster change.
	b, _ := json.Marshal(roster)
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])
	n := &s.ownerNotice
	// Establish the initial roster without turning an agent restart into a
	// presence check. A fresh READY observation below still starts a notice.
	if n.challenge == "" {
		n.challenge = t.Random()
		n.session = t.Random()
		n.digest = digest
		n.approved = true
	}
	reset := n.digest != digest
	newSession := false
	freshPower := false
	snap := s.snapshot()
	if snap != nil {
		at := snap.FieldTimes["power"]
		if at > 0 && now.UnixMilli()-at >= 0 && now.UnixMilli()-at < 5000 {
			switch snap.Values["power"] {
			case "ready":
				freshPower = true
				if !n.ready {
					newSession = true
					reset = true
				}
				n.ready = true
				n.readyAt = now
			case "on", "sleep":
				freshPower = true
				n.ready = false
				n.readyAt = now
				n.lastBeat = time.Time{}
			}
		}
	}
	if !freshPower && n.ready && now.Sub(n.readyAt) >= 2*time.Second {
		// A READY/off/on cycle could have occurred during an observation gap.
		// Never carry a READY receipt silently across that gap.
		reset = true
		newSession = true
		n.ready = false
	}
	if newSession {
		n.session = t.Random()
		n.reminder = false
		n.closed = false
	}
	due := false
	for _, d := range s.store.State.Devices {
		if d.ExpiresAt < now.Add(7*24*time.Hour).Unix() {
			due = true
		}
	}
	if n.ready && due && !n.reminder {
		n.reminder = true
		reset = true
	}
	if reset {
		n.closed = false
		n.challenge = t.Random()
		n.digest = digest
		// Roster edits outside READY must not create an undisplayable notice gate.
		// Preserve an existing pending READY gate; a new READY still revokes.
		if n.ready || newSession || !freshPower {
			n.approved = false
		}
		n.visible = 0
		n.lastBeat = time.Time{}
	}
}
func (s *service) remoteAllowed(now time.Time) bool {
	if (s.integrityGuard && !applicationIntact()) || !s.store.Allowed(now) || !s.presenceAllowed(now) {
		return false
	}
	if !s.ownerGuard {
		return true
	} // Unit-test service instances only; main always enables it.
	s.updateNotice(now)
	return s.localChannel != nil && s.ownerNotice.approved
}
func (s *service) noticeState(now time.Time) map[string]any {
	s.updateNotice(now)
	n := &s.ownerNotice
	return map[string]any{"devices": s.noticeDevices(), "challenge": n.challenge, "digest": n.digest,
		"pending": (!n.approved || (n.reminder && !n.closed)) && len(s.store.State.Devices) > 0, "reminder": n.reminder, "session": n.session, "now": now.Unix(), "ready": n.ready && now.Sub(n.readyAt) < 2*time.Second, "remainingMs": max(int64(0), (5*time.Second - n.visible).Milliseconds())}
}
func (s *service) noticeBeat(challenge, digest string, visible bool, now time.Time) bool {
	s.updateNotice(now)
	n := &s.ownerNotice
	if challenge != n.challenge || digest != n.digest {
		return false
	}
	if !visible || !n.ready || now.Sub(n.readyAt) >= 2*time.Second || len(s.store.State.Devices) == 0 {
		n.lastBeat = time.Time{}
		return false
	}
	if !n.lastBeat.IsZero() {
		gap := now.Sub(n.lastBeat)
		if gap > 0 && gap <= time.Second {
			n.visible += gap
		}
	}
	n.lastBeat = now
	if n.visible >= 5*time.Second {
		n.approved = true
	}
	return n.approved
}
