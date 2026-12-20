package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

// Jobs outlive phone socket reconnects, but never resume/replay after agent restart.
// The same authenticated request ID is the job ID; submitting is never retried.
type controlJob struct {
	ID        string `json:"id"`
	Command   string `json:"command"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
	owner     string
}
type controlState struct {
	climateResults map[string]controlJob
	climateQueue   []climateIntent
	climateWorker  bool
	scheduled      []scheduledControl
	mu             sync.Mutex
	job            *controlJob
}

func nativeControl(ctx context.Context, input []byte, args ...string) map[string]any {
	cmd := exec.CommandContext(ctx, "/data/vi-remote/bin/r3", args...)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	for _, line := range strings.Split(string(output), "\n") {
		if strings.HasPrefix(line, "VI_RESULT ") {
			var r map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "VI_RESULT ")), &r) == nil {
				return r
			}
		}
	}
	if err != nil {
		log.Printf("Vehicle command helper: %v", err)
	}
	return map[string]any{"status": "unconfirmed"}
}
func (s *service) executeControl(owner string, req t.Request) (string, map[string]any) {
	if strings.HasPrefix(req.Action, "climate-") {
		return s.climateControl(owner, req)
	}
	c := &s.controls
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job == nil {
		for _, v := range c.scheduled {
			if v.Owner == owner && !v.Claimed && !strings.HasSuffix(v.Request.ID, "-stop") {
				c.job = &controlJob{ID: v.Request.ID, Command: v.Request.Command, Status: "scheduled", UpdatedAt: time.Now().UnixMilli(), owner: owner}
				break
			}
		}
	}
	if req.Action == "catalog" {
		parent := s.ctx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(parent, 3*time.Second)
		defer cancel()
		r := nativeControl(ctx, nil, "--catalog")
		status, _ := r["status"].(string)
		if c.job != nil && c.job.owner == owner {
			copy := *c.job
			r["job"] = copy
		}
		return status, r
	}
	if req.Action == "cancel-schedule" {
		old := append([]scheduledControl(nil), c.scheduled...)
		next := []scheduledControl{}
		for _, v := range c.scheduled {
			if v.Owner != owner || v.Claimed || strings.HasSuffix(v.Request.ID, "-stop") {
				next = append(next, v)
			}
		}
		c.scheduled = next
		if s.saveSchedules() != nil {
			c.scheduled = old
			return "failed", nil
		}
		_ = s.armControlRTC()
		if c.job != nil && c.job.owner == owner && c.job.Status == "scheduled" {
			c.job.Status = "cancelled"
		}
		return "ok", nil
	}
	if req.Action == "status" {
		if c.job == nil || c.job.owner != owner || (req.Job != "" && req.Job != c.job.ID) {
			return "not_found", nil
		}
		copy := *c.job
		return "ok", map[string]any{"job": copy}
	}
	if req.Action != "start" || req.Command == "" || len(req.Command) > 32 {
		return "invalid", nil
	}
	if !validControlParameters(req) {
		return "invalid", nil
	}
	if req.StartAt != 0 && req.Command != "81:0" {
		if !s.commandMu.TryLock() {
			return "busy", nil
		}
		defer s.commandMu.Unlock()
		if !climateCommand(req.Command) || req.StartAt < time.Now().Add(10*time.Second).UnixMilli() || req.StartAt > time.Now().Add(7*24*time.Hour).UnixMilli() {
			return "invalid", nil
		}
		if err := s.queueControl(owner, req, req.StartAt); err != nil {
			return "failed", nil
		}
		c.job = &controlJob{ID: req.ID, Command: req.Command, Status: "scheduled", UpdatedAt: time.Now().UnixMilli(), owner: owner}
		copy := *c.job
		return "accepted", map[string]any{"job": copy}
	}
	if !s.commandMu.TryLock() {
		return "busy", nil
	}
	c.job = &controlJob{ID: req.ID, Command: req.Command, Status: "running", UpdatedAt: time.Now().UnixMilli(), owner: owner}
	copy := *c.job
	go s.runControl(owner, req)
	return "accepted", map[string]any{"job": copy}
}
func (s *service) runControl(owner string, req t.Request, safetyStop ...bool) {
	cleanup := len(safetyStop) > 0 && safetyStop[0]
	defer s.commandMu.Unlock()
	parent := s.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 175*time.Second)
	defer cancel()
	// Renewal belongs to the bounded job, not an indefinitely running keepalive.
	done := make(chan map[string]any, 1)
	s.keepAwake()
	input, _ := json.Marshal(map[string]any{"command": req.Command, "parameters": req.Parameters, "deadline": time.Now().Add(170 * time.Second).UnixMilli()})
	go func() { done <- nativeControl(ctx, input) }()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	status := "unconfirmed"
	reason := ""
loop:
	for {
		select {
		case r := <-done:
			reason, _ = r["reason"].(string)
			if v, ok := r["status"].(string); ok {
				status = v
			}
			log.Printf("Vehicle command %s result=%s atom=%v code=%v cleanup=%v", req.Command, status, r["atom"], r["code"], r["cleanup"])
			break loop
		case <-ticker.C:
			s.store.Mu.Lock()
			allowed := s.remoteAllowed(time.Now())
			paired := false
			for _, d := range s.store.State.Devices {
				if d.ID == owner && d.Active(time.Now()) {
					paired = true
				}
			}
			s.store.Mu.Unlock()
			if (!allowed || !paired) && !cleanup {
				cancel()
				<-done
				status = "unconfirmed"
				break loop
			}
			s.keepAwake()
		case <-ctx.Done():
			<-done
			break loop
		}
	}
	if cleanup && req.Command == "900:9" {
		s.store.Mu.Lock()
		if s.store.State.Departure.Climate.FinishStop(req.ID, status == "accepted" || status == "confirmed") {
			if err := s.store.Save(); err != nil {
				log.Printf("Climate stop notice result: %v", err)
			}
		}
		s.store.Mu.Unlock()
	}
	// The battery guard rejects activation before HVAC starts. A matching
	// scheduled attempt can report this even if CAN goes back to sleep.
	if req.Command == "900:1" && status == "state_blocked" && reason == "battery_low" {
		s.store.Mu.Lock()
		for i := range s.store.State.Departure.Climate.Attempts {
			attempt := &s.store.State.Departure.Climate.Attempts[i]
			if attempt.ID == req.ID {
				attempt.Missed = true
				if err := s.store.Save(); err != nil {
					log.Printf("Climate notice result: %v", err)
				}
				break
			}
		}
		s.store.Mu.Unlock()
	}
	s.controls.mu.Lock()
	defer s.controls.mu.Unlock()
	status = s.completeControlSchedule(owner, req, status)
	if strings.HasPrefix(req.Command, "900:") {
		if s.controls.climateResults == nil {
			s.controls.climateResults = map[string]controlJob{}
		}
		s.controls.climateResults[owner] = controlJob{ID: req.ID, Command: req.Command, Status: status, Reason: reason, UpdatedAt: time.Now().UnixMilli()}
	}
	if s.controls.job != nil && s.controls.job.ID == req.ID {
		s.controls.job.Status = status
		s.controls.job.Reason = reason
		s.controls.job.UpdatedAt = time.Now().UnixMilli()
	}
}
