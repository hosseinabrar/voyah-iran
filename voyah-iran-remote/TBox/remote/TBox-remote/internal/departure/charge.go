package departure

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Event codes above the departure bit set are single, mutually exclusive events.
const (
	ChargeStart uint16 = 128 + iota
	ChargeComplete
	ChargeUnplugged
	ChargeMissed
	ChargeUnknown
	ChargeInterrupted
)

var iran = time.FixedZone("Iran", 12600)

type ChargeWatch struct {
	Start, End                                   string
	StoppedAt                                    int64
	Next, Stop, WindowEnd                        int64
	HasSOC, Running, Finished, Started, Awaiting bool
	SOC, Limit                                   int
	Last                                         uint16
}

func (c ChargeWatch) Due() int64 {
	d := c.Next
	if c.Awaiting {
		d += 300
	}
	if c.Stop != 0 && (d == 0 || c.Stop+300 < d) {
		d = c.Stop + 300
	}
	return d
}
func (s Sample) fresh(k string, now int64) bool {
	at := s.FieldTimes[k]
	return at > 0 && at <= now*1000+5000 && at >= now*1000-30000
}
func clockAt(day int64, clock string) int64 {
	t, e := time.Parse("15:04", clock)
	if e != nil {
		return 0
	}
	y, m, d := time.Unix(day, 0).In(iran).Date()
	return time.Date(y, m, d, t.Hour(), t.Minute(), 0, 0, iran).Unix()
}
func (c *ChargeWatch) Step(s Sample, now int64) uint16 {
	v := s.Values
	if n, ok := v["battery"].(float64); ok && n >= 0 && n <= 100 && s.fresh("battery", now) {
		c.SOC = int(n)
		c.HasSOC = true
	}
	if n, ok := v["chargeLimit"].(float64); ok && n >= 50 && n <= 100 && s.fresh("chargeLimit", now) {
		c.Limit = int(n)
	}
	target := c.Limit > 0 && c.HasSOC && c.SOC >= c.Limit
	if enabled, ok := v["chargeScheduled"].(bool); ok && s.fresh("chargeScheduled", now) {
		if !enabled {
			c.Start = ""
			c.End = ""
			c.Next = 0
			c.WindowEnd = 0
			c.Awaiting = false
			c.Started = false
			if c.Last >= ChargeUnplugged && c.Last <= ChargeUnknown {
				c.Last = 0
			}
		} else if s.fresh("chargeStart", now) && s.fresh("chargeEnd", now) {
			start, _ := v["chargeStart"].(string)
			end, _ := v["chargeEnd"].(string)
			a, b := clockAt(now, start), clockAt(now, end)
			if a != 0 && b != 0 && a != b && (start != c.Start || end != c.End) {
				c.Start = start
				c.End = end
				c.Started = false
				c.Awaiting = false
				c.Last = 0
				if a > now {
					a -= 86400
				}
				if b <= a {
					b += 86400
				}
				if b > a+86400 {
					b -= 86400
				}
				c.WindowEnd = b
				c.Next = a
				if now >= a+300 || now >= b {
					c.Next += 86400
				}
			}
		}
	}
	if c.Next > 0 && now >= c.Next && !c.Awaiting {
		if now-c.Next >= 86400 {
			c.Next += (now - c.Next) / 86400 * 86400
		}
		c.WindowEnd = clockAt(c.Next, c.End)
		if c.WindowEnd <= c.Next {
			c.WindowEnd += 86400
		}
		c.Awaiting = true
		c.Started = c.Running
		c.Last = 0
	}
	inWindow := c.Start != "" && now < c.WindowEnd
	// A schedule can cross midnight. Determine the actual start for today's end.
	if inWindow {
		start := clockAt(c.WindowEnd, c.Start)
		if start >= c.WindowEnd {
			start -= 86400
		}
		inWindow = now >= start
	}
	connected, hasPlug := v["chargeConnected"].(bool)
	plugFresh := hasPlug && s.fresh("chargeConnected", now)
	running, hasRun := v["charging"].(bool)
	runFresh := hasRun && s.fresh("charging", now)
	complete := v["chargeComplete"] == true && s.fresh("chargeComplete", now)
	var event uint16
	switch {
	case complete:
		if (c.Running || c.Stop != 0 || (c.StoppedAt > 0 && now-c.StoppedAt <= 300)) && !c.Finished {
			event = ChargeComplete
		}
		c.Running = false
		c.Stop = 0
		c.StoppedAt = 0
		c.Finished = true
		c.Started = true
	case runFresh && running:
		if !c.Running && inWindow && !c.Started && c.Stop == 0 {
			event = ChargeStart
		}
		if inWindow {
			c.Started = true
		}
		if !c.Running {
			c.Last = 0
		}
		c.StoppedAt = 0
		c.Running = true
		c.Finished = false
		c.Stop = 0
	case runFresh && !running || plugFresh && !connected:
		if c.Running {
			c.StoppedAt = now
			c.Running = false
			c.Last = 0
			if !target && (c.WindowEnd == 0 || now < c.WindowEnd-60 || now > c.WindowEnd+300) {
				c.Stop = now
			}
		}
		if plugFresh && !connected {
			c.Finished = false
		}
	}
	if c.Last == ChargeInterrupted && target {
		c.Last = 0
	}
	if c.Stop != 0 {
		if target || c.WindowEnd >= c.Stop && now >= c.WindowEnd {
			c.Stop = 0
		} else if now >= c.Stop+300 {
			if now-c.Stop < 600 {
				event = ChargeInterrupted
			}
			c.Stop = 0
		}
	}
	if c.Awaiting && now >= c.Next+300 {
		if now-c.Next < 600 && !c.Started && !c.Running && !complete && !target && event == 0 {
			switch {
			case plugFresh && !connected:
				event = ChargeUnplugged
			case runFresh && !running && plugFresh && connected:
				event = ChargeMissed
			default:
				event = ChargeUnknown
			}
		}
		c.Next += 86400
		c.Awaiting = false
	}
	if event != 0 {
		c.Last = event
	}
	return event
}

