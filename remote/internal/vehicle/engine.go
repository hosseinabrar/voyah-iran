package vehicle

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Match is three-valued: false dominates unavailable; branches remain ordered.
func Match(c Condition, s *Snapshot, after int64) *bool {
	unknown := false
	for _, it := range c.Items {
		v := value(s, it.Signal, after)
		if v == nil {
			unknown = true
			continue
		}
		target, e := strconv.ParseFloat(it.Value, 64)
		if e != nil {
			return nil
		}
		m := false
		switch it.Relation {
		case "equal":
			m = *v == target
		case "unequal":
			m = *v != target
		case "greater":
			m = *v > target
		case "less":
			m = *v < target
		case "greater_equal":
			m = *v >= target
		case "less_equal":
			m = *v <= target
		default:
			return nil
		}
		if !m {
			return &m
		}
	}
	if unknown {
		return nil
	}
	yes := true
	return &yes
}
func conditionReason(items []Item) string {
	window, ambient, lock, power := false, len(items) > 0, false, false
	for _, i := range items {
		window = window || strings.Contains(strings.ToLower(i.Signal), "window")
		ambient = ambient && i.Signal == "ac_ambientTemp"
		lock = lock || strings.Contains(i.Signal, "LockSts")
		power = power || strings.Contains(i.Signal, "PowerMode") || strings.Contains(i.Signal, "remoteMode")
	}
	if window {
		return "windows_open"
	}
	if ambient {
		return "ambient_warm"
	}
	if lock && !power {
		return "lock_required"
	}
	if power {
		return "power_mode"
	}
	return "state_blocked"
}
func Check(cs []Condition, s *Snapshot, atom, phase string) (bool, error) {
	if len(cs) == 0 {
		return true, nil
	}
	all := []Item{}
	for _, c := range cs {
		all = append(all, c.Items...)
		m := Match(c, s, 0)
		if m == nil {
			return false, &Failure{Status: "data_unavailable", Atom: atom, Reason: "data_unavailable"}
		}
		if *m {
			if c.Value == "pass" {
				return true, nil
			}
			if phase == "execute" {
				return false, nil
			}
			return false, &Failure{Status: "state_blocked", Atom: atom, Code: c.Code, Reason: conditionReason(c.Items)}
		}
	}
	return false, &Failure{Status: "state_blocked", Atom: atom, Reason: conditionReason(all)}
}
func stationary(s *Snapshot) error {
	ready, gear := value(s, "vcu_ready", 0), value(s, "vcu_gear", 0)
	if ready == nil || gear == nil {
		return fail("data_unavailable")
	}
	if *gear != 0 {
		return &Failure{Status: "state_blocked", Reason: "park_required"}
	}
	if *ready != 0 {
		return &Failure{Status: "state_blocked", Reason: "ready_off_required"}
	}
	return nil
}

// These body commands use the audited OEM preconditions directly. A blanket
// P/non-READY gate would reject states explicitly accepted by the factory.
func commandStationary(p *Profile, id string, s *Snapshot) error {
	if p.Name == "Original-X" || p.Name == "VT-C" || p.Name == "Official-C-2.2.2" {
		switch id {
		case "10:0", "10:1", "5:1", "1:2":
			return nil
		}
	}
	return stationary(s)
}

