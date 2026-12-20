package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

type scheduledControl struct {
	SafetyStop bool      `json:"safetyStop,omitempty"`
	Owner      string    `json:"owner"`
	Request    t.Request `json:"request"`
	Due        int64     `json:"due"`
	Claimed    bool      `json:"claimed"`
	Waiting    bool      `json:"waiting,omitempty"`
	Duration   int       `json:"duration,omitempty"`
	ArmedAt    int64     `json:"armedAt,omitempty"`
}

func (s *service) schedulePath() string {
	return filepath.Join(filepath.Dir(s.snapshotPath), "control-schedule.json")
}

// Atomic durable intent. Claimed entries never replay after a restart.
func (s *service) saveSchedules() error {
	b, err := json.Marshal(s.controls.scheduled)
	if err != nil {
		return err
	}
	path := s.schedulePath()
	f, err := os.OpenFile(path+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(path+".new", path); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		log.Printf("Control schedule directory open after commit: %v", err)
		return nil
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		log.Printf("Control schedule directory sync: %v", err)
	}
	return nil
}
func family(command string) string { return strings.SplitN(command, ":", 2)[0] }
func climateCommand(command string) bool {
	switch family(command) {
	case "33", "48", "49", "52", "80", "81", "900":
		return true
	}
	return false
}
func stopCommand(command string) string {
	switch family(command) {
	case "33":
		return "33:0"
	case "48":
		return "48:0"
	case "49":
		return "49:0"
	case "52":
		return "52:0"
	}
	return ""
}
func (s *service) queueControl(owner string, req t.Request, due int64, safetyStop ...bool) error {
	// Called with controls.mu held; replace only this owner's same command family.
	old := append([]scheduledControl(nil), s.controls.scheduled...)
	next := []scheduledControl{}
	for _, v := range old {
		if v.Owner != owner || family(v.Request.Command) != family(req.Command) || strings.HasSuffix(v.Request.ID, "-stop") != strings.HasSuffix(req.ID, "-stop") {
			next = append(next, v)
		}
	}
	if len(next) >= 8 {
		return fmt.Errorf("schedule full")
	}
	if req.Command == "900:1" {
		for i, v := range next {
			if v.Owner == owner && v.Duration > 0 && !v.Claimed && (v.Request.Command == "900:9" || v.Request.Command == "900:0") {
				next[i].Waiting = true
				next[i].Due = 0
				next[i].ArmedAt = time.Now().UnixMilli()
			}
		}
	}
	req.StartAt = 0
	next = append(next, scheduledControl{Owner: owner, Request: req, Due: due, SafetyStop: len(safetyStop) > 0 && safetyStop[0]})
	s.controls.scheduled = next
	if err := s.saveSchedules(); err != nil {
		s.controls.scheduled = old
		return err
	}
	if err := s.armControlRTC(); err != nil {
		log.Printf("Control RTC registration failed: %v", err)
		s.controls.scheduled = old
		_ = s.saveSchedules()
		_ = s.armControlRTC()
		return err
	}
	return nil
}
func (s *service) initControlSchedule() {
	// No task on startup may execute without the runtime subscription/device check.
	s.controls.mu.Lock()
	if b, err := os.ReadFile(s.schedulePath()); err == nil {
		var items []scheduledControl
		if json.Unmarshal(b, &items) == nil && len(items) <= 8 {
			s.controls.scheduled = items
		}
	}
	_ = s.armControlRTC()
	s.controls.mu.Unlock()
	go s.runControlSchedule()
}

