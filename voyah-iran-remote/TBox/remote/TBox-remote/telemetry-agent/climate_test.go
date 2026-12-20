package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func TestClimateParameters(tst *testing.T) {
	for _, n := range []string{"900:0", "900:3", "900:10", "900:13", "900:23", "900:30", "900:43"} {
		if !validClimateRequest(t.Request{Command: n}) {
			tst.Fatal(n)
		}
	}
	for _, n := range []string{"33:1", "900:14", "900:44", "900:50", "900:2"} {
		if validClimateRequest(t.Request{Command: n}) {
			tst.Fatal(n)
		}
	}
	for _, v := range []float64{17.5, 23.5, 32.5} {
		if !validClimateRequest(t.Request{Command: "900:2", Parameters: map[string]float64{"temperature": v}}) {
			tst.Fatal(v)
		}
	}
	for _, v := range []float64{17, 23.3, 33} {
		if validClimateRequest(t.Request{Command: "900:2", Parameters: map[string]float64{"temperature": v}}) {
			tst.Fatal(v)
		}
	}
}
func TestClimateTimersGuardsAndOwnerScope(tst *testing.T) {
	s := service{snapshotPath: filepath.Join(tst.TempDir(), "snapshot.json")}
	snapshot := func(on bool, age time.Duration) {
		now := time.Now().Add(-age).UnixMilli()
		b, _ := json.Marshal(t.Snapshot{ObservedAt: now, LastCANAt: now, FieldTimes: map[string]int64{"hvacOn": now}, Values: map[string]any{"hvacOn": on}})
		if e := os.WriteFile(s.snapshotPath, b, 0600); e != nil {
			tst.Fatal(e)
		}
	}
	snapshot(false, 0)
	status, _ := s.climateControl("a", t.Request{Action: "climate-timer", Command: "900:0", Parameters: map[string]float64{"duration": 10}})
	if status != "ok" || len(s.controls.scheduled) != 1 || !s.controls.scheduled[0].Waiting {
		tst.Fatal(status)
	}
	snapshot(true, 0)
	status, _ = s.climateControl("a", t.Request{Action: "climate-timer", Command: "900:1", StartAt: time.Now().Add(time.Hour).UnixMilli()})
	if status != "climate_on" {
		tst.Fatal(status)
	}
	for _, v := range []float64{5, 11, 61} {
		status, _ = s.climateControl("a", t.Request{Action: "climate-timer", Command: "900:0", Parameters: map[string]float64{"duration": v}})
		if status != "invalid" {
			tst.Fatal(v, status)
		}
	}
	snapshot(true, 6*time.Second)
	status, _ = s.climateControl("a", t.Request{Action: "climate-send", Command: "900:0"})
	if status != "data_unavailable" {
		tst.Fatal(status)
	}
	due := time.Now().Add(time.Minute).UnixMilli()
	s.controls.scheduled = []scheduledControl{{Owner: "a", Due: due, Request: t.Request{Command: "900:0"}}, {Owner: "b", Due: due + 1, Request: t.Request{Command: "900:1"}}}
	status, r := s.climateControl("a", t.Request{Action: "climate-state"})
	if status != "ok" || r["stopAt"] != due || r["startAt"] != int64(0) {
		tst.Fatal(r)
	}
	// No implicit reset from page visit/reconnect; absolute persisted deadline.
	_, r = s.climateControl("a", t.Request{Action: "climate-state"})
	if r["stopAt"] != due {
		tst.Fatal(r)
	}
}

