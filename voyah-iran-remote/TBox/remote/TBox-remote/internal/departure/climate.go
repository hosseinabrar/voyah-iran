package departure

const (
	ClimateStarted uint16 = 1100 + iota
	ClimateMissed
	ClimateUnknown
	LegacyClimateStopped // Older agents reported any observed shutdown.
	ClimateStopped
)

func IsClimate(m uint16) bool { return m >= ClimateStarted && m <= ClimateStopped }

type ClimateAttempt struct {
	ID                                  string
	After, Deadline                     int64 // Unix milliseconds
	Heat, Missed                        bool
	AutoStop, StopAccepted, OffObserved bool
}
type ClimateWatch struct {
	Attempts []ClimateAttempt
}

func (w *ClimateWatch) Expect(id string, at int64, heat, missed bool) {
	for _, p := range w.Attempts {
		if p.ID == id {
			return
		}
	}
	w.Attempts = append(w.Attempts, ClimateAttempt{ID: id, After: at, Deadline: at + 240000, Heat: heat, Missed: missed})
}
func (w *ClimateWatch) ExpectStop(id string, at int64, on bool, observed int64) {
	if on && observed > 0 && observed <= at && at-observed <= 15000 {
		w.Attempts = append(w.Attempts, ClimateAttempt{ID: id, After: at, Deadline: at + 240000, AutoStop: true})
	}
}
func (w *ClimateWatch) FinishStop(id string, accepted bool) bool {
	for i := range w.Attempts {
		p := &w.Attempts[i]
		if p.AutoStop && p.ID == id {
			if accepted {
				p.StopAccepted = true
			} else {
				w.Attempts = append(w.Attempts[:i], w.Attempts[i+1:]...)
			}
			return true
		}
	}
	return false
}
func (w *ClimateWatch) Step(s Sample, now int64) (events []uint16, changed bool) {
	read := func(key string) (bool, int64, bool) {
		v, ok := s.Values[key].(bool)
		at := s.FieldTimes[key]
		return v, at, ok && at > 0 && at <= now+1000 && now-at <= 15000
	}
	on, onAt, known := read("hvacOn")
	keep := w.Attempts[:0]
	for _, p := range w.Attempts {
		if p.AutoStop {
			if known && !on && onAt > p.After && onAt <= p.Deadline && !p.OffObserved {
				p.OffObserved = true
				changed = true
			}
			if p.StopAccepted && p.OffObserved {
				events = append(events, ClimateStopped)
			} else if now < p.Deadline {
				keep = append(keep, p)
			}
			continue
		}
		key := "hvacCool"
		if p.Heat {
			key = "hvacHeat"
		}
		mode, modeAt, modeKnown := read(key)
		switch {
		case p.Missed:
			events = append(events, ClimateMissed)
		case known && on && onAt >= p.After && modeKnown && mode && modeAt >= p.After && modeAt <= p.Deadline && onAt <= p.Deadline:
			events = append(events, ClimateStarted)
		case now >= p.Deadline:
			if known && onAt >= p.After && !on {
				events = append(events, ClimateMissed)
			} else {
				events = append(events, ClimateUnknown)
			}
		default:
			keep = append(keep, p)
		}
	}
	changed = changed || len(keep) != len(w.Attempts)
	w.Attempts = keep
	return
}
