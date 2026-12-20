package main

import (
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

var climateSeatKeys = []string{"driverHeat", "driverVent", "passengerHeat", "passengerVent"}

func validClimatePlan(p map[string]float64) bool {
	if d, present := p["defrost"]; (len(p) != 5 && !(len(p) == 6 && present)) || (present && (d != 0 && d != 1)) {
		return false
	}
	temperature, ok := p["temperature"]
	if heat, x := p["heat"]; x {
		if _, hasDefrost := p["defrost"]; hasDefrost || ok || (heat != 0 && heat != 1) || p["driverVent"] != 0 || p["passengerVent"] != 0 {
			return false
		}
	} else if !ok || temperature < 17.5 || temperature > 32.5 || temperature*2 != float64(int(temperature*2)) {
		return false
	}
	for _, k := range climateSeatKeys {
		v, ok := p[k]
		if !ok || v < 0 || v > 3 || v != float64(int(v)) {
			return false
		}
	}
	return !(p["driverHeat"] > 0 && p["driverVent"] > 0) && !(p["passengerHeat"] > 0 && p["passengerVent"] > 0)
}

// Called with controls.mu held. Only fresh observed CAN activity starts a timer.
func climateRunning(v *t.Snapshot, now int64) bool { return climateRunningAfter(v, now, 0) }
func climateRunningAfter(v *t.Snapshot, now, after int64) bool {
	if v == nil || now-v.LastCANAt >= 5000 {
		return false
	}
	for _, k := range append([]string{"hvacOn", "hvacDefrost"}, climateSeatKeys...) {
		at := v.FieldTimes[k]
		if at <= 0 || at < after || now-at >= 5000 || at > now+1000 {
			continue
		}
		if b, ok := v.Values[k].(bool); ok && b {
			return true
		}
		if n, ok := v.Values[k].(float64); ok && n > 0 && n <= 3 {
			return true
		}
	}
	return false
}
func (s *service) climateTimers(owner string) map[string]any {
	r := map[string]any{"stopAt": int64(0), "startAt": int64(0), "waiting": false, "duration": 0}
	if result, ok := s.controls.climateResults[owner]; ok {
		r["result"] = result
	}
	for _, v := range s.controls.scheduled {
		if v.Owner != owner || v.Claimed {
			continue
		}
		if v.Request.Command == "900:0" || v.Request.Command == "900:9" {
			r["stopAt"] = v.Due
			r["waiting"] = v.Waiting
			r["duration"] = v.Duration
		}
		if v.Request.Command == "900:1" {
			r["startAt"] = v.Due
			r["settings"] = v.Request.Parameters
		}
	}
	return r
}
func (s *service) armClimateDuration(owner string, req t.Request, minutes int, now time.Time) (string, map[string]any) {
	old := append([]scheduledControl(nil), s.controls.scheduled...)
	next := []scheduledControl{}
	for _, v := range old {
		if v.Owner != owner || (v.Request.Command != "900:0" && v.Request.Command != "900:9") || v.Claimed {
			next = append(next, v)
		}
	}
	if len(next) >= 8 {
		return "busy", nil
	}
	running := climateRunning(s.snapshot(), now.UnixMilli())
	for _, p := range next {
		if p.Owner == owner && p.Request.Command == "900:1" {
			running = false
		}
	}
	due := int64(0)
	if running {
		due = now.Add(time.Duration(minutes) * time.Minute).UnixMilli()
	}
	req.ID += "-stop"
	req.Command = "900:9"
	req.Action = "start"
	req.Parameters = nil
	req.StartAt = 0
	next = append(next, scheduledControl{SafetyStop: true, Owner: owner, Request: req, Due: due, Waiting: !running, Duration: minutes, ArmedAt: now.UnixMilli()})
	s.controls.scheduled = next
	if s.saveSchedules() != nil {
		s.controls.scheduled = old
		return "schedule_failed", nil
	}
	if s.armControlRTC() != nil {
		s.controls.scheduled = old
		_ = s.saveSchedules()
		_ = s.armControlRTC()
		return "schedule_failed", nil
	}
	return "ok", s.climateTimers(owner)
}
func (s *service) activateClimateTimer(i int, now int64) {
	item := s.controls.scheduled[i]
	if !climateRunningAfter(s.snapshot(), now, item.ArmedAt) {
		return
	}
	// Never start from pre-suspension seat telemetry while an activation is scheduled.
	for _, plan := range s.controls.scheduled {
		if plan.Owner == item.Owner && plan.Request.Command == "900:1" && !plan.Claimed {
			return
		}
	}
	item.Waiting = false
	item.Due = now + int64(item.Duration)*60000
	old := s.controls.scheduled[i]
	s.controls.scheduled[i] = item
	if s.saveSchedules() != nil {
		s.controls.scheduled[i] = old
		return
	}
	if s.armControlRTC() != nil {
		s.controls.scheduled[i] = old
		_ = s.saveSchedules()
		_ = s.armControlRTC()
	}
}
