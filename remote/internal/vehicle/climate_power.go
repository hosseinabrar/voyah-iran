package vehicle

// Remote climate power may be released only from an observed remote session.
// The OEM atom checks all other consumers again immediately before sending.
func climatePowerRelease(p *Profile, s *Snapshot) (bool, error) {
	power, mode := value(s, "bcm_pepsPowerMode", 0), value(s, "bcm_remoteMode", 0)
	if power == nil || mode == nil {
		return false, fail("data_unavailable")
	}
	if *power != 2 || *mode != 2 {
		return false, nil
	}
	name := "power_off"
	if p.Name == "Original-X" {
		name = "x_climate_power_off"
	}
	a, ok := p.Atoms[name]
	if !ok || a.Unsupported != "" || len(a.Execute) == 0 {
		return false, fail("profile_unavailable")
	}
	return Check(a.Execute, s, name, "execute")
}
