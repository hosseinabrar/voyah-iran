package departure

import "testing"

func TestAlarmEpisode(t *testing.T) {
	var active bool
	const now int64 = 90000
	for _, c := range []struct {
		value float64
		age   int64
		want  uint16
	}{
		{0, 0, 0}, {1, 0, 0}, {3, 0, 0}, {2, 20000, 0}, {2, 0, TheftAlarm}, {2, 0, 0},
		{7, 0, 0}, {0, 20000, 0}, {2, 0, 0}, {1, 0, 0}, {2, 0, TheftAlarm},
	} {
		var event uint16
		active, event = ObserveAlarm(active, Sample{Values: map[string]any{"antiTheftState": c.value}, FieldTimes: map[string]int64{"antiTheftState": now - c.age}}, now)
		if event != c.want {
			t.Fatalf("value %v age %d: got %d want %d", c.value, c.age, event, c.want)
		}
	}
	if (Event{Mask: TheftAlarm}).Message() == "" {
		t.Fatal("missing alarm message")
	}
}
