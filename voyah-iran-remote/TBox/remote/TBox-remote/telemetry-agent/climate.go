package main

import (
	"context"
	"strconv"
	"strings"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

type climateIntent struct {
	owner   string
	req     t.Request
	expires time.Time
}

// Authenticated/replay-checked by handle before entry. Serial CAN execution,
// bounded FIFO, independent UI interactions, and no retries after uncertainty.
func (s *service) climateControl(owner string, req t.Request) (string, map[string]any) {
	c := &s.controls
	c.mu.Lock()
	defer c.mu.Unlock()
	timers := func() map[string]any { return s.climateTimers(owner) }
	if req.Action == "climate-state" {
		return "ok", timers()
	}
	if req.Command != "900:0" && req.Command != "900:1" && req.Action != "climate-send" && req.Action != "climate-draft" && req.Action != "climate-start-now" {
		return "invalid", nil
	}
	if req.Action == "climate-cancel" {
		old := append([]scheduledControl(nil), c.scheduled...)
		next := []scheduledControl{}
		for _, v := range old {
			if v.Owner != owner || (v.Request.Command != req.Command && !(req.Command == "900:0" && v.Request.Command == "900:9")) || v.Claimed {
				next = append(next, v)
			}
		}
		c.scheduled = next
		if s.saveSchedules() != nil {
			c.scheduled = old
			return "failed", nil
		}
		// A stale RTC wake is harmless after the durable job has been removed.
		_ = s.armControlRTC()
		return "ok", timers()
	}
	// Updating a durable plan sends no CAN command and must not require awake telemetry.
	plan := -1
	for i, v := range c.scheduled {
		if v.Owner == owner && v.Request.Command == "900:1" && !v.Claimed {
			plan = i
			break
		}
	}
	if req.Action == "climate-draft" {
		if plan < 0 || !validClimatePlan(req.Parameters) {
			return "invalid", nil
		}
		old := c.scheduled[plan].Request.Parameters
		c.scheduled[plan].Request.Parameters = req.Parameters
		if s.saveSchedules() != nil {
			c.scheduled[plan].Request.Parameters = old
			return "failed", nil
		}
		return "ok", timers()
	}
	snap := s.snapshot()
	now := time.Now()
	if snap == nil || now.UnixMilli()-snap.LastCANAt >= 5000 {
		return "data_unavailable", nil
	}
	on, ok := snap.Values["hvacOn"].(bool)
	at := snap.FieldTimes["hvacOn"]
	if !ok || at <= 0 || now.UnixMilli()-at >= 5000 || at > now.UnixMilli()+1000 {
		return "data_unavailable", nil
	}
	if req.Action == "climate-timer" {
		if req.Command == "900:1" && on {
			return "climate_on", nil
		}
		if req.Command == "900:0" {
			m := req.Parameters["duration"]
			if m < 10 || m > 60 || m/5 != float64(int(m/5)) {
				return "invalid", nil
			}
			return s.armClimateDuration(owner, req, int(m), now)
		}
		if !validClimatePlan(req.Parameters) || req.StartAt < now.Add(10*time.Second).UnixMilli() || req.StartAt > now.Add(7*24*time.Hour).UnixMilli() {
			return "invalid", nil
		}
		if len(c.climateQueue) >= 7 {
			return "busy", nil
		}
		due := req.StartAt
		req.Action = "start"
		req.StartAt = 0
		if s.queueControl(owner, req, due) != nil {
			return "schedule_failed", nil
		}
		// Remove superseded, not-yet-executed seat/temperature intents before suspending seats.
		kept := c.climateQueue[:0]
		for _, q := range c.climateQueue {
			if q.owner != owner {
				kept = append(kept, q)
			}
		}
		c.climateQueue = kept
		// Already-off seats need no vehicle command. A redundant suspend can
		// fail after CAN goes to sleep and incorrectly discard a valid plan.
		needsSuspend := false
		for _, k := range climateSeatKeys {
			level, ok := snap.Values[k].(float64)
			at := snap.FieldTimes[k]
			if !ok || level != 0 || at <= 0 || now.UnixMilli()-at >= 5000 || at > now.UnixMilli()+1000 {
				needsSuspend = true
				break
			}
		}
		if needsSuspend {
			s.enqueueClimate(owner, t.Request{ID: req.ID + "-suspend", Command: "900:8", Action: "start"}, now)
		}
		return "ok", timers()
	}
	if (req.Action != "climate-send" && req.Action != "climate-start-now") || !validClimateRequest(req) {
		return "invalid", nil
	}
	if req.Action == "climate-start-now" && req.Command != "900:1" && req.Command != "900:4" {
		return "invalid", nil
	}
	if climateActivation(req.Command) {
		soc, ok := snap.Values["battery"].(float64)
		at := snap.FieldTimes["battery"]
		if !ok || !(soc >= 0 && soc <= 100) || at <= 0 || now.UnixMilli()-at >= 5000 || at > now.UnixMilli()+1000 {
			return "data_unavailable", nil
		}
		if soc < 15 {
			return "battery_low", nil
		}
	}
	if plan >= 0 {
		if req.Action != "climate-start-now" {
			return "schedule_conflict", nil
		}
		if len(c.climateQueue) >= 8 {
			return "busy", nil
		}
		old := append([]scheduledControl(nil), c.scheduled...)
		c.scheduled = append(c.scheduled[:plan], c.scheduled[plan+1:]...)
		if s.saveSchedules() != nil {
			c.scheduled = old
			return "failed", nil
		}
		_ = s.armControlRTC()
	}
	if len(c.climateQueue) >= 8 {
		return "busy", nil
	}
	// Only scheduled plans and explicit seat commands should actuate seats.
	if req.Action == "climate-send" && (req.Command == "900:1" || req.Command == "900:4") {
		settings := make(map[string]float64)
		for _, k := range []string{"heat", "temperature", "defrost"} {
			if v, ok := req.Parameters[k]; ok {
				settings[k] = v
			}
		}
		req.Parameters = settings
	}
	s.enqueueClimate(owner, req, now)
	return "accepted", timers()
}
func (s *service) enqueueClimate(owner string, req t.Request, now time.Time) {
	req.Action = "start"
	s.controls.climateQueue = append(s.controls.climateQueue, climateIntent{owner, req, now.Add(60 * time.Second)})
	if !s.controls.climateWorker {
		s.controls.climateWorker = true
		go s.drainClimate()
	}
}

func validClimateRequest(r t.Request) bool {
	if !strings.HasPrefix(r.Command, "900:") || r.StartAt != 0 || !validControlParameters(r) {
		return false
	}
	n, e := strconv.Atoi(strings.TrimPrefix(r.Command, "900:"))
	if e != nil {
		return false
	}
	if n == 1 || n == 4 {
		return validClimatePlan(r.Parameters)
	}
	if n == 2 {
		_, ok := r.Parameters["temperature"]
		return ok && len(r.Parameters) == 1
	}
	if len(r.Parameters) != 0 {
		return false
	}
	return n == 0 || n == 3 || n == 5 || n == 6 || (n/10 >= 1 && n/10 <= 4 && n%10 <= 3)
}
func (s *service) drainClimate() {
	for {
		s.controls.mu.Lock()
		if len(s.controls.climateQueue) == 0 {
			s.controls.climateWorker = false
			s.controls.mu.Unlock()
			return
		}
		item := s.controls.climateQueue[0]
		s.controls.climateQueue = s.controls.climateQueue[1:]
		s.controls.mu.Unlock()
		parent := s.ctx
		if parent == nil {
			parent = context.Background()
		}
		acquired := false
		for time.Now().Before(item.expires) && parent.Err() == nil {
			if s.commandMu.TryLock() {
				acquired = true
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !acquired {
			continue
		}
		s.store.Mu.Lock()
		allowed := s.remoteAllowed(time.Now())
		paired := false
		for _, d := range s.store.State.Devices {
			if d.ID == item.owner && d.Active(time.Now()) {
				paired = true
			}
		}
		s.store.Mu.Unlock()
		if !allowed || !paired || time.Now().After(item.expires) {
			s.commandMu.Unlock()
			continue
		}
		s.runControl(item.owner, item.req)
	}
}

func climateActivation(command string) bool {
	n, e := strconv.Atoi(strings.TrimPrefix(command, "900:"))
	if e != nil || !strings.HasPrefix(command, "900:") {
		return false
	}
	return n == 1 || n == 4 || n == 6 || (n/10 >= 1 && n/10 <= 4 && n%10 >= 1 && n%10 <= 3)
}