// Caller holds store.Mu. Persist observation intent before consuming the schedule.
func (s *service) watchClimateSchedule(item scheduledControl, at int64, missed bool) {
	isStop := item.Request.Command == "900:9" && item.safeCleanup() && !missed
	if item.Request.Command != "900:1" && !isStop {
		return
	}
	for _, d := range s.store.State.Devices {
		st := &s.store.State.Departure
		if d.Active(time.UnixMilli(at)) && st.Phones[d.ID].Climate {
			p := item.Request.Parameters
			if isStop {
				snap := s.snapshot()
				if snap == nil {
					return
				}
				on, _ := snap.Values["hvacOn"].(bool)
				st.Climate.ExpectStop(item.Request.ID, at, on, snap.FieldTimes["hvacOn"])
			} else {
				st.Climate.Expect(item.Request.ID, at, p["heat"] == 1 || p["temperature"] > 24, missed)
			}
			if err := s.store.Save(); err != nil {
				log.Printf("Climate notice persistence: %v", err)
			}
			return
		}
	}
}
func (s *service) runControlSchedule() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
		s.store.Mu.Lock()
		s.controls.mu.Lock()
		now := time.Now().UnixMilli()
		wakeDue := false
		allowed := s.remoteAllowed(time.Now())
		for i := 0; i < len(s.controls.scheduled); i++ {
			item := s.controls.scheduled[i]
			cleanup := item.safeCleanup()
			if item.Due > now {
				if item.Due-now <= 20000 && (allowed || cleanup) {
					wakeDue = true
				}
				continue
			}
			if item.Waiting {
				paired := false
				for _, d := range s.store.State.Devices {
					if d.ID == item.Owner && d.Active(time.Now()) {
						paired = true
						break
					}
				}
				if paired && s.remoteAllowed(time.Now()) {
					s.activateClimateTimer(i, now)
					continue
				}
			}
			if item.Claimed && s.controls.job != nil && s.controls.job.ID == item.Request.ID && s.controls.job.Status == "running" {
				continue
			}
			if s.controls.job != nil && s.controls.job.Status == "running" {
				continue
			}
			paired := false
			for _, d := range s.store.State.Devices {
				if d.ID == item.Owner && d.Active(time.Now()) {
					paired = true
				}
			}
			if item.Claimed || (!item.Waiting && now-item.Due > 60000) || ((!paired || !allowed) && !cleanup) {
				s.controls.job = &controlJob{ID: item.Request.ID, Command: item.Request.Command, Status: func() string {
					if item.Claimed {
						return "unconfirmed"
					}
					return "schedule_expired"
				}(), UpdatedAt: now, owner: item.Owner}
				old := append([]scheduledControl(nil), s.controls.scheduled...)
				s.controls.scheduled = append(s.controls.scheduled[:i], s.controls.scheduled[i+1:]...)
				if s.saveSchedules() != nil {
					s.controls.scheduled = old
				} else if !item.Claimed {
					s.watchClimateSchedule(item, now, true)
				}
				_ = s.armControlRTC()
				break
			}

			if !s.commandMu.TryLock() {
				break
			}
			s.controls.scheduled[i].Claimed = true
			if s.saveSchedules() != nil {
				s.controls.scheduled[i].Claimed = false
				s.commandMu.Unlock()
				break
			}
			s.controls.job = &controlJob{ID: item.Request.ID, Command: item.Request.Command, Status: "running", UpdatedAt: now, owner: item.Owner}
			s.watchClimateSchedule(item, now, false)
			// runControl releases commandMu and records completion. A claimed durable
			// item remains until completion so crashes are reported, never retried.
			go s.runControl(item.Owner, item.Request, cleanup)
			break
		}
		s.controls.mu.Unlock()
		s.store.Mu.Unlock()
		if wakeDue {
			s.keepAwake()
		}
	}
}
func (s *service) completeControlSchedule(owner string, req t.Request, status string) string {
	// Called with controls.mu held, before commandMu is released.
	old := append([]scheduledControl(nil), s.controls.scheduled...)
	next := []scheduledControl{}
	for _, v := range old {
		if !(v.Owner == owner && v.Request.ID == req.ID) {
			next = append(next, v)
		}
	}
	if len(next) != len(old) {
		s.controls.scheduled = next
		if s.saveSchedules() != nil {
			s.controls.scheduled = old
			return "schedule_failed"
		}
		if err := s.armControlRTC(); err != nil {
			log.Printf("Control RTC after completion: %v", err)
		}
	}
	if status != "confirmed" && status != "accepted" && status != "already" {
		if req.Command == "900:8" {
			previous := append([]scheduledControl(nil), s.controls.scheduled...)
			kept := []scheduledControl{}
			for _, v := range previous {
				if v.Owner != owner || v.Request.ID+"-suspend" != req.ID {
					kept = append(kept, v)
				}
			}
			s.controls.scheduled = kept
			if s.saveSchedules() != nil {
				s.controls.scheduled = previous
				return "schedule_failed"
			}
			_ = s.armControlRTC()
		}
		return status
	}
	// An explicit successful power transition supersedes this owner's matching
	// pending transition. Cancelling a timer itself never sends a power command.
	if req.Command == "900:0" || req.Command == "900:1" {
		previous := append([]scheduledControl(nil), s.controls.scheduled...)
		remaining := []scheduledControl{}
		for _, v := range previous {
			if v.Owner != owner || v.Request.Command != req.Command || v.Claimed {
				remaining = append(remaining, v)
			}
		}
		s.controls.scheduled = remaining
		if err := s.saveSchedules(); err != nil {
			s.controls.scheduled = previous
			return "schedule_failed"
		}
		_ = s.armControlRTC()
	}
	if req.Command == "81:0" && req.StartAt != 0 {
		if req.StartAt <= time.Now().UnixMilli() {
			return "schedule_expired"
		}
		start := t.Request{ID: req.ID + "-start", Kind: "vehicle-command", Action: "start", Command: "81:1", Parameters: map[string]float64{}}
		if s.queueControl(owner, start, req.StartAt) != nil {
			return "schedule_failed"
		}
		return "scheduled"
	}
	minutes := req.Parameters["duration"]
	stop := stopCommand(req.Command)
	// New AC0x91 includes the ECU run-time parameter, so no duplicate host timer.
	// Legacy optional cooling/heating/AC uses the OEM inverse sequence at expiry.
	parameter, _ := strconv.Atoi(strings.SplitN(req.Command, ":", 2)[1])
	if parameter == 0 && stop != "" {
		kept := []scheduledControl{}
		for _, v := range s.controls.scheduled {
			if v.Owner != owner || family(v.Request.Command) != family(req.Command) || !strings.HasSuffix(v.Request.ID, "-stop") {
				kept = append(kept, v)
			}
		}
		s.controls.scheduled = kept
		if s.saveSchedules() != nil {
			return "schedule_failed"
		}
		_ = s.armControlRTC()
	}
	if stop != "" && parameter != 0 && minutes >= 1 && minutes <= 60 {
		off := t.Request{ID: req.ID + "-stop", Kind: "vehicle-command", Action: "start", Command: stop, Parameters: map[string]float64{}}
		if err := s.queueControl(owner, off, time.Now().Add(time.Duration(minutes)*time.Minute).UnixMilli(), true); err != nil {
			return "schedule_failed"
		}
	}
	return status
}

