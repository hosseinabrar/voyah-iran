package vehicle

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ebitengine/purego"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

var gsmAlphabet = []rune("@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà")
var gsmExt = map[int]rune{10: '\f', 20: '^', 40: '{', 41: '}', 47: '\\', 60: '[', 61: '~', 62: ']', 64: '|', 101: '€'}
var errPDU = errors.New("invalid_pdu")

func gsmDecode(b []byte, count, offset int) (string, error) {
	var out []rune
	escape := false
	for i := 0; i < count; i++ {
		bit := offset + 7*i
		pos, shift := bit/8, bit%8
		if bit+7 > len(b)*8 {
			return "", errPDU
		}
		v := int(b[pos]) >> shift
		if shift > 1 && pos+1 < len(b) {
			v |= int(b[pos+1]) << (8 - shift)
		}
		v &= 127
		if escape {
			r, ok := gsmExt[v]
			if !ok {
				r = '�'
			}
			out = append(out, r)
			escape = false
		} else if v == 27 {
			escape = true
		} else {
			out = append(out, gsmAlphabet[v])
		}
	}
	if escape {
		return "", errPDU
	}
	return string(out), nil
}

type SMSPart struct{ Reference, Total, Index int }
type SMSMessage struct {
	Sender string `json:"sender"`
	Body   string `json:"body"`
	Stamp  string `json:"stamp"`
}

func DecodePDU(raw []byte) (msg SMSMessage, part *SMSPart, err error) {
	defer func() {
		if recover() != nil {
			msg = SMSMessage{}
			part = nil
			err = errPDU
		}
	}()
	pos := 0
	take := func(n int) []byte {
		if n < 0 || pos+n > len(raw) {
			panic(errPDU)
		}
		b := raw[pos : pos+n]
		pos += n
		return b
	}
	take(int(take(1)[0]))
	first := take(1)[0]
	if first&3 != 0 {
		return msg, nil, errPDU
	}
	addr := take(2)
	digits, toa := int(addr[0]), addr[1]
	address := take((digits + 1) / 2)
	if toa&0x70 == 0x50 {
		msg.Sender, err = gsmDecode(address, digits*4/7, 0)
		if err != nil {
			return msg, nil, err
		}
	} else {
		var s strings.Builder
		const chars = "0123456789*#abcF"
		for _, v := range address {
			s.WriteByte(chars[v&15])
			s.WriteByte(chars[v>>4])
		}
		msg.Sender = s.String()[:digits]
		if toa&0x70 == 0x10 {
			msg.Sender = "+" + msg.Sender
		}
	}
	dcs := take(2)[1]
	alphabet := 0
	switch {
	case dcs&0xc0 == 0:
		if dcs&0x20 != 0 {
			return msg, nil, errPDU
		}
		alphabet = int(dcs>>2) & 3
	case dcs&0xf0 == 0xc0 || dcs&0xf0 == 0xd0:
	case dcs&0xf0 == 0xe0:
		alphabet = 2
	case dcs&0xf0 == 0xf0:
		if dcs&4 != 0 {
			alphabet = 1
		}
	default:
		return msg, nil, errPDU
	}
	t := take(7)
	bcd := func(x byte) int {
		if x&15 > 9 || x>>4 > 9 {
			panic(errPDU)
		}
		return int(x&15)*10 + int(x>>4)
	}
	vals := make([]int, 6)
	for i := range vals {
		vals[i] = bcd(t[i])
	}
	zone := bcd(t[6]&0xf7) * 15
	if t[6]&8 != 0 {
		zone = -zone
	}
	date := time.Date(2000+vals[0], time.Month(vals[1]), vals[2], vals[3], vals[4], vals[5], 0, time.UTC)
	if date.Year() != 2000+vals[0] || int(date.Month()) != vals[1] || date.Day() != vals[2] || date.Hour() != vals[3] || date.Minute() != vals[4] || date.Second() != vals[5] {
		return msg, nil, errPDU
	}
	msg.Stamp = date.Add(-time.Duration(zone) * time.Minute).Format("2006-01-02T15:04:05Z")
	length := int(take(1)[0])
	n := length
	if alphabet == 0 {
		n = (length*7 + 7) / 8
	}
	payload := take(n)
	header := 0
	if first&64 != 0 {
		if len(payload) == 0 {
			return msg, nil, errPDU
		}
		header = int(payload[0]) + 1
		if header > len(payload) {
			return msg, nil, errPDU
		}
		for i := 1; i < header; {
			if i+2 > header {
				return msg, nil, errPDU
			}
			kind, n := payload[i], int(payload[i+1])
			i += 2
			if i+n > header {
				return msg, nil, errPDU
			}
			v := payload[i : i+n]
			i += n
			switch {
			case kind == 0 && n == 3:
				part = &SMSPart{int(v[0]), int(v[1]), int(v[2])}
			case kind == 8 && n == 4:
				part = &SMSPart{int(v[0])*256 + int(v[1]), int(v[2]), int(v[3])}
			case kind == 0x24 || kind == 0x25:
				return msg, nil, errPDU
			}
		}
	}
	if alphabet == 0 {
		skip := (header*8 + 6) / 7
		if skip > length {
			return msg, nil, errPDU
		}
		msg.Body, err = gsmDecode(payload, length-skip, skip*7)
		if err != nil {
			return msg, nil, err
		}
	} else if alphabet == 2 {
		b := payload[header:]
		if len(b)%2 != 0 {
			return msg, nil, errPDU
		}
		var runes []rune
		for i := 0; i < len(b); i += 2 {
			r := rune(binary.BigEndian.Uint16(b[i:]))
			if r >= 0xd800 && r <= 0xdbff {
				if i+4 > len(b) {
					return msg, nil, errPDU
				}
				next := rune(binary.BigEndian.Uint16(b[i+2:]))
				if next < 0xdc00 || next > 0xdfff {
					return msg, nil, errPDU
				}
				r = utf16.DecodeRune(r, next)
				i += 2
			} else if r >= 0xdc00 && r <= 0xdfff {
				return msg, nil, errPDU
			}
			runes = append(runes, r)
		}
		msg.Body = string(runes)
	} else {
		return msg, nil, errPDU
	}
	if part != nil && (part.Index < 1 || part.Index > part.Total || part.Total > 20) {
		return msg, nil, errPDU
	}
	return msg, part, nil
}

