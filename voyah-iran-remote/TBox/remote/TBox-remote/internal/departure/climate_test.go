package departure

import (
	"reflect"
	"testing"
)

func TestClimateNoticeLifecycle(t *testing.T) {
	const now int64 = 1000000
	sample := func(at int64, on, heat, cool bool) Sample {
		return Sample{Values: map[string]any{"hvacOn": on, "hvacHeat": heat, "hvacCool": cool}, FieldTimes: map[string]int64{"hvacOn": at, "hvacHeat": at, "hvacCool": at}}
	}
	for _, heat := range []bool{false, true} {
		var watch ClimateWatch
		check := func(s Sample, at int64, want ...uint16) {
			t.Helper()
			got, _ := watch.Step(s, at)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		}
		check(sample(now, false, false, false), now)
		watch.Expect("first", now+1, heat, false)
		check(sample(now, true, heat, !heat), now+2)
		check(sample(now+3, true, !heat, heat), now+3)
		check(sample(now+4, true, heat, !heat), now+4, ClimateStarted)
		check(sample(now+5, true, heat, !heat), now+5)
		check(Sample{}, now+60000)
		check(sample(now+60001, false, false, false), now+60001)
		check(sample(now+60002, false, false, false), now+60002)
		watch.Expect("failed", now+70000, heat, false)
		check(sample(now+310000, false, false, false), now+310000, ClimateMissed)
		watch.Expect("unknown", now+400000, heat, false)
		check(Sample{}, now+640000, ClimateUnknown)
		watch.Expect("expired", now+700000, heat, true)
		check(Sample{}, now+700000, ClimateMissed)
	}
}

func TestOnlyAutomaticStopNotifies(t *testing.T) {
	for _, c := range []struct {
		name         string
		on, accepted bool
		at           int64
		want         int
	}{
		{"timer", true, true, 100000, 1}, {"already off", false, true, 100000, 0}, {"stale", true, true, 70000, 0}, {"failed timer", true, false, 100000, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var w ClimateWatch
			w.ExpectStop("timer", 100000, c.on, c.at)
			off := Sample{Values: map[string]any{"hvacOn": false}, FieldTimes: map[string]int64{"hvacOn": 100400}}
			events, _ := w.Step(off, 100500)
			if len(events) != 0 {
				t.Fatal("notice before command completion")
			}
			w.FinishStop("timer", c.accepted)
			events, _ = w.Step(Sample{}, 100600)
			if len(events) != c.want || len(events) > 0 && events[0] != ClimateStopped {
				t.Fatal(events)
			}
			events, _ = w.Step(off, 100700)
			if len(events) != 0 {
				t.Fatal("repeat")
			}
		})
	}
}
