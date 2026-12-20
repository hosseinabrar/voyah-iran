package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func noticeFixture(tt *testing.T) (*service, time.Time) {
	tt.Helper()
	now := time.Now()
	s := &service{ownerGuard: true, localChannel: &localChannel{}, snapshotPath: filepath.Join(tt.TempDir(), "snapshot.json"), store: &t.Store{Path: filepath.Join(tt.TempDir(), "state.json"), State: t.State{RemoteAccess: true, Expires: now.Add(time.Hour).Unix(), Devices: []t.Device{{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: "phone", Name: "Owner", Key: "secret", WakeNumbers: []string{"+989121234567"}}}}}}
	writePower(tt, s, now, "ready")
	return s, now
}
func writePower(tt *testing.T, s *service, now time.Time, power string) {
	tt.Helper()
	b, _ := json.Marshal(t.Snapshot{ObservedAt: now.UnixMilli(), FieldTimes: map[string]int64{"power": now.UnixMilli()}, Values: map[string]any{"power": power}})
	if e := os.WriteFile(s.snapshotPath, b, 0600); e != nil {
		tt.Fatal(e)
	}
}
func TestNoticeRejectsForgedEarlyStaleAndChangedRoster(tt *testing.T) {
	s, now := noticeFixture(tt)
	if noticeReceiptAllowed(s, now) {
		tt.Fatal("no receipt")
	}
	s.noticeState(now)
	ch, d := s.ownerNotice.challenge, s.ownerNotice.digest
	if s.noticeBeat("forged", d, true, now) {
		tt.Fatal("forged challenge")
	}
	for i := 0; i <= 20; i++ {
		at := now.Add(time.Duration(i) * 250 * time.Millisecond)
		writePower(tt, s, at, "ready")
		s.noticeBeat(ch, d, true, at)
		if i < 20 && noticeReceiptAllowed(s, at) {
			tt.Fatal("early approval")
		}
	}
	at := now.Add(5 * time.Second)
	if !noticeReceiptAllowed(s, at) {
		tt.Fatal("valid receipt not accepted")
	}
	for _, dev := range s.noticeDevices() {
		if dev.Key != "" {
			tt.Fatal("key leaked")
		}
	}
	s.ownerNotice.approved = false // A pending notice must bind the current roster.
	s.store.State.Devices[0].Name = "Changed"
	if noticeReceiptAllowed(s, at) {
		tt.Fatal("roster mutation retained approval")
	}
	if s.noticeBeat(ch, d, true, at) {
		tt.Fatal("old digest accepted")
	}
}
func TestNoticeGapsCameraAndReadyFailClosed(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.noticeState(now)
	ch, d := s.ownerNotice.challenge, s.ownerNotice.digest
	s.noticeBeat(ch, d, true, now)
	writePower(tt, s, now.Add(4*time.Second), "ready")
	s.noticeBeat(ch, d, true, now.Add(4*time.Second))
	if s.ownerNotice.visible != 0 {
		tt.Fatal("long unobserved gap counted")
	}
	s.noticeBeat(ch, d, false, now.Add(4100*time.Millisecond))
	s.noticeBeat(ch, d, true, now.Add(4200*time.Millisecond))
	if s.ownerNotice.visible != 0 {
		tt.Fatal("covered camera interval counted")
	}
	s.ownerNotice.approved = true
	writePower(tt, s, now.Add(4300*time.Millisecond), "sleep")
	s.updateNotice(now.Add(4300 * time.Millisecond))
	writePower(tt, s, now.Add(4400*time.Millisecond), "ready")
	if noticeReceiptAllowed(s, now.Add(4400*time.Millisecond)) {
		tt.Fatal("new READY did not revoke")
	}
	s.ownerNotice.approved = true
	s.ownerNotice = ownerNotice{}
	if noticeReceiptAllowed(s, now.Add(4400*time.Millisecond)) {
		tt.Fatal("fresh READY after restart did not require notice")
	}
	s.ownerNotice.approved = true
	s.localChannel = nil
	if noticeReceiptAllowed(s, now.Add(4400*time.Millisecond)) {
		tt.Fatal("missing provisioned key allowed")
	}
}

