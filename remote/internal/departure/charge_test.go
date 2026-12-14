package departure

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCharge(t *testing.T) {
	start := time.Date(2026, 12, 14, 23, 0, 0, 0, iran).Unix()
	for _, tc := range []struct {
		name  string
		want  uint16
		plug  bool
		stale bool
		soc   float64
	}{
		{"missing cable", ChargeUnplugged, false, false, 40}, {"charger", ChargeMissed, true, false, 40}, {"sleep", ChargeUnknown, true, true, 40}, {"at target", 0, true, false, 95}} {
		t.Run(tc.name, func(t *testing.T) {
			var c ChargeWatch
			s := Sample{Values: map[string]any{"chargeScheduled": true, "chargeStart": "23:00", "chargeEnd": "07:00", "charging": false, "chargeConnected": tc.plug, "battery": tc.soc, "chargeLimit": float64(95)}, FieldTimes: map[string]int64{}}
			step := func(delta int64, want uint16) {
				now := start + delta
				if !tc.stale || delta < 0 {
					for k := range s.Values {
						s.FieldTimes[k] = now * 1000
					}
				}
				if got := c.Step(s, now); got != want {
					t.Fatalf("%d: got %d want %d", delta, got, want)
				}
			}
			step(-600, 0)
			if c.Due() != start {
				t.Fatal(c.Due())
			}
			step(0, 0)
			step(299, 0)
			b, _ := json.Marshal(c)
			c = ChargeWatch{}
			json.Unmarshal(b, &c)
			step(300, tc.want)
			step(301, 0)
			if c.Due() != start+86400 {
				t.Fatal(c.Due())
			}
		})
	}
}
func TestChargeTransitions(t *testing.T) {
	start := time.Date(2026, 12, 14, 23, 0, 0, 0, iran).Unix()
	for _, scheduled := range []bool{false, true} {
		var c ChargeWatch
		s := Sample{Values: map[string]any{"chargeScheduled": scheduled, "chargeStart": "23:00", "chargeEnd": "07:00", "chargeConnected": true, "battery": float64(44), "chargeLimit": float64(95)}, FieldTimes: map[string]int64{}}
		step := func(delta int64, running, done bool, want uint16) {
			now := start + delta
			s.Values["charging"] = running
			s.Values["chargeComplete"] = done
			for k := range s.Values {
				s.FieldTimes[k] = now * 1000
			}
			if got := c.Step(s, now); got != want {
				t.Fatalf("%v %d: got %d want %d", scheduled, delta, got, want)
			}
		}
		var first uint16
		if scheduled {
			first = ChargeStart
		}
		step(-100, false, false, 0)
		step(1, true, false, first)
		step(300, true, false, 0)
		step(350, false, false, 0)
		step(649, true, false, 0)
		step(650, false, false, 0)
		step(950, false, false, ChargeInterrupted)
		step(951, false, false, 0)
		step(1000, true, false, 0)
		step(1010, false, true, ChargeComplete)
		step(1020, false, true, 0)
		if scheduled {
			step(28000, true, false, 0)
			step(28800, false, false, 0)
			step(29100, false, false, 0)
		}
	}
}
func TestCompletionAfterTarget(t *testing.T) {
	c := ChargeWatch{Running: true, Limit: 90}
	now := time.Now().Unix()
	s := Sample{Values: map[string]any{"battery": float64(90), "charging": false}, FieldTimes: map[string]int64{"battery": now * 1000, "charging": now * 1000}}
	if c.Step(s, now) != 0 {
		t.Fatal("percentage alone is not BMS completion")
	}
	s.Values["chargeComplete"] = true
	s.FieldTimes["chargeComplete"] = now * 1000
	if c.Step(s, now+2) != ChargeComplete || c.Step(s, now+3) != 0 {
		t.Fatal("late BMS completion")
	}
}
