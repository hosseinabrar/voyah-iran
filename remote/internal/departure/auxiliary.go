package departure

import "math"

// Product warning levels, independent of any OEM charging threshold.
const (
	AuxLow uint16 = 512 + iota
	AuxSerious
	AuxCritical
	AuxDrop
	AuxPeriod int64 = 12 * 3600
)

func IsAux(m uint16) bool { return m >= AuxLow && m <= AuxDrop }

type AuxWatch struct {
	Next, LastSeen, PeakAt int64
	SOC, Peak              int
	Level, Last            uint16
	DropReported           bool
}

// One periodic deadline for all phones. A natural observation postpones the
// probe without continually reprogramming the RTC while driving.
func (w *AuxWatch) Step(s Sample, now int64) (event uint16, probe bool) {
	if w.Next == 0 || w.Next > now+AuxPeriod {
		w.Next = now + AuxPeriod
	}
	if w.LastSeen > now+5 {
		w.LastSeen = 0
		w.PeakAt = 0
	}
	gear, known := s.Raw["vcu_gear"]
	if known && gear != 0 {
		w.PeakAt = 0
		w.DropReported = false
	}
	soc, ok := s.Values["auxSOC"].(float64)
	stamp := s.FieldTimes["auxSOC"] / 1000
	if ok && soc >= 0 && soc <= 100 && math.Trunc(soc) == soc && s.fresh("auxSOC", now) && stamp > w.LastSeen {
		w.SOC = int(soc)
		w.LastSeen = stamp
		var level uint16
		switch {
		case soc <= 20:
			level = AuxCritical
		case soc <= 40:
			level = AuxSerious
		case soc <= 60:
			level = AuxLow
		}
		if level > w.Level {
			w.Level = level
			event = level
		}
		if soc >= 65 {
			w.Level = 0
		}
		if w.Last != AuxDrop && level < w.Last {
			w.Last = 0
		}
		if known && gear == 0 {
			// Keep the parked peak, replacing it after one monitoring interval.
			if w.PeakAt == 0 || stamp-w.PeakAt > AuxPeriod+30 || w.SOC >= w.Peak {
				w.PeakAt = stamp
				w.Peak = w.SOC
				w.DropReported = false
			} else if w.Peak-w.SOC > 20 && !w.DropReported {
				w.DropReported = true
				if event == 0 && level == 0 {
					event = AuxDrop
				}
			}
		}
		if event != 0 {
			w.Last = event
		}
	}
	if w.Last == AuxDrop && !w.DropReported {
		w.Last = 0
	}
	if now >= w.Next {
		if w.LastSeen > 0 && now-w.LastSeen < AuxPeriod {
			w.Next = w.LastSeen + AuxPeriod
		} else {
			w.Next = now + AuxPeriod
			probe = true
		}
	}
	return
}
