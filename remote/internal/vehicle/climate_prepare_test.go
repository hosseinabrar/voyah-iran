package vehicle

import (
	"reflect"
	"testing"
	"time"
)

func TestXClimatePreparesBeforeFreshBattery(t *testing.T) {
	for _, tc := range []struct {
		name, profile  string
		soc            float64
		arrives, known bool
		ready          float64
		want           []int
	}{
		{"fresh after preparation", "Original-X", 613, true, false, 0, []int{1, 2}},
		{"missing battery rolls back", "Original-X", 0, false, false, 0, []int{1, 3}},
		{"low after preparation rolls back", "Original-X", 140, true, false, 0, []int{1, 3}},
		{"known low never powers on", "Original-X", 140, true, true, 0, nil},
		{"no invented ready gate in fixture", "Original-X", 613, true, false, 1, []int{1, 2}},
		{"C retains initial guard", "Official-C-2.2.2", 61, true, false, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := time.Now()
			prepared := false
			var sent []int
			var preparedAt time.Time
			atom := func(id int) Atom { return Atom{Frames: []Frame{{ID: id, Data: make([]int, 8), Mask: make([]int, 8)}}} }
			p := &Profile{Name: tc.profile, Commands: []Command{{ID: "fixture", Climate: true, Steps: []Step{{Name: "x_climate_power_on"}, {Name: "ac_start"}}}}, Atoms: map[string]Atom{"x_climate_power_on": atom(1), "ac_start": atom(2), "x_climate_power_off": atom(3)}}
			e := Engine{Now: func() time.Time { return clock }, Sleep: func(d time.Duration) { clock = clock.Add(d) }, Send: func(f []Frame, _ bool) error {
				sent = append(sent, f[0].ID)
				if f[0].ID == 1 {
					prepared = true
					preparedAt = clock
				}
				return nil
			}, Read: func() (*Snapshot, error) {
				s := &Snapshot{Raw: map[string]float64{"vcu_ready": tc.ready, "vcu_gear": 0}, RawTimes: map[string]int64{"vcu_ready": nowMS(), "vcu_gear": nowMS()}}
				if tc.known || (prepared && tc.arrives && clock.Sub(preparedAt) >= time.Second) {
					s.Raw["bms_SOC"] = tc.soc
					s.RawTimes["bms_SOC"] = nowMS()
				}
				return s, nil
			}}
			out, err := e.Execute(p, Request{Command: "fixture", Deadline: clock.Add(90 * time.Second).UnixMilli()})
			if !reflect.DeepEqual(sent, tc.want) {
				t.Fatalf("sent=%v want=%v out=%v err=%v", sent, tc.want, out, err)
			}
		})
	}
}

func TestXBundleSkipsAlreadyOffModes(t *testing.T) {
	ps, err := Profiles()
	if err != nil {
		t.Fatal(err)
	}
	var p *Profile
	for i := range ps {
		if ps[i].Name == "Original-X" {
			p = &ps[i]
		}
	}
	if p == nil {
		t.Fatal("missing X")
	}
	for _, code := range []string{"900:0", "900:9", "900:1"} {
		var params map[string]any
		if code == "900:1" {
			params = map[string]any{"heat": float64(1), "driverHeat": float64(0), "driverVent": float64(0), "passengerHeat": float64(0), "passengerVent": float64(0)}
		}
		c := Climate(p, code, params)
		if c == nil {
			t.Fatal(code)
		}
		found := false
		for _, s := range c.Steps {
			if s.Name == "cool_stop" {
				found = true
				if s.OnlySignal != "AC_OneTouchCoolSts" || s.OnlyValue != 1 {
					t.Fatalf("unguarded stop: %+v", s)
				}
			}
		}
		if !found {
			t.Fatal("missing stop", code)
		}
	}
}

func TestManualHeatingDoesNotCommandSeats(t *testing.T) {
	for _, tc := range []struct {
		profile string
		params  map[string]any
		want    []string
	}{
		{"Original-X", map[string]any{"heat": float64(1)}, []string{"x_climate_power_on", "cool_stop", "x_climate_heat_start"}},
		{"Official-C-2.2.2", map[string]any{"temperature": float64(28)}, []string{"powerstate_check", "cool_stop", "power_on", "power_on", "heat_start"}},
	} {
		p := &Profile{Name: tc.profile, Atoms: map[string]Atom{}}
		for _, name := range tc.want {
			p.Atoms[name] = Atom{}
		}
		c := Climate(p, "900:1", tc.params)
		if c == nil {
			t.Fatalf("%s rejected mode-only heating", tc.profile)
		}
		var got []string
		for _, step := range c.Steps {
			got = append(got, step.Name)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: %v", tc.profile, got)
		}
	}
}