func TestNoticeRejectsMissingAndStaleCAN(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.noticeState(now)
	ch, d := s.ownerNotice.challenge, s.ownerNotice.digest
	os.Remove(s.snapshotPath)
	if s.noticeBeat(ch, d, true, now.Add(3*time.Second)) {
		tt.Fatal("unknown readiness approved")
	}
	if s.ownerNotice.visible != 0 {
		tt.Fatal("unknown readiness counted")
	}
	s.store.State.Devices = append(s.store.State.Devices, t.Device{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: "hidden", Name: "Other"})
	s.ownerNotice.approved = false
	if noticeReceiptAllowed(s, now) {
		tt.Fatal("new device not bound to receipt")
	}
}

func TestNoticeGateCoversEveryPhoneRequestKind(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.store.State.NoticeHistory.Failures = 3
	s.store.Path = filepath.Join(tt.TempDir(), "state.json")
	s.store.State.Seen = map[string]int64{}
	s.store.State.Vehicle = "vehicle"
	key := make([]byte, 32)
	s.store.State.Devices[0].Key = t.Encoding.EncodeToString(key)
	for _, kind := range []string{"snapshot", "security", "sms", "vehicle-command", "battery-command", "ping"} {
		id := t.Random()
		q, e := t.Seal(key, t.Envelope{Vehicle: "vehicle", Device: "phone", ID: id}, "request", t.Request{ID: id, Kind: kind, SentAt: now.UnixMilli()})
		if e != nil {
			tt.Fatal(e)
		}
		reply, e := s.handle(q)
		if e != nil {
			tt.Fatal(e)
		}
		var decoded t.Reply
		if e = t.Open(key, reply, "reply", &decoded); e != nil {
			tt.Fatal(e)
		}
		if decoded.Status != "owner_notice_required" || decoded.Snapshot != nil || decoded.Control != nil || decoded.SMS != nil || decoded.Security != nil {
			tt.Fatalf("unapproved %s leaked data or ran: %#v", kind, decoded)
		}
	}
	if s.locationSMSAuthorized("phone", "+989121234567") {
		tt.Fatal("offline location bypassed notice")
	}
}

func TestNoticeApprovalSurvivesUnknownReadyGap(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.noticeState(now)
	s.ownerNotice.approved = true
	os.Remove(s.snapshotPath)
	if !noticeReceiptAllowed(s, now.Add(3*time.Second)) {
		tt.Fatal("telemetry gap invented a READY session")
	}
}

func TestNoticeRestartAloneDoesNotBlockRemoteOrSMS(tt *testing.T) {
	for _, power := range []string{"sleep", "on", "unknown"} {
		tt.Run(power, func(tt *testing.T) {
			s, now := noticeFixture(tt)
			if power == "unknown" {
				os.Remove(s.snapshotPath)
			} else {
				writePower(tt, s, now, power)
			}
			if !noticeReceiptAllowed(s, now) {
				tt.Fatal("startup alone blocked remote")
			}
			if !s.locationSMSAuthorized("phone", "+989121234567") {
				tt.Fatal("startup alone blocked SMS location")
			}
			s.ownerNotice = ownerNotice{}
			if !noticeReceiptAllowed(s, now) {
				tt.Fatal("restart alone blocked remote")
			}
			writePower(tt, s, now, "ready")
			if noticeReceiptAllowed(s, now) {
				tt.Fatal("fresh READY failed to require notice")
			}
		})
	}
}

func TestPairingOutsideReadyDoesNotBlockSMS(tt *testing.T) {
	s, now := noticeFixture(tt)
	writePower(tt, s, now, "on")
	if !noticeReceiptAllowed(s, now) {
		tt.Fatal("initial authorization")
	}
	s.store.State.Devices = append(s.store.State.Devices, t.Device{ID: "new", Name: "New", ExpiresAt: now.Add(30 * 24 * time.Hour).Unix()})
	if !noticeReceiptAllowed(s, now) {
		tt.Fatal("pairing outside READY blocked access")
	}
	writePower(tt, s, now, "ready")
	if noticeReceiptAllowed(s, now) {
		tt.Fatal("READY notice gate lost")
	}
	writePower(tt, s, now, "on")
	s.store.State.Devices[0].Name = "Edited"
	if noticeReceiptAllowed(s, now) {
		tt.Fatal("pending READY receipt bypassed")
	}
}

