package vehicle

import (
	"strconv"
	"strings"
)

func Activation(name string, p map[string]float64) bool {
	if name == "ac_ctrl" {
		for _, k := range []string{"power", "cool", "heat", "glass", "driverHeat", "driverVent", "passengerHeat", "passengerVent"} {
			if p[k] > 0 {
				return true
			}
		}
		return false
	}
	switch name {
	case "x_climate_cool_start", "x_climate_heat_start", "ac_start", "ac_start_appointment", "cool_start", "cool_start2", "heat_start", "heat_start2", "windshield_open_nocheck":
		return true
	}
	return strings.Contains(name, "Seat") && strings.Contains(name, "_lv")
}
func BatteryStatus(profile string, raw *float64) string {
	if raw == nil {
		return "data_unavailable"
	}
	v := *raw
	if profile == "Original-X" {
		v *= .1
	}
	if v < 0 || v > 100 {
		return "data_unavailable"
	}
	if v < 20 {
		return "battery_low"
	}
	return ""
}
func Climate(p *Profile, id string, params map[string]any) *Command {
	if !strings.HasPrefix(id, "900:") {
		return nil
	}
	code, e := strconv.Atoi(strings.TrimPrefix(id, "900:"))
	if e != nil {
		return nil
	}
	if p.Name == "Original-X" {
		return xClimate(p, id, code, params)
	}
	if p.Name != "VT-C" && p.Name != "Official-C-2.2.2" {
		return nil
	}
	n := func(k string) float64 { v, _ := number(params[k]); return v }
	var names []string
	switch code {
	case 0:
		names = []string{"ac_stop_nocheck", "ac_stop_result"}
	case 1:
		if _, ok := params["temperature"]; !ok {
			return nil
		}
		stop, start := "cool_stop", "heat_start"
		if n("temperature") <= 24 {
			stop, start = "heat_stop", "cool_start"
		}
		names = []string{"powerstate_check", stop, "power_on", start}
	case 5:
		names = []string{"cool_stop"}
	case 6:
		names = []string{"power_on", "cool_start"}
	case 2:
		if len(params) != 1 {
			return nil
		}
		if _, ok := params["temperature"]; !ok {
			return nil
		}
		names = []string{"ac_ctrl"}
	case 3:
		names = []string{"windshield_close_nocheck", "windshield_close_result"}
	case 4:
		names = []string{"powerstate_check", "cool_stop", "power_on", "ac_start_appointment", "ac_start_check", "empty_800ms", "windshield_open_nocheck", "windshield_open_result"}
	case 8, 9:
		names = []string{"DrSeatHeat_close", "DrSeatVent_close", "PassSeatHeat_close", "PassSeatVent_close4"}
		if code == 9 {
			names = append(names, "windshield_close_nocheck", "windshield_close_result", "cool_stop", "heat_stop", "ac_stop_nocheck", "ac_stop_result")
		}
	default:
		g, l := code/10, code%10
		if g < 1 || g > 4 || l > 3 || l < 0 {
			return nil
		}
		seat, feature := "Dr", "Heat"
		if g > 2 {
			seat = "Pass"
		}
		if g == 2 || g == 4 {
			feature = "Vent"
		}
		if l > 0 {
			if feature == "Heat" {
				names = append(names, "win_close_check")
			}
			opp := "Heat"
			suffix := "_close"
			if feature == "Heat" {
				opp = "Vent"
				if seat == "Pass" {
					suffix = "_close4"
				}
			}
			names = append(names, "power_on", seat+"Seat"+opp+suffix)
		}
		suffix := "_close"
		if l > 0 {
			suffix = "_lv" + strconv.Itoa(l)
		} else if seat == "Pass" && feature == "Vent" {
			suffix = "_close4"
		}
		names = append(names, seat+"Seat"+feature+suffix)
	}
	if code == 1 || code == 4 {
		allowed := map[string]bool{"defrost": true, "temperature": true, "driverHeat": true, "driverVent": true, "passengerHeat": true, "passengerVent": true}
		for k := range params {
			if !allowed[k] {
				return nil
			}
		}
		if n("defrost") != 0 && n("defrost") != 1 {
			return nil
		}
		if code == 1 {
			if _, ok := params["defrost"]; ok {
				if n("defrost") == 1 {
					names = append(names, "windshield_open_nocheck", "windshield_open_result")
				} else {
					names = append(names, "windshield_close_nocheck", "windshield_close_result")
				}
			}
		}
		for _, pair := range [][2]string{{"Dr", "driver"}, {"Pass", "passenger"}} {
			seat, owner := pair[0], pair[1]
			if n(owner+"Heat") != 0 && n(owner+"Vent") != 0 {
				return nil
			}
			for _, feature := range []string{"Heat", "Vent"} {
				level := n(owner + feature)
				if level < 0 || level > 3 || level != float64(int(level)) {
					return nil
				}
				if _, ok := params[owner+feature]; !ok {
					continue
				}
				if level > 0 && feature == "Heat" {
					names = append(names, "win_close_check")
				}
				suffix := "_close"
				if level > 0 {
					suffix = "_lv" + strconv.Itoa(int(level))
				} else if seat == "Pass" && feature == "Vent" {
					suffix = "_close4"
				}
				names = append(names, seat+"Seat"+feature+suffix)
			}
		}
	} else if code != 2 && len(params) > 0 {
		return nil
	}
	if code == 1 {
		start := "heat_start"
		if n("temperature") <= 24 {
			start = "cool_start"
		}
		ordered := make([]string, 0, len(names)+1)
		for _, name := range names {
			if name != start {
				ordered = append(ordered, name)
			}
		}
		names = append(ordered, "power_on", start)
	}
	c := &Command{ID: id, Climate: true}
	for _, name := range names {
		a, ok := p.Atoms[name]
		if !ok || a.Unsupported != "" {
			return nil
		}
		s := Step{Name: name, OnlyHVACOff: code == 4 && (name == "cool_stop" || name == "ac_start_appointment" || name == "ac_start_check")}
		if name == "cool_stop" || name == "heat_stop" || name == "cool_start" || name == "heat_start" {
			mode := "Heat"
			if strings.Contains(name, "cool") {
				mode = "Cool"
			}
			s.OnlySignal = "AC_OneTouch" + mode + "Sts"
			s.OnlyValue = 1
			if strings.HasSuffix(name, "start") {
				s.OnlyValue = 0
			}
		}
		c.Steps = append(c.Steps, s)
	}
	return c
}
func xClimate(p *Profile, id string, code int, params map[string]any) *Command {
	var names, guards []string
	n := func(k string) float64 { v, _ := number(params[k]); return v }
	early := false
	switch code {
	case 0, 8, 9:
		if len(params) > 0 {
			return nil
		}
		names = []string{"DrSeatHeat_close", "PassSeatHeat_close"}
		if code == 0 || code == 9 {
			names = append([]string{"cool_stop", "heat_stop"}, names...)
		}
		early = true
	case 1:
		if len(params) != 5 {
			return nil
		}
		for _, k := range []string{"heat", "driverHeat", "driverVent", "passengerHeat", "passengerVent"} {
			if _, ok := params[k]; !ok {
				return nil
			}
		}
		if (n("heat") != 0 && n("heat") != 1) || n("driverVent") != 0 || n("passengerVent") != 0 {
			return nil
		}
		mode, stop := "cool", "heat_stop"
		if n("heat") == 1 {
			mode, stop = "heat", "cool_stop"
		}
		names = []string{"x_climate_power_on", stop, "x_climate_" + mode + "_start"}
		for _, v := range [][2]string{{"Dr", "driverHeat"}, {"Pass", "passengerHeat"}} {
			level := n(v[1])
			if level < 0 || level > 3 || level != float64(int(level)) {
				return nil
			}
			suffix := "close"
			if level > 0 {
				suffix = "lv" + strconv.Itoa(int(level))
			}
			names = append(names, v[0]+"SeatHeat_"+suffix)
		}
		guards = []string{"dscu_fsvh_drSeatVentSts", "dscu_fsvh_passSeatVentSts"}
		early = true
	default:
		if len(params) > 0 {
			return nil
		}
		switch code {
		case 50:
			names = []string{"x_climate_power_on", "heat_stop", "x_climate_cool_start"}
		case 51:
			names = []string{"x_climate_power_on", "cool_stop", "x_climate_heat_start"}
		case 52:
			names = []string{"cool_stop"}
		case 53:
			names = []string{"heat_stop"}
		case 10, 11, 12, 13, 30, 31, 32, 33:
			seat, raw := "Dr", "dr"
			if code >= 20 {
				seat, raw = "Pass", "pass"
			}
			level := code % 10
			suffix := "close"
			if level > 0 {
				names = append(names, "x_climate_power_on")
				suffix = "lv" + strconv.Itoa(level)
				guards = []string{"dscu_fsvh_" + raw + "SeatVentSts"}
			}
			names = append(names, seat+"SeatHeat_"+suffix)
		default:
			return nil
		}
	}
	c := &Command{ID: id, Climate: true, RequireZero: guards}
	for _, name := range names {
		if !(code == 0 || code == 8 || code == 9) {
			a, ok := p.Atoms[name]
			if !ok || a.Unsupported != "" {
				return nil
			}
		}
		s := Step{Name: name}
		if !early && (name == "cool_stop" || name == "heat_stop" || name == "x_climate_cool_start" || name == "x_climate_heat_start") {
			mode := "Heat"
			if strings.Contains(name, "cool") {
				mode = "Cool"
			}
			s.OnlySignal = "AC_OneTouch" + mode + "Sts"
			s.OnlyValue = 1
			if strings.HasSuffix(name, "start") {
				s.OnlyValue = 0
			}
		}
		c.Steps = append(c.Steps, s)
	}
	return c
}
