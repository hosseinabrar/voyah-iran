package departure

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const ChargeReminder uint16 = 256

type Place struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}
type Reminder struct {
	Enabled   bool    `json:"enabled"`
	SMS       bool    `json:"sms"`
	Threshold int     `json:"threshold"`
	Time      string  `json:"time"`
	Places    []Place `json:"places"`
}

func (r Reminder) Valid() bool {
	if r.Threshold < 20 || r.Threshold > 60 || len(r.Time) != 5 || len(r.Places) > 20 || r.Enabled && len(r.Places) == 0 {
		return false
	}
	if _, err := time.Parse("15:04", r.Time); err != nil {
		return false
	}
	for _, p := range r.Places {
		if strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 40 || math.Abs(p.Lat) > 90 || math.Abs(p.Lon) > 180 || math.IsNaN(p.Lat) || math.IsNaN(p.Lon) {
			return false
		}
	}
	return true
}
func (r Reminder) Near(lat, lon float64) bool {
	const rad = math.Pi / 180
	for _, p := range r.Places {
		x := math.Sin((lat - p.Lat) * rad / 2)
		y := math.Sin((lon - p.Lon) * rad / 2)
		h := x*x + math.Cos(lat*rad)*math.Cos(p.Lat*rad)*y*y
		if h <= math.Pow(math.Sin(100.0/(2*6371000)), 2) {
			return true
		}
	}
	return false
}

// Decide once per local day. A short grace period accommodates RTC wakeup.
func (r Reminder) Due(now, last int64) (next int64, check bool) {
	if !r.Enabled || len(r.Places) == 0 {
		return 0, false
	}
	at := clockAt(now, r.Time)
	if at == 0 {
		return 0, false
	}
	if last >= clockAt(now, "00:00") || now >= at+60 {
		return at + 86400, false
	}
	if now < at {
		return at, false
	}
	return at + 86400, true
}

// Retain the last valid parked readings when CAN sleeps. Timestamps are
// observation times, never the time at which we polled a cached snapshot.
type ReminderReadings struct {
	Battery                                  float64
	Plug, Schedule, Running                  bool
	BatteryAt, PlugAt, ScheduleAt, RunningAt int64
}

func (b *ReminderReadings) Observe(s Sample, now int64) {
	// Persist on changes and periodically, not on every CAN frame.
	update := func(k string, at *int64, changed bool) bool {
		stamp := s.FieldTimes[k]
		if stamp <= 0 || stamp > now*1000+5000 || stamp < *at || (!changed && stamp-*at < 1800000) {
			return false
		}
		*at = stamp
		return true
	}
	if n, ok := s.Values["battery"].(float64); ok && n >= 0 && n <= 100 && update("battery", &b.BatteryAt, n != b.Battery) {
		b.Battery = n
	}
	record := func(k string, at *int64, dst *bool) {
		if v, ok := s.Values[k].(bool); ok && update(k, at, *dst != v) {
			*dst = v
		}
	}
	record("charging", &b.RunningAt, &b.Running)
	record("chargeConnected", &b.PlugAt, &b.Plug)
	record("chargeScheduled", &b.ScheduleAt, &b.Schedule)
}
func (b ReminderReadings) Needed(r Reminder, now int64) bool {
	valid := func(at int64) bool { return at > 0 && at <= now*1000+5000 && at >= now*1000-86400000 }
	if !r.Enabled || !valid(b.BatteryAt) || b.Battery >= float64(r.Threshold) || !valid(b.PlugAt) {
		return false
	}
	if valid(b.RunningAt) && b.Running && b.RunningAt >= b.PlugAt {
		return false
	}
	if !b.Plug {
		return true
	}
	return valid(b.RunningAt) && !b.Running && valid(b.ScheduleAt) && !b.Schedule
}
