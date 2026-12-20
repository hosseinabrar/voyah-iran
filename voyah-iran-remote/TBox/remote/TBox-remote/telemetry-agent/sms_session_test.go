package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func sessionFixture(test *testing.T) *service {
	test.Helper()
	store, e := t.Load(filepath.Join(test.TempDir(), "state.json"))
	if e != nil {
		test.Fatal(e)
	}
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(time.Hour).Unix()
	for i, number := range []string{"+989121234567", "+989121234568"} {
		store.State.Devices = append(store.State.Devices, t.Device{ID: []string{"one", "two"}[i], Key: t.Encoding.EncodeToString(make([]byte, 32)), WakeNumbers: []string{number}, ExpiresAt: time.Now().Add(time.Hour).Unix()})
	}
	return &service{store: store, smsSessionGuard: true}
}
func sessionRequest(test *testing.T, s *service, device, kind string) t.Envelope {
	test.Helper()
	q := t.Envelope{Vehicle: s.store.State.Vehicle, Device: device, ID: t.Random()}
	q, e := t.Seal(make([]byte, 32), q, "request", t.Request{ID: q.ID, Kind: kind, SentAt: time.Now().UnixMilli()})
	if e != nil {
		test.Fatal(e)
	}
	return q
}
func TestSMSSessionOnlyOwnerAndNoImplicitExtension(test *testing.T) {
	s := sessionFixture(test)
	for _, kind := range []string{"ping", "snapshot", "sms", "security", "vehicle-command", "battery-command"} {
		if _, e := s.handle(sessionRequest(test, s, "one", kind)); e == nil {
			test.Fatal("request without SMS", kind)
		}
	}
	if s.receiveWakeSMS("09121234567", "سلام", "random") || !s.relayDeadline().IsZero() {
		test.Fatal("random message opened relay")
	}
	if s.receiveWakeSMS("09121234569", "وویا بیدار شو", "outsider") || !s.relayDeadline().IsZero() {
		test.Fatal("unknown number opened relay")
	}
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "one")
	until := s.smsWake.grants["one"].until
	if _, e := s.handle(sessionRequest(test, s, "one", "ping")); e != nil {
		test.Fatal(e)
	}
	for _, kind := range []string{"ping", "snapshot", "sms", "security", "vehicle-command", "battery-command"} {
		if _, e := s.handle(sessionRequest(test, s, "two", kind)); e == nil {
			test.Fatal("other owner received reply", kind)
		}
	}
	if s.smsWake.grants["one"].until != until {
		test.Fatal("poll extended SMS deadline")
	}
	s.receiveWakeSMS("09121234568", "وویا بیدار شو", "two")
	if _, e := s.handle(sessionRequest(test, s, "one", "ping")); e != nil {
		test.Fatal("second SMS revoked first owner", e)
	}
	if _, e := s.handle(sessionRequest(test, s, "two", "ping")); e != nil {
		test.Fatal(e)
	}
	s.smsWake.grants["one"].until = time.Now().Add(-time.Millisecond)
	s.smsWake.grants["two"].until = time.Now().Add(-time.Millisecond)
	if _, e := s.handle(sessionRequest(test, s, "two", "ping")); e == nil || !s.relayDeadline().IsZero() {
		test.Fatal("expired session accepted")
	}
}
func TestAmbiguousSMSNumberAndRevocation(test *testing.T) {
	s := sessionFixture(test)
	s.store.State.Devices[1].WakeNumbers = s.store.State.Devices[0].WakeNumbers
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "ambiguous")
	if !s.relayDeadline().IsZero() {
		test.Fatal("ambiguous owner chosen")
	}
	s.store.State.Devices[1].WakeNumbers = nil
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "valid")
	s.store.State.Devices[0].WakeNumbers = nil
	if !s.relayDeadline().IsZero() {
		test.Fatal("revoked number kept session")
	}
}
func TestPairingExceptionIsOneMinuteAndNotDeviceAccess(test *testing.T) {
	s := sessionFixture(test)
	signing := pairingFixture(test, s)
	writeManagementKey(test, s, true, time.Now())
	inv, e := s.store.InviteWithNumbers("three", []string{"09121234569"}, time.Now())
	if e != nil {
		test.Fatal(e)
	}
	if left := time.Until(s.relayDeadline()); left <= 58*time.Second || left > time.Minute {
		test.Fatal(left)
	}
	if _, e := s.handle(sessionRequest(test, s, "one", "ping")); e == nil {
		test.Fatal("invitation allowed ordinary device")
	}
	phone, _ := t.GenerateKey()
	key, _ := t.Encoding.DecodeString(inv.Secret)
	q := t.Envelope{Vehicle: s.store.State.Vehicle, Device: inv.ID, ID: t.Random()}
	q, _ = t.Seal(key, q, "request", map[string]any{"id": q.ID, "sentAt": time.Now().UnixMilli(), "public": t.Encoding.EncodeToString(phone.PublicKey().Bytes()), "grant": testPairGrant(test, s, signing, inv, t.Encoding.EncodeToString(phone.PublicKey().Bytes()))})
	if _, e := s.handle(q); e != nil {
		test.Fatal(e)
	}
	if !s.relayDeadline().IsZero() {
		test.Fatal("consumed invitation kept relay open")
	}
	newPhone := s.store.State.Devices[2]
	if s.smsSessionAllowsLocked(newPhone.ID, time.Now()) {
		test.Fatal("pairing implicitly opened SMS window")
	}
}
func TestSocketDropsOtherPhoneAndClosesWithoutTraffic(test *testing.T) {
	s := sessionFixture(test)
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "socket")
	s.smsWake.grants["one"].until = time.Now().Add(400 * time.Millisecond)
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e != nil {
			return
		}
		s.serveStream(context.Background(), c)
		close(done)
	}))
	defer server.Close()
	c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if e != nil {
		test.Fatal(e)
	}
	defer c.Close()
	c.WriteJSON(sessionRequest(test, s, "two", "ping"))
	own := sessionRequest(test, s, "one", "ping")
	c.WriteJSON(own)
	c.SetReadDeadline(time.Now().Add(time.Second))
	var response t.Envelope
	if e = c.ReadJSON(&response); e != nil || response.ID != own.ID {
		test.Fatal("wrong owner reply", response.ID, e)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		test.Fatal("idle websocket survived expiry")
	}
}
func TestNoRelayDialAtBootOrRandomSMS(test *testing.T) {
	s := sessionFixture(test)
	var attempts atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			attempts.Add(1)
		}
	}
	server.StartTLS()
	defer server.Close()
	s.relay = server.URL
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	s.receiveWakeSMS("09121234567", "سلام", "random")
	s.runStreams(ctx)
	if attempts.Load() != 0 {
		test.Fatal("relay connected without grant")
	}
}

