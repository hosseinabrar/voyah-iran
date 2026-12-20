package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/sms"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestOfflineLocationAuthorizedFreshAndDeduplicated(test *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, _ := t.Load(filepath.Join(test.TempDir(), "state.json"))
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(time.Hour).Unix()
	store.State.Devices = []t.Device{{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: "phone", WakeNumbers: []string{"+989358624411"}}}
	sent := make(chan string, 4)
	s := &service{store: store, ctx: ctx, smsSend: func(ctx context.Context, to, body string) error { sent <- to + "|" + body; return nil }}
	s.security.location = &vehicleLocation{Latitude: 35, Longitude: 51, At: time.Now().Add(-time.Minute).UnixMilli()}
	inbox, _ := sms.Load(filepath.Join(test.TempDir(), "messages.json"))
	inbox.Intercept = s.receiveWakeSMS
	if s.receiveWakeSMS("09358624412", "لوکیشن", "unauthorized") {
		test.Fatal("unauthorized intercepted")
	}
	if s.receiveWakeSMS("09358624411", "متن لوکیشن", "not-exact") {
		test.Fatal("substring accepted")
	}
	if err := inbox.Receive("۰۹۳۵۸۶۲۴۴۱۱", "لوکیشن", "test-request"); err != nil {
		test.Fatal(err)
	}
	if s.smsWakeRemainingLocked(time.Now()) != 0 {
		test.Fatal("location opened websocket window")
	}
	if s.wakeRemainingLocked(&s.locationWake, time.Now()) < 179000 {
		test.Fatal("not awake")
	}
	select {
	case <-sent:
		test.Fatal("stale location sent")
	case <-time.After(20 * time.Millisecond):
	}
	s.security.mu.Lock()
	s.security.location = &vehicleLocation{Latitude: 35.123456, Longitude: 51.123456, At: time.Now().UnixMilli()}
	s.security.mu.Unlock()
	select {
	case body := <-sent:
		if !strings.Contains(body, "+989358624411|موقعیت خودرو\nhttps://maps.google.com/?q=35.123456,51.123456") {
			test.Fatal(body)
		}
	case <-time.After(2 * time.Second):
		test.Fatal("no reply")
	}
	s.receiveWakeSMS("+989358624411", "لوکیشن", "test-request")
	select {
	case <-sent:
		test.Fatal("duplicate reply")
	case <-time.After(20 * time.Millisecond):
	}
	store.Mu.Lock()
	store.State.Devices = nil
	store.Mu.Unlock()
	if s.locationSMSAuthorized("phone", "+989358624411") {
		test.Fatal("unpaired sender remains authorized")
	}
}
func TestOfflineLocationRejectsOldFix(test *testing.T) {
	s := &service{}
	now := time.Now()
	s.security.location = &vehicleLocation{Latitude: 35, Longitude: 51, At: now.Add(-time.Second).UnixMilli()}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if s.awaitSMSLocation(ctx, now) != nil {
		test.Fatal("returned stale fix")
	}
}
