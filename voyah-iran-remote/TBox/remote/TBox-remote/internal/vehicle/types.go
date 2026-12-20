// Package vehicle implements the audited OEM recipes as native code.
package vehicle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const Base = "/data/vi-remote"

type Object = map[string]any

func fail(status string) error { return &Failure{Status: status, Reason: status} }

type Failure struct {
	Status string `json:"status"`
	Atom   string `json:"atom,omitempty"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func (e *Failure) Error() string { return e.Status }
func failure(err error) Object {
	if e, ok := err.(*Failure); ok {
		return Object{"status": e.Status, "atom": e.Atom, "code": e.Code, "reason": e.Reason}
	}
	return Object{"status": "failed", "reason": "failed"}
}
func nowMS() int64 { return time.Now().UnixMilli() }
func digest(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), e
}
func readJSON(path string, v any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func writeJSON(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return atomicWrite(path, b, 0600)
}
func atomicWrite(path string, b []byte, mode os.FileMode) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".w-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(mode); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func lockCommand() (*os.File, error) {
	f, e := os.OpenFile(Base+"/vehicle-command.lock", os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return nil, e
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, fail("busy")
	}
	return f, nil
}

type Item struct {
	Signal   string `json:"signal"`
	Relation string `json:"relation"`
	Value    string `json:"value"`
}
type Condition struct {
	Value string `json:"value"`
	Code  string `json:"code"`
	Items []Item `json:"items"`
}
type Frame struct {
	ID       int   `json:"id"`
	Channel  int   `json:"channel"`
	Count    int   `json:"count"`
	Interval int   `json:"interval"`
	Data     []int `json:"data"`
	Mask     []int `json:"mask,omitempty"`
}
type Dynamic struct {
	Name     string  `json:"name"`
	ID       int     `json:"id"`
	Channel  int     `json:"channel"`
	Count    int     `json:"count"`
	Interval int     `json:"interval"`
	Offset   float64 `json:"offset"`
	Factor   float64 `json:"factor"`
	Bits     int     `json:"bits"`
	Start    int     `json:"start"`
}
type Atom struct {
	Unsupported string      `json:"unsupported"`
	Timeout     float64     `json:"timeout"`
	Auth        bool        `json:"auth"`
	Pre         []Condition `json:"pre"`
	Execute     []Condition `json:"execute"`
	Result      []Condition `json:"result"`
	Frames      []Frame     `json:"frames"`
	Dynamic     []Dynamic   `json:"dynamic"`
}
type Step struct {
	Name             string  `json:"name"`
	NameOptional     string  `json:"name_optional,omitempty"`
	OptionalPosition string  `json:"optional_position,omitempty"`
	Cancel           string  `json:"cancel,omitempty"`
	CancelOption     string  `json:"cancel_option,omitempty"`
	OnlyHVACOff      bool    `json:"only_if_hvac_off,omitempty"`
	OnlySignal       string  `json:"only_if_signal,omitempty"`
	OnlyValue        float64 `json:"only_if_value,omitempty"`
}
type Command struct {
	ID          string   `json:"id"`
	Label       string   `json:"label,omitempty"`
	Unsupported string   `json:"unsupported"`
	Parameters  any      `json:"parameters,omitempty"`
	Climate     bool     `json:"climate_parameters,omitempty"`
	Steps       []Step   `json:"steps"`
	RequireZero []string `json:"require_zero,omitempty"`
}
type Profile struct {
	Name     string            `json:"name"`
	Hashes   map[string]string `json:"hashes"`
	Commands []Command         `json:"commands"`
	Atoms    map[string]Atom   `json:"atoms"`
}
type Snapshot struct {
	Source      string             `json:"source,omitempty"`
	LastCANAt   int64              `json:"lastCANAt"`
	ObservedAt  int64              `json:"observedAt"`
	CANMessages int64              `json:"canMessages"`
	Raw         map[string]float64 `json:"raw"`
	RawTimes    map[string]int64   `json:"rawTimes"`
	RawFrames   map[string][]int   `json:"rawFrames,omitempty"`
	FrameTimes  map[string]int64   `json:"frameTimes,omitempty"`
	Values      Object             `json:"values"`
	FieldTimes  map[string]int64   `json:"fieldTimes"`
}
type Request struct {
	Command    string         `json:"command"`
	Parameters map[string]any `json:"parameters"`
	Deadline   int64          `json:"deadline"`
	Action     string         `json:"action"`
	Percent    any            `json:"percent"`
	Enabled    any            `json:"enabled"`
	Start      any            `json:"start"`
	End        any            `json:"end"`
	Settings   Object         `json:"settings"`
	CanID      int            `json:"canID"`
	Data       []int          `json:"data"`
}

func readRequest(r io.Reader) (Request, error) {
	var q Request
	b, e := io.ReadAll(io.LimitReader(r, 4097))
	if e != nil || len(b) > 4096 {
		return q, fail("invalid")
	}
	e = json.Unmarshal(b, &q)
	return q, e
}

var plansJSON string

func Profiles() ([]Profile, error) {
	if e := loadData(); e != nil {
		return nil, e
	}
	var p []Profile
	e := json.Unmarshal([]byte(plansJSON), &p)
	return p, e
}
func profile() (*Profile, error) {
	p, e := Profiles()
	if e != nil {
		return nil, e
	}
	hashes := map[string]string{}
	for _, name := range []string{"control_command.xml", "control_atoms.xml", "can-in.xml"} {
		paths := []string{"/mnt/hirain_conf/app/remotecontrol/", "/mnt/hirain_app/usr/etc/remotecontrol/", "/mnt/hirain_app/etc/remotecontrol/", "/usr/etc/remotecontrol/", "/etc/remotecontrol/"}
		if name == "can-in.xml" {
			paths = []string{"/etc/vns/dbc/", "/mnt/hirain_app/etc/vns/dbc/"}
		}
		for _, prefix := range paths {
			if _, e := os.Stat(prefix + name); e == nil {
				h, e := digest(prefix + name)
				if e != nil {
					return nil, e
				}
				hashes[name] = h
				break
			}
		}
	}
	for _, v := range p {
		match := len(v.Hashes) == len(hashes)
		for k, h := range v.Hashes {
			match = match && hashes[k] == h
		}
		if match {
			return &v, nil
		}
	}
	return nil, fail("profile_unavailable")
}
func readSnapshot() (*Snapshot, error) {
	var s Snapshot
	if e := readJSON(Base+"/snapshot.json", &s); e != nil {
		return nil, fail("data_unavailable")
	}
	age := nowMS() - s.LastCANAt
	if age < 0 || age >= 3000 {
		return nil, &Failure{Status: "data_unavailable", Code: fmt.Sprintf("can_age_ms=%d", age), Reason: "data_unavailable"}
	}
	return &s, nil
}
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		n, e := x.Float64()
		return n, e == nil
	}
	return 0, false
}
func ptrnum(v float64) *float64 { return &v }
func value(s *Snapshot, k string, after int64) *float64 {
	at := s.RawTimes[k]
	v, ok := s.Raw[k]
	age := nowMS() - at
	if !ok || at <= after || age < 0 || age >= 3000 {
		return nil
	}
	return &v
}
