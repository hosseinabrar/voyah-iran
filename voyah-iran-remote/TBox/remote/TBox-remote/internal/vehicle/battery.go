package vehicle

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type ChargeChange struct {
	Name  string
	Value int
}

func chargeTime(v any) (int, int, error) {
	s, ok := v.(string)
	if !ok || len(s) != 5 || s[2] != ':' {
		return 0, 0, fail("invalid")
	}
	for i, b := range []byte(s) {
		if i != 2 && (b < '0' || b > '9') {
			return 0, 0, fail("invalid")
		}
	}
	h, e := strconv.Atoi(s[:2])
	m, e2 := strconv.Atoi(s[3:])
	if e != nil || e2 != nil || h > 23 || m > 59 {
		return 0, 0, fail("invalid")
	}
	return h, m, nil
}
func SchedulePlan(q Request, preserve bool) ([]ChargeChange, Object, error) {
	enabled, ok := q.Enabled.(bool)
	if !ok {
		return nil, nil, fail("invalid")
	}
	form, mode := 1, 0
	if enabled {
		form, mode = 2, 1
	}
	expected := Object{"chargeScheduled": enabled, "chargeForm": float64(form)}
	var changes []ChargeChange
	if enabled || preserve && q.Start != nil && q.Start != "" && q.End != nil && q.End != "" {
		if q.Start == q.End {
			return nil, nil, fail("invalid")
		}
		for _, part := range []struct {
			name  string
			value any
		}{{"Start", q.Start}, {"End", q.End}} {
			h, m, e := chargeTime(part.value)
			if e != nil {
				return nil, nil, e
			}
			for _, v := range []ChargeChange{{"HalfDay", h / 12}, {"Hour", (h+11)%12 + 1}, {"Minute", m}, {"Valid", 1}} {
				changes = append(changes, ChargeChange{"tbox_Charge" + part.name + "Time" + v.Name, v.Value})
			}
			expected["charge"+part.name] = part.value
		}
	}
	changes = append(changes, ChargeChange{"tbox_reservationChargeMode", mode}, ChargeChange{"tbox_ChargeFormSet", form})
	return changes, expected, nil
}

type Reserve struct {
	Call  func(string, ...string) (string, error)
	Read  func() (*Snapshot, error)
	Now   func() time.Time
	Sleep func(time.Duration)
}