func TestCompletedNoticeOnlyRepeatsOnObservedReadyEdge(tt *testing.T) {
	s, now := noticeFixture(tt)
	now = now.Add(-11 * time.Second)
	writePower(tt, s, now, "ready")
	s.noticeState(now)
	s.ownerNotice.approved = true
	session := s.ownerNotice.session
	os.Remove(s.snapshotPath)
	s.noticeState(now.Add(10 * time.Second))
	at := now.Add(11 * time.Second)
	writePower(tt, s, at, "ready")
	if state := s.noticeState(at); state["pending"] != false || s.ownerNotice.session != session {
		tt.Fatal("gap reopened notice", state)
	}
	s.store.State.Devices[0].Name = "Updated"
	s.store.State.Devices[0].ExpiresAt = at.Add(time.Hour).Unix()
	if state := s.noticeState(at); state["pending"] != false {
		tt.Fatal("roster/expiry reopened completed notice", state)
	}
	writePower(tt, s, at, "on")
	s.noticeState(at)
	writePower(tt, s, at, "ready")
	if state := s.noticeState(at); state["pending"] != true || state["reminder"] != true || s.ownerNotice.session == session {
		tt.Fatal("real READY did not start reminder", state)
	}
}

// Receipt validation remains strict even while authorization has a grace period.
func noticeReceiptAllowed(s *service, now time.Time) bool {
	s.updateNotice(now)
	return s.localChannel != nil && s.ownerNotice.approved && !s.ownerNotice.persistFailed
}

func TestThreeFailedReadySessionsAndRecovery(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.presenceGuard = true
	s.store.State.Presence.PublicKey = "pinned-headunit-key"
	s.store.State.Presence.LastVerified = now.Unix()
	s.store.State.Presence.LastClock = now.Unix()
	for i := 1; i <= 3; i++ {
		writePower(tt, s, now, "ready")
		if !s.remoteAllowed(now) {
			tt.Fatal("blocked before third failed session completed", i)
		}
		session := s.ownerNotice.session
		os.Remove(s.snapshotPath)
		s.updateNotice(now.Add(time.Second))
		if s.ownerNotice.failures != i-1 {
			tt.Fatal("gap counted")
		}
		writePower(tt, s, now, "ready")
		s.updateNotice(now)
		if s.ownerNotice.session != session {
			tt.Fatal("gap created session")
		}
		loaded, err := t.Load(s.store.Path)
		if err != nil {
			tt.Fatal(err)
		}
		s.store = loaded
		s.ownerNotice = ownerNotice{} // process restart must resume, not increment
		s.updateNotice(now)
		if s.ownerNotice.failures != i-1 {
			tt.Fatal("restart counted")
		}
		writePower(tt, s, now, "on")
		s.updateNotice(now)
		if got := s.remoteAllowed(now); got != (i < 3) {
			tt.Fatal("wrong threshold", i, got)
		}
	}
	s.ownerNotice = ownerNotice{}
	if s.remoteAllowed(now) {
		tt.Fatal("restart bypassed threshold")
	}
	writePower(tt, s, now, "ready")
	s.noticeState(now)
	ch, d := s.ownerNotice.challenge, s.ownerNotice.digest
	for i := 0; i <= 20; i++ {
		at := now.Add(time.Duration(i) * 250 * time.Millisecond)
		writePower(tt, s, at, "ready")
		s.noticeBeat(ch, d, true, at)
	}
	if s.ownerNotice.failures != 0 || !s.remoteAllowed(now.Add(5*time.Second)) {
		tt.Fatal("successful display did not restore access")
	}
}