type assemblyKey struct {
	Sender           string
	Reference, Total int
}
type assemblyEntry struct {
	At    time.Time
	Items map[int]SMSMessage
}
type SMSAssembly struct {
	mu    sync.Mutex
	parts map[assemblyKey]*assemblyEntry
}

func (a *SMSAssembly) Accept(raw []byte, now time.Time) (*SMSMessage, error) {
	msg, part, e := DecodePDU(raw)
	if e != nil {
		return nil, e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.parts == nil {
		a.parts = map[assemblyKey]*assemblyEntry{}
	}
	for k, v := range a.parts {
		if now.Sub(v.At) >= 300*time.Second {
			delete(a.parts, k)
		}
	}
	if part != nil {
		k := assemblyKey{msg.Sender, part.Reference, part.Total}
		entry := a.parts[k]
		if entry == nil {
			if len(a.parts) >= 64 {
				return nil, errPDU
			}
			entry = &assemblyEntry{now, map[int]SMSMessage{}}
			a.parts[k] = entry
		}
		entry.Items[part.Index] = msg
		if len(entry.Items) != part.Total {
			return nil, nil
		}
		var body strings.Builder
		for i := 1; i <= part.Total; i++ {
			body.WriteString(entry.Items[i].Body)
		}
		msg.Body = body.String()
		msg.Stamp = entry.Items[1].Stamp
		delete(a.parts, k)
	}
	if len(msg.Body) > 6000 {
		return nil, errPDU
	}
	return &msg, nil
}
func receiveSMS(out, errOut io.Writer) error {
	path := "/usr/lib64/libql_sdk.so"
	h, e := digest(path)
	if e != nil {
		return e
	}
	if h != "5896d6f51b0f92246b36887313e5c955c76abf473525c193d3fdf132c40ef519" && h != "97fddda596bbd9ea7108d48e028059fc45c33bf53305e33b46b340d8adb2cf4e" {
		return fail("profile_unavailable")
	}
	lib := openLibrary(path)
	assembly := &SMSAssembly{}
	var mu sync.Mutex
	emit := func(v any) { mu.Lock(); defer mu.Unlock(); _ = json.NewEncoder(out).Encode(v) }
	cb := purego.NewCallback(func(sim int32, p uintptr) {
		if sim != 1 || p == 0 {
			return
		}
		b := nativeBytes(p, 8)
		n := int(int32(binary.LittleEndian.Uint32(b[4:])))
		if n < 1 || n > 256 {
			return
		}
		raw := append([]byte(nil), nativeBytes(p+8, n)...)
		msg, e := assembly.Accept(raw, time.Now())
		clear(raw)
		if e != nil {
			fmt.Fprintln(errOut, "SMS PDU decode rejected")
		} else if msg != nil {
			emit(msg)
		}
	})
	if int32(lib.call("ql_ms_sms_init")) != 0 || int32(lib.call("ql_ms_sms_set_pdu_recv_cb", 1, cb)) != 0 {
		return fail("native_unavailable")
	}
	emit(Object{"ready": true})
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		<-ticker.C
		emit(Object{"alive": true})
	}
}
