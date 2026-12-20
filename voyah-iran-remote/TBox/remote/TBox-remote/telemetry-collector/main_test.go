package main

import (
	"testing"
)

func TestIntelOneBased(t *testing.T) {
	v, ok := decode([]byte{0, 0, 0x10, 0, 0, 0, 0, 0}, signal{Start: 21, Bits: 1, Factor: 1})
	if !ok || v != 1 {
		t.Fatal(v, ok)
	}
	v, ok = decode([]byte{0x0f, 0x01, 0, 0, 0, 0, 0, 0}, signal{Start: 1, Bits: 10, Factor: .1})
	if !ok || v != 27.1 {
		t.Fatal(v, ok)
	}
	if _, ok = decode([]byte{1}, signal{Start: 9, Bits: 1, Factor: 1}); ok {
		t.Fatal("truncated frame accepted")
	}
}

func TestChargeETA(t *testing.T) {
	s := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
	raw := map[string]float64{"bms_acChargeConnection": 1, "bms_vehicleChargingSts": 1}
	times := map[string]int64{"bms_acChargeConnection": 100000, "bms_vehicleChargingSts": 100000}
	for _, tc := range []struct {
		hours, connected float64
		at               int64
		want             any
	}{
		{1.1, 1, 99000, 66.0}, {25.5, 1, 99000, nil}, {0, 1, 99000, 0.0}, {1, 1, 1, nil}, {1, 0, 99000, nil},
	} {
		raw["bms_acChargeConnection"] = tc.connected
		raw["bms_remainChargeTime"] = tc.hours
		times["bms_remainChargeTime"] = tc.at
		normalize(raw, times, &s, 100000)
		if got := s.Values["chargeRemainingMinutes"]; got != tc.want {
			t.Fatalf("%+v got %v", tc, got)
		}
	}
}

func TestOEMEnumsAndFreshness(t *testing.T) {
	s := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
	raw := map[string]float64{"bcm_doorFLLockSts": 0, "pot_tailgateOpenSts": 1, "bcm_sunroofSts": 0, "bcm_windowLFSts": 2, "BCM_FRWindowHorizontalSts": 10, "bcm_pepsPowerMode": 1}
	times := map[string]int64{}
	for k := range raw {
		times[k] = 100000
	}
	normalize(raw, times, &s, 100000)
	if s.Values["locked"] != true || s.Values["trunk"] != false || s.Values["sunroof"] != "vent" || s.Values["windowFL"] != "closed" || s.Values["windowFR"] != "vent" || s.Values["power"] != "sleep" {
		t.Fatal(s)
	}
	normalize(raw, times, &s, 200000)
	if _, exists := s.Values["locked"]; exists {
		t.Fatal("stale value remained valid")
	}
}

func TestChargingNormalization(t *testing.T) {
	for state := float64(0); state <= 7; state++ {
		out := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
		raw := map[string]float64{"bms_vehicleChargingSts": state, "vcu_chargePortIsConnected": 1}
		times := map[string]int64{"bms_vehicleChargingSts": 1000, "vcu_chargePortIsConnected": 1000}
		normalize(raw, times, &out, 1000)
		value, ok := out.Values["charging"]
		if ok != (state >= 1 && state <= 5) {
			t.Fatalf("state %v validity", state)
		}
		if ok && value != (state == 1 || state == 2) {
			t.Fatalf("state %v charging", state)
		}
		if ok && out.Values["chargeComplete"] != (state == 4) {
			t.Fatalf("state %v complete", state)
		}
		if out.Values["chargeConnected"] != true {
			t.Fatal("connector")
		}
		normalize(raw, times, &out, 62000)
		if _, ok = out.Values["charging"]; ok {
			t.Fatal("stale charging retained")
		}
		if _, ok = out.Values["chargeConnected"]; ok {
			t.Fatal("stale connector retained")
		}
	}
}

func TestScheduleSettingsFeedback(t *testing.T) {
	out := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
	raw := map[string]float64{"ivi_chargeFormSet": 2, "ivi_reservationChargeModeSet": 0, "ivi_ChargeStartTimeHour": 12, "ivi_ChargeStartTimeHalfDay": 0, "ivi_ChargeStartTimeMinute": 5, "ivi_ChargeStartTimeValid": 0, "ivi_ChargeEndTimeHour": 12, "ivi_ChargeEndTimeHalfDay": 1, "ivi_ChargeEndTimeMinute": 30, "ivi_ChargeEndTimeValid": 0}
	times := map[string]int64{}
	for k := range raw {
		times[k] = 1000
	}
	normalize(raw, times, &out, 1000)
	if out.Values["chargeStart"] != "00:05" || out.Values["chargeEnd"] != "12:30" || out.Values["chargeScheduled"] != true {
		t.Fatal(out.Values)
	}
}

