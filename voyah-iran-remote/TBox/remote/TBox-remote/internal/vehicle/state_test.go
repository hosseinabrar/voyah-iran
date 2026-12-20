package vehicle

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"
)

func TestXChargeETA(t *testing.T) {
	if err := loadData(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ticks, state float64
		want         any
	}{
		{11, 1, 66.0}, {9, 2, 54.0}, {0, 1, 0.0}, {255, 1, nil}, {10, 4, nil},
	} {
		q := Snapshot{Raw: map[string]float64{"bms_acChargeConnection": 1, "bms_vehicleChargingSts": tc.state, "bms_remainChargeTime": tc.ticks}, RawTimes: map[string]int64{"bms_acChargeConnection": 1000, "bms_vehicleChargingSts": 1000, "bms_remainChargeTime": 1000}}
		normalizeX(&q)
		if got := q.Values["chargeRemainingMinutes"]; got != tc.want {
			t.Fatalf("%+v got %v", tc, got)
		}
	}
}

func TestXFreshnessRequiresNewCounter(t *testing.T) {
	if e := loadData(); e != nil {
		t.Fatal(e)
	}
	clock := time.Now()
	counter := float64(1)
	read := func(name string) *float64 {
		for _, names := range xMarkers {
			for _, marker := range names {
				if marker == name {
					return ptrnum(counter)
				}
			}
		}
		return ptrnum(0)
	}
	lookup := func(name string) (int, bool) {
		for _, spec := range xSignals {
			if spec[0] == name {
				return int(spec[1].(float64)), true
			}
		}
		for key, names := range xMarkers {
			for _, marker := range names {
				if marker == name {
					switch key {
					case "0":
						return 0, true
					case "1":
						return 1, true
					case "3":
						return 3, true
					}
				}
			}
		}
		return 0, false
	}
	s, e := NewXState(read, lookup)
	if e != nil {
		t.Fatal(e)
	}
	s.Now = func() time.Time { return clock }
	if _, e = s.Snapshot(); e == nil {
		t.Fatal("first cached sample became fresh")
	}
	if _, e = s.Snapshot(); e == nil {
		t.Fatal("poll refreshed cache")
	}
	counter = 2
	if _, e = s.Public(); e != nil {
		t.Fatal(e)
	}
	clock = clock.Add(2100 * time.Millisecond)
	if _, e = s.Snapshot(); e == nil {
		t.Fatal("cached signal extended freshness")
	}
	counter = 3
	if _, e = s.Snapshot(); e != nil {
		t.Fatal(e)
	}
}
func TestReserveResetAfterEnableFailure(t *testing.T) {
	clock := time.Now()
	var writes []string
	r := Reserve{Now: func() time.Time { return clock }, Sleep: func(d time.Duration) { clock = clock.Add(d) }, Read: func() (*Snapshot, error) { return &Snapshot{}, nil }, Call: func(method string, args ...string) (string, error) {
		if method == "get_charge_signal" {
			return "d 0", nil
		}
		writes = append(writes, strings.Join(args, " "))
		if args[1] == "tbox_ChargeSetEnable" && args[2] == "1" {
			return "", fail("failed")
		}
		return "i 0", nil
	}}
	_, e := r.apply(Request{Deadline: clock.Add(6 * time.Second).UnixMilli()}, []ChargeChange{{"tbox_MaxChargeSOCSet", 85}}, Object{"chargeLimit": float64(85)})
	if e == nil || len(writes) != 3 || writes[2] != "sd tbox_ChargeSetEnable 0" {
		t.Fatalf("enable was not reset: %v %v", e, writes)
	}
}
func TestReserveRejectsStaleConfirmation(t *testing.T) {
	clock := time.Now()
	start := clock.UnixMilli()
	r := Reserve{Now: func() time.Time { return clock }, Sleep: func(d time.Duration) { clock = clock.Add(d) }, Read: func() (*Snapshot, error) {
		return &Snapshot{Values: Object{"chargeLimit": float64(85)}, FieldTimes: map[string]int64{"chargeLimit": start - 1}}, nil
	}, Call: func(method string, args ...string) (string, error) {
		if method == "get_charge_signal" {
			return "d 0", nil
		}
		return "i 0", nil
	}}
	_, e := r.apply(Request{Deadline: clock.Add(6 * time.Second).UnixMilli()}, []ChargeChange{{"tbox_MaxChargeSOCSet", 85}}, Object{"chargeLimit": float64(85)})
	if e == nil || e.Error() != "charge_feedback_timeout" {
		t.Fatalf("stale feedback confirmed: %v", e)
	}
}
func TestLocationValidity(t *testing.T) {
	raw := make([]byte, 48)
	binary.LittleEndian.PutUint64(raw, 5)
	binary.LittleEndian.PutUint64(raw[8:], uint64(nowMS()))
	binary.LittleEndian.PutUint64(raw[24:], math.Float64bits(35.7))
	binary.LittleEndian.PutUint64(raw[40:], math.Float64bits(51.4))
	if _, e := ParseLocation(raw, nowMS()); e != nil {
		t.Fatal(e)
	}
	binary.LittleEndian.PutUint64(raw[24:], math.Float64bits(math.NaN()))
	if _, e := ParseLocation(raw, nowMS()); e == nil {
		t.Fatal("invalid fix accepted")
	}
}
func TestRadioSlotIsolation(t *testing.T) {
	text := "mtd1: 04000000 00020000 \"system\"\nmtd2: 04000000 00020000 \"system_b\"\nmtd3: 02000000 00020000 \"md1img\"\nmtd4: 01000000 00020000 \"md1dsp\"\nmtd5: 02000000 00020000 \"md1img_b\"\nmtd6: 01000000 00020000 \"md1dsp_b\""
	slots, e := RadioPartitions(text, "2")
	if e != nil || len(slots) != 2 || slots[0].Actual != "md1img_b" || slots[1].Actual != "md1dsp_b" {
		t.Fatal(slots, e)
	}
	if _, e = RadioPartitions(text, "0"); e == nil {
		t.Fatal("unknown slot accepted")
	}
}
func TestEngineKeepsBatteryFloorWithoutInventingReadyGate(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ready, soc float64
		want       string
	}{{"ready", 1, 80, "accepted"}, {"battery", 0, 14, "battery_low"}} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			s := &Snapshot{LastCANAt: now.UnixMilli(), Raw: map[string]float64{"vcu_ready": tc.ready, "vcu_gear": 0, "bms_SOC": tc.soc}, RawTimes: map[string]int64{"vcu_ready": now.UnixMilli(), "vcu_gear": now.UnixMilli(), "bms_SOC": now.UnixMilli()}}
			sends := 0
			p := Profile{Name: "Official-C-2.2.2", Commands: []Command{{ID: "fixture", Steps: []Step{{Name: "heat_start"}}}}, Atoms: map[string]Atom{"heat_start": {Timeout: 1000, Frames: []Frame{{ID: 1, Data: make([]int, 8), Mask: make([]int, 8)}}}}}
			engine := Engine{Now: time.Now, Sleep: time.Sleep, Read: func() (*Snapshot, error) { return s, nil }, Send: func([]Frame, bool) error { sends++; return nil }}
			out, e := engine.Execute(&p, Request{Command: "fixture", Deadline: now.Add(10 * time.Second).UnixMilli()})
			if e != nil {
				out = failure(e)
			}
			wantSends := 0
			actual := out["reason"]
			if tc.want == "accepted" {
				wantSends = 1
				actual = out["status"]
			}
			if sends != wantSends || actual != tc.want {
				t.Fatalf("unsafe execution %v %d", out, sends)
			}
		})
	}
}

