package vehicle

import (
	"encoding/binary"
	"errors"
	"time"
)

// No key/challenge/answer is logged or persisted. Buffers cleared after use.
func AuthResponse(key, challenge []byte) ([]byte, error) {
	if len(key) != 16 || len(challenge) != 8 {
		return nil, errors.New("invalid_auth_size")
	}
	var k [4]uint32
	defer clear(k[:])
	for i := range k {
		k[i] = binary.BigEndian.Uint32(key[i*4:])
	}
	y, z := binary.BigEndian.Uint32(challenge), binary.BigEndian.Uint32(challenge[4:])
	var sum uint32
	for i := 0; i < 32; i++ {
		y += (((z << 4) ^ (z >> 5)) + z) ^ (sum + k[sum&3])
		sum += 0x9e3779b9
		z += (((y << 4) ^ (y >> 5)) + y) ^ (sum + k[(sum>>11)&3])
	}
	out := make([]byte, 8)
	binary.BigEndian.PutUint32(out, y)
	binary.BigEndian.PutUint32(out[4:], z)
	out[0] = 0
	out[1] = 0
	return out, nil
}
func validBytes(v []byte, n int) bool {
	if len(v) != n {
		return false
	}
	zero, ones := true, true
	for _, b := range v {
		zero = zero && b == 0
		ones = ones && b == 255
	}
	return !zero && !ones
}

type AuthTransport struct {
	ReadKey       func(time.Time) ([]byte, error)
	ReadChallenge func() ([]byte, error)
	Send          func(int, []byte) bool
	Now           func() time.Time
	Sleep         func(time.Duration)
	Last          []byte
}

func (t *AuthTransport) Transmit(frames []Frame, auth bool, deadline time.Time) error {
	for _, f := range frames {
		if (f.ID != 0x58 && f.ID != 0xa8) || f.Channel != 1 || len(f.Data) != 8 {
			return errors.New("unsupported_x_frame")
		}
		for _, b := range f.Data {
			if b < 0 || b > 255 {
				return errors.New("unsupported_x_frame")
			}
		}
		if f.Count != 3 || f.Interval != 2 {
			return errors.New("unsupported_x_timing")
		}
	}
	if !t.Now().Add(2500 * time.Millisecond).Before(deadline) {
		return errors.New("auth_deadline")
	}
	var key []byte
	defer func() { clear(key) }()
	if auth {
		var e error
		key, e = t.ReadKey(deadline)
		if e != nil || !validBytes(key, 16) {
			return errors.New("device_key_unavailable")
		}
	}
	for _, f := range frames {
		if !t.Now().Add(2500 * time.Millisecond).Before(deadline) {
			return errors.New("auth_deadline")
		}
		var before []byte
		if auth {
			before, _ = t.ReadChallenge()
		}
		payload := make([]byte, 8)
		for i, v := range f.Data {
			payload[i] = byte(v)
		}
		if !t.Send(f.ID, payload) {
			return errors.New("request_rejected")
		}
		if !auth {
			continue
		}
		until := t.Now().Add(2 * time.Second)
		if d := deadline.Add(-250 * time.Millisecond); d.Before(until) {
			until = d
		}
		var challenge []byte
		for t.Now().Before(until) {
			candidate, _ := t.ReadChallenge()
			if validBytes(candidate, 8) && string(candidate) != string(before) && string(candidate) != string(t.Last) {
				challenge = candidate
				break
			}
			t.Sleep(50 * time.Millisecond)
		}
		if challenge == nil {
			return errors.New("fresh_challenge_timeout")
		}
		clear(t.Last)
		t.Last = append([]byte(nil), challenge...)
		answer, e := AuthResponse(key, challenge)
		if e != nil {
			return e
		}
		if !t.Now().Before(deadline.Add(-100 * time.Millisecond)) {
			clear(answer)
			return errors.New("auth_deadline")
		}
		ok := t.Send(0x48, answer)
		clear(answer)
		if !ok {
			return errors.New("response_rejected")
		}
	}
	return nil
}