func (r *Reserve) Apply(q Request, changes []ChargeChange, expected Object) (Object, error) {
	lock, e := lockCommand()
	if e != nil {
		return nil, e
	}
	defer lock.Close()
	return r.apply(q, changes, expected)
}
func (r *Reserve) apply(q Request, changes []ChargeChange, expected Object) (Object, error) {
	if r.Now == nil {
		r.Now = time.Now
	}
	if r.Sleep == nil {
		r.Sleep = time.Sleep
	}
	set := func(name string, v int) error {
		out, e := r.Call("send_can_signal", "sd", name, strconv.Itoa(v))
		if e != nil || out != "i 0" {
			return fail("charge_write_failed")
		}
		return nil
	}
	observed := func(since int64) bool {
		s, e := r.Read()
		if e != nil {
			return false
		}
		for k, v := range expected {
			at := s.FieldTimes[k]
			if at < since || at > r.Now().UnixMilli()+1000 || !reflect.DeepEqual(s.Values[k], v) {
				return false
			}
		}
		return true
	}
	out, e := r.Call("get_charge_signal", "s", "tbox_ChargeSetEnable")
	if e != nil || out != "d 0" {
		return nil, fail("charge_settings_busy")
	}
	for _, c := range changes {
		if q.Deadline-r.Now().UnixMilli() < 2200 {
			return nil, fail("expired")
		}
		if e = set(c.Name, c.Value); e != nil {
			return nil, e
		}
	}
	start := r.Now().UnixMilli()
	e = func() (err error) {
		defer func() {
			if reset := set("tbox_ChargeSetEnable", 0); reset != nil {
				reset = set("tbox_ChargeSetEnable", 0)
				if reset != nil {
					err = reset
				}
			}
		}()
		if err = set("tbox_ChargeSetEnable", 1); err != nil {
			return err
		}
		until := min(start+2500, q.Deadline-2000)
		for r.Now().UnixMilli() < until && !observed(start) {
			r.Sleep(100 * time.Millisecond)
		}
		return nil
	}()
	if e != nil {
		return nil, e
	}
	for r.Now().UnixMilli() < q.Deadline-250 {
		if observed(start) {
			return Object{"status": "confirmed", "path": "reservecontrol", "observed": expected}, nil
		}
		r.Sleep(100 * time.Millisecond)
	}
	return nil, fail("charge_feedback_timeout")
}
func reserveNative() *Reserve {
	var literals map[string]bool
	return &Reserve{Read: func() (*Snapshot, error) { var s Snapshot; e := readJSON(Base+"/snapshot.json", &s); return &s, e }, Call: func(method string, args ...string) (string, error) {
		if method == "get_charge_signal" || method == "send_can_signal" {
			if literals == nil {
				b, e := os.ReadFile("/mnt/hirain_app/usr/bin/reservecontrol")
				if e != nil {
					return "", e
				}
				literals = map[string]bool{}
				for _, p := range bytes.Split(b, []byte{0}) {
					literals[string(p)] = true
				}
			}
			name := args[1]
			if !literals[name] {
				name += "_0x7E_1"
			}
			if !literals[name] {
				return "", fail("charge_signal_unavailable")
			}
			args[1] = name
		}
		address := os.Getenv("VI_OEM_BUS_ADDRESS")
		if address == "" {
			return "", fail("native_unavailable")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancel()
		argv := append([]string{"--timeout=500ms", "--address=" + address, "call", "gdbus.app.reservecontrol", "/gdbus/app/reservecontrol", "gdbus.app.reservecontrol", method}, args...)
		out, e := exec.CommandContext(ctx, "busctl", argv...).Output()
		return strings.TrimSpace(string(out)), e
	}}
}
func battery(q Request, probe bool) (Object, error) {
	if !probe {
		remaining := q.Deadline - nowMS()
		if remaining <= 0 || remaining > 7000 {
			return nil, fail("expired")
		}
		if q.Action == "limit" {
			target, ok := number(q.Percent)
			if !ok || target != math.Trunc(target) || target < 60 || target > 100 || int(target)%5 != 0 {
				return nil, fail("invalid")
			}
			enabled, ok := q.Settings["chargeScheduled"].(bool)
			if !ok {
				return nil, fail("invalid")
			}
			preserve := q
			preserve.Enabled = enabled
			preserve.Start = q.Settings["chargeStart"]
			preserve.End = q.Settings["chargeEnd"]
			changes, expected, e := SchedulePlan(preserve, true)
			if e != nil {
				return nil, e
			}
			expected["chargeLimit"] = target
			r := reserveNative()
			if _, e = r.Apply(q, []ChargeChange{{"tbox_MaxChargeSOCSet", int(target)}}, Object{"chargeLimit": target}); e != nil {
				return nil, e
			}
			return r.Apply(q, changes, expected)
		}
		if q.Action == "schedule" {
			changes, expected, e := SchedulePlan(q, false)
			if e != nil {
				return nil, e
			}
			return reserveNative().Apply(q, changes, expected)
		}
	}
	n, e := newVNS(false)
	if e != nil {
		return nil, e
	}
	if probe {
		abi := "X"
		if n.IsC {
			abi = "archive"
		}
		return Object{"status": "ready", "abi": abi}, nil
	}
	if q.CanID != 126 || len(q.Data) != 8 {
		return nil, fail("invalid")
	}
	payload := make([]byte, 8)
	for i, v := range q.Data {
		if v < 0 || v > 255 {
			return nil, fail("invalid")
		}
		payload[i] = byte(v)
	}
	if q.Deadline <= nowMS() || q.Deadline-nowMS() > 7000 {
		return nil, fail("expired")
	}
	p := n.a.alloc(24)
	b := nativeBytes(p, 24)
	binary.LittleEndian.PutUint32(b, 126)
	binary.LittleEndian.PutUint16(b[12:], 1)
	binary.LittleEndian.PutUint16(b[14:], 8)
	put64(p+16, n.a.copy(payload))
	if nowMS() >= q.Deadline {
		return nil, fail("expired")
	}
	result := byte(n.v.call(proxy+"14vnsSendCanDataEPvRK12__can_data__", n.obj, n.session, p))
	status := "failed"
	if n.IsC && result == 1 || !n.IsC && result == 0 {
		status = "accepted"
	}
	return Object{"status": status, "nativeCode": int(result)}, nil
}
