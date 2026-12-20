package departure

const TheftAlarm uint16 = 1024

// Ignore unknown values and expired observations, including across CAN sleep.
func ObserveAlarm(active bool, sample Sample, nowMS int64) (bool, uint16) {
	at := sample.FieldTimes["antiTheftState"]
	v, ok := sample.Values["antiTheftState"].(float64)
	if !ok || at <= 0 || at > nowMS+1000 || nowMS-at > 15000 {
		return active, 0
	}
	switch v {
	case 0, 1, 3:
		return false, 0
	case 2:
		if !active {
			return true, TheftAlarm
		}
	}
	return active, 0
}