func TestColdWakeWaitsBeforeFirstSend(t *testing.T) {
	for _, delay := range []time.Duration{8 * time.Second, 40 * time.Second} {
		clock := time.Now()
		start := clock
		sends := 0
		p := Profile{Name: "Official-C-2.2.2", Commands: []Command{{ID: "fixture", Steps: []Step{{Name: "heat_start"}}}}, Atoms: map[string]Atom{"heat_start": {Timeout: 1000}}}
		engine := Engine{Now: func() time.Time { return clock }, Sleep: func(d time.Duration) { clock = clock.Add(d) }, Send: func([]Frame, bool) error { sends++; return nil }, Read: func() (*Snapshot, error) {
			if clock.Sub(start) < delay {
				return nil, fail("data_unavailable")
			}
			// Once fresh, low SOC must still block the actuator.
			return &Snapshot{Raw: map[string]float64{"vcu_ready": 0, "vcu_gear": 0, "bms_SOC": 14}, RawTimes: map[string]int64{"vcu_ready": nowMS(), "vcu_gear": nowMS(), "bms_SOC": nowMS()}}, nil
		}}
		_, err := engine.Execute(&p, Request{Command: "fixture", Deadline: start.Add(time.Minute).UnixMilli()})
		want := "battery_low"
		if delay > 30*time.Second {
			want = "data_unavailable"
		}
		if err == nil || failure(err)["reason"] != want || sends != 0 || clock.Sub(start) > 30*time.Second {
			t.Fatal(err, sends, clock.Sub(start))
		}
	}
}