func validControlParameters(req t.Request) bool {
	parts := strings.Split(req.Command, ":")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		v, e := strconv.Atoi(p)
		if e != nil || v < 0 || v > 65535 {
			return false
		}
	}
	for k, v := range req.Parameters {
		lo, hi, step := 0.0, 2.0, 1.0
		switch k {
		case "temperature":
			lo, hi, step = 17.5, 32.5, .5
		case "duration":
			lo, hi = 1, 60
		case "power", "cool", "heat", "glass", "book":
		case "driverHeat", "driverVent", "passengerHeat", "passengerVent":
			hi = 4
		case "defrost", "option0", "option1", "option2", "option3", "option4":
			hi = 1
		default:
			return false
		}
		if !(v >= lo && v <= hi) || float64(int((v-lo)/step)) != (v-lo)/step {
			return false
		}
	}
	if req.StartAt != 0 && (!climateCommand(req.Command) || req.StartAt < time.Now().Add(10*time.Second).UnixMilli() || req.StartAt > time.Now().Add(7*24*time.Hour).UnixMilli()) {
		return false
	}
	return true
}

// This marker is created only by accepted timer setup, never from Request fields.
func (item scheduledControl) safeCleanup() bool {
	if !item.SafetyStop || item.Waiting {
		return false
	}
	switch item.Request.Command {
	case "900:9", "33:0", "48:0", "49:0", "52:0":
		return true
	}
	return false
}