var noticeNumber = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func (e Event) Message() string {
	var text string
	switch e.Mask {
	case GuardExit:
		return "خودرو از شعاع مجاز حالت نگهبان خارج شده است!"
	case ClimateStarted:
		return "تهویهٔ زمان‌بندی‌شده روشن شد."
	case ClimateMissed:
		return "تهویهٔ زمان‌بندی‌شده روشن نشد!"
	case ClimateUnknown:
		return "روشن‌شدن تهویهٔ زمان‌بندی‌شده تأیید نشد!"
	case LegacyClimateStopped:
		return "تهویهٔ خودرو خاموش شد."
	case ClimateStopped:
		return "تهویه در پایان مدت کارکرد خودکار خاموش شد."
	case WakeNumbersChanged:
		if len(e.WakeNumbers) == 0 {
			return "همهٔ شماره‌های بیدارباش یک گوشی حذف شدند."
		}
		if len(e.WakeNumbers) > 2 {
			return ""
		}
		for _, number := range e.WakeNumbers {
			if !noticeNumber.MatchString(number) {
				return ""
			}
		}
		return "شمارهٔ بیدارباش تغییر کرد. شمارهٔ فعلی: " + strings.Join(e.WakeNumbers, "، ")
	case NewPhone:
		return "یک گوشی جدید به ریموت خودرو اضافه شد."
	case TheftAlarm:
		return "دزدگیر خودرو فعال شده است!"
	case AuxLow, AuxSerious, AuxCritical, AuxDrop:
		switch e.Mask {
		case AuxLow:
			text = "شارژ باتری ۱۲ ولت کم است."
		case AuxSerious:
			text = "شارژ باتری ۱۲ ولت بسیار کم است."
		case AuxCritical:
			text = "شارژ باتری ۱۲ ولت بحرانی است. ممکن است خودرو روشن نشود."
		case AuxDrop:
			text = "شارژ باتری ۱۲ ولت به‌سرعت کاهش یافته است."
		}
		if e.SOC != nil && *e.SOC >= 0 && *e.SOC <= 100 {
			text += fmt.Sprintf(" شارژ فعلی %d٪.", *e.SOC)
		}
		return text
	case ChargeReminder:
		return "شارژ باتری کم است. یادتان نرود خودرو را شارژ کنید."
	case ChargeStart:
		text = "شارژ زمان‌بندی‌شده آغاز شد."
	case ChargeComplete:
		text = "شارژ خودرو تکمیل شد."
	case ChargeUnplugged:
		return "شارژ زمان‌بندی‌شده آغاز نشد. کابل شارژ متصل نیست."
	case ChargeMissed:
		return "شارژ زمان‌بندی‌شده آغاز نشد. برق و اتصال شارژر را بررسی کنید."
	case ChargeUnknown:
		return "شروع شارژ زمان‌بندی‌شده تأیید نشد. وضعیت خودرو را بررسی کنید."
	case ChargeInterrupted:
		text = "شارژ خودرو پیش از تکمیل متوقف شد."
	default:
		return Text(e.Mask)
	}
	if e.SOC != nil && *e.SOC >= 0 && *e.SOC <= 100 {
		text += fmt.Sprintf(" شارژ باتری %d٪.", *e.SOC)
	}
	if e.Mask != ChargeComplete && e.Limit >= 50 && e.Limit <= 100 {
		text += fmt.Sprintf(" هدف %d٪.", e.Limit)
	}
	return text
}
