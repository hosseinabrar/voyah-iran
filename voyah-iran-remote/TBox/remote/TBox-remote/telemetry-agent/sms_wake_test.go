package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/sms"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestWakeSMSIsConsumedAndBounded(tst *testing.T) {
	dir := tst.TempDir()
	store, err := t.Load(filepath.Join(dir, "state.json"))
	if err != nil {
		tst.Fatal(err)
	}
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(time.Hour).Unix()
	store.State.Devices = []t.Device{{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: "phone", WakeNumbers: []string{"+989358624411"}}}
	s := &service{store: store}
	inbox, err := sms.Load(filepath.Join(dir, "messages.json"))
	if err != nil {
		tst.Fatal(err)
	}
	inbox.Intercept = s.receiveWakeSMS
	if err := inbox.Receive("۰۹۳۵۸۶۲۴۴۱۱", "وویا بیدار شو", "unique"); err != nil {
		tst.Fatal(err)
	}
	remaining := s.smsWakeRemainingLocked(time.Now())
	if remaining < 179000 || remaining > 180000 {
		tst.Fatal(remaining)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "messages.json"))
	if strings.Contains(string(b), "وویا") || strings.Contains(string(b), "9358624411") {
		tst.Fatal("wake SMS persisted")
	}
	before := s.smsWake.grants["phone"].until
	inbox.Receive("+989358624411", "وویا بیدار شو", "unique")
	if !s.smsWake.grants["phone"].until.Equal(before) {
		tst.Fatal("redelivery extended window")
	}
	inbox.Receive("+989358624411", "وویا بیدار شو", "new")
	if !s.smsWake.grants["phone"].until.After(before) {
		tst.Fatal("new message did not restart window")
	}
	if s.receiveWakeSMS("+989358624412", "وویا بیدار شو", "unauthorized") {
		tst.Fatal("unauthorized sender")
	}
	if s.receiveWakeSMS("+989358624411", "متن وویا بیدار شو", "wrong") {
		tst.Fatal("substring accepted")
	}
	store.State.Devices = nil
	if s.smsWakeRemainingLocked(time.Now()) != 0 {
		tst.Fatal("unpaired lease")
	}
}
func TestWakeSMSExpiredSubscriptionAndDeadline(tst *testing.T) {
	s := &service{store: &t.Store{State: t.State{Devices: []t.Device{{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: "p", WakeNumbers: []string{"+989358624411"}}}}}}
	if !s.receiveWakeSMS("+989358624411", "وویا بیدار شو", "expired") {
		tst.Fatal("recognized SMS should be consumed")
	}
	if len(s.smsWake.grants) != 0 {
		tst.Fatal("expired subscription woke car")
	}
	s.store.State.RemoteAccess = true
	s.store.State.Expires = time.Now().Add(time.Hour).Unix()
	s.smsWake.grants = map[string]*smsWakeGrant{"p": {owner: "p", number: "+989358624411", until: time.Now().Add(-time.Second)}}
	if s.smsWakeRemainingLocked(time.Now()) != 0 {
		tst.Fatal("expired deadline")
	}
}
