package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/internal/telemetry"
)

func noticeFixture(tt *testing.T) (*service, time.Time) {
	tt.Helper()
	now := time.Now()
	s := &service{ownerGuard: true, localChannel: &localChannel{}, snapshotPath: filepath.Join(tt.TempDir(), "snapshot.json"), store: &t.Store{State: t.State{RemoteAccess: true, Expires: now.Add(time.Hour).Unix(), Devices: []t.Device{{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: "phone", Name: "Owner", Key: "secret", WakeNumbers: []string{"+989121234567"}}}}}}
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
	if s.remoteAllowed(now) {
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
		if i < 20 && s.remoteAllowed(at) {
			tt.Fatal("early approval")
		}
	}
	at := now.Add(5 * time.Second)
	if !s.remoteAllowed(at) {
		tt.Fatal("valid receipt not accepted")
	}
	for _, dev := range s.noticeDevices() {
		if dev.Key != "" {
			tt.Fatal("key leaked")
		}
	}
	s.store.State.Devices[0].Name = "Changed"
	if s.remoteAllowed(at) {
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
	if s.remoteAllowed(now.Add(4400 * time.Millisecond)) {
		tt.Fatal("new READY did not revoke")
	}
	s.ownerNotice.approved = true
	s.ownerNotice = ownerNotice{}
	if s.remoteAllowed(now.Add(4400 * time.Millisecond)) {
		tt.Fatal("fresh READY after restart did not require notice")
	}
	s.ownerNotice.approved = true
	s.localChannel = nil
	if s.remoteAllowed(now.Add(4400 * time.Millisecond)) {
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
	s.ownerNotice.approved = true
	if s.remoteAllowed(now) {
		tt.Fatal("new device not bound to receipt")
	}
}

func TestNoticeGateCoversEveryPhoneRequestKind(tt *testing.T) {
	s, now := noticeFixture(tt)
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

func TestNoticeApprovalDoesNotSurviveUnknownReadyGap(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.noticeState(now)
	s.ownerNotice.approved = true
	os.Remove(s.snapshotPath)
	if s.remoteAllowed(now.Add(3 * time.Second)) {
		tt.Fatal("receipt survived an unobserved READY gap")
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
			if !s.remoteAllowed(now) {
				tt.Fatal("startup alone blocked remote")
			}
			if !s.locationSMSAuthorized("phone", "+989121234567") {
				tt.Fatal("startup alone blocked SMS location")
			}
			s.ownerNotice = ownerNotice{}
			if !s.remoteAllowed(now) {
				tt.Fatal("restart alone blocked remote")
			}
			writePower(tt, s, now, "ready")
			if s.remoteAllowed(now) {
				tt.Fatal("fresh READY failed to require notice")
			}
		})
	}
}

func TestPairingOutsideReadyDoesNotBlockSMS(tt *testing.T) {
	s, now := noticeFixture(tt)
	writePower(tt, s, now, "on")
	if !s.remoteAllowed(now) {
		tt.Fatal("initial authorization")
	}
	s.store.State.Devices = append(s.store.State.Devices, t.Device{ID: "new", Name: "New", ExpiresAt: now.Add(30 * 24 * time.Hour).Unix()})
	if !s.remoteAllowed(now) {
		tt.Fatal("pairing outside READY blocked access")
	}
	writePower(tt, s, now, "ready")
	if s.remoteAllowed(now) {
		tt.Fatal("READY notice gate lost")
	}
	writePower(tt, s, now, "on")
	s.store.State.Devices[0].Name = "Edited"
	if s.remoteAllowed(now) {
		tt.Fatal("pending READY receipt bypassed")
	}
}
