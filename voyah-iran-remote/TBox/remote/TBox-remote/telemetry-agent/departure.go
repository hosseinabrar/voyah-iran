package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"
	a "voyah/remote/TBox/remote/TBox-remote/internal/departure"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func (s *service) alertSettings(d t.Device, q t.Request, r *t.Reply) {
	st := &s.store.State.Departure
	v := st.Phones[d.ID]
	switch q.Action {
	case "register-push":
		if q.Alerts == nil || !a.Valid(q.Alerts.Subscription) {
			r.Status = "invalid"
			return
		}
		v.Subscription = q.Alerts.Subscription
		if st.Phones == nil {
			st.Phones = map[string]a.Settings{}
		}
		st.Phones[d.ID] = v
		for i := range st.Jobs {
			j := &st.Jobs[i]
			if j.Device == d.ID && a.MandatoryNotice(j.Mask) && !j.SMSOnly {
				j.Next = time.Now().Unix()
			}
		}
		if s.store.Save() != nil {
			r.Status = "storage_error"
			return
		}
	case "set", "set-v2", "set-v3", "set-v4", "set-v5", "set-v6":
		if q.Alerts == nil {
			r.Status = "invalid"
			return
		}
		old := v
		v = *q.Alerts
		v.Guard = old.Guard
		if v.Guard.Enabled && !a.Valid(v.Subscription) {
			v.Subscription = old.Subscription
		}
		if q.Action == "set" {
			v.Charge = old.Charge
			v.ChargeSMS = old.ChargeSMS
			if !v.Enabled && v.Charge {
				v.Subscription = old.Subscription
			}
		}
		v.LastReminder = old.LastReminder
		if q.Action != "set-v3" && q.Action != "set-v4" && q.Action != "set-v5" && q.Action != "set-v6" {
			v.Reminder = old.Reminder
			if !v.Enabled && !v.Charge && v.Reminder.Enabled {
				v.Subscription = old.Subscription
			}
		} else if !v.Reminder.Valid() {
			r.Status = "invalid"
			return
		}
		if q.Action != "set-v4" && q.Action != "set-v5" && q.Action != "set-v6" {
			v.Aux = old.Aux
			v.AuxSMS = old.AuxSMS
			if !v.Enabled && !v.Charge && !v.Reminder.Enabled && v.Aux {
				v.Subscription = old.Subscription
			}
		}
		if q.Action != "set-v5" && q.Action != "set-v6" {
			v.Alarm, v.AlarmSMS = old.Alarm, old.AlarmSMS
			if !v.Enabled && !v.Charge && !v.Reminder.Enabled && !v.Aux && v.Alarm {
				v.Subscription = old.Subscription
			}
		}
		if q.Action != "set-v6" {
			v.Climate, v.ClimateSMS = old.Climate, old.ClimateSMS
			if !v.Enabled && !v.Charge && !v.Reminder.Enabled && !v.Aux && !v.Alarm && v.Climate {
				v.Subscription = old.Subscription
			}
		}
		if (v.Enabled || v.Charge || v.Reminder.Enabled || v.Aux || v.Alarm || v.Climate) && !a.Valid(v.Subscription) {
			r.Status = "invalid"
			return
		}
		if !v.Enabled && !v.Charge && !v.Reminder.Enabled && !v.Aux && !v.Alarm && !v.Climate {
			if !a.Valid(v.Subscription) {
				v.Subscription = old.Subscription
			}
		}
		if st.Phones == nil {
			st.Phones = map[string]a.Settings{}
		}
		st.Phones[d.ID] = v
		keep := st.Jobs[:0]
		for _, j := range st.Jobs {
			if j.Device != d.ID || enabledFor(v, j.Mask) {
				keep = append(keep, j)
			}
		}
		st.Jobs = keep
		if s.store.Save() != nil {
			r.Status = "storage_error"
			return
		}
	case "get":
	default:
		r.Status = "unsupported"
		return
	}
	if v.Reminder.Threshold == 0 {
		v.Reminder = a.Reminder{Threshold: 40, Time: "21:00", Places: []a.Place{}}
	}
	r.Alerts = map[string]any{"climate": v.Climate, "climateSMS": v.ClimateSMS, "pairingNotice": true, "alarm": v.Alarm, "alarmSMS": v.AlarmSMS, "aux": v.Aux, "auxSMS": v.AuxSMS, "reminder": v.Reminder, "charge": v.Charge, "chargeSMS": v.ChargeSMS, "enabled": v.Enabled, "sms": v.SMS, "canSMS": len(d.WakeNumbers) > 0, "endpoint": v.Subscription.Endpoint}
}
func enabledFor(v a.Settings, m uint16) bool {
	if m == a.GuardExit {
		return v.Guard.Enabled
	}
	if a.IsClimate(m) {
		return v.Climate
	}
	if a.MandatoryNotice(m) {
		return true
	}
	if m == a.TheftAlarm {
		return v.Alarm
	}
	if a.IsAux(m) {
		return v.Aux
	}
	if m == a.ChargeReminder {
		return v.Reminder.Enabled
	}
	if m >= a.ChargeStart {
		return v.Charge
	}
	return v.Enabled
}
func smsFor(v a.Settings, m uint16) bool {
	if a.MandatoryNotice(m) {
		return true
	}
	if m == a.GuardExit {
		return v.Guard.Enabled
	}
	if a.IsClimate(m) {
		return v.ClimateSMS
	}
	if m == a.TheftAlarm {
		return v.AlarmSMS
	}
	if a.IsAux(m) {
		return v.AuxSMS
	}
	if m == a.ChargeReminder {
		return v.Reminder.SMS
	}
	if m >= a.ChargeStart {
		return v.ChargeSMS
	}
	return v.SMS
}
func relevant(st *a.State, m uint16) uint16 {
	if m == a.GuardExit {
		return m
	}
	if m == a.LegacyClimateStopped {
		return 0
	}
	if a.IsClimate(m) {
		return m
	}
	if a.MandatoryNotice(m) {
		return m
	}
	if m == a.TheftAlarm {
		return m
	}
	if a.IsAux(m) {
		if st.Aux.Last == m {
			return m
		}
		return 0
	}
	if m == a.ChargeReminder {
		return m
	}
	if m >= a.ChargeStart {
		if st.Charge.Last == m {
			return m
		}
		return 0
	}
	if !st.Watch.Parked() {
		return 0
	}
	return st.Watch.Risk() & m
}
func (s *service) runDeparture(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var armed, retry int64
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			due := s.departureTick(ctx, now)
			s.departureProgress.Add(1)
			if due != armed && now.Unix() >= retry {
				if armNamedRTC("vi-departure", due*1000) == nil {
					armed = due
					retry = 0
				} else {
					retry = now.Unix() + 10
				}
			}
		}
	}
}
func (s *service) departureTick(ctx context.Context, now time.Time) int64 {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	st := &s.store.State.Departure
	active := map[string]t.Device{}
	var wantCharge, wantDoors, wantReminder, wantAux, wantAlarm, wantClimate, wantGuard bool
	pendingNotice := map[string]bool{}
	for _, j := range st.Jobs {
		if a.MandatoryNotice(j.Mask) {
			pendingNotice[j.Device] = true
		}
	}
	for _, d := range s.store.State.Devices {
		cfg := st.Phones[d.ID]
		if d.Active(now) && (cfg.Enabled || cfg.Charge || cfg.Reminder.Enabled || cfg.Aux || cfg.Alarm || cfg.Climate || cfg.Guard.Enabled || pendingNotice[d.ID]) {
			wantGuard = wantGuard || cfg.Guard.Enabled
			wantClimate = wantClimate || cfg.Climate
			wantAlarm = wantAlarm || cfg.Alarm
			wantAux = wantAux || cfg.Aux
			wantReminder = wantReminder || cfg.Reminder.Enabled
			wantDoors = wantDoors || cfg.Enabled
			wantCharge = wantCharge || cfg.Charge
			active[d.ID] = d
		}
	}
	if len(active) == 0 {
		if st.GuardCheck != 0 || st.GuardProbe != 0 || len(st.Climate.Attempts) > 0 || st.AlarmActive || st.Aux != (a.AuxWatch{}) || st.Readings != (a.ReminderReadings{}) || st.Watch != (a.Watch{}) || len(st.Jobs) > 0 || st.Charge != (a.ChargeWatch{}) {
			st.Climate = a.ClimateWatch{}
			st.GuardCheck, st.GuardProbe = 0, 0
			st.AlarmActive = false
			st.Aux = a.AuxWatch{}
			st.Readings = a.ReminderReadings{}
			st.Charge = a.ChargeWatch{}
			st.Watch = a.Watch{}
			st.Jobs = nil
			s.store.Save()
		}
		return 0
	}
	var sample a.Sample
	if b, e := os.ReadFile(s.snapshotPath); e != nil || json.Unmarshal(b, &sample) != nil || sample.ObservedAt <= 0 || sample.ObservedAt > now.UnixMilli()+5000 {
		sample = a.Sample{}
	}
	before := st.Watch
	ts := now.Unix()
	previous := st.Charge
	var mask, charge uint16
	if !wantCharge {
		st.Charge = a.ChargeWatch{}
	} else {
		charge = st.Charge.Step(sample, ts)
	}
	if !wantDoors {
		st.Watch = a.Watch{}
	} else if sample.ObservedAt > 0 && (before != (a.Watch{}) || now.UnixMilli()-sample.ObservedAt <= 15000) {
		mask = st.Watch.Step(sample, ts)
	}
	prior := st.Aux
	var aux uint16
	var probe bool
	if wantAux {
		aux, probe = st.Aux.Step(sample, ts)
	} else {
		st.Aux = a.AuxWatch{}
	}
	// Periodically checkpoint the observation time instead of writing every frame.
	persisted := st.Aux
	if persisted.LastSeen-prior.LastSeen < 1800 {
		persisted.LastSeen = prior.LastSeen
	}
	if persisted.PeakAt-prior.PeakAt < 1800 && prior.PeakAt != 0 && persisted.PeakAt != 0 {
		persisted.PeakAt = prior.PeakAt
	}
	priorAlarm := st.AlarmActive
	var alarm uint16
	if wantAlarm {
		st.AlarmActive, alarm = a.ObserveAlarm(priorAlarm, sample, now.UnixMilli())
	} else {
		st.AlarmActive = false
	}
	changed := priorAlarm != st.AlarmActive || before != st.Watch || previous != st.Charge || persisted != prior
	if st.Watch.At != before.At && st.Watch.At != 0 {
		keep := st.Jobs[:0]
		for _, j := range st.Jobs {
			if j.Mask >= a.ChargeStart {
				keep = append(keep, j)
			}
		}
		st.Jobs = keep
	}
	var smsJobs, pushJobs []a.Job
	stages := []uint16{mask & a.Ready, mask &^ a.Ready, charge, aux, alarm}
	if wantClimate {
		events, updated := st.Climate.Step(sample, now.UnixMilli())
		changed = changed || updated
		stages = append(stages, events...)
	} else if len(st.Climate.Attempts) > 0 {
		st.Climate = a.ClimateWatch{}
		changed = true
	}
	for _, stage := range stages {
		if stage == 0 {
			continue
		}
		for id := range active {
			if !enabledFor(st.Phones[id], stage) {
				continue
			}
			job := a.Job{Device: id, Mask: stage, ID: t.Random(), Next: ts}
			st.Jobs = append(st.Jobs, job)
			changed = true
			if smsFor(st.Phones[id], stage) {
				smsJobs = append(smsJobs, job)
			}
		}
	}
	due := st.Watch.Due()
	for _, p := range st.Climate.Attempts {
		deadline := (p.Deadline + 999) / 1000
		if due == 0 || deadline < due {
			due = deadline
		}
	}
	if d := st.Aux.Next; d != 0 && (due == 0 || d < due) {
		due = d
	}
	if d := st.Charge.Due(); d != 0 && (due == 0 || d < due) {
		due = d
	}
	fix := s.guardSample(wantGuard, sample, now)
	priorCheck, priorProbe := st.GuardCheck, st.GuardProbe
	parkedFix, guardWake := s.parkedGuard(st, wantGuard, now)
	if parkedFix != nil {
		fix = parkedFix
	}
	changed = changed || priorCheck != st.GuardCheck || priorProbe != st.GuardProbe
	if d := st.GuardCheck; d > 0 && (due == 0 || d < due) {
		due = d
	}
	beforeReadings := st.Readings
	if wantReminder {
		st.Readings.Observe(sample, ts)
	} else {
		st.Readings = a.ReminderReadings{}
	}
	changed = changed || beforeReadings != st.Readings
	for id := range active {
		cfg := st.Phones[id]
		if fix != nil && cfg.Guard.AlertDue(fix.Latitude, fix.Longitude, ts) {
			j := a.Job{Device: id, Mask: a.GuardExit, ID: t.Random(), Next: ts}
			st.Jobs = append(st.Jobs, j)
			smsJobs = append(smsJobs, j)
			cfg.Guard.LastAlert = ts
			st.Phones[id] = cfg
			changed = true
		}
		next, check := cfg.Reminder.Due(ts, cfg.LastReminder)
		if check {
			if s.reminderEligible(st, cfg, now) {
				j := a.Job{Device: id, Mask: a.ChargeReminder, ID: t.Random(), Next: ts}
				st.Jobs = append(st.Jobs, j)
				if cfg.Reminder.SMS {
					smsJobs = append(smsJobs, j)
				}
				cfg.LastReminder = ts
				st.Phones[id] = cfg
				changed = true
			}
		}
		if next > 0 && (due == 0 || next < due) {
			due = next
		}
	}
	keep := st.Jobs[:0]
	for _, j := range st.Jobs {
		if _, ok := active[j.Device]; !ok || !enabledFor(st.Phones[j.Device], j.Mask) || relevant(st, j.Mask) == 0 {
			changed = true
			continue
		}
		if a.MandatoryNotice(j.Mask) && ts >= j.Expires {
			changed = true
			continue
		}
		if ts >= j.Next && a.MandatoryNotice(j.Mask) {
			if j.SMSOnly {
				smsJobs = append(smsJobs, j)
			} else if a.Valid(st.Phones[j.Device].Subscription) {
				pushJobs = append(pushJobs, j)
			}
			j.Next = ts + min(int64(3600), int64(20)<<min(j.Attempts, 8))
			j.Attempts++
			changed = true
		} else if ts >= j.Next {
			changed = true
			if j.Attempts >= 4 || ts-j.Next > 300 {
				continue
			}
			pushJobs = append(pushJobs, j)
			j.Next = ts + int64(20<<j.Attempts)
			j.Attempts++
		}
		keep = append(keep, j)
		if due == 0 || j.Next < due {
			due = j.Next
		}
	}
	st.Jobs = keep
	if changed && s.store.Save() != nil {
		return before.Due()
	}
	if (probe || guardWake) && ctx.Err() == nil && s.remoteAllowed(now) {
		// One finite OEM lease, without opening a phone session or renewing it.
		if s.wake != nil {
			go s.wake()
		} else {
			seconds := 15
			if guardWake {
				seconds = wakeLeaseSeconds
			}
			go activeWake.renewFor(time.Now(), seconds)
		}
	}
	for _, j := range smsJobs {
		go s.deliverDeparture(ctx, j, true)
	}
	for _, j := range pushJobs {
		go s.deliverDeparture(ctx, j, false)
	}
	return due
}
func (s *service) deliverDeparture(ctx context.Context, j a.Job, sms bool) {
	if sms {
		s.smsLocation.sendMu.Lock()
		defer s.smsLocation.sendMu.Unlock()
	}
	s.store.Mu.Lock()
	st := &s.store.State
	cfg := st.Departure.Phones[j.Device]
	token := st.SubscriptionToken
	now := time.Now()
	authorized := false
	number := ""
	for _, d := range st.Devices {
		if d.ID == j.Device && d.Active(now) {
			authorized = true
			if len(d.WakeNumbers) > 0 {
				number = d.WakeNumbers[0]
			}
		}
	}
	if a.MandatoryNotice(j.Mask) {
		pending := false
		for _, queued := range st.Departure.Jobs {
			if queued.ID == j.ID && queued.Expires > now.Unix() {
				pending = true
				break
			}
		}
		if !pending {
			s.store.Mu.Unlock()
			return
		}
	}
	mask := relevant(&st.Departure, j.Mask)
	if j.Mask == a.WakeNumbersChanged && sms {
		number = j.PreviousRecipient
	}
	event := a.Event{WakeNumbers: j.WakeNumbers, Subscription: cfg.Subscription, Mask: mask, ID: j.ID}
	if mask == a.ChargeReminder && !s.reminderEligible(&st.Departure, cfg, now) {
		s.store.Mu.Unlock()
		return
	}
	if a.IsAux(mask) {
		soc := st.Departure.Aux.SOC
		event.SOC = &soc
	} else if mask >= a.ChargeStart && mask != a.ChargeReminder && mask != a.TheftAlarm && !a.MandatoryNotice(mask) && !a.IsClimate(mask) && mask != a.GuardExit {
		c := st.Departure.Charge
		if c.HasSOC {
			event.SOC = &c.SOC
		}
		event.Limit = c.Limit
	}
	ok := authorized && enabledFor(cfg, mask) && mask != 0 && s.remoteAllowed(now)
	s.store.Mu.Unlock()
	if !ok {
		return
	}
	send, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if sms {
		if smsFor(cfg, mask) && number != "" && s.smsSend != nil {
			if err := s.smsSend(send, number, event.Message()); err == nil && j.SMSOnly {
				s.finishNotice(j.ID)
			}
		}
		return
	}
	b, _ := json.Marshal(event)
	req, err := http.NewRequestWithContext(send, "POST", "https://remote.voyah-iran.ir/v2/push/departure", bytes.NewReader(b))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return
	}
	res.Body.Close()
	if res.StatusCode != 204 && res.StatusCode != 410 {
		return
	}
	if res.StatusCode != 410 || !a.MandatoryNotice(j.Mask) {
		s.finishNotice(j.ID)
	}
}
func (s *service) finishNotice(id string) {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	jobs := s.store.State.Departure.Jobs
	for i, v := range jobs {
		if v.ID == id {
			s.store.State.Departure.Jobs = append(jobs[:i], jobs[i+1:]...)
			s.store.Save()
			break
		}
	}
}

func (s *service) reminderEligible(st *a.State, cfg a.Settings, now time.Time) bool {
	if !st.Readings.Needed(cfg.Reminder, now.Unix()) {
		return false
	}
	s.security.mu.Lock()
	defer s.security.mu.Unlock()
	p := s.security.location
	return validLocation(p, now.UnixMilli()) && p.At >= now.Add(-24*time.Hour).UnixMilli() && p.Accuracy <= 100 && (p.Latitude != 0 || p.Longitude != 0) && cfg.Reminder.Near(p.Latitude, p.Longitude)
}
