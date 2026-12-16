// Package departure contains only passive observations. No remote command path.
package departure

import (
	"crypto/ecdh"
	"encoding/base64"
	push "github.com/SherClockHolmes/webpush-go"
	"net/url"
	"strings"
)

type Settings struct {
	Guard        Guard             `json:"guard"`
	Climate      bool              `json:"climate"`
	ClimateSMS   bool              `json:"climateSMS"`
	Alarm        bool              `json:"alarm"`
	AlarmSMS     bool              `json:"alarmSMS"`
	Aux          bool              `json:"aux"`
	AuxSMS       bool              `json:"auxSMS"`
	Reminder     Reminder          `json:"reminder"`
	LastReminder int64             `json:"lastReminder,omitempty"`
	Charge       bool              `json:"charge"`
	ChargeSMS    bool              `json:"chargeSMS"`
	Enabled      bool              `json:"enabled"`
	SMS          bool              `json:"sms"`
	Subscription push.Subscription `json:"subscription"`
}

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
		return "خودرو هنوز در حالت READY است."
	}
	if mask == 0 || mask&^(Unlocked|Doors|Trunk|Hood|Windows|Roof) != 0 {
		return ""
	}
	var parts []string
	for i, s := range []string{"درها قفل نشده‌اند", "درِ خودرو باز است", "صندوق عقب باز است", "کاپوت باز است", "شیشه باز است", "سانروف باز است"} {
		if mask&(Unlocked<<i) != 0 {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "، ") + "."
}

type Sample struct {
	FieldTimes map[string]int64
	ObservedAt int64
	Values     map[string]any
	Raw        map[string]float64
}
type Watch struct {
	Known, Flags uint16
	At           int64 // Unix seconds
	Checked      bool
}

const park uint16 = 1 << 13
const openings uint16 = 0x3f << 2
const all uint16 = park - 1

func (w Watch) Risk() uint16 {
	mask := w.Flags & (Ready | Unlocked)
	if w.Flags&0x3c != 0 {
		mask |= Doors
	}
	if w.Flags&64 != 0 {
		mask |= Trunk
	}
	if w.Flags&128 != 0 {
		mask |= Hood
	}
	if w.Flags&0xf00 != 0 {
		mask |= Windows
	}
	if w.Flags&4096 != 0 {
		mask |= Roof
	}
	return mask
}
func (w Watch) Due() int64 {
	if w.At == 0 {
		return 0
	}
	if w.Checked {
		return w.At + 300
	}
	return w.At + 30
}

// Missing fields during CAN sleep retain their last valid observations.
func (w *Watch) Step(s Sample, now int64) (mask uint16) {
	old := *w
	set := func(bit uint16, on bool) {
		w.Known |= bit
		w.Flags &^= bit
		if on {
			w.Flags |= bit
		}
	}
	if v, ok := s.Raw["vcu_gear"]; ok && v >= 0 && v <= 6 {
		set(park, v == 0)
	}
	if v, ok := s.Raw["vcu_ready"]; ok && (v == 0 || v == 1) {
		set(Ready, v == 1)
	}
	if locked, ok := s.Values["locked"].(bool); ok {
		set(Unlocked, !locked)
	}
	for i, k := range []string{"doorFL", "doorFR", "doorRL", "doorRR", "trunk", "hood"} {
		if v, ok := s.Values[k].(bool); ok {
			set(4<<i, v)
		}
	}
	for i, k := range []string{"windowFL", "windowFR", "windowRL", "windowRR", "sunroof"} {
		switch s.Values[k] {
		case "closed":
			set(256<<i, false)
		case "vent", "open":
			set(256<<i, true)
		}
	}
	if w.Flags&park == 0 || w.Known&all == all && w.Risk() == 0 {
		w.At = 0
		w.Checked = false
		return
	}
	if w.Flags&openings != 0 && (old.Flags&park == 0 || w.Flags&^old.Flags&openings != 0) || w.Flags&Unlocked != 0 && old.Known&Unlocked != 0 && old.Flags&Unlocked == 0 {
		w.At = now
		w.Checked = false
	}
	if w.At == 0 {
		return
	}
	if !w.Checked && now >= w.At+30 {
		w.Checked = true
		mask = w.Risk() & Ready
	}
	if now >= w.At+300 {
		w.At = 0
		w.Checked = false
		mask |= w.Risk() &^ Ready
	}
	return
}

const NewPhone uint16 = 1025
const WakeNumbersChanged uint16 = 1026

func MandatoryNotice(mask uint16) bool { return mask == NewPhone || mask == WakeNumbersChanged }

type Job struct {
	PreviousRecipient string   `json:",omitempty"`
	WakeNumbers       []string `json:",omitempty"`
	SMSOnly           bool     `json:",omitempty"`
	Expires           int64    `json:",omitempty"`
	Device, ID        string
	Mask              uint16
	Next              int64
	Attempts          int
}
type State struct {
	GuardCheck  int64 // Next parked GPS sample, Unix seconds
	GuardProbe  int64 // Start of pending acquisition, Unix milliseconds
	Climate     ClimateWatch
	AlarmActive bool
	Aux         AuxWatch
	Readings    ReminderReadings
	Charge      ChargeWatch
	Watch       Watch
	Phones      map[string]Settings
	Jobs        []Job
}

func (w Watch) Parked() bool { return w.Flags&park != 0 }