func TestSocketHardDeadlineDoesNotWaitForCommandMutex(test *testing.T) {
	s := sessionFixture(test)
	s.receiveWakeSMS("09121234567", "وویا بیدار شو", "deadline")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e == nil {
			s.serveStream(ctx, c)
		}
	}))
	defer server.Close()
	c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if e != nil {
		test.Fatal(e)
	}
	defer c.Close()
	s.store.Mu.Lock()
	c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	_, _, e = c.ReadMessage()
	s.store.Mu.Unlock()
	if e == nil {
		test.Fatal("socket stayed open")
	}
	if n, ok := e.(net.Error); ok && n.Timeout() {
		test.Fatal("only client timeout closed read")
	}
}

func TestThreeIndependentSMSWindows(test *testing.T) {
	s := sessionFixture(test)
	s.store.State.Devices = append(s.store.State.Devices, t.Device{ID: "three", Key: t.Encoding.EncodeToString(make([]byte, 32)), WakeNumbers: []string{"+989121234569"}, ExpiresAt: time.Now().Add(time.Hour).Unix()})
	ids := []string{"one", "two", "three"}
	for i, number := range []string{"09121234567", "09121234568", "09121234569"} {
		s.receiveWakeSMS(number, "وویا بیدار شو", ids[i])
	}
	for _, id := range ids {
		if _, err := s.handle(sessionRequest(test, s, id, "ping")); err != nil {
			test.Fatal(id, err)
		}
	}
	first := s.smsWake.grants["one"].until
	third := s.smsWake.grants["three"].until
	s.receiveWakeSMS("09121234568", "وویا بیدار شو", "renew-two")
	if s.smsWake.grants["one"].until != first || s.smsWake.grants["three"].until != third {
		test.Fatal("renewal changed another phone")
	}
	second := s.smsWake.grants["two"].until
	if !s.relayDeadline().Equal(second) {
		test.Fatal("relay did not select latest expiry")
	}
	// Simulate minute4 in the user's scenario: first expired, second still has1min.
	s.smsWake.grants["one"].until = time.Now().Add(-time.Minute)
	s.smsWake.grants["two"].until = time.Now().Add(time.Minute)
	s.store.State.Devices[2].WakeNumbers = nil // independent revocation
	if _, err := s.handle(sessionRequest(test, s, "one", "ping")); err == nil {
		test.Fatal("expired first accepted")
	}
	if _, err := s.handle(sessionRequest(test, s, "three", "ping")); err == nil {
		test.Fatal("revoked third accepted")
	}
	if _, err := s.handle(sessionRequest(test, s, "two", "ping")); err != nil {
		test.Fatal("second lost access", err)
	}
	if s.relayDeadline().IsZero() {
		test.Fatal("relay lost surviving grant")
	}
}
