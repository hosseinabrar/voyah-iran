package vehicle

import "testing"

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

func TestUnauditedCommandsRetainStationaryGuard(t *testing.T) {
	p, s := powerFixture(t, "Original-X")
	s.Raw["vcu_ready"] = 1
	for _, id := range []string{"900:1", "56:0", "11:1", "8:0"} {
		if commandStationary(p, id, s) == nil {
			t.Fatal(id)
		}
	}
}
