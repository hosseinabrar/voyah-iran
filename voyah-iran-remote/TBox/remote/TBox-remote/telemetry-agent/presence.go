package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"strconv"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/release"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

const presenceLease = 30 * 24 * time.Hour

// All access is under store.Mu. Challenge freshness uses monotonic time in the
// running process; persisted deadlines survive restart. No BCM material involved.
type presenceRuntime struct {
	nonce, public string
	issued        time.Time
	storageFailed bool
	clockFloor    int64
}

func presenceKey(encoded string) (*ecdsa.PublicKey, error) {
	b, e := t.Encoding.DecodeString(encoded)
	if e != nil || len(b) > 256 {
		return nil, errors.New("invalid key")
	}
	value, e := x509.ParsePKIXPublicKey(b)
	if e != nil {
		return nil, e
	}
	key, ok := value.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("P256 required")
	}
	return key, nil
}
func (s *service) presenceChallenge(public string, now time.Time) (map[string]string, error) {
	if s.localChannel == nil {
		return nil, errors.New("no trusted channel")
	}
	if _, err := presenceKey(public); err != nil {
		return nil, err
	}
	pinned := s.store.State.Presence.PublicKey
	if pinned != "" && pinned != public {
		return nil, errors.New("identity changed")
	}
	nonce := t.Random()
	s.presence.nonce = nonce
	s.presence.public = public
	s.presence.issued = now
	return map[string]string{"challenge": nonce, "vehicle": s.store.State.Vehicle, "boot": s.localChannel.boot, "versionCode": strconv.Itoa(release.Current.Code), "versionName": release.Current.Name}, nil
}
func presenceMessage(vehicle, boot, nonce string) []byte {
	return []byte("VI-PRESENCE2|" + vehicle + "|" + boot + "|" + nonce + "|" + strconv.Itoa(release.Current.Code))
}
func (s *service) presenceProof(nonce, signature string, now time.Time) error {
	if s.store.State.Presence.MinimumVersion > release.Current.Code {
		return errors.New("update required")
	}
	r := &s.presence
	if s.localChannel == nil || nonce == "" || nonce != r.nonce || now.Sub(r.issued) < 0 || now.Sub(r.issued) > 30*time.Second {
		return errors.New("stale challenge")
	}
	public := r.public
	r.nonce = "" // one attempt, including a bad signature
	key, err := presenceKey(public)
	if err != nil {
		return err
	}
	sig, err := t.Encoding.DecodeString(signature)
	if err != nil || len(sig) > 80 {
		return errors.New("invalid signature")
	}
	sum := sha256.Sum256(presenceMessage(s.store.State.Vehicle, s.localChannel.boot, nonce))
	if !ecdsa.VerifyASN1(key, sum[:], sig) {
		return errors.New("bad proof")
	}
	previous := s.store.State.Presence
	if previous.PublicKey != "" && previous.PublicKey != public {
		return errors.New("identity changed")
	}
	if now.Unix() < previous.LastVerified || now.Unix() < previous.LastClock || now.Unix() < s.presence.clockFloor {
		return errors.New("clock rollback")
	}
	s.store.State.Presence.PublicKey = public
	s.store.State.Presence.LastVerified = now.Unix()
	s.store.State.Presence.LastClock = now.Unix()
	s.store.State.Presence.CheckSince = 0
	s.store.State.Presence.Suspended = false
	if err = s.store.Save(); err != nil {
		s.store.State.Presence = previous
		r.storageFailed = true
		return err
	}
	r.storageFailed = false
	return nil
}
func (s *service) updatePresence(now time.Time) {
	if !s.presenceGuard {
		return
	}
	previous := s.store.State.Presence
	p := &s.store.State.Presence
	rollback := now.Unix()+5 < p.LastClock || now.Unix()+5 < s.presence.clockFloor
	if now.Unix() > s.presence.clockFloor {
		s.presence.clockFloor = now.Unix()
	}
	if now.Unix() >= p.LastClock+60 {
		p.LastClock = now.Unix()
	}
	// Do not infer a failed headunit verification from generic "on" telemetry.
	// Periodic RTC/telemetry wakes can produce that state while parked, without
	// READY ever being entered or the owner notice having a chance to appear.
	// Failed READY notice sessions are counted independently by updateNotice.
	if p.CheckSince != 0 || p.Awake {
		p.CheckSince = 0
		p.Awake = false
	}
	if rollback || p.LastVerified > now.Unix()+5 {
		p.Suspended = true
	} else if p.Suspended {
		// Older releases also suspended presence after a generic 120s power-on
		// timeout. That is superseded by the durable three-failed-READY rule.
		// Clock rollback remains independently enforced by the high-water mark.
		p.Suspended = false
	}
	if *p != previous {
		if err := s.store.Save(); err != nil {
			s.store.State.Presence = previous
			s.presence.storageFailed = true
		}
	}
}
func (s *service) presenceAllowed(now time.Time) bool {
	if s.store.State.Presence.MinimumVersion > release.Current.Code {
		return false
	}
	if !s.presenceGuard {
		return true
	} // Unit-test instances only; production always enables.
	s.updatePresence(now)
	p := s.store.State.Presence
	clockValid := now.Unix()+5 >= p.LastClock && now.Unix()+5 >= s.presence.clockFloor
	return !s.presence.storageFailed && clockValid && p.PublicKey != "" && p.LastVerified > 0 && now.Unix() >= p.LastVerified && now.Unix()-p.LastVerified < int64(presenceLease/time.Second)
}
