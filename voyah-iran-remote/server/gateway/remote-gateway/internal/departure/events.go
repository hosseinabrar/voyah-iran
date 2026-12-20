package departure

import (
	"crypto/ecdh"
	"encoding/base64"
	"fmt"
	push "github.com/SherClockHolmes/webpush-go"
	"net/url"
	"regexp"
	"strings"
)

func Valid(s push.Subscription) bool {
	u, e := url.Parse(s.Endpoint)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || len(u.Path) < 2 || len(s.Endpoint) > 4096 {
		return false
	}
	switch u.Host {
	case "web.push.apple.com", "fcm.googleapis.com", "updates.push.services.mozilla.com":
	default:
		return false
	}
	a, e := base64.RawURLEncoding.DecodeString(s.Keys.Auth)
	if e != nil || len(a) != 16 {
		return false
	}
	b, e := base64.RawURLEncoding.DecodeString(s.Keys.P256dh)
	if e != nil {
		return false
	}
	_, e = ecdh.P256().NewPublicKey(b)
	return e == nil
}

type Event struct {
	WakeNumbers  []string `json:",omitempty"`
	SOC          *int
	Limit        int
	Subscription push.Subscription
	Mask         uint16
	ID           string
}

const (
	Ready uint16 = 1 << iota
	Unlocked
	Doors
	Trunk
	Hood
	Windows
	Roof
)

func Text(mask uint16) string {
	if mask == Ready {
		return "خودرو هنوز در حالت READY است!"
	}
	if mask == 0 || mask&^(Unlocked|Doors|Trunk|Hood|Windows|Roof) != 0 {
		return ""
	}
	var parts []string
	for i, s := range []string{"درها قفل نشده‌اند!", "درِ خودرو باز است!", "صندوق عقب باز است!", "کاپوت باز است!", "شیشه باز است!", "سانروف باز است!"} {
		if mask&(Unlocked<<i) != 0 {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "، ")
}

const NewPhone uint16 = 1025
const WakeNumbersChanged uint16 = 1026

func MandatoryNotice(mask uint16) bool { return mask == NewPhone || mask == WakeNumbersChanged }

const (
	ChargeStart uint16 = 128 + iota
	ChargeComplete
	ChargeUnplugged
	ChargeMissed
	ChargeUnknown
	ChargeInterrupted
)

const (
	ClimateStarted uint16 = 1100 + iota
	ClimateMissed
	ClimateUnknown
	LegacyClimateStopped // Older agents reported any observed shutdown.
	ClimateStopped
)

const (
	AuxLow uint16 = 512 + iota
	AuxSerious
	AuxCritical
	AuxDrop
)
const ChargeReminder uint16 = 256
const TheftAlarm uint16 = 1024
const GuardExit uint16 = 1200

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
