package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	a "voyah/remote/internal/departure"
	t "voyah/remote/internal/telemetry"
)

func TestDepartureDeliveryScope(test *testing.T) {
	store, err := t.Load(filepath.Join(test.TempDir(), "state"))
	if err != nil {
		test.Fatal(err)
	}
	st := &store.State
	st.RemoteAccess = true
	st.Expires = time.Now().Unix() + 300
	d := t.Device{ID: "first", ExpiresAt: st.Expires, WakeNumbers: []string{"09121234567", "09120000000"}}
	st.Devices = []t.Device{d, {ID: "other", ExpiresAt: st.Expires}}
	var sent []string
	s := service{store: store, smsSend: func(_ context.Context, to, body string) error { sent = append(sent, to+body); return nil }}
	v := a.Settings{Enabled: true, SMS: true}
	v.Subscription.Endpoint = "https://web.push.apple.com/demo"
	v.Subscription.Keys.Auth = t.Encoding.EncodeToString(make([]byte, 16))
	v.Subscription.Keys.P256dh = st.Public
	var r t.Reply
	s.alertSettings(d, t.Request{Action: "set", Alerts: &v}, &r)
	if r.Alerts["enabled"] != true {
		test.Fatal(r)
	}
	s.alertSettings(st.Devices[1], t.Request{Action: "get"}, &r)
	if r.Alerts["enabled"] != false || r.Alerts["endpoint"] != "" {
		test.Fatal("settings leaked")
	}
	st.Departure.Watch.Step(a.Sample{Raw: map[string]float64{"vcu_gear": 0, "vcu_ready": 1}, Values: map[string]any{"doorFL": true}}, 1)
	job := a.Job{Device: d.ID, Mask: a.Ready}
	send := func() { s.deliverDeparture(context.Background(), job, true) }
	send()
	st.Devices[0].ExpiresAt = time.Now().Unix() - 1
	send()
	st.Devices[0].ExpiresAt = st.Expires
	st.RemoteAccess = false
	send()
	st.RemoteAccess = true
	st.Devices = st.Devices[1:]
	store.Save()
	send()
	if len(sent) != 1 || !strings.HasPrefix(sent[0], d.WakeNumbers[0]) || len(st.Departure.Phones) != 0 {
		test.Fatal("SMS permission or revocation")
	}
}
func TestChargeOnlyAndLegacyPreferences(test *testing.T) {
	store, err := t.Load(filepath.Join(test.TempDir(), "state"))
	if err != nil {
		test.Fatal(err)
	}
	d := t.Device{ID: "first", ExpiresAt: time.Now().Unix() + 300}
	store.State.Devices = []t.Device{d}
	svc := service{store: store}
	v := a.Settings{Charge: true, ChargeSMS: true}
	v.Subscription.Endpoint = "https://web.push.apple.com/demo"
	v.Subscription.Keys.Auth = t.Encoding.EncodeToString(make([]byte, 16))
	v.Subscription.Keys.P256dh = store.State.Public
	var r t.Reply
	svc.alertSettings(d, t.Request{Action: "set-v2", Alerts: &v}, &r)
	svc.alertSettings(d, t.Request{Action: "set", Alerts: &a.Settings{}}, &r)
	if r.Alerts["charge"] != true || r.Alerts["chargeSMS"] != true || r.Alerts["endpoint"] != v.Subscription.Endpoint {
		test.Fatal("legacy preference lost destination")
	}
	st := &store.State.Departure
	st.Charge.Last = a.ChargeStart
	if relevant(st, a.ChargeStart) == 0 || enabledFor(v, a.Ready) || !smsFor(v, a.ChargeComplete) {
		test.Fatal("charge unexpectedly gated on P or departure")
	}
}

func TestReminderIsolation(test *testing.T) {
	store, err := t.Load(filepath.Join(test.TempDir(), "state"))
	if err != nil {
		test.Fatal(err)
	}
	st := &store.State
	now := time.Now()
	st.RemoteAccess = true
	st.Expires = now.Unix() + 600
	d := t.Device{ID: "first", ExpiresAt: st.Expires, WakeNumbers: []string{"09121234567"}}
	st.Devices = []t.Device{d, {ID: "other", ExpiresAt: st.Expires}}
	svc := service{store: store}
	v := a.Settings{Reminder: a.Reminder{Enabled: true, SMS: true, Threshold: 40, Time: "21:00", Places: []a.Place{{Name: "خانه", Lat: 35, Lon: 51}}}}
	v.Subscription.Endpoint = "https://web.push.apple.com/demo"
	v.Subscription.Keys.Auth = t.Encoding.EncodeToString(make([]byte, 16))
	v.Subscription.Keys.P256dh = st.Public
	var r t.Reply
	svc.alertSettings(d, t.Request{Action: "set-v3", Alerts: &v}, &r)
	svc.alertSettings(d, t.Request{Action: "set-v2", Alerts: &a.Settings{}}, &r)
	if r.Alerts["endpoint"] != v.Subscription.Endpoint || !r.Alerts["reminder"].(a.Reminder).Enabled {
		test.Fatal("lost reminder")
	}
	svc.alertSettings(st.Devices[1], t.Request{Action: "get"}, &r)
	if len(r.Alerts["reminder"].(a.Reminder).Places) > 0 {
		test.Fatal("cross-device leak")
	}
	st.Departure.Readings = a.ReminderReadings{Battery: 39, BatteryAt: now.UnixMilli(), PlugAt: now.UnixMilli()}
	sent := 0
	svc.smsSend = func(_ context.Context, to, body string) error {
		if to != d.WakeNumbers[0] || strings.Contains(body, "خانه") {
			test.Fatal("destination or body")
		}
		sent++
		return nil
	}
	send := func() { svc.deliverDeparture(context.Background(), a.Job{Device: d.ID, Mask: a.ChargeReminder}, true) }
	send()
	svc.security.location = &vehicleLocation{Latitude: 35, Longitude: 51, At: now.UnixMilli()}
	send()
	svc.security.location.Latitude = 36
	send()
	svc.security.location.Latitude = 35
	svc.security.location.At = now.Add(-25 * time.Hour).UnixMilli()
	send()
	if sent != 1 {
		test.Fatal(sent)
	}
}

func TestSharedAuxProbeAfterRestart(test *testing.T) {
	path := filepath.Join(test.TempDir(), "state")
	store, err := t.Load(path)
	if err != nil {
		test.Fatal(err)
	}
	st := &store.State
	now := time.Now()
	st.Expires = now.Unix() + 86400
	st.RemoteAccess = true
	st.Devices = []t.Device{{ID: "first", ExpiresAt: st.Expires}, {ID: "second", ExpiresAt: st.Expires}}
	st.Departure.Phones = map[string]a.Settings{"first": {Aux: true}, "second": {Aux: true}}
	st.Departure.Aux.Next = now.Unix()
	wake := make(chan bool, 2)
	svc := service{store: store, wake: func() { wake <- true }}
	svc.departureTick(context.Background(), now)
	select {
	case <-wake:
	case <-time.After(time.Second):
		test.Fatal("missing probe")
	}
	saved, err := t.Load(path)
	if err != nil {
		test.Fatal(err)
	}
	if saved.State.Departure.Aux.Next != now.Unix()+a.AuxPeriod {
		test.Fatal("deadline lost")
	}
	restarted := service{store: saved, wake: func() { wake <- true }}
	restarted.departureTick(context.Background(), now.Add(time.Duration(a.AuxPeriod)*time.Second-time.Second))
	select {
	case <-wake:
		test.Fatal("duplicate probe")
	case <-time.After(50 * time.Millisecond):
	}
}
