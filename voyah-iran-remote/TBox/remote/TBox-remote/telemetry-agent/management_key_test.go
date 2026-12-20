package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func writeManagementKey(test *testing.T, s *service, value any, at time.Time) {
	test.Helper()
	if s.snapshotPath == "" {
		s.snapshotPath = filepath.Join(test.TempDir(), "snapshot.json")
	}
	snap := s.snapshot()
	if snap == nil {
		snap = &t.Snapshot{Values: map[string]any{}, FieldTimes: map[string]int64{}}
	}
	snap.ObservedAt = time.Now().UnixMilli()
	snap.Values["keyInCar"] = value
	snap.FieldTimes["keyInCar"] = at.UnixMilli()
	b, _ := json.Marshal(snap)
	if err := os.WriteFile(s.snapshotPath, b, 0600); err != nil {
		test.Fatal(err)
	}
}
func TestManagementWithoutKeyTelemetry(test *testing.T) {
	s := sessionFixture(test)
	s.headunit = "127.0.0.1"
	call := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/local", strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		w := httptest.NewRecorder()
		s.local(w, r)
		return w
	}
	for _, value := range []any{nil, false} {
		writeManagementKey(test, s, value, time.Now())
		for _, body := range []string{`{"action":"management-check"}`, `{"action":"edit","id":"one","name":"Changed","wakeNumbers":["09121111111"]}`} {
			if w := call(body); w.Code != 200 {
				test.Fatal(w.Code, w.Body.String())
			}
		}
	}
	s.store.State.RemoteAccess = false
	if w := call(`{"action":"management-check"}`); w.Code != 403 {
		test.Fatal("subscription gate removed", w.Code)
	}
}
func TestPairingWithoutKeyPresenceTelemetry(test *testing.T) {
	s := sessionFixture(test)
	signing := pairingFixture(test, s)
	now := time.Now()
	inv, err := s.store.InviteWithNumbers("three", []string{"09121111111"}, now)
	if err != nil {
		test.Fatal(err)
	}
	phone, _ := t.GenerateKey()
	key, _ := t.Encoding.DecodeString(inv.Secret)
	pair := func() string {
		q := t.Envelope{Vehicle: s.store.State.Vehicle, Device: inv.ID, ID: t.Random()}
		q, _ = t.Seal(key, q, "request", map[string]any{"id": q.ID, "sentAt": time.Now().UnixMilli(), "public": t.Encoding.EncodeToString(phone.PublicKey().Bytes()), "grant": testPairGrant(test, s, signing, inv, t.Encoding.EncodeToString(phone.PublicKey().Bytes()))})
		out, err := s.handle(q)
		if err != nil {
			test.Fatal(err)
		}
		var result map[string]string
		if err := t.Open(key, out, "reply", &result); err != nil {
			test.Fatal(err)
		}
		return result["status"]
	}
	writeManagementKey(test, s, false, now)
	if pair() != "paired" || len(s.store.State.Devices) != 3 {
		test.Fatal("pair with key")
	}
}
