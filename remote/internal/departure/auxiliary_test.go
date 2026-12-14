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
		{90, 0}, {60, AuxLow}, {59, 0}, {61, 0}, {60, 0}, {40, AuxSerious}, {20, AuxCritical}, {19, 0}, {65, 0}, {20, AuxCritical}, {255, 0}} {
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
	w.Step(auxSample(now, 95), now)
	w.Step(auxSample(now+300, 95), now+300)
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
	if e, probe := w.Step(auxSample(ts+5, 74), ts+5); probe || e != AuxDrop {
		t.Fatal(e, probe)
	}
	if e, _ := w.Step(auxSample(ts+6, 73), ts+6); e != 0 {
		t.Fatal(e)
	}
}
func TestAuxDriving(t *testing.T) {
	var w AuxWatch
	w.Step(auxSample(100000, 95), 100000)
	moving := auxSample(100010, 90)
	moving.Raw["vcu_gear"] = 1
	w.Step(moving, 100010)
	if e, _ := w.Step(auxSample(100020, 65), 100020); e != 0 {
		t.Fatal(e)
	}
}