func TestClimateTimerPersistenceAndCancellation(tst *testing.T) {
	dir := tst.TempDir()
	// Fake OEM RTC transport, not an actual vehicle command.
	if err := os.WriteFile(filepath.Join(dir, "busctl"), []byte("#!/bin/sh\nprintf 'bs true \"vi-remote-controls\"\\n'\n"), 0700); err != nil {
		tst.Fatal(err)
	}
	tst.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := service{snapshotPath: filepath.Join(dir, "snapshot.json")}
	now := time.Now().UnixMilli()
	b, _ := json.Marshal(t.Snapshot{ObservedAt: now, LastCANAt: now, FieldTimes: map[string]int64{"hvacOn": now}, Values: map[string]any{"hvacOn": true}})
	os.WriteFile(s.snapshotPath, b, 0600)
	status, r := s.climateControl("a", t.Request{ID: "test", Action: "climate-timer", Command: "900:0", Parameters: map[string]float64{"duration": 15}})
	if status != "ok" {
		tst.Fatal(status)
	}
	due := r["stopAt"].(int64)
	if due < now+899000 || due > now+901000 {
		tst.Fatal(due - now)
	}
	data, err := os.ReadFile(s.schedulePath())
	if err != nil {
		tst.Fatal(err)
	}
	var restored []scheduledControl
	if json.Unmarshal(data, &restored) != nil || len(restored) != 1 || restored[0].Due != due || restored[0].Request.Command != "900:9" {
		tst.Fatal(string(data))
	}
	status, _ = s.climateControl("b", t.Request{Action: "climate-cancel", Command: "900:0"})
	if status != "ok" || len(s.controls.scheduled) != 1 {
		tst.Fatal("owner isolation")
	}
	status, r = s.climateControl("a", t.Request{Action: "climate-cancel", Command: "900:0"})
	if status != "ok" || r["stopAt"] != int64(0) || len(s.controls.climateQueue) != 0 {
		tst.Fatal("cancel must not enqueue power-off", status, r)
	}
	if err := os.WriteFile(filepath.Join(dir, "busctl"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		tst.Fatal(err)
	}
	status, _ = s.climateControl("a", t.Request{ID: "failed", Action: "climate-timer", Command: "900:0", Parameters: map[string]float64{"duration": 10}})
	if status != "schedule_failed" || len(s.controls.scheduled) != 0 {
		tst.Fatal("failed RTC must not create a countdown", status)
	}
}

func TestClimatePlansAndWaitingTimer(tst *testing.T) {
	p := map[string]float64{"temperature": 24, "driverHeat": 3, "driverVent": 0, "passengerHeat": 0, "passengerVent": 2}
	if !validClimateRequest(t.Request{Command: "900:1", Parameters: p}) || !validClimateRequest(t.Request{Command: "900:4", Parameters: p}) {
		tst.Fatal("valid plan rejected")
	}
	p["driverVent"] = 1
	if validClimatePlan(p) {
		tst.Fatal("conflicting seat modes")
	}
	p["driverVent"] = 0
	dir := tst.TempDir()
	tst.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	os.WriteFile(filepath.Join(dir, "busctl"), []byte("#!/bin/sh\nprintf 'bs true \"vi-remote-controls\"\n'\n"), 0700)
	s := service{snapshotPath: filepath.Join(dir, "snapshot.json")}
	now := time.Now().UnixMilli()
	write := func(heat float64, at int64) {
		v := t.Snapshot{LastCANAt: at, ObservedAt: at, Values: map[string]any{"hvacOn": false, "driverHeat": heat}, FieldTimes: map[string]int64{"hvacOn": at, "driverHeat": at}}
		b, _ := json.Marshal(v)
		os.WriteFile(s.snapshotPath, b, 0600)
	}
	write(0, now)
	status, r := s.climateControl("a", t.Request{ID: "duration", Action: "climate-timer", Command: "900:0", Parameters: map[string]float64{"duration": 15}})
	if status != "ok" || r["waiting"] != true || r["stopAt"] != int64(0) {
		tst.Fatal(status, r)
	}
	write(3, now-6000)
	s.activateClimateTimer(0, now)
	if !s.controls.scheduled[0].Waiting {
		tst.Fatal("stale activity started countdown")
	}
	now = time.Now().UnixMilli() + 10
	write(3, now)
	s.activateClimateTimer(0, now)
	if s.controls.scheduled[0].Waiting || s.controls.scheduled[0].Due != now+900000 {
		tst.Fatal("seat activity must start countdown", s.controls.scheduled)
	}
	if err := s.queueControl("a", t.Request{ID: "start", Command: "900:1", Parameters: p}, now+3600000); err != nil {
		tst.Fatal(err)
	}
	if !s.controls.scheduled[0].Waiting || s.controls.scheduled[0].Due != 0 {
		tst.Fatal("schedule must re-arm duration")
	}
	s.activateClimateTimer(0, now)
	if !s.controls.scheduled[0].Waiting {
		tst.Fatal("pre-suspension data started timer")
	}
}

func TestClimateActivationClassification(tst *testing.T) {
	for _, cmd := range []string{"900:1", "900:4", "900:6", "900:11", "900:23", "900:32", "900:41"} {
		if !climateActivation(cmd) {
			tst.Fatal(cmd)
		}
	}
	for _, cmd := range []string{"900:0", "900:2", "900:3", "900:5", "900:9", "900:10", "900:20", "900:30", "900:40"} {
		if climateActivation(cmd) {
			tst.Fatal(cmd)
		}
	}
}

func TestXClimateSchedulePlan(tt *testing.T) {
	p := map[string]float64{"heat": 1, "driverHeat": 3, "driverVent": 0, "passengerHeat": 1, "passengerVent": 0}
	if !validClimatePlan(p) || !validClimateRequest(t.Request{Command: "900:1", Parameters: p}) {
		tt.Fatal("X plan rejected")
	}
	p["heat"] = 0
	if !validClimatePlan(p) {
		tt.Fatal("X cooling rejected")
	}
	p["driverVent"] = 1
	if validClimatePlan(p) {
		tt.Fatal("unsupported X vent accepted")
	}
	p["driverVent"] = 0
	p["temperature"] = 24
	if validClimatePlan(p) {
		tt.Fatal("ambiguous plan accepted")
	}
}

func TestClimatePlanOptionalDefrost(tst *testing.T) {
	p := map[string]float64{"temperature": 28, "driverHeat": 0, "driverVent": 0, "passengerHeat": 0, "passengerVent": 0, "defrost": 1}
	if !validClimatePlan(p) {
		tst.Fatal("C scheduled windshield plan rejected")
	}
	p["defrost"] = 2
	if validClimatePlan(p) {
		tst.Fatal("invalid windshield selection accepted")
	}
	p["defrost"] = 1
	delete(p, "temperature")
	p["heat"] = 1
	if validClimatePlan(p) {
		tst.Fatal("X windshield plan accepted")
	}
}

func TestScheduledDraftPersistsWithoutLiveCAN(tst *testing.T) {
	s := service{snapshotPath: filepath.Join(tst.TempDir(), "snapshot.json")}
	plan := map[string]float64{"heat": 1, "driverHeat": 0, "driverVent": 0, "passengerHeat": 0, "passengerVent": 0}
	due := time.Now().Add(time.Minute).UnixMilli()
	s.controls.scheduled = []scheduledControl{{Owner: "a", Due: due, Request: t.Request{Command: "900:1"}}}
	if status, _ := s.climateControl("b", t.Request{Action: "climate-draft", Command: "900:1", Parameters: plan}); status != "invalid" {
		tst.Fatal(status)
	}
	if status, _ := s.climateControl("a", t.Request{Action: "climate-draft", Command: "900:1", Parameters: plan}); status != "ok" {
		tst.Fatal(status)
	}
	var restored []scheduledControl
	b, err := os.ReadFile(s.schedulePath())
	if err != nil {
		tst.Fatal(err)
	}
	if json.Unmarshal(b, &restored) != nil || len(restored) != 1 || restored[0].Request.Parameters["heat"] != 1 || restored[0].Due != due {
		tst.Fatal("draft not persisted")
	}
	if len(s.controls.climateQueue) != 0 {
		tst.Fatal("saving a draft sent a vehicle command")
	}
}
