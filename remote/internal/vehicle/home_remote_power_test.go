package vehicle

import (
	"testing"
	"time"
)

func TestHomeCommandsDuringRemoteClimate(t *testing.T) {
	for _, profile := range []string{"Original-X", "Official-C-2.2.2", "VT-C"} {
		for _, id := range []string{"10:0", "10:1", "5:1", "1:2"} {
			t.Run(profile+"/"+id, func(t *testing.T) {
				p, s := powerFixture(t, profile)
				s.LastCANAt = nowMS()
				s.Raw["bcm_doorFLLockSts"] = 0
				if id == "10:1" {
					s.Raw["bcm_doorFLLockSts"] = 1
				}
				s.Raw["bcm_hazardLightSts"] = 0
				for k := range s.Raw {
					s.RawTimes[k] = nowMS()
				}
				if ok, err := available(p, s, id); err != nil || !ok {
					t.Fatalf("remote climate: %v %v", ok, err)
				}
				// Execution must see the same allowed preconditions as availability.
				delete(s.Raw, "vcu_ready")
				delete(s.Raw, "vcu_gear")
				if err := commandStationary(p, id, s); err != nil {
					t.Fatal(err)
				}
				c, _, err := Recipe(p, Request{Command: id})
				if err != nil {
					t.Fatal(err)
				}
				for _, step := range c.Steps {
					if ok, err := Check(p.Atoms[step.Name].Pre, s, step.Name, "pre"); err != nil || !ok {
						t.Fatalf("execution gate: %v %v", ok, err)
					}
				}
				s.Raw["vcu_ready"] = 1
				if ok, err := available(p, s, id); !ok || err != nil {
					t.Fatal("added READY restriction", err)
				}
				s.Raw["vcu_ready"] = 0
				s.Raw["vcu_gear"] = 1
				if ok, err := available(p, s, id); !ok || err != nil {
					t.Fatal("added gear restriction", err)
				}
				s.Raw["vcu_gear"] = 0
				if profile == "Original-X" && id != "10:1" {
					s.Raw["bcm_remoteMode"] = 0
					if ok, _ := available(p, s, id); ok {
						t.Fatal("allowed non-remote powered X")
					}
					s.Raw["bcm_remoteMode"] = 2
					s.RawTimes["bcm_remoteMode"] = nowMS() - 4000
					if ok, _ := available(p, s, id); ok {
						t.Fatal("allowed stale remote mode")
					}
					s.RawTimes["bcm_remoteMode"] = nowMS()
				}
				if id == "1:2" {
					s.Raw["bcm_doorFLLockSts"] = 1
					if ok, _ := available(p, s, id); ok {
						t.Fatal("allowed horn with unlocked doors")
					}
				}
			})
		}
	}
}

func TestAllCommandsOnlyAddParkForTrunkOpening(t *testing.T) {
	ps, err := Profiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Name != "Original-X" && p.Name != "VT-C" && p.Name != "Official-C-2.2.2" {
			continue
		}
		for _, c := range p.Commands {
			s := &Snapshot{Raw: map[string]float64{}, RawTimes: map[string]int64{}}
			err := commandStationary(&p, c.ID, s)
			if c.ID == "11:1" {
				if err == nil {
					t.Fatal("missing gear allowed")
				}
			} else if err != nil {
				t.Fatalf("invented gate %s %s: %v", p.Name, c.ID, err)
			}
		}
		for _, gear := range []float64{0, 1, 2, 3} {
			s := &Snapshot{Raw: map[string]float64{"vcu_gear": gear, "vcu_ready": 1}, RawTimes: map[string]int64{"vcu_gear": nowMS(), "vcu_ready": nowMS()}}
			if err := commandStationary(&p, "11:1", s); (err == nil) != (gear == 0) {
				t.Fatalf("open gear=%v: %v", gear, err)
			}
			if err := commandStationary(&p, "11:0", s); err != nil {
				t.Fatal("close gear gate", err)
			}
			s.RawTimes["vcu_gear"] = nowMS() - 4000
			if commandStationary(&p, "11:1", s) == nil {
				t.Fatal("stale gear allowed")
			}
		}
	}
}

func TestEngineTrunkParkPolicyAndOEMConditions(t *testing.T) {
	for _, name := range []string{"Original-X", "Official-C-2.2.2"} {
		for _, tc := range []struct {
			id           string
			gear         float64
			factoryBlock bool
			sends        int
		}{
			{"11:1", 1, false, 0}, {"11:1", 0, false, 1}, {"11:0", 1, false, 1},
			{"8:0", 1, false, 1}, {"11:0", 0, true, 0}, {"8:0", 0, true, 0},
		} {
			p := &Profile{Name: name, Commands: []Command{{ID: tc.id, Steps: []Step{{Name: "fixture"}}}}, Atoms: map[string]Atom{"fixture": {Pre: []Condition{{Value: "pass", Items: []Item{{Signal: "bcm_pepsPowerMode", Relation: "equal", Value: "1"}}}}, Frames: []Frame{{ID: 88, Data: make([]int, 8), Mask: make([]int, 8)}}}}}
			power := float64(1)
			if tc.factoryBlock {
				power = 2
			}
			sends := 0
			e := Engine{Now: time.Now, Sleep: func(time.Duration) {}, Read: func() (*Snapshot, error) {
				return &Snapshot{Raw: map[string]float64{"vcu_gear": tc.gear, "vcu_ready": 1, "bcm_pepsPowerMode": power}, RawTimes: map[string]int64{"vcu_gear": nowMS(), "vcu_ready": nowMS(), "bcm_pepsPowerMode": nowMS()}}, nil
			}, Send: func([]Frame, bool) error { sends++; return nil }}
			out, err := e.Execute(p, Request{Command: tc.id, Deadline: time.Now().Add(time.Minute).UnixMilli()})
			if sends != tc.sends {
				t.Fatalf("%s %+v sends=%d out=%v err=%v", name, tc, sends, out, err)
			}
		}
	}
}
