package departure

import (
	"encoding/json"
	"testing"
)

func auxSample(at int64, soc float64) Sample {
	return Sample{Values: map[string]any{"auxSOC": soc}, FieldTimes: map[string]int64{"auxSOC": at * 1000}, Raw: map[string]float64{"vcu_gear": 0}}
}
func TestAuxLevels(t *testing.T) {
	var w AuxWatch
	for i, test := range []struct {
		v    float64
		want uint16
	}{
		{71, 0}, {70, AuxLow}, {69, 0}, {71, 0}, {70, AuxLow}, {60, AuxSerious}, {50, AuxCritical}, {49, 0}, {100, 0}, {50, AuxCritical}, {255, 0}} {
		now := int64(100000 + i)
		event, wake := w.Step(auxSample(now, test.v), now)
		if wake || event != test.want {
			t.Fatalf("%v %v %v", test, event, wake)
		}
		if event != 0 && (Event{Mask: event, SOC: &w.SOC}).Message() == "" {
			t.Fatal("empty text")
		}
		b, _ := json.Marshal(w)
		w = AuxWatch{}
		json.Unmarshal(b, &w)
	}
}
func TestAuxProbe(t *testing.T) {
	const now int64 = 100000
	var w AuxWatch
	w.Step(auxSample(now, 70), now)
	w.Step(auxSample(now+300, 70), now+300)
	if _, probe := w.Step(Sample{}, now+AuxPeriod); probe || w.Next != now+300+AuxPeriod {
		t.Fatal("natural update ignored")
	}
	ts := now + 300 + AuxPeriod
	if e, probe := w.Step(auxSample(now, 10), ts); !probe || e != 0 {
		t.Fatal("stale frame")
	}
	if _, probe := w.Step(Sample{}, ts+1); probe {
		t.Fatal("repeated wake")
	}
	if e, probe := w.Step(auxSample(ts+5, 49), ts+5); probe || e != AuxCritical || !w.DropReported {
		t.Fatal(e, probe)
	}
	if e, _ := w.Step(auxSample(ts+6, 48), ts+6); e != 0 {
		t.Fatal(e)
	}
}
func TestAuxDriving(t *testing.T) {
	var w AuxWatch
	w.Step(auxSample(100000, 70), 100000)
	moving := auxSample(100010, 50)
	moving.Raw["vcu_gear"] = 1
	if e, _ := w.Step(moving, 100010); e != AuxCritical || w.DropReported {
		t.Fatal(e)
	}
	if e, _ := w.Step(auxSample(100020, 45), 100020); e != 0 {
		t.Fatal(e)
	}
}

func TestAuxRepeatsAtTwelveHourCheck(t *testing.T) {
	var watch AuxWatch
	const start int64 = 100000
	for _, offset := range []int64{0, AuxPeriod, 2 * AuxPeriod} {
		now := start + offset
		if event, _ := watch.Step(auxSample(now, 69), now); event != AuxLow {
			t.Fatalf("12-hour reading at %d: event %d", now, event)
		}
	}
}

func TestAuxWarnsOnceOnEachReady(t *testing.T) {
	var w AuxWatch
	const start int64 = 100000
	for _, tc := range []struct {
		offset, sampleAt int64
		ready            float64
		want             uint16
	}{
		{0, 0, 0, AuxCritical}, {50, 0, 1, 0}, {52, 52, 1, AuxCritical}, {53, 53, 1, 0},
		{60, 60, 0, 0}, {65, 65, 1, AuxCritical}, {65 + AuxPeriod, 65 + AuxPeriod, 0, AuxCritical},
	} {
		s := auxSample(start+tc.sampleAt, 18)
		s.Raw["vcu_ready"] = tc.ready
		if got, _ := w.Step(s, start+tc.offset); got != tc.want {
			t.Fatalf("offset %d: got %d want %d", tc.offset, got, tc.want)
		}
	}
}
