package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

// Explicit opt-in only: changes the connected vehicle limit and restores it.
func TestLiveBatteryLimit(tst *testing.T) {
	if os.Getenv("VI_LIVE_CHARGE_LIMIT_TEST") != "1" {
		tst.Skip("requires connected owner's TBox and explicit live-test authorization")
	}
	store, err := t.Load(filepath.Join(tst.TempDir(), "state.json"))
	if err != nil {
		tst.Fatal(err)
	}
	key := make([]byte, 32)
	device := t.Device{ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(), ID: t.Random(), Key: t.Encoding.EncodeToString(key)}
	store.State.Devices = []t.Device{device}
	store.State.RemoteAccess = true
	store.State.Expires = time.Now().Add(time.Hour).Unix()
	svc := service{store: store, snapshotPath: "/data/vi-remote/snapshot.json"}
	before := svc.snapshot()
	if before == nil {
		tst.Fatal("no snapshot")
	}
	original, ok := before.Values["chargeLimit"].(float64)
	if !ok || original != 90 {
		tst.Fatal("test expects original limit90")
	}

	send := func(req t.Request) {
		q := t.Envelope{Vehicle: store.State.Vehicle, Device: device.ID, ID: t.Random()}
		req.ID = q.ID
		req.SentAt = time.Now().UnixMilli()
		req.Kind = "battery-command"
		previous := svc.snapshot()
		p, e := t.Seal(key, q, "request", req)
		if e != nil {
			tst.Fatal(e)
		}
		started := time.Now()
		reply, e := svc.handle(p)
		if e != nil {
			tst.Fatal(e)
		}
		var r t.Reply
		if e = t.Open(key, reply, "reply", &r); e != nil || r.Status != "confirmed" {
			tst.Fatalf("command: %s %v", r.Status, e)
		}
		after := svc.snapshot()
		if after == nil || r.Snapshot == nil {
			tst.Fatal("no feedback")
		}
		expected := map[string]any{}
		preserved := []string{"chargeCurrentLimit"}
		if req.Action == "limit" {
			expected["chargeLimit"] = float64(*req.Percent)
			preserved = append(preserved, "chargeScheduled", "chargeStart", "chargeEnd", "chargeForm")
		} else {
			expected["chargeScheduled"] = *req.Enabled
			if *req.Enabled {
				expected["chargeStart"] = req.Start
				expected["chargeEnd"] = req.End
				expected["chargeForm"] = float64(2)
			} else {
				expected["chargeForm"] = float64(1)
			}
			preserved = append(preserved, "chargeLimit")
		}
		for k, v := range expected {
			if after.Values[k] != v || after.FieldTimes[k] < started.UnixMilli() {
				tst.Fatalf("missing fresh feedback %s: %v", k, after.Values[k])
			}
		}
		for _, k := range preserved {
			a, _ := json.Marshal(previous.Values[k])
			b, _ := json.Marshal(after.Values[k])
			if string(a) != string(b) {
				tst.Errorf("unrelated setting changed: %s", k)
			}
		}
		tst.Logf("encrypted %s applied in %s: %v", req.Action, time.Since(started).Round(time.Millisecond), expected)
	}
	yes, no := true, false
	originalStart, _ := before.Values["chargeStart"].(string)
	originalEnd, _ := before.Values["chargeEnd"].(string)
	if originalStart == "" || originalEnd == "" || before.Values["chargeScheduled"] != false {
		tst.Fatal("test requires known original times and inactive schedule")
	}
	defer func() {
		send(t.Request{Action: "schedule", Enabled: &yes, Start: originalStart, End: originalEnd})
		send(t.Request{Action: "schedule", Enabled: &no})
		pct := int(original)
		send(t.Request{Action: "limit", Percent: &pct})
	}()
	send(t.Request{Action: "schedule", Enabled: &yes, Start: "23:05", End: "07:10"})
	send(t.Request{Action: "schedule", Enabled: &yes, Start: "00:05", End: "12:30"})
	pct := 85
	send(t.Request{Action: "limit", Percent: &pct})
	send(t.Request{Action: "schedule", Enabled: &no})
}
