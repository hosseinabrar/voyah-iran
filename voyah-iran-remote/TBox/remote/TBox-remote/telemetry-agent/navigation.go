package main

import (
	"math"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

// Guarded by store.Mu. Never persist destinations or replay them on restart.
type routeRequest struct {
	phone, id, state string
	lat, lon         float64
	expires          time.Time
}

func (s *service) phoneRoute(phone string, req t.Request, r *t.Reply, now time.Time) {
	q := &s.route
	if req.Action == "result" {
		if q.phone != phone || q.id != req.Job || !now.Before(q.expires) {
			r.Status = "expired"
			return
		}
		r.Control = map[string]any{"state": q.state}
		return
	}
	lat, a := req.Parameters["latitude"]
	lon, b := req.Parameters["longitude"]
	if req.Action != "send" || req.ID == "" || !a || !b || len(req.Parameters) != 2 || !(math.Abs(lat) <= 90 && math.Abs(lon) <= 180) {
		r.Status = "invalid"
		return
	}
	if now.Before(q.expires) && (q.state == "pending" || q.state == "claimed") {
		r.Status = "busy"
		return
	}
	*q = routeRequest{phone, req.ID, "pending", lat, lon, now.Add(15 * time.Second)}
	r.Control = map[string]any{"job": q.id}
}

func (s *service) localRoute(action, id, result string, now time.Time) map[string]any {
	empty := map[string]any{"ok": false}
	q := &s.route
	if !now.Before(q.expires) {
		*q = routeRequest{}
		return empty
	}
	if action == "navigation-next" && q.state != "pending" {
		return empty
	}
	if !s.remoteAllowed(now) || (s.smsSessionGuard && !s.smsSessionAllowsLocked(q.phone, now)) {
		*q = routeRequest{}
		return empty
	}
	valid := false
	for _, d := range s.store.State.Devices {
		if d.ID == q.phone && d.Active(now) {
			valid = true
			break
		}
	}
	if !valid {
		*q = routeRequest{}
		return empty
	}
	if action == "navigation-next" {
		q.state = "claimed"
		q.expires = now.Add(30 * time.Second)
		return map[string]any{"ok": true, "id": q.id, "latitude": q.lat, "longitude": q.lon}
	}
	if action == "navigation-ack" && q.state == "claimed" && q.id == id {
		switch result {
		case "accepted", "no_map", "failed":
			q.state = result
		default:
			return empty
		}
		q.lat, q.lon = 0, 0
		return map[string]any{"ok": true}
	}
	return empty
}
