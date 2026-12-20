package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func presenceFixture(tt *testing.T) (*service, *ecdsa.PrivateKey, time.Time) {
	tt.Helper()
	dir := tt.TempDir()
	store, e := t.Load(filepath.Join(dir, "state.json"))
	if e != nil {
		tt.Fatal(e)
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		tt.Fatal(e)
	}
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(90 * 24 * time.Hour).Unix()
	return &service{store: store, presenceGuard: true, localChannel: &localChannel{boot: strings.Repeat("a", 64)}, snapshotPath: filepath.Join(dir, "snapshot.json")}, key, time.Now()
}
func publicPresence(key *ecdsa.PrivateKey) string {
	b, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	return t.Encoding.EncodeToString(b)
}
func signedPresence(tt *testing.T, s *service, key *ecdsa.PrivateKey, now time.Time) (string, string) {
	tt.Helper()
	c, e := s.presenceChallenge(publicPresence(key), now)
	if e != nil {
		tt.Fatal(e)
	}
	sum := sha256.Sum256(presenceMessage(c["vehicle"], c["boot"], c["challenge"]))
	sig, e := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if e != nil {
		tt.Fatal(e)
	}
	return c["challenge"], t.Encoding.EncodeToString(sig)
}
func provePresence(tt *testing.T, s *service, key *ecdsa.PrivateKey, now time.Time) {
	tt.Helper()
	n, sig := signedPresence(tt, s, key, now)
	if e := s.presenceProof(n, sig, now); e != nil {
		tt.Fatal(e)
	}
}
func presencePower(tt *testing.T, s *service, now time.Time, power string) {
	tt.Helper()
	b, _ := json.Marshal(t.Snapshot{ObservedAt: time.Now().UnixMilli(), FieldTimes: map[string]int64{"power": now.UnixMilli()}, Values: map[string]any{"power": power}})
	if e := os.WriteFile(s.snapshotPath, b, 0600); e != nil {
		tt.Fatal(e)
	}
	s.updatePresence(now)
}
func TestPresencePinFreshnessAndBinding(tt *testing.T) {
	s, key, now := presenceFixture(tt)
	if s.presenceAllowed(now) {
		tt.Fatal("unprovisioned presence allowed")
	}
	n, sig := signedPresence(tt, s, key, now)
	if e := s.presenceProof(n, sig, now); e != nil {
		tt.Fatal(e)
	}
	if !s.presenceAllowed(now) {
		tt.Fatal("valid proof denied")
	}
	if s.presenceProof(n, sig, now) == nil {
		tt.Fatal("replay accepted")
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if _, e := s.presenceChallenge(publicPresence(other), now); e == nil {
		tt.Fatal("key replacement accepted")
	}
	n, sig = signedPresence(tt, s, key, now)
	if s.presenceProof(n, sig, now.Add(31*time.Second)) == nil {
		tt.Fatal("stale proof accepted")
	}
	n, sig = signedPresence(tt, s, key, now)
	s.localChannel.boot = strings.Repeat("b", 64)
	if s.presenceProof(n, sig, now) == nil {
		tt.Fatal("other boot accepted")
	}
	n, sig = signedPresence(tt, s, key, now)
	s.store.State.Vehicle = strings.Repeat("c", 64)
	if s.presenceProof(n, sig, now) == nil {
		tt.Fatal("other vehicle accepted")
	}
}
func TestPresenceSleepLeaseRestartAndExpiry(tt *testing.T) {
	s, key, now := presenceFixture(tt)
	provePresence(tt, s, key, now)
	restored, e := t.Load(s.store.Path)
	if e != nil {
		tt.Fatal(e)
	}
	reboot := &service{store: restored, presenceGuard: true}
	if !reboot.presenceAllowed(now.Add(29 * 24 * time.Hour)) {
		tt.Fatal("parked restart blocked valid lease")
	}
	if reboot.presenceAllowed(now.Add(30 * 24 * time.Hour)) {
		tt.Fatal("lease did not expire")
	}
}
func TestPresenceGenericPowerDoesNotSuspendBeforeThreeFailedReadySessions(tt *testing.T) {
	s, key, now := presenceFixture(tt)
	provePresence(tt, s, key, now)
	// Parked RTC wakeups may briefly report generic power-on. They are not READY
	// sessions and must not consume the owner-notice three-failure allowance.
	for _, tc := range []struct {
		at    time.Time
		power string
	}{
		{now.Add(time.Second), "on"}, {now.Add(3 * time.Minute), "sleep"},
		{now.Add(6 * time.Minute), "on"}, {now.Add(9 * time.Minute), "sleep"},
	} {
		presencePower(tt, s, tc.at, tc.power)
		if !s.presenceAllowed(tc.at) {
			tt.Fatalf("generic %s power telemetry suspended parked presence", tc.power)
		}
	}
	restored, err := t.Load(s.store.Path)
	if err != nil {
		tt.Fatal(err)
	}
	reboot := &service{store: restored, presenceGuard: true}
	if !reboot.presenceAllowed(now.Add(10 * time.Minute)) {
		tt.Fatal("agent restart converted parked telemetry into a failed READY notice")
	}
}
func TestPresencePeriodicProofAndSleep(tt *testing.T) {
	s, key, now := presenceFixture(tt)
	provePresence(tt, s, key, now)
	presencePower(tt, s, now.Add(time.Second), "ready")
	provePresence(tt, s, key, now.Add(60*time.Second))
	if !s.presenceAllowed(now.Add(179 * time.Second)) {
		tt.Fatal("fresh periodic proof denied")
	}
	if !s.presenceAllowed(now.Add(180 * time.Second)) {
		tt.Fatal("generic READY telemetry bypassed the three-failed-notice policy")
	}
	presencePower(tt, s, now.Add(182*time.Second), "sleep")
	if !s.presenceAllowed(now.Add(24 * time.Hour)) {
		tt.Fatal("sleep should keep the parked lease valid")
	}
}
func TestPresenceRollbackAndStorageFailure(tt *testing.T) {
	s, key, now := presenceFixture(tt)
	provePresence(tt, s, key, now)
	s.updatePresence(now.Add(time.Hour))
	if s.presenceAllowed(now.Add(time.Minute)) {
		tt.Fatal("clock rollback accepted")
	}
	if _, e := s.presenceChallenge(publicPresence(key), now); e != nil {
		tt.Fatal(e)
	}
	n, sig := signedPresence(tt, s, key, now.Add(time.Hour))
	s.store.Path = tt.TempDir()
	if s.presenceProof(n, sig, now.Add(time.Hour)) == nil || s.presenceAllowed(now.Add(time.Hour)) {
		tt.Fatal("failed persistence accepted")
	}
}
func TestPresenceDeniesPhoneAndSMSWithoutUpdatingActivity(tt *testing.T) {
	s, _, now := presenceFixture(tt)
	key := make([]byte, 32)
	s.store.State.Devices = []t.Device{{ID: "phone", Key: t.Encoding.EncodeToString(key), ExpiresAt: now.Add(time.Hour).Unix(), WakeNumbers: []string{"+989121234567"}}}
	for _, kind := range []string{"snapshot", "security", "sms", "vehicle-command", "battery-command", "ping"} {
		id := t.Random()
		q, _ := t.Seal(key, t.Envelope{Vehicle: s.store.State.Vehicle, Device: "phone", ID: id}, "request", t.Request{ID: id, Kind: kind, SentAt: time.Now().UnixMilli()})
		out, e := s.handle(q)
		if e != nil {
			tt.Fatal(e)
		}
		var reply t.Reply
		if e = t.Open(key, out, "reply", &reply); e != nil || reply.Status != "headunit_unavailable" {
			tt.Fatal(kind, e, reply.Status)
		}
	}
	if !s.receiveWakeSMS("09121234567", "وویا بیدار شو", "unique") || len(s.smsWake.grants) != 0 {
		tt.Fatal("SMS bypass")
	}
	if s.store.State.Devices[0].LastAccessAt != 0 || s.locationSMSAuthorized("phone", "+989121234567") {
		tt.Fatal("presence denial counted or location allowed")
	}
}
func TestSafetyCleanupIsNarrowAndServerOwned(tt *testing.T) {
	for _, command := range []string{"900:9", "33:0", "48:0", "49:0", "52:0"} {
		item := scheduledControl{SafetyStop: true, Request: t.Request{Command: command}}
		if !item.safeCleanup() {
			tt.Fatal(command)
		}
		item.Waiting = true
		if item.safeCleanup() {
			tt.Fatal("waiting timer bypass")
		}
	}
	for _, command := range []string{"900:1", "5:1", "8:0", "900:0"} {
		if (scheduledControl{SafetyStop: true, Request: t.Request{Command: command}}).safeCleanup() {
			tt.Fatal(command)
		}
	}
	if (scheduledControl{Request: t.Request{ID: "fake-stop", Command: "33:0"}}).safeCleanup() {
		tt.Fatal("client ID spoof")
	}
}

func TestPresenceRequiresAuthenticatedLocalChannel(tt *testing.T) {
	s, key, _ := presenceFixture(tt)
	s.localChannel = testChannel(tt)
	s.headunit = "172.16.104.40"
	call := func(body map[string]string, host string) (int, map[string]string) {
		var id string
		// A unique outer request ID for each exchange, separate from presence nonce.
		rawID := make([]byte, 32)
		rand.Read(rawID)
		id = fmt.Sprintf("%x", rawID)
		raw, _ := json.Marshal(map[string]any{"boot": s.localChannel.boot, "at": time.Now().UnixMilli(), "body": body})
		nonce := make([]byte, 12)
		rand.Read(nonce)
		packet := localPacket{ID: id, Data: t.Encoding.EncodeToString(s.localChannel.aead.Seal(nonce, nonce, raw, []byte("VI-HU1|request|"+id)))}
		b, _ := json.Marshal(packet)
		r := httptest.NewRequest("POST", "/local", bytes.NewReader(b))
		r.RemoteAddr = host + ":1234"
		w := httptest.NewRecorder()
		s.authenticatedLocal(w, r)
		var out localPacket
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			tt.Fatal(e)
		}
		cipher, _ := t.Encoding.DecodeString(out.Data)
		plain, e := s.localChannel.aead.Open(nil, cipher[:12], cipher[12:], []byte("VI-HU1|reply|"+id))
		if e != nil {
			tt.Fatal(e)
		}
		var envelope struct {
			Status int    `json:"status"`
			Body   string `json:"body"`
		}
		json.Unmarshal(plain, &envelope)
		result := map[string]string{}
		_ = json.Unmarshal([]byte(envelope.Body), &result)
		return envelope.Status, result
	}
	if code, _ := call(map[string]string{"action": "presence-challenge", "publicKey": publicPresence(key)}, "172.16.104.99"); code != 403 {
		tt.Fatal(code)
	}
	code, c := call(map[string]string{"action": "presence-challenge", "publicKey": publicPresence(key)}, s.headunit)
	if code != 200 {
		tt.Fatal(code)
	}
	sum := sha256.Sum256(presenceMessage(c["vehicle"], c["boot"], c["challenge"]))
	signature, _ := ecdsa.SignASN1(rand.Reader, key, sum[:])
	code, _ = call(map[string]string{"action": "presence-proof", "challenge": c["challenge"], "signature": t.Encoding.EncodeToString(signature)}, s.headunit)
	if code != 200 || !s.presenceAllowed(time.Now()) {
		tt.Fatal(code)
	}
}

func TestPresenceVersionFloorRevokesExistingGrant(tst *testing.T) {
	s, key, now := presenceFixture(tst)
	provePresence(tst, s, key, now)
	if !s.presenceAllowed(now) {
		tst.Fatal("grant missing")
	}
	s.store.State.Presence.MinimumVersion = 1000000
	if s.presenceAllowed(now) {
		tst.Fatal("old version retained remote grant")
	}
	n, sig := signedPresence(tst, s, key, now)
	if s.presenceProof(n, sig, now) == nil {
		tst.Fatal("proof accepted below required version")
	}
}