func Availability(p *Profile, s *Snapshot) Object {
	out := Object{}
	for _, id := range []string{"5:1", "1:2", "10:0", "10:1", "11:1", "11:0", "8:2", "8:0", "9:2", "9:0", "56:0"} {
		changed, e := available(p, s, id)
		reason := ""
		if e != nil {
			reason = failure(e)["reason"].(string)
		} else if !changed {
			reason = "already"
		}
		out[id] = Object{"available": e == nil && changed, "reason": reason}
	}
	return Object{"observedAt": nowMS(), "commands": out}
}
func available(p *Profile, s *Snapshot, id string) (bool, error) {
	var c *Command
	for _, v := range p.Commands {
		if v.ID == id {
			copy := v
			c = &copy
			break
		}
	}
	if c == nil {
		return false, fail("profile_unavailable")
	}
	if c.Unsupported != "" {
		return false, fail(c.Unsupported)
	}
	age := nowMS() - s.LastCANAt
	if age < 0 || age >= 3000 {
		return false, fail("data_unavailable")
	}
	if e := commandStationary(p, id, s); e != nil {
		return false, e
	}
	changed := false
	for _, step := range c.Steps {
		a, ok := p.Atoms[step.Name]
		if !ok {
			return false, fail("profile_unavailable")
		}
		if a.Unsupported != "" {
			return false, fail(a.Unsupported)
		}
		if _, e := Check(a.Pre, s, step.Name, "pre"); e != nil {
			return false, e
		}
		yes, e := Check(a.Execute, s, step.Name, "execute")
		if e != nil {
			return false, e
		}
		changed = changed || yes
	}
	return changed, nil
}
func Recipe(p *Profile, q Request) (*Command, map[string]float64, error) {
	var c *Command
	for _, v := range p.Commands {
		if v.ID == q.Command {
			copy := v
			c = &copy
			break
		}
	}
	if c == nil {
		c = Climate(p, q.Command, q.Parameters)
	}
	if c == nil {
		return nil, nil, fail("invalid")
	}
	if c.Unsupported != "" {
		return nil, nil, fail(c.Unsupported)
	}
	params, e := Validate(q.Parameters)
	if e != nil {
		return nil, nil, e
	}
	if c.Climate {
		keep := map[string]float64{}
		if n, ok := params["temperature"]; ok {
			keep["temperature"] = n
		}
		params = keep
	}
	steps := append([]Step(nil), c.Steps...)
	for i, step := range steps {
		if step.NameOptional != "" {
			n, ok := params["option"+step.OptionalPosition]
			if !ok {
				return nil, nil, fail("invalid")
			}
			if n == 1 {
				step.Name = step.NameOptional
			}
			step.NameOptional = ""
			steps[i] = step
		}
		a, ok := p.Atoms[step.Name]
		if !ok || a.Unsupported != "" {
			return nil, nil, fail("profile_unavailable")
		}
	}
	if _, ok := params["temperature"]; ok {
		switch strings.Split(q.Command, ":")[0] {
		case "33", "48", "49", "52":
			a, ok := p.Atoms["ac_ctrl"]
			if !ok || a.Unsupported != "" {
				return nil, nil, fail("profile_unavailable")
			}
			steps = append(steps, Step{Name: "ac_ctrl"})
		}
	}
	c.Steps = steps
	return c, params, nil
}

type Engine struct {
	Read     func() (*Snapshot, error)
	Send     func([]Frame, bool) error
	Deadline func(time.Time)
	Sleep    func(time.Duration)
	Now      func() time.Time
}

