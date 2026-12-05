package vehicle

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"
	"time"
)

func equivalent(a, b any) bool {
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	var x, y any
	_ = json.Unmarshal(aa, &x)
	_ = json.Unmarshal(bb, &y)
	return reflect.DeepEqual(x, y)
}
func TestPythonParity(t *testing.T) {
	out, e := exec.Command("python3", "../../TBox/TBox-remote/native/native_vectors.py").Output()
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		Auth []struct {
			Key       string `json:"key"`
			Challenge string `json:"challenge"`
			Answer    string `json:"answer"`
		} `json:"auth"`
		Frames []struct {
			Profile  string             `json:"profile"`
			Atom     string             `json:"atom"`
			Params   map[string]float64 `json:"params"`
			Snapshot Snapshot           `json:"snapshot"`
			Out      []Frame            `json:"out"`
			Error    bool               `json:"error"`
		} `json:"frames"`
		Climate []struct {
			Profile string          `json:"profile"`
			ID      string          `json:"id"`
			Params  map[string]any  `json:"params"`
			Out     json.RawMessage `json:"out"`
		} `json:"climate"`
		Match []struct {
			Condition Condition `json:"condition"`
			Snapshot  Snapshot  `json:"snapshot"`
			Out       *bool     `json:"out"`
		} `json:"match"`
		Schedule []struct {
			Request  Request `json:"request"`
			Preserve bool    `json:"preserve"`
			Error    bool    `json:"error"`
			Out      struct {
				Changes  [][]any `json:"changes"`
				Expected Object  `json:"expected"`
			} `json:"out"`
		} `json:"schedule"`
		PDU []struct {
			Raw   string `json:"raw"`
			Error bool   `json:"error"`
			Out   struct {
				Sender string `json:"sender"`
				Body   string `json:"body"`
				Stamp  string `json:"stamp"`
				Part   []int  `json:"part"`
			} `json:"out"`
		} `json:"pdu"`
		Public []struct {
			Snapshot Snapshot         `json:"snapshot"`
			Values   Object           `json:"values"`
			Times    map[string]int64 `json:"times"`
		} `json:"public"`
	}

	if e = json.Unmarshal(out, &v); e != nil {
		t.Fatal(e)
	}
	if len(v.Auth) != 100 || len(v.Frames) < 2000 || len(v.Climate) < 4000 || len(v.Match) < 9000 || len(v.PDU) < 300 {
		t.Fatal("incomplete differential fixtures")
	}
	plans, e := Profiles()
	if e != nil {
		t.Fatal(e)
	}
	ps := map[string]*Profile{}
	for i := range plans {
		ps[plans[i].Name] = &plans[i]
	}
	t.Run("challenge", func(t *testing.T) {
		for _, v := range v.Auth {
			k, _ := hex.DecodeString(v.Key)
			c, _ := hex.DecodeString(v.Challenge)
			got, e := AuthResponse(k, c)
			if e != nil || hex.EncodeToString(got) != v.Answer {
				t.Fatal("auth mismatch")
			}
		}
	})
	t.Run("frames", func(t *testing.T) {
		for _, v := range v.Frames {
			v.Snapshot.FrameTimes["126"] = nowMS()
			got, e := Frames(ps[v.Profile].Atoms[v.Atom], v.Params, &v.Snapshot)
			if (e != nil) != v.Error || e == nil && !equivalent(got, v.Out) {
				t.Fatalf("%s %s: %v got=%v want=%v", v.Profile, v.Atom, e, got, v.Out)
			}
		}
	})
	t.Run("climate", func(t *testing.T) {
		for _, v := range v.Climate {
			got := Climate(ps[v.Profile], v.ID, v.Params)
			var want any
			_ = json.Unmarshal(v.Out, &want)
			var actual any
			if got != nil {
				m := Object{"id": got.ID, "climate_parameters": got.Climate, "steps": got.Steps}
				if len(got.RequireZero) > 0 {
					m["require_zero"] = got.RequireZero
				}
				b, _ := json.Marshal(m)
				_ = json.Unmarshal(b, &actual)
				for _, step := range actual.(map[string]any)["steps"].([]any) {
					s := step.(map[string]any)
					if _, ok := s["only_if_signal"]; ok {
						if _, ok := s["only_if_value"]; !ok {
							s["only_if_value"] = float64(0)
						}
					}
				}
			}
			if !equivalent(actual, want) {
				t.Fatalf("%s %s %v got=%v want=%v", v.Profile, v.ID, v.Params, actual, want)
			}
		}
	})
	t.Run("conditions", func(t *testing.T) {
		for _, v := range v.Match {
			for k := range v.Snapshot.RawTimes {
				v.Snapshot.RawTimes[k] = nowMS()
			}
			got := Match(v.Condition, &v.Snapshot, 0)
			if !reflect.DeepEqual(got, v.Out) {
				t.Fatalf("condition mismatch %+v", v.Condition)
			}
		}
	})
	t.Run("schedule", func(t *testing.T) {
		for _, v := range v.Schedule {
			changes, want, e := SchedulePlan(v.Request, v.Preserve)
			if (e != nil) != v.Error {
				t.Fatalf("schedule validation %v %v", v.Request, e)
			}
			if e != nil {
				continue
			}
			var pairs [][]any
			for _, c := range changes {
				pairs = append(pairs, []any{c.Name, c.Value})
			}
			if !equivalent(pairs, v.Out.Changes) || !equivalent(want, v.Out.Expected) {
				t.Fatalf("schedule mismatch %v", v.Request)
			}
		}
	})
	t.Run("messages", func(t *testing.T) {
		for _, v := range v.PDU {
			raw, _ := hex.DecodeString(v.Raw)
			msg, part, e := DecodePDU(raw)
			if (e != nil) != v.Error {
				t.Fatalf("PDU rejection mismatch %x %v", raw, e)
			}
			if e != nil {
				continue
			}
			var p []int
			if part != nil {
				p = []int{part.Reference, part.Total, part.Index}
			}
			if msg.Sender != v.Out.Sender || msg.Body != v.Out.Body || msg.Stamp != v.Out.Stamp || !reflect.DeepEqual(p, v.Out.Part) {
				t.Fatalf("PDU decode mismatch %v %+v", msg, v.Out)
			}
		}
	})
	t.Run("telemetry", func(t *testing.T) {
		for _, v := range v.Public {
			normalizeX(&v.Snapshot)
			if !equivalent(v.Snapshot.Values, v.Values) || !equivalent(v.Snapshot.FieldTimes, v.Times) {
				a, _ := json.Marshal(v.Snapshot.Values)
				b, _ := json.Marshal(v.Values)
				t.Fatalf("normalization\ngot %s\nwant %s", a, b)
			}
		}
	})
	t.Logf("compared %d auth, %d frame recipes, %d climate recipes, %d conditions, %d schedule, %d PDU, %d snapshots", len(v.Auth), len(v.Frames), len(v.Climate), len(v.Match), len(v.Schedule), len(v.PDU), len(v.Public))
}
func TestTransportBatchAndReplay(t *testing.T) {
	now := time.Now()
	sends := 0
	challengeReads := 0
	key := bytes.Repeat([]byte{7}, 16)
	tr := AuthTransport{Now: func() time.Time { return now }, Sleep: func(d time.Duration) { now = now.Add(d) }, ReadKey: func(time.Time) ([]byte, error) { return append([]byte(nil), key...), nil }, ReadChallenge: func() ([]byte, error) {
		challengeReads++
		if challengeReads == 1 {
			return bytes.Repeat([]byte{1}, 8), nil
		}
		return bytes.Repeat([]byte{2}, 8), nil
	}, Send: func(int, []byte) bool { sends++; return true }}
	f := Frame{ID: 0x58, Channel: 1, Count: 3, Interval: 2, Data: make([]int, 8)}
	bad := f
	bad.ID = 0x99
	if e := tr.Transmit([]Frame{f, bad}, true, now.Add(10*time.Second)); e == nil || sends != 0 {
		t.Fatal("invalid batch sent")
	}
	if e := tr.Transmit([]Frame{f}, true, now.Add(10*time.Second)); e != nil || sends != 2 {
		t.Fatalf("valid exchange %v", e)
	}
	if e := tr.Transmit([]Frame{f}, true, now.Add(10*time.Second)); e == nil || e.Error() != "fresh_challenge_timeout" || sends != 3 {
		t.Fatalf("challenge replay %v %d", e, sends)
	}
}
