package main

import (
	"path/filepath"
	"testing"
	"time"
	a "voyah/remote/TBox/remote/TBox-remote/internal/departure"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestGuard(tst *testing.T) {
	store, err := t.Load(filepath.Join(tst.TempDir(), "state"))
	if err != nil {
		tst.Fatal(err)
	}
	now := time.Now()
	d := t.Device{ID: "first", WakeNumbers: []string{"09121234567"}, ExpiresAt: now.Unix() + 86400}
	store.State.Devices = []t.Device{d}
	svc := service{store: store}
	enabled := true
	cfg := a.Settings{}
	cfg.Subscription.Endpoint = "https://web.push.apple.com/demo"
	cfg.Subscription.Keys.Auth = t.Encoding.EncodeToString(make([]byte, 16))
	cfg.Subscription.Keys.P256dh = store.State.Public
	q := t.Request{Enabled: &enabled, Radius: 200, Alerts: &cfg}
	save := func(want string) {
		tst.Helper()
		s, _ := svc.setGuard(d, q, now)
		if s != want {
			tst.Fatalf("got %s, want %s", s, want)
		}
	}
	save("gps_unavailable")
	p := &vehicleLocation{Latitude: 35, Longitude: 51, At: now.Add(-time.Minute).UnixMilli()}
	svc.security.location = p
	save("ok")
	if svc.guardFix(now) != nil {
		tst.Fatal("old origin used as a live sample")
	}
	p.At = now.UnixMilli()
	q.Radius = 150
	save("invalid")
	q.Radius = 100
	save("ok")
	p.Latitude += 0.01
	q.Radius = 200
	save("ok")
	loaded, err := t.Load(store.Path)
	if err != nil {
		tst.Fatal(err)
	}
	g := loaded.State.Departure.Phones[d.ID].Guard
	if g.Lat != 35 || g.Lon != 51 || g.Radius != 200 || g.AlertDue(35.0001, 51, now.Unix()) || !g.AlertDue(p.Latitude, p.Longitude, now.Unix()) {
		tst.Fatal("radius or origin")
	}
	g.LastAlert = now.Unix()
	if g.AlertDue(p.Latitude, 51, now.Unix()+3599) || !g.AlertDue(p.Latitude, 51, now.Unix()+3600) {
		tst.Fatal("hourly throttle")
	}
	sample := a.Sample{Values: map[string]any{"power": "sleep"}, FieldTimes: map[string]int64{"power": now.UnixMilli()}}
	if svc.guardSample(true, sample, now) != nil {
		tst.Fatal("sampling asleep")
	}
	sample.Values["power"] = "on"
	if svc.guardSample(true, sample, now) == nil || svc.guardSample(true, sample, now.Add(9*time.Second)) != nil || svc.guardSample(true, sample, now.Add(10*time.Second)) == nil {
		tst.Fatal("sampling cadence")
	}
	if svc.guardSample(true, sample, now.Add(30*time.Second)) != nil {
		tst.Fatal("stale data")
	}
	enabled = false
	save("ok")
	if store.State.Departure.Phones[d.ID].Guard.Enabled {
		tst.Fatal("still enabled")
	}
}
