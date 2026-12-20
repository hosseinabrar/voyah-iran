package departure

import (
	"encoding/json"
	"testing"
)

func TestDeparture(t *testing.T) {
	s := Sample{Raw: map[string]float64{"vcu_gear": 1, "vcu_ready": 1}, Values: map[string]any{"locked": false, "doorFL": true, "doorFR": false, "doorRL": false, "doorRR": false, "trunk": false, "hood": false, "windowFL": "vent", "windowFR": "closed", "windowRL": "closed", "windowRR": "closed", "sunroof": "open"}}
	var w Watch
	check := func(at int64, want uint16) {
		t.Helper()
		if got := w.Step(s, at); got != want {
			t.Fatalf("%d: %v want %v", at, got, want)
		}
	}
	check(1, 0)
	s.Raw["vcu_gear"] = 0
	check(10, 0)
	check(39, 0)
	check(40, Ready)
	check(41, 0)
	b, _ := json.Marshal(w)
	w = Watch{}
	json.Unmarshal(b, &w)
	check(310, Unlocked|Doors|Windows|Roof)
	check(400, 0)
	s.Values["locked"] = true
	s.Values["doorFL"] = false
	s.Values["windowFL"] = "closed"
	s.Values["sunroof"] = "closed"
	s.Raw["vcu_ready"] = 0
	check(410, 0)
	s.Values["locked"] = false
	check(4010, 0)
	check(4040, 0)
	check(4310, Unlocked)
	s.Values["doorFR"] = true
	check(4500, 0)
	s.Values["trunk"] = true
	check(4700, 0)
	check(4800, 0)
	saved := s
	s = Sample{}
	check(5000, Doors|Trunk|Unlocked)
	s = saved
	s.Values["hood"] = true
	check(5100, 0)
	s.Raw["vcu_gear"] = 2
	check(5120, 0)
	check(5500, 0)
}
func TestSafeAndUnknown(t *testing.T) {
	var w Watch
	s := Sample{Raw: map[string]float64{"vcu_gear": 0}, Values: map[string]any{"locked": false}}
	w.Step(s, 1)
	if w.Due() != 0 {
		t.Fatal("no edge")
	}
	s.Values["doorFL"] = true
	w.Step(s, 10)
	s.Values["doorFL"] = false
	s.Values["locked"] = true
	s.Values["power"] = "on"
	if w.Step(s, 40) != 0 || w.Step(s, 310) != 0 {
		t.Fatal("no alert from accessory power or unknown signals")
	}
}
