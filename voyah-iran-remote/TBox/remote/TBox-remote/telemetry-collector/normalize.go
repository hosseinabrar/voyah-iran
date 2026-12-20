package main

import (
	"fmt"
	"math"
)

// The remotecontrol/control_atoms.xml result predicates, not the generic
// veh_common_stat defaults, define these OEM wire values. See README-telemetry.txt.
func normalize(raw map[string]float64, times map[string]int64, out *sample, now int64) {
	for _, key := range []string{"hvacTemperature", "charging", "chargeComplete", "chargeConnected", "locked", "trunk", "sunroof", "windowFL", "windowFR", "windowRL", "windowRR", "power", "lights", "chargeScheduled", "chargeStart", "chargeEnd"} {
		delete(out.Values, key)
		delete(out.FieldTimes, key)
	}
	get := func(k string) (float64, bool) { v, ok := raw[k]; return v, ok && times[k] > 0 && now-times[k] <= 60000 }
	put := func(key string, value any, signals ...string) {
		at := now
		for _, s := range signals {
			if times[s] < at {
				at = times[s]
			}
		}
		out.Values[key] = value
		out.FieldTimes[key] = at
	}
	// Prefer fresh remote setpoint, falling back to the actual driver setpoint.
	for _, key := range []string{"AC_RemTemp_Sts", "ac_driverTempC"} {
		if v, ok := get(key); ok && v >= 17.5 && v <= 32.5 {
			put("hvacTemperature", v, key)
			break
		}
	}
	// Prefer the BMS's physical AC/DC connector flags over the generic VCU flag.
	ac, acOK := get("bms_acChargeConnection")
	dc, dcOK := get("bms_dcChargeConnection")
	acOK = acOK && (ac == 0 || ac == 1)
	dcOK = dcOK && (dc == 0 || dc == 1)
	if acOK && ac == 1 {
		put("chargeConnected", true, "bms_acChargeConnection")
	} else if dcOK && dc == 1 {
		put("chargeConnected", true, "bms_dcChargeConnection")
	} else if acOK && dcOK {
		put("chargeConnected", false, "bms_acChargeConnection", "bms_dcChargeConnection")
	} else if v, ok := get("vcu_chargePortIsConnected"); ok && (v == 0 || v == 1) {
		put("chargeConnected", v == 1, "vcu_chargePortIsConnected")
	}
	// Generic BMS energy flow includes regeneration: always require a connector.
	if v, ok := get("bms_vehicleChargingSts"); ok && v >= 1 && v <= 5 {
		if connected, valid := out.Values["chargeConnected"].(bool); valid {
			put("charging", connected && (v == 1 || v == 2), "bms_vehicleChargingSts")
			put("chargeComplete", connected && v == 4, "bms_vehicleChargingSts")
			for _, key := range []string{"charging", "chargeComplete"} {
				if out.FieldTimes["chargeConnected"] < out.FieldTimes[key] {
					out.FieldTimes[key] = out.FieldTimes["chargeConnected"]
				}
			}
		}
	}
	delete(out.Values, "chargeRemainingMinutes")
	delete(out.FieldTimes, "chargeRemainingMinutes")
	// The XML decoder already applied the 0.1 factor. Raw 0xff is unavailable.
	if hours, ok := get("bms_remainChargeTime"); ok && out.Values["charging"] == true && hours >= 0 && hours < 25.5 {
		put("chargeRemainingMinutes", math.Round(hours*10)*6, "bms_remainChargeTime")
	}
	if v, ok := get("bcm_doorFLLockSts"); ok && (v == 0 || v == 1) {
		put("locked", v == 0, "bcm_doorFLLockSts")
	}
	if v, ok := get("pot_tailgateOpenSts"); ok && (v == 0 || v == 1) {
		put("trunk", v == 0, "pot_tailgateOpenSts")
	}
	if v, ok := get("bcm_sunroofSts"); ok {
		switch v {
		case 0:
			put("sunroof", "vent", "bcm_sunroofSts")
		case 3:
			put("sunroof", "closed", "bcm_sunroofSts")
		case 1, 2, 4, 5, 6:
			put("sunroof", "open", "bcm_sunroofSts")
		}
	}
	for _, side := range []struct{ raw, ui string }{{"LF", "FL"}, {"RF", "FR"}, {"LR", "RL"}, {"RR", "RR"}} {
		status := "bcm_window" + side.raw + "Sts"
		pos := "BCM_" + side.ui + "WindowHorizontalSts"
		if v, ok := get(status); ok {
			if v == 2 {
				put("window"+side.ui, "closed", status)
			} else if v == 1 {
				put("window"+side.ui, "open", status)
			}
		}
		// OEM vent command explicitly requests and confirms position 10.
		if v, ok := get(pos); ok && v >= 0 && v <= 100 && times[pos] >= times[status] {
			state := "open"
			if v == 0 {
				state = "closed"
			} else if v == 10 {
				state = "vent"
			}
			put("window"+side.ui, state, pos)
		}
	}
	// Headunit setting feedback is distinct from our transmitted TBOX command.
	// OEM form1=immediate, form2=scheduled. The reservation bit means repeat.
	if form, ok := get("ivi_chargeFormSet"); ok && (form == 1 || form == 2) {
		put("chargeScheduled", form == 2, "ivi_chargeFormSet")
	}
	for _, part := range []string{"Start", "End"} {
		prefix := "ivi_Charge" + part + "Time"
		hour, a := get(prefix + "Hour")
		minute, b := get(prefix + "Minute")
		half, c := get(prefix + "HalfDay")
		// Valid is a transient write strobe, not validity of stored time feedback.
		if a && b && c && hour >= 1 && hour <= 12 && minute >= 0 && minute <= 59 && (half == 0 || half == 1) {
			put("charge"+part, fmt.Sprintf("%02d:%02d", int(hour)%12+int(half)*12, int(minute)), prefix+"Hour", prefix+"Minute", prefix+"HalfDay")
		}
	}
	p, pok := get("bcm_pepsPowerMode")
	r, rok := get("vcu_ready")
	if rok && r == 1 {
		put("power", "ready", "vcu_ready")
	} else if pok && p == 1 {
		put("power", "sleep", "bcm_pepsPowerMode")
	} else if pok && p == 2 && rok && r == 0 {
		put("power", "on", "bcm_pepsPowerMode", "vcu_ready")
	}
	low, lok := get("bcm_lowBeamSts")
	high, hok := get("bcm_highBeamSts")
	if lok && hok {
		put("lights", low == 1 || high == 1, "bcm_lowBeamSts", "bcm_highBeamSts")
	}
}
