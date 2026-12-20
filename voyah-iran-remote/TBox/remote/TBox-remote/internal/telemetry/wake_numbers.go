package telemetry

import (
	"fmt"
	"strings"
	"unicode"
	"voyah/remote/TBox/remote/TBox-remote/internal/sms"
)

// Only complete phone numbers, never short codes or substring matching.
func WakeNumber(value string) string {
	value = sms.Digits(value)
	var b strings.Builder
	for _, r := range value {
		if unicode.IsSpace(r) || r == '-' || r == '(' || r == ')' {
			continue
		}
		if r != '+' && (r < '0' || r > '9') {
			return ""
		}
		b.WriteRune(r)
	}
	value = b.String()
	if strings.HasPrefix(value, "00") {
		value = "+" + value[2:]
	}
	if len(value) == 11 && strings.HasPrefix(value, "09") {
		value = "+98" + value[1:]
	}
	if len(value) == 12 && strings.HasPrefix(value, "989") {
		value = "+" + value
	}
	if len(value) < 9 || len(value) > 16 || value[0] != '+' || value[1] == '0' {
		return ""
	}
	for _, r := range value[1:] {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if strings.HasPrefix(value, "+98") && (len(value) != 13 || value[3] != '9') {
		return ""
	}
	return value
}
func WakeNumbers(values []string) ([]string, error) {
	if len(values) > 2 {
		return nil, fmt.Errorf("two phone numbers per device")
	}
	out := []string{}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		v := WakeNumber(value)
		if v == "" {
			return nil, fmt.Errorf("invalid phone number")
		}
		duplicate := false
		for _, old := range out {
			if old == v {
				duplicate = true
			}
		}
		if !duplicate {
			out = append(out, v)
		}
	}
	return out, nil
}
