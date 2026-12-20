package main

import (
	"time"
	a "voyah/remote/TBox/remote/TBox-remote/internal/departure"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func (s *service) guardFix(now time.Time) *vehicleLocation {
	s.security.mu.Lock()
	defer s.security.mu.Unlock()
	p := s.security.location
	if p == nil || p.At <= 0 || p.At > now.UnixMilli()+1000 || now.UnixMilli()-p.At > 15000 {
		return nil
	}
	fix := *p
	return &fix
}
func guardView(g a.Guard) map[string]any {
	radius := g.Radius
	if radius == 0 {
		radius = 100
	}
	return map[string]any{"enabled": g.Enabled, "radius": radius}
}

// Called only in the authenticated session for the requesting phone, under store.Mu.
func (s *service) setGuard(d t.Device, q t.Request, now time.Time) (string, map[string]any) {
	if q.Enabled == nil || q.Radius < 100 || q.Radius > 1000 || q.Radius%100 != 0 {
		return "invalid", nil
	}
	st := &s.store.State.Departure
	cfg := st.Phones[d.ID]
	g := cfg.Guard
	if *q.Enabled && !g.Enabled {
		p := s.guardFix(now)
		if p == nil {
			return "gps_unavailable", nil
		}
		if len(d.WakeNumbers) == 0 {
			return "sms_number_required", nil
		}
		if q.Alerts != nil && a.Valid(q.Alerts.Subscription) {
			cfg.Subscription = q.Alerts.Subscription
		}
		if !a.Valid(cfg.Subscription) {
			return "push_required", nil
		}
		g = a.Guard{Enabled: true, Lat: p.Latitude, Lon: p.Longitude}
	}
	if !*q.Enabled {
		g = a.Guard{}
		keep := st.Jobs[:0]
		for _, j := range st.Jobs {
			if j.Device != d.ID || j.Mask != a.GuardExit {
				keep = append(keep, j)
			}
		}
		st.Jobs = keep
	}
	g.Radius = q.Radius
	cfg.Guard = g
	if st.Phones == nil {
		st.Phones = map[string]a.Settings{}
	}
	st.Phones[d.ID] = cfg
	if err := s.store.Save(); err != nil {
		return "storage_error", nil
	}
	return "ok", map[string]any{"guard": guardView(g)}
}

func (s *service) guardSample(wantGuard bool, sample a.Sample, now time.Time) *vehicleLocation {
	var fix *vehicleLocation
	power, _ := sample.Values["power"].(string)
	stamp := sample.FieldTimes["power"]
	if wantGuard && (power == "on" || power == "ready") && stamp > 0 && stamp <= now.UnixMilli()+1000 && now.UnixMilli()-stamp <= 15000 {
		if !now.Before(s.guardNext) {
			s.guardNext = now.Add(10 * time.Second)
			fix = s.guardFix(now)
		}
	} else {
		s.guardNext = time.Time{}
	}
	return fix
}

func (s *service) parkedGuard(st *a.State, enabled bool, now time.Time) (*vehicleLocation, bool) {
	if !enabled || !s.guardNext.IsZero() {
		st.GuardCheck, st.GuardProbe = 0, 0
		return nil, false
	}
	ts := now.Unix()
	if st.GuardCheck == 0 || st.GuardCheck > ts+3600 {
		st.GuardCheck, st.GuardProbe = ts+3600, 0
	}
	if ts >= st.GuardCheck {
		st.GuardCheck, st.GuardProbe = ts+3600, now.UnixMilli()
		return nil, true
	}
	if st.GuardProbe != 0 {
		if now.UnixMilli()-st.GuardProbe > wakeLeaseSeconds*1000 {
			st.GuardProbe = 0
		} else if fix := s.guardFix(now); fix != nil && fix.At > st.GuardProbe {
			st.GuardProbe = 0
			return fix, false
		}
	}
	return nil, false
}
