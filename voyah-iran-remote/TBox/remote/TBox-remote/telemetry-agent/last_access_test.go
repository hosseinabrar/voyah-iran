package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestLastAccessOnlySuccessfulExchange(tt *testing.T) {
	store, err := t.Load(filepath.Join(tt.TempDir(), "state.json"))
	if err != nil {
		tt.Fatal(err)
	}
	key := make([]byte, 32)
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(time.Hour).Unix()
	store.State.Devices = []t.Device{{ID: "phone", Key: t.Encoding.EncodeToString(key), ExpiresAt: time.Now().Add(time.Hour).Unix()}}
	s := &service{store: store}
	call := func(kind string) string {
		id := t.Random()
		q, e := t.Seal(key, t.Envelope{Vehicle: store.State.Vehicle, Device: "phone", ID: id}, "request", t.Request{ID: id, Kind: kind, SentAt: time.Now().UnixMilli()})
		if e != nil {
			tt.Fatal(e)
		}
		out, e := s.handle(q)
		if e != nil {
			tt.Fatal(e)
		}
		var r t.Reply
		if e = t.Open(key, out, "reply", &r); e != nil {
			tt.Fatal(e)
		}
		return r.Status
	}
	if call("unsupported") != "unsupported" || store.State.Devices[0].LastAccessAt != 0 {
		tt.Fatal("rejected request counted")
	}
	if call("ping") != "ok" || store.State.Devices[0].LastAccessAt == 0 {
		tt.Fatal("successful exchange missing")
	}
	at := store.State.Devices[0].LastAccessAt
	restored, e := t.Load(store.Path)
	if e != nil || restored.State.Devices[0].LastAccessAt != at {
		tt.Fatal("activity not durable", e)
	}
	store.State.Devices[0].ExpiresAt = time.Now().Unix() - 1
	if call("ping") != "device_expired" || store.State.Devices[0].LastAccessAt != at {
		tt.Fatal("expired request changed activity")
	}
}

func TestActivityDoesNotResetOwnerNotice(tt *testing.T) {
	s, now := noticeFixture(tt)
	s.noticeState(now)
	s.ownerNotice.approved = true
	challenge, digest := s.ownerNotice.challenge, s.ownerNotice.digest
	s.store.State.Devices[0].LastAccessAt = now.Unix()
	s.store.State.Devices[0].LastExpiryReplyAt = now.Unix()
	s.noticeState(now)
	if !s.ownerNotice.approved || s.ownerNotice.challenge != challenge || s.ownerNotice.digest != digest {
		tt.Fatal("activity invalidated owner notice")
	}
	if s.noticeDevices()[0].LastAccessAt != now.Unix() {
		tt.Fatal("activity hidden from headunit")
	}
}

func TestExpiredWakeSMSRepliesWithoutWakeOrActivity(tt *testing.T) {
	store, e := t.Load(filepath.Join(tt.TempDir(), "state.json"))
	if e != nil {
		tt.Fatal(e)
	}
	store.State.Devices = []t.Device{{ID: "phone", ExpiresAt: time.Now().Unix() - 1, LastAccessAt: 123, WakeNumbers: []string{"+989121234567"}}}
	sent := make(chan string, 4)
	s := &service{store: store, smsSend: func(_ context.Context, number, body string) error { sent <- number + "|" + body; return nil }}
	if !s.receiveWakeSMS("09121234567", "وویا بیدار شو", "one") {
		tt.Fatal("not consumed")
	}
	select {
	case got := <-sent:
		if got != "+989121234567|"+expiredSMSBody {
			tt.Fatal(got)
		}
	case <-time.After(time.Second):
		tt.Fatal("no expiry SMS")
	}
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "one")
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "two")
	if s.receiveWakeSMS("09129999999", "وویا بیدار شو", "unknown") {
		tt.Fatal("unknown sender consumed")
	}
	if len(s.smsWake.grants) != 0 || store.State.Devices[0].LastAccessAt != 123 {
		tt.Fatal("expiry response woke car or counted as access")
	}
	select {
	case <-sent:
		tt.Fatal("duplicate expiry reply")
	case <-time.After(30 * time.Millisecond):
	}
	restored, e := t.Load(store.Path)
	if e != nil || restored.State.Devices[0].LastExpiryReplyAt == 0 {
		tt.Fatal("rate limit not durable", e)
	}
	// A valid device sharing the same wake number must take precedence.
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(time.Hour).Unix()
	store.State.Devices = append(store.State.Devices, t.Device{ID: "valid", ExpiresAt: time.Now().Add(time.Hour).Unix(), WakeNumbers: []string{"+989121234567"}})
	if !s.receiveWakeSMS("09121234567", "وویا بیدار شو", "three") || s.smsWake.grants["valid"] == nil {
		tt.Fatal("expired record shadowed valid owner")
	}
}