func (e *Engine) Execute(p *Profile, q Request) (Object, error) {
	c, params, err := Recipe(p, q)
	if err != nil {
		return nil, err
	}
	remaining := time.Duration(q.Deadline-e.Now().UnixMilli()) * time.Millisecond
	if remaining <= 0 || remaining > 180*time.Second {
		return nil, fail("expired")
	}
	if remaining > 170*time.Second {
		remaining = 170 * time.Second
	}
	end := e.Now().Add(remaining)
	if e.Deadline != nil {
		e.Deadline(end)
	}
	activation := false
	for _, s := range c.Steps {
		activation = activation || Activation(s.Name, params)
	}
	// X only publishes its slow battery group after the OEM remote-power step.
	// Never start HVAC on cached SOC; permit only that bounded preparation first.
	xPrepare := p.Name == "Original-X" && c.Climate && len(c.Steps) > 0 && c.Steps[0].Name == "x_climate_power_on"
	var initial *Snapshot
	// Wait for CAN after wake before sending anything; never replay a recipe.
	wait := e.Now().Add(30 * time.Second)
	if end.Before(wait) {
		wait = end
	}
	for {
		initial, err = e.Read()
		if err == nil && activation && !xPrepare && value(initial, "bms_SOC", 0) == nil {
			err = &Failure{Status: "data_unavailable", Code: "battery_not_fresh", Reason: "data_unavailable"}
		}
		if err == nil {
			break
		}
		if !e.Now().Before(wait) {
			return nil, err
		}
		e.Sleep(200 * time.Millisecond)
	}
	for _, k := range c.RequireZero {
		v := value(initial, k, 0)
		if v == nil {
			return nil, fail("data_unavailable")
		}
		if *v != 0 {
			return nil, &Failure{Status: "state_blocked", Reason: "opposite_seat_mode"}
		}
	}
	battery := func(s *Snapshot) error {
		reason := BatteryStatus(p.Name, value(s, "bms_SOC", 0))
		if reason == "" {
			return nil
		}
		status := reason
		if reason == "battery_low" {
			status = "state_blocked"
		}
		return &Failure{Status: status, Reason: reason}
	}
	if activation && (!xPrepare || value(initial, "bms_SOC", 0) != nil) {
		if err = battery(initial); err != nil {
			return nil, err
		}
	}
	// A shared-group sample can race an OEM update. Retry briefly without
	// re-sending a command; never turn that temporary gap into stale data.
	readFresh := func() (*Snapshot, error) {
		limit := e.Now().Add(3 * time.Second)
		if end.Before(limit) {
			limit = end
		}
		for {
			s, err := e.Read()
			if err == nil || err.Error() != "data_unavailable" || !e.Now().Before(limit) {
				return s, err
			}
			e.Sleep(150 * time.Millisecond)
		}
	}
	sent, unverified, cleanup := []string{}, []string{}, []string{}
	releasingPower := false
	atom := func(name string) (bool, error) {
		a := p.Atoms[name]
		if p.Name == "Original-X" && c.Climate && len(a.Result) == 0 {
			feedback := map[string]struct {
				key string
				val int
			}{"cool_start": {"AC_OneTouchCoolSts", 1}, "cool_stop": {"AC_OneTouchCoolSts", 0}, "heat_start": {"AC_OneTouchHeatSts", 1}, "heat_stop": {"AC_OneTouchHeatSts", 0}, "DrSeatHeat_close": {"dscu_fsvh_drSeatHeatSts", 0}, "PassSeatHeat_close": {"dscu_fsvh_passSeatHeatSts", 0}, "DrSeatHeat_lv2": {"dscu_fsvh_drSeatHeatSts", 2}, "PassSeatHeat_lv2": {"dscu_fsvh_passSeatHeatSts", 2}}
			if v, ok := feedback[strings.ReplaceAll(name, "x_climate_", "")]; ok {
				a.Timeout = 10000
				a.Result = []Condition{{Value: "pass", Items: []Item{{Signal: v.key, Relation: "equal", Value: strconv.Itoa(v.val)}}}}
			}
		}
		duration := time.Duration(a.Timeout * float64(time.Millisecond))
		if !e.Now().Add(duration).Before(end) {
			return false, &Failure{Status: "unconfirmed", Atom: name, Reason: "unconfirmed"}
		}
		s, err := readFresh()
		if err != nil {
			return false, err
		}
		if err = commandStationary(p, q.Command, s); err != nil {
			return false, err
		}
		if p.Name == "Original-X" && c.Climate && (name == "DrSeatHeat_close" || name == "PassSeatHeat_close") {
			key := "dscu_fsvh_drSeatHeatSts"
			if name == "PassSeatHeat_close" {
				key = "dscu_fsvh_passSeatHeatSts"
			}
			v := value(s, key, 0)
			if v == nil {
				return false, &Failure{Status: "data_unavailable", Atom: name, Reason: "data_unavailable"}
			}
			if *v == 0 {
				return false, nil
			}
		}
		if releasingPower {
			allow, err := climatePowerRelease(p, s)
			if err != nil || !allow {
				return false, err
			}
		}
		if Activation(name, params) {
			if xPrepare {
				limit := e.Now().Add(30 * time.Second)
				if end.Before(limit) {
					limit = end
				}
				for value(s, "bms_SOC", 0) == nil && e.Now().Before(limit) {
					e.Sleep(200 * time.Millisecond)
					s, err = readFresh()
					if err != nil {
						return false, err
					}
					if err = commandStationary(p, q.Command, s); err != nil {
						return false, err
					}
				}
			}
			if err = battery(s); err != nil {
				return false, err
			}
		}
		if _, err = Check(a.Pre, s, name, "pre"); err != nil {
			return false, err
		}
		ok, err := Check(a.Execute, s, name, "execute")
		if err != nil || !ok {
			return false, err
		}
		since := e.Now().UnixMilli()
		frames, err := Frames(a, params, s)
		if err != nil {
			status := "invalid"
			if err.Error() == "shared_frame_unavailable" {
				status = "data_unavailable"
			}
			return false, &Failure{Status: status, Atom: name, Reason: status}
		}
		if len(frames) > 0 {
			err = e.Send(frames, a.Auth)
			if err != nil {
				code := err.Error()
				switch code {
				case "device_key_unavailable", "fresh_challenge_timeout", "auth_deadline", "request_rejected", "response_rejected":
				default:
					code = ""
				}
				if !(p.Name == "Original-X" && c.Climate && code == "fresh_challenge_timeout" && len(a.Result) > 0) {
					return false, &Failure{Status: "failed", Atom: name, Code: code, Reason: "failed"}
				}
			}
			sent = append(sent, name)
		}
		limit := e.Now().Add(duration)
		if limit.After(end) {
			limit = end
		}
		for e.Now().Before(limit) {
			e.Sleep(150 * time.Millisecond)
			s, err = readFresh()
			if err != nil {
				return false, err
			}
			if err = commandStationary(p, q.Command, s); err != nil {
				return false, err
			}
			for _, cond := range a.Result {
				m := Match(cond, s, since)
				if cond.Value == "pass" && m != nil && *m {
					return len(frames) > 0, nil
				}
			}
			for _, cond := range a.Result {
				m := Match(cond, s, since)
				if cond.Code == "signal" && m != nil && *m {
					code := ""
					if v := value(s, "bcm_failCode", since); v != nil {
						code = fmt.Sprint(*v)
					}
					return false, &Failure{Status: "failed", Atom: name, Code: code, Reason: "failed"}
				}
			}
		}
		if len(a.Result) == 0 {
			if len(frames) > 0 {
				unverified = append(unverified, name)
			}
			return len(frames) > 0, nil
		}
		return false, &Failure{Status: "unconfirmed", Atom: name, Reason: "unconfirmed"}
	}
	hvac := value(initial, "ac_systemOnOffSts", 0)
	for _, step := range c.Steps {
		if step.OnlyHVACOff && (hvac == nil || (*hvac != 0 && *hvac != 1)) {
			return nil, fail("data_unavailable")
		}
	}
	if (q.Command == "900:5" || q.Command == "900:6") && (hvac == nil || *hvac != 1) {
		return nil, &Failure{Status: "state_blocked", Reason: "climate_off"}
	}
	for _, step := range c.Steps {
		if step.OnlySignal != "" {
			s, re := readFresh()
			if re != nil {
				err = re
				break
			}
			v := value(s, step.OnlySignal, 0)
			if v == nil || (*v != 0 && *v != 1) {
				err = fail("data_unavailable")
				break
			}
			if *v != step.OnlyValue {
				continue
			}
		}
		if step.OnlyHVACOff && *hvac == 1 {
			continue
		}
		var changed bool
		changed, err = atom(step.Name)
		// Restore only power acquired by this recipe, including a failed receipt.
		if xPrepare && step.Name == "x_climate_power_on" {
			for _, name := range sent {
				if name == step.Name {
					cleanup = append(cleanup, "x_climate_power_off")
					break
				}
			}
		}
		if err != nil {
			break
		}
		if step.Cancel == "yes" && (changed || len(p.Atoms[step.Name].Frames) == 0) {
			cleanup = append(cleanup, step.CancelOption)
		}
	}
	// Both direct controls and the persisted duration timer use this engine.
	// Release remote power only after a complete stop recipe, never between
	// the stop/start atoms of a mode change or after cancelling a future timer.
	if err == nil && c.Climate && !activation && q.Command != "900:2" {
		name := "power_off"
		if p.Name == "Original-X" {
			name = "x_climate_power_off"
		}
		if a, ok := p.Atoms[name]; !ok || a.Unsupported != "" {
			err = fail("profile_unavailable")
		} else {
			releasingPower = true
			_, err = atom(name)
			releasingPower = false
		}
	}
	if err == nil {
		status := "already"
		if len(sent) > 0 {
			status = "confirmed"
		}
		if len(unverified) > 0 {
			status = "accepted"
		}
		return Object{"status": status, "profile": p.Name, "atoms": sent}, nil
	}
	undone := []string{}
	for i := len(cleanup) - 1; i >= 0; i-- {
		name := cleanup[i]
		if name == "power_off" {
			found := false
			for _, v := range sent {
				found = found || v == "power_on"
			}
			if !found {
				continue
			}
		}
		if _, ce := atom(name); ce != nil {
			break
		}
		undone = append(undone, name)
	}
	out := failure(err)
	out["submitted"] = sent
	out["cleanup"] = undone
	return out, nil
}
