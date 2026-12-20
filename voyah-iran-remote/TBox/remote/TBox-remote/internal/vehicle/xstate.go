package vehicle

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const remainingTimeSignal = "bms_remainChargeTime_0x514_1"

type XState struct {
	hasRemainingTime bool
	Read             func(string) *float64
	Now              func() time.Time
	previous         map[int][]float64
	updated          map[int]time.Time
	observed         map[int]int64
	cached           map[string]float64
	deliveries       int64
}

func NewXState(read func(string) *float64, lookup func(string) (int, bool)) (*XState, error) {
	if e := loadData(); e != nil {
		return nil, e
	}
	for _, s := range xSignals {
		g, ok := lookup(s[0].(string))
		if !ok || g != int(s[1].(float64)) {
			return nil, fail("profile_unavailable")
		}
	}
	for key, names := range xMarkers {
		want, _ := strconv.Atoi(key)
		for _, name := range names {
			g, ok := lookup(name)
			if !ok || g != want {
				return nil, fail("profile_unavailable")
			}
		}
	}
	group, found := lookup(remainingTimeSignal)
	return &XState{Read: read, hasRemainingTime: found && group == 0, Now: time.Now, previous: map[int][]float64{}, updated: map[int]time.Time{}, observed: map[int]int64{}, cached: map[string]float64{}}, nil
}
func (s *XState) marker(g int) ([]float64, error) {
	var r []float64
	for _, name := range xMarkers[strconv.Itoa(g)] {
		v := s.Read(name)
		if v == nil || math.IsNaN(*v) || *v < 0 || *v > 15 {
			return nil, fail("data_unavailable")
		}
		r = append(r, *v)
	}
	return r, nil
}
func (s *XState) Snapshot() (*Snapshot, error) {
	for _, g := range []int{0, 3, 1} {
		before, e := s.marker(g)
		if e != nil {
			if g == 0 {
				continue
			}
			return nil, e
		}
		values := map[string]float64{}
		missing := false
		for key, spec := range xSignals {
			if int(spec[1].(float64)) != g {
				continue
			}
			v := s.Read(spec[0].(string))
			if v == nil {
				missing = true
			} else {
				values[key] = *v
			}
		}
		// Optional on older profiles. Never fail a control snapshot for an absent ETA.
		if g == 0 && s.hasRemainingTime {
			values["bms_remainChargeTime"] = 255
			if raw := s.Read(remainingTimeSignal); raw != nil {
				values["bms_remainChargeTime"] = *raw
			}
		}
		after, e := s.marker(g)
		if e != nil {
			return nil, e
		}
		if !reflect.DeepEqual(before, after) {
			continue
		}
		if missing {
			return nil, fail("data_unavailable")
		}
		previous := s.previous[g]
		s.previous[g] = after
		if previous != nil && !reflect.DeepEqual(previous, after) {
			s.deliveries++
			s.updated[g] = s.Now()
			s.observed[g] = s.Now().UnixMilli()
			for k, v := range values {
				s.cached[k] = v
			}
		}
	}
	for _, g := range []int{1, 3} {
		at, ok := s.updated[g]
		age := s.Now().Sub(at)
		if !ok || age < 0 || age >= 2*time.Second {
			return nil, fail("data_unavailable")
		}
	}
	for _, side := range []string{"LF", "RF", "LR", "RR"} {
		v := s.cached["bcm_window"+side+"Sts"]
		if v < 0 || v > 5 || v != math.Trunc(v) {
			return nil, fail("data_unavailable")
		}
	}
	for _, side := range []string{"FL", "FR", "RL", "RR"} {
		v := s.cached["BCM_"+side+"WindowHorizontalSts"]
		if v < 0 || v > 100 {
			return nil, fail("data_unavailable")
		}
	}
	q := &Snapshot{Source: "x-oem-shared-groups", LastCANAt: min(s.observed[1], s.observed[3]), Raw: map[string]float64{}, RawTimes: map[string]int64{}}
	for k, v := range s.cached {
		if k == "bms_remainChargeTime" {
			if at, ok := s.updated[0]; ok && s.Now().Sub(at) < 2*time.Second && v >= 0 && v < 255 {
				q.Raw[k] = v
				q.RawTimes[k] = s.observed[0]
			}
			continue
		}
		g := int(xSignals[k][1].(float64))
		if at, ok := s.updated[g]; ok && s.Now().Sub(at) < 2*time.Second && !(k == "bcm_failCode" && v == 255) {
			q.Raw[k] = v
		}
	}
	for key, spec := range xSignals {
		if at, ok := s.observed[int(spec[1].(float64))]; ok {
			q.RawTimes[key] = at
		}
	}
	return q, nil
}
func (s *XState) Control() (*Snapshot, error) {
	q, e := s.Snapshot()
	if e == nil && q.Raw["bcm_remoteForbidden"] != 0 {
		return nil, fail("state_blocked")
	}
	return q, e
}
func (s *XState) Public() (*Snapshot, error) {
	q, e := s.Snapshot()
	if e != nil {
		return nil, e
	}
	normalizeX(q)
	q.ObservedAt = s.Now().UnixMilli()
	q.CANMessages = s.deliveries
	return q, nil
}
func normalizeX(q *Snapshot) {
	raw, times := q.Raw, q.RawTimes
	v := Object{"climateMode": "one-touch-x"}
	ft := map[string]int64{"climateMode": q.LastCANAt}
	bools := map[string]bool{}
	for _, k := range strings.Fields("keyInCar chargeConnected chargeFlap hvacDefrost hvacCool hvacHeat hvacOn hood doorFL doorFR doorRL doorRR") {
		bools[k] = true
	}
	for key, spec := range xPublic {
		ui := spec[2].(string)
		factor, offset, bits := spec[3].(float64), spec[4].(float64), int(spec[5].(float64))
		if ui == "batteryRangeReal" {
			v[ui] = nil
			ft[ui] = q.LastCANAt
			continue
		}
		x, ok := raw[key]
		maxraw := float64(int64(1) << bits)
		if !ok || math.IsNaN(x) || x < 0 || x >= maxraw {
			continue
		}
		if (strings.HasPrefix(ui, "tire") || strings.Contains("|battery|fuel|batteryRange|batteryRangeReal|fuelRange|outside|cabin|", "|"+ui+"|")) && x == maxraw-1 {
			continue
		}
		physical := x*factor + offset
		if ui == "battery" && (physical < 0 || physical > 100) {
			continue
		}
		if bounds, ok := xBounds[ui]; ok && (physical < bounds[0] || physical > bounds[1]) {
			continue
		}
		if strings.HasSuffix(ui, "Psi") {
			physical *= 14.5037738
		}
		if bools[ui] {
			if x != 0 && x != 1 {
				continue
			}
			v[ui] = x == 1
		} else {
			v[ui] = physical
		}
		ft[ui] = times[key]
	}
	if n, ok := number(v["chargeForm"]); ok && (n == 1 || n == 2) {
		v["chargeScheduled"] = n == 2
		ft["chargeScheduled"] = ft["chargeForm"]
	}
	for _, part := range []string{"Start", "End"} {
		keys := []string{"_charge" + part + "Hour", "_charge" + part + "Minute", "_charge" + part + "HalfDay"}
		h, hOK := number(v[keys[0]])
		m, mOK := number(v[keys[1]])
		half, fOK := number(v[keys[2]])
		at := min(ft[keys[0]], ft[keys[1]], ft[keys[2]])
		for _, k := range keys {
			delete(v, k)
			delete(ft, k)
		}
		if hOK && mOK && fOK && h >= 1 && h <= 12 && m >= 0 && m <= 59 && (half == 0 || half == 1) {
			v["charge"+part] = fmt.Sprintf("%02d:%02d", int(h)%12+int(half)*12, int(m))
			ft["charge"+part] = at
		}
	}
	ac, aOK := number(v["_acConnected"])
	dc, dOK := number(v["_dcConnected"])
	if aOK && ac == 1 {
		v["chargeConnected"] = true
		ft["chargeConnected"] = ft["_acConnected"]
	} else if dOK && dc == 1 {
		v["chargeConnected"] = true
		ft["chargeConnected"] = ft["_dcConnected"]
	} else if aOK && dOK && ac == 0 && dc == 0 {
		v["chargeConnected"] = false
		ft["chargeConnected"] = min(ft["_acConnected"], ft["_dcConnected"])
	}
	if st, ok := number(v["_chargeState"]); ok && st >= 1 && st <= 5 {
		if connected, ok := v["chargeConnected"].(bool); ok {
			v["charging"] = connected && (st == 1 || st == 2)
			v["chargeComplete"] = connected && st == 4
			ft["charging"] = min(ft["_chargeState"], ft["chargeConnected"])
			ft["chargeComplete"] = ft["charging"]
		}
	}
	if ticks, ok := raw["bms_remainChargeTime"]; ok && v["charging"] == true && ticks >= 0 && ticks < 255 && times["bms_remainChargeTime"] > 0 {
		v["chargeRemainingMinutes"] = ticks * 6
		ft["chargeRemainingMinutes"] = times["bms_remainChargeTime"]
	}
	for _, k := range []string{"_acConnected", "_dcConnected", "_chargeState"} {
		delete(v, k)
		delete(ft, k)
	}
	if low, ok := raw["bcm_lowBeamSts"]; ok {
		if high, ok := raw["bcm_highBeamSts"]; ok {
			v["lights"] = low == 1 || high == 1
			ft["lights"] = min(times["bcm_lowBeamSts"], times["bcm_highBeamSts"])
		}
	}
	for _, side := range []string{"FL", "FR", "RL", "RR"} {
		k := "BCM_" + side + "WindowHorizontalSts"
		if p, ok := raw[k]; ok && p >= 0 && p <= 100 {
			status := "open"
			if p == 0 {
				status = "closed"
			} else if p == 10 {
				status = "vent"
			}
			v["window"+side] = status
			ft["window"+side] = times[k]
		}
	}
	for ui, k := range map[string]string{"trunk": "pot_tailgateOpenSts", "locked": "bcm_doorFLLockSts"} {
		if x, ok := raw[k]; ok && (x == 0 || x == 1) {
			v[ui] = x == 0
			ft[ui] = times[k]
		}
	}
	if x, ok := raw["bcm_sunroofSts"]; ok && x >= 0 && x < 7 {
		status := "open"
		if x == 3 {
			status = "closed"
		} else if x == 0 {
			status = "vent"
		}
		v["sunroof"] = status
		ft["sunroof"] = times["bcm_sunroofSts"]
	}
	power := "on"
	if raw["vcu_ready"] == 1 {
		power = "ready"
	} else if raw["bcm_pepsPowerMode"] == 1 {
		power = "sleep"
	}
	v["power"] = power
	ft["power"] = min(times["vcu_ready"], times["bcm_pepsPowerMode"])
	q.Values = v
	q.FieldTimes = ft
}
