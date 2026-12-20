package departure

import (
	"strings"
	"testing"
	"time"
)

func TestReminder(t *testing.T) {
	r := Reminder{Enabled: true, Time: "21:00", Threshold: 40, Places: []Place{{"خانه", 35, 51}, {"کار", 36, 52}}}
	now := time.Date(2026, 12, 14, 21, 0, 0, 0, iran).Unix()
	if !r.Valid() || !r.Near(36.00089, 52) || r.Near(36.00091, 52) || !r.Near(35, 51) {
		t.Fatal("radius")
	}
	for _, tc := range []struct {
		at, last, due int64
		fire          bool
	}{{now - 1, 0, now, false}, {now, 0, now + 86400, true}, {now + 15, now, now + 86400, false}, {now + 60, 0, now + 86400, false}, {now + 86400, now, now + 172800, true}} {
		if d, f := r.Due(tc.at, tc.last); d != tc.due || f != tc.fire {
			t.Fatal(tc, d, f)
		}
	}
	for _, n := range []int{19, 20, 60, 61} {
		x := r
		x.Threshold = n
		if x.Valid() != (n == 20 || n == 60) {
			t.Fatal(n)
		}
	}
	for i := 0; i < 8; i++ {
		s := Sample{Values: map[string]any{"battery": 39.9, "charging": i&1 != 0, "chargeConnected": i&2 != 0, "chargeScheduled": i&4 != 0}, FieldTimes: map[string]int64{}}
		for k := range s.Values {
			s.FieldTimes[k] = now * 1000
		}
		var b ReminderReadings
		b.Observe(s, now)
		if b.Needed(r, now) != (i == 0 || i == 2 || i == 4) {
			t.Fatal(i)
		}
		b.Battery = 40
		if b.Needed(r, now) {
			t.Fatal("equal")
		}
		b.Battery = 20
		if b.Needed(r, now+86401) {
			t.Fatal("stale")
		}
	}
	if !strings.Contains((Event{Mask: ChargeReminder}).Message(), "شارژ") {
		t.Fatal("message")
	}
}
