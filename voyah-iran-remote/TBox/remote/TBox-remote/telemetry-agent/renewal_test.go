package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestRenewalThresholdAndLatch(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.store.State.Devices[0].ExpiresAt = now.Add(7 * 24 * time.Hour).Unix()
	state := s.noticeState(now)
	if state["reminder"] != false {
		tt.Fatal("seven whole days should not trigger")
	}
	s.store.State.Devices[0].ExpiresAt--
	if s.noticeState(now)["reminder"] != false {
		tt.Fatal("expiry created a mid-session reminder")
	}
	writePower(tt, s, now, "on")
	s.noticeState(now)
	writePower(tt, s, now, "ready")
	state = s.noticeState(now)
	if state["reminder"] != true {
		tt.Fatal("under seven days should trigger")
	}
	session := state["session"]
	s.store.State.Devices = append(s.store.State.Devices, t.Device{ID: "healthy", ExpiresAt: now.Add(23 * 24 * time.Hour).Unix()})
	if len(s.noticeState(now)["devices"].([]t.Device)) != 2 {
		tt.Fatal("healthy devices omitted")
	}
	s.store.State.Devices[0].ExpiresAt = now.Add(30 * 24 * time.Hour).Unix()
	s.ownerNotice.approved = true
	state = s.noticeState(now)
	if state["reminder"] != true || state["pending"] != true || state["session"] != session {
		tt.Fatal("renewal switched to notice one or auto closed")
	}
	s.ownerNotice.closed = true
	s.ownerNotice.approved = true
	if s.noticeState(now)["pending"] != false {
		tt.Fatal("dismiss did not stick")
	}
	writePower(tt, s, now, "sleep")
	s.updateNotice(now)
	writePower(tt, s, now, "ready")
	if s.noticeState(now)["reminder"] != false {
		tt.Fatal("reminder did not reset on next READY")
	}
}
func TestRenewalLocalActionsRequireVisibleBoundNotice(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.headunit = "172.16.104.40"
	writeManagementKey(tt, s, true, now)
	s.store.Path = filepath.Join(tt.TempDir(), "state.json")
	s.store.State.Devices[0].ExpiresAt = now.Add(time.Hour).Unix()
	if e := s.store.Save(); e != nil {
		tt.Fatal(e)
	}
	s.noticeState(now)
	call := func(action, digest string) int {
		body, _ := json.Marshal(map[string]any{"action": action, "id": "phone", "challenge": s.ownerNotice.challenge, "digest": digest})
		r := httptest.NewRequest("POST", "/local", bytes.NewReader(body))
		r.RemoteAddr = "172.16.104.40:1234"
		w := httptest.NewRecorder()
		s.local(w, r)
		return w.Code
	}
	if call("notice-renew", s.ownerNotice.digest) != 409 {
		tt.Fatal("invisible renewal accepted")
	}
	s.noticeBeat(s.ownerNotice.challenge, s.ownerNotice.digest, true, time.Now())
	if call("notice-renew", "forged") != 409 {
		tt.Fatal("forged roster accepted")
	}
	if call("notice-renew", s.ownerNotice.digest) != 200 {
		tt.Fatal("visible renewal failed")
	}
	remaining := s.store.State.Devices[0].ExpiresAt - time.Now().Unix()
	if remaining < 30*86400-2 || remaining > 30*86400 {
		tt.Fatal("renewal is not exactly thirty days from now")
	}
	s.noticeBeat(s.ownerNotice.challenge, s.ownerNotice.digest, true, time.Now())
	if call("notice-dismiss", s.ownerNotice.digest) != 200 || !s.ownerNotice.closed {
		tt.Fatal("explicit close failed")
	}
	// A subsequent READY supports revocation directly in the reminder.
	s.store.State.Devices[0].ExpiresAt = now.Unix()
	s.noticeState(now)
	s.noticeBeat(s.ownerNotice.challenge, s.ownerNotice.digest, true, time.Now())
	if call("notice-revoke", s.ownerNotice.digest) != 200 || len(s.store.State.Devices) != 0 {
		tt.Fatal("revoke failed")
	}
	restored, e := t.Load(s.store.Path)
	if e != nil || len(restored.State.Devices) != 0 {
		tt.Fatal("revocation not durable")
	}
}
func TestExpiredPhoneDeniedRegardlessOfNoticeApproval(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.store.Path = filepath.Join(tt.TempDir(), "state.json")
	s.store.State.Seen = map[string]int64{}
	s.store.State.Vehicle = "vehicle"
	key := make([]byte, 32)
	s.store.State.Devices[0].Key = t.Encoding.EncodeToString(key)
	s.store.State.Devices[0].ExpiresAt = now.Unix()
	s.noticeState(now)
	s.ownerNotice.approved = true
	for _, kind := range []string{"snapshot", "security", "sms", "vehicle-command", "battery-command", "ping"} {
		id := t.Random()
		q, _ := t.Seal(key, t.Envelope{Vehicle: "vehicle", Device: "phone", ID: id}, "request", t.Request{ID: id, Kind: kind, SentAt: now.UnixMilli()})
		out, e := s.handle(q)
		if e != nil {
			tt.Fatal(e)
		}
		var reply t.Reply
		if e = t.Open(key, out, "reply", &reply); e != nil || reply.Status != "device_expired" {
			tt.Fatal("expired phone accepted", kind, e, reply.Status)
		}
	}
	if s.locationSMSAuthorized("phone", "+989121234567") {
		tt.Fatal("expired SMS location accepted")
	}
}

func TestManagementPageRenewsWithoutReminderOrREADY(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.headunit = "172.16.104.40"
	writeManagementKey(tt, s, true, now)
	s.store.Path = filepath.Join(tt.TempDir(), "state.json")
	s.store.State.Devices[0].ExpiresAt = now.Unix() - 1
	writePower(tt, s, now, "sleep")
	writeManagementKey(tt, s, true, now)
	if err := s.store.Save(); err != nil {
		tt.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/local", bytes.NewBufferString(`{"action":"renew","id":"phone"}`))
	r.RemoteAddr = "172.16.104.40:1234"
	w := httptest.NewRecorder()
	s.local(w, r)
	if w.Code != 200 || !s.store.State.Devices[0].Active(time.Now()) {
		tt.Fatal("management renewal failed", w.Code)
	}
	if s.store.State.Devices[0].ExpiresAt > time.Now().Add(30*24*time.Hour).Unix() {
		tt.Fatal("validity accumulated")
	}
	r = httptest.NewRequest("POST", "/local", bytes.NewBufferString(`{"action":"renew","id":"phone"}`))
	r.RemoteAddr = "172.16.104.50:1234"
	w = httptest.NewRecorder()
	s.local(w, r)
	if w.Code != 403 {
		tt.Fatal("untrusted local source renewed phone")
	}
}
