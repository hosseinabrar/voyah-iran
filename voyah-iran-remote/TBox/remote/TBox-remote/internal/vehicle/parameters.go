package vehicle

import (
	"fmt"
	"math"
	"strings"
)

func Validate(params map[string]any) (map[string]float64, error) {
	limits := map[string][3]float64{"temperature": {17.5, 32.5, .5}, "duration": {1, 60, 1}}
	for _, k := range []string{"power", "cool", "heat", "glass", "book"} {
		limits[k] = [3]float64{0, 2, 1}
	}
	for _, k := range []string{"driverHeat", "driverVent", "passengerHeat", "passengerVent"} {
		limits[k] = [3]float64{0, 4, 1}
	}
	for _, k := range []string{"defrost", "option0", "option1", "option2", "option3", "option4"} {
		limits[k] = [3]float64{0, 1, 1}
	}
	out := map[string]float64{}
	for k, v := range params {
		lim, ok := limits[k]
		n, nok := number(v)
		if !ok || !nok || math.IsNaN(n) || n < lim[0] || n > lim[1] || math.Mod((n-lim[0])/lim[2], 1) != 0 {
			return nil, fail("invalid")
		}
		out[k] = n
	}
	return out, nil
}
func Frames(a Atom, params map[string]float64, s *Snapshot) ([]Frame, error) {
	fields := map[string]string{"RemCool": "cool", "RemHeat": "heat", "RemOnOff": "power", "RemTemp": "temperature", "RemGlassHeat": "glass", "FLSeatHeat": "driverHeat", "FLSeatCool": "driverVent", "FRSeatHeat": "passengerHeat", "FRSeatCool": "passengerVent", "RemRunTime": "duration", "BookAC": "book"}
	out := make([]Frame, len(a.Frames))
	for i, f := range a.Frames {
		out[i] = f
		out[i].Data = append([]int(nil), f.Data...)
		out[i].Mask = append([]int(nil), f.Mask...)
	}
	groups := map[[2]int]int{}
	for _, d := range a.Dynamic {
		if len(d.Name) < 5 {
			return nil, fail("invalid")
		}
		stem := d.Name[5:]
		n := strings.LastIndex(stem, "_")
		if n < 0 {
			return nil, fail("invalid")
		}
		key, ok := fields[stem[:n]]
		if !ok {
			return nil, fail("invalid")
		}
		v, ok := params[key]
		if !ok {
			if key == "temperature" {
				v = 33
			} else if key == "duration" && strings.HasSuffix(d.Name, "_Req") {
				v = 62
			}
		}
		raw := (v - d.Offset) / d.Factor
		if d.Factor == 0 || math.IsNaN(raw) || math.Trunc(raw) != raw || raw < 0 || raw >= math.Exp2(float64(d.Bits)) || d.Start < 0 || d.Start+d.Bits > 64 {
			return nil, fail("invalid")
		}
		ident := [2]int{d.ID, d.Channel}
		i, ok := groups[ident]
		if !ok {
			i = len(out)
			groups[ident] = i
			out = append(out, Frame{ID: d.ID, Channel: d.Channel, Count: d.Count, Interval: d.Interval, Data: make([]int, 8), Mask: make([]int, 8)})
		}
		for bit := 0; bit < d.Bits; bit++ {
			pos := d.Start + bit
			out[i].Mask[pos/8] |= 1 << (pos % 8)
			if uint64(raw)&(1<<bit) != 0 {
				out[i].Data[pos/8] |= 1 << (pos % 8)
			}
		}
	}
	for i, f := range out {
		if len(f.Data) != 8 || len(f.Mask) != 8 {
			return nil, fail("invalid")
		}
		if f.ID != 126 {
			continue
		}
		k := fmt.Sprint(f.ID)
		at := s.FrameTimes[k]
		old := s.RawFrames[k]
		if len(old) != 8 || nowMS()-at < 0 || nowMS()-at >= 3000 {
			return nil, fail("shared_frame_unavailable")
		}
		var persistent uint64
		for _, v := range [][2]int{{1, 1}, {9, 6}, {15, 2}, {17, 1}, {18, 4}, {25, 6}, {33, 1}, {34, 4}, {41, 6}, {49, 7}, {57, 3}} {
			persistent |= ((1 << v[1]) - 1) << (v[0] - 1)
		}
		for j := 0; j < 8; j++ {
			a := old[j] & int((persistent>>(8*j))&255)
			out[i].Data[j] = (a & (^f.Mask[j] & 255)) | (f.Data[j] & f.Mask[j])
		}
	}
	return out, nil
}
