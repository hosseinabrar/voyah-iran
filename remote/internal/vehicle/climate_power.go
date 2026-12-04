package vehicle

// Remote climate power may be released only from an observed remote session.
// The OEM atom checks all other consumers again immediately before sending.
func climatePowerRelease(p *Profile, s *Snapshot) (bool, error) {
	if err := stationary(s); err != nil {
		return false, err
	}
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
	// C exposes an independently controllable heated windshield. Its state
	// is separate from cabin HVAC and must also protect the power supply.
	if p.Name == "VT-C" || p.Name == "Official-C-2.2.2" {
		glass := value(s, "BCM_GlassHeatSta", 0)
		if glass == nil {
			return false, fail("data_unavailable")
		}
		if *glass != 0 {
			return false, nil
		}
	}
	return Check(a.Execute, s, name, "execute")
}
