package vehicle

import (
	"testing"
	"time"
)

func powerFixture(t *testing.T, name string) (*Profile, *Snapshot) {
	t.Helper()
	ps, err := Profiles()
	if err != nil {
		t.Fatal(err)
	}
	var p *Profile
	for i := range ps {
		if ps[i].Name == name {
			p = &ps[i]
			break
		}
	}
	if p == nil {
		t.Fatal(name)
	}
	s := &Snapshot{Raw: map[string]float64{}, RawTimes: map[string]int64{}}
	atom := "power_off"
	if name == "Original-X" {
		atom = "x_climate_power_off"
	}
	for _, c := range p.Atoms[atom].Execute {
		for _, it := range c.Items {
			s.Raw[it.Signal] = 0
		}
	}
	s.Raw["vcu_ready"] = 0
	s.Raw["vcu_gear"] = 0
	s.Raw["bcm_remoteMode"] = 2
	s.Raw["bcm_pepsPowerMode"] = 2
	s.Raw["BCM_GlassHeatSta"] = 0
	for k := range s.Raw {
		s.RawTimes[k] = nowMS()
	}
	return p, s
}

func TestClimatePowerPreservesEveryConsumer(t *testing.T) {
	for _, name := range []string{"Original-X", "VT-C", "Official-C-2.2.2"} {
		t.Run(name, func(t *testing.T) {
			p, s := powerFixture(t, name)
			if ok, err := climatePowerRelease(p, s); err != nil || !ok {
				t.Fatalf("idle: %v %v", ok, err)
			}
			consumers := []string{"ac_systemOnOffSts", "AC_OneTouchCoolSts", "AC_OneTouchHeatSts", "dscu_fsvh_drSeatHeatSts", "dscu_fsvh_passSeatHeatSts", "dscu_fsvh_drSeatVentSts", "dscu_fsvh_passSeatVentSts", "dscu_SteerWheelHeatgSts", "dscu_RLseatHeatSts", "dscu_RRseatHeatSts"}
			if name != "Original-X" {
				consumers = append(consumers, "BCM_GlassHeatSta")
			}
			for _, k := range consumers {
				s.Raw[k] = 1
				if ok, err := climatePowerRelease(p, s); ok || err != nil {
					t.Fatalf("active %s: %v %v", k, ok, err)
				}
				s.Raw[k] = 0
				s.RawTimes[k] = nowMS() - 4000
				if ok, err := climatePowerRelease(p, s); ok || err == nil {
					t.Fatalf("stale %s: %v %v", k, ok, err)
				}
				s.RawTimes[k] = nowMS()
			}
			for _, k := range []string{"vcu_ready", "vcu_gear", "bcm_remoteMode", "bcm_pepsPowerMode"} {
				old := s.Raw[k]
				s.Raw[k] = 1
				if ok, _ := climatePowerRelease(p, s); ok {
					t.Fatal("unsafe", k)
				}
				s.Raw[k] = old
			}
		})
	}
}

func TestStopEngineReleasesOnlyIdleRemotePower(t *testing.T) {
	for _, name := range []string{"Original-X", "Official-C-2.2.2"} {
		for _, seatOn := range []bool{false, true} {
			p, s := powerFixture(t, name)
			p.Commands = append(p.Commands, Command{ID: "stop-fixture", Climate: true, Steps: []Step{{Name: "fixture_stop"}}})
			p.Atoms["fixture_stop"] = Atom{Frames: []Frame{{ID: 1, Data: make([]int, 8), Mask: make([]int, 8)}}}
			if seatOn {
				s.Raw["dscu_fsvh_drSeatHeatSts"] = 2
			}
			var ids []int
			e := Engine{Now: time.Now, Sleep: func(time.Duration) { time.Sleep(2 * time.Millisecond) }, Read: func() (*Snapshot, error) {
				for k := range s.Raw {
					s.RawTimes[k] = nowMS()
				}
				return s, nil
			}, Send: func(f []Frame, _ bool) error {
				ids = append(ids, f[0].ID)
				if f[0].ID == 88 {
					s.Raw["bcm_pepsPowerMode"] = 1
				}
				return nil
			}}
			out, err := e.Execute(p, Request{Command: "stop-fixture", Deadline: time.Now().Add(time.Minute).UnixMilli()})
			want := 2
			if seatOn {
				want = 1
			}
			if err != nil || len(ids) != want || out["status"] != "accepted" {
				t.Fatalf("%s seat=%v ids=%v out=%v err=%v", name, seatOn, ids, out, err)
			}
		}
	}
}

func TestXCabinStopPreservesSeatsAndTimerStopsAll(t *testing.T) {
	p, _ := powerFixture(t, "Original-X")
	for _, code := range []string{"900:0", "900:9"} {
		c := Climate(p, code, nil)
		if c == nil {
			t.Fatal(code)
		}
		seats := 0
		for _, step := range c.Steps {
			if step.Name == "DrSeatHeat_close" || step.Name == "PassSeatHeat_close" {
				seats++
			}
		}
		want := 0
		if code == "900:9" {
			want = 2
		}
		if seats != want {
			t.Fatalf("%s seats=%d", code, seats)
		}
	}
}