func TestScheduleClearsStaleOrInvalidFeedback(t *testing.T) {
	out := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
	raw := map[string]float64{"ivi_chargeFormSet": 1, "ivi_reservationChargeModeSet": 1}
	times := map[string]int64{"ivi_chargeFormSet": 1000, "ivi_reservationChargeModeSet": 1000}
	normalize(raw, times, &out, 1000)
	if out.Values["chargeScheduled"] != false {
		t.Fatal("repeat bit must not enable schedule")
	}
	normalize(raw, times, &out, 62000)
	if _, ok := out.Values["chargeScheduled"]; ok {
		t.Fatal("stale schedule retained")
	}
}
func TestLivePressureAndRangeContracts(t *testing.T) {
	for _, name := range []string{"bcm_tyreLFPressure", "bcm_tyreRFPressure", "bcm_tyreLRPressure", "bcm_tyreRRPressure"} {
		m := mappings[name]
		v, ok := decode([]byte{0, 0, 27, 0, 0, 0, 0, 0}, signal{Start: 17, Bits: 8, Factor: .1})
		if !ok || v*m.Scale < 39.15 || v*m.Scale > 39.17 {
			t.Fatal(name, v, m)
		}
		invalid, _ := decode([]byte{0, 0, 255, 0, 0, 0, 0, 0}, signal{Start: 17, Bits: 8, Factor: .1})
		if invalid <= m.Max {
			t.Fatal("unavailable pressure accepted")
		}
	}
	m := mappings["vcu_remainingMileage"]
	if m.Key != "batteryRange" || 178 < m.Min || 178 > m.Max || 1023 <= m.Max {
		t.Fatal(m)
	}
	if m, ok := mappings["ic_RemainingMileage"]; ok && m.Key == "batteryRange" {
		t.Fatal("ambiguous IC range must not overwrite EV range")
	}
}

func TestPartialWindowsAndRegeneration(t *testing.T) {
	for _, position := range []float64{0, 1, 10, 50, 99, 100} {
		out := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
		raw := map[string]float64{"bcm_windowLFSts": 0, "BCM_FLWindowHorizontalSts": position, "bms_vehicleChargingSts": 2, "vcu_chargePortIsConnected": 0}
		times := map[string]int64{}
		for k := range raw {
			times[k] = 1000
		}
		normalize(raw, times, &out, 1000)
		want := "open"
		if position == 0 {
			want = "closed"
		}
		if position == 10 {
			want = "vent"
		}
		if out.Values["windowFL"] != want {
			t.Fatalf("position %v: %v", position, out.Values["windowFL"])
		}
		if out.Values["charging"] != false {
			t.Fatal("regeneration reported as charging")
		}
		normalize(raw, times, &out, 62000)
		if _, ok := out.Values["windowFL"]; ok {
			t.Fatal("stale window position retained")
		}
	}
}

func TestClimateSetpointFallback(t *testing.T) {
	s := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
	raw := map[string]float64{"ac_driverTempC": 22, "AC_RemTemp_Sts": 24}
	times := map[string]int64{"ac_driverTempC": 100000, "AC_RemTemp_Sts": 1}
	normalize(raw, times, &s, 100000)
	if s.Values["hvacTemperature"] != float64(22) || s.FieldTimes["hvacTemperature"] != 100000 {
		t.Fatal(s)
	}
	times["AC_RemTemp_Sts"] = 100000
	normalize(raw, times, &s, 100000)
	if s.Values["hvacTemperature"] != float64(24) {
		t.Fatal(s)
	}
	normalize(raw, times, &s, 200000)
	if _, ok := s.Values["hvacTemperature"]; ok {
		t.Fatal("stale setpoint retained")
	}
}

func TestBMSConnectorPrecedence(t *testing.T) {
	for _, tc := range []struct {
		ac, dc, vcu float64
		connected   bool
	}{
		{1, 0, 0, true}, {0, 1, 0, true}, {0, 0, 1, false},
	} {
		raw := map[string]float64{"bms_acChargeConnection": tc.ac, "bms_dcChargeConnection": tc.dc, "vcu_chargePortIsConnected": tc.vcu, "bms_vehicleChargingSts": 2}
		times := map[string]int64{}
		for k := range raw {
			times[k] = 1000
		}
		out := sample{Values: map[string]any{}, FieldTimes: map[string]int64{}}
		normalize(raw, times, &out, 1000)
		if out.Values["chargeConnected"] != tc.connected || out.Values["charging"] != tc.connected {
			t.Fatal(tc, out)
		}
		normalize(raw, times, &out, 62000)
		if _, ok := out.Values["chargeConnected"]; ok {
			t.Fatal("stale connector retained")
		}
	}
}

func TestRemoteClimateHasIndependentHeatAndCool(t *testing.T) {
	for signal, key := range map[string]string{"AC_OneTouchHeatSts": "hvacHeat", "AC_OneTouchCoolSts": "hvacCool"} {
		m, ok := mappings[signal]
		if !ok || m.Key != key || !m.Bool || m.Min != 0 || m.Max != 1 {
			t.Fatalf("missing explicit remote mode: %s", signal)
		}
	}
}
