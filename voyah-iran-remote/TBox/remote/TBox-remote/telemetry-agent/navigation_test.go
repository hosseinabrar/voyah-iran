package main

import (
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestRouteScope(test *testing.T) {
	now := time.Now()
	s := service{store: &t.Store{}}
	st := &s.store.State
	st.RemoteAccess = true
	st.Expires = now.Unix() + 600
	st.Devices = []t.Device{{ID: "a", ExpiresAt: st.Expires}}
	send := t.Request{ID: "xyz", Action: "send", Parameters: map[string]float64{"latitude": 35, "longitude": 51}}
	result := t.Request{Action: "result", Job: "xyz"}
	var r t.Reply
	s.phoneRoute("a", send, &r, now)
	s.phoneRoute("b", result, &r, now)
	if r.Status != "expired" {
		test.Fatal("another device can read")
	}
	next := func() bool { return s.localRoute("navigation-next", "", "", now)["ok"] == true }
	if !next() || next() {
		test.Fatal("must dispatch exactly once")
	}
	s.localRoute("navigation-ack", "xyz", "accepted", now)
	s.phoneRoute("a", result, &r, now)
	if r.Control["state"] != "accepted" {
		test.Fatal("no ack")
	}
	s.phoneRoute("a", send, &r, now)
	now = now.Add(16 * time.Second)
	if next() {
		test.Fatal("expired")
	}
	s.phoneRoute("a", send, &r, now)
	st.Devices = nil
	if next() {
		test.Fatal("revoked")
	}
	send.Parameters["longitude"] = 200
	s.phoneRoute("a", send, &r, now)
	if r.Status != "invalid" {
		test.Fatal("bad longitude")
	}
}
