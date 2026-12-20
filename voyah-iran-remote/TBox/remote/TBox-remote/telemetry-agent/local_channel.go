package main

// The local IP is a routing restriction, not an identity. This channel requires
// a per-vehicle secret provisioned over the trusted installer/USB path on BOTH
// devices. There is deliberately no LAN enrollment or plaintext fallback.
import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"time"
)

type localPacket struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}
type localChannel struct {
	boot string
	aead cipher.AEAD
	mu   sync.Mutex
	seen map[string]time.Time
}

func loadLocalChannel(path string) (*localChannel, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("unsafe local credential file")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	key, e := hex.DecodeString(strings.TrimSpace(string(b)))
	if e != nil || len(key) != 32 {
		return nil, fmt.Errorf("invalid local credentials")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	nonce := make([]byte, 32)
	if _, e = rand.Read(nonce); e != nil {
		return nil, e
	}
	return &localChannel{boot: hex.EncodeToString(nonce), aead: a, seen: map[string]time.Time{}}, nil
}
func (c *localChannel) open(p localPacket) ([]byte, error) {
	id, e := hex.DecodeString(p.ID)
	if e != nil || len(id) != 32 {
		return nil, fmt.Errorf("invalid id")
	}
	b, e := base64.RawURLEncoding.DecodeString(p.Data)
	if e != nil || len(b) < 28 {
		return nil, fmt.Errorf("invalid packet")
	}
	raw, e := c.aead.Open(nil, b[:12], b[12:], []byte("VI-HU1|request|"+p.ID))
	if e != nil {
		return nil, e
	}
	var req struct {
		Boot string          `json:"boot"`
		At   int64           `json:"at"`
		Body json.RawMessage `json:"body"`
	}
	if json.Unmarshal(raw, &req) != nil || req.Boot != c.boot || abs(time.Now().UnixMilli()-req.At) > 30000 {
		return nil, fmt.Errorf("expired")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for id, at := range c.seen {
		if now.Sub(at) > time.Minute {
			delete(c.seen, id)
		}
	}
	if _, ok := c.seen[p.ID]; ok {
		return nil, fmt.Errorf("replay")
	}
	if len(c.seen) >= 2048 {
		return nil, fmt.Errorf("busy")
	}
	c.seen[p.ID] = now
	return req.Body, nil
}
func (c *localChannel) seal(id string, status int, body []byte) (localPacket, error) {
	raw, e := json.Marshal(struct {
		Status int    `json:"status"`
		Body   string `json:"body"`
	}{status, string(body)})
	if e != nil {
		return localPacket{}, e
	}
	nonce := make([]byte, 12)
	if _, e = rand.Read(nonce); e != nil {
		return localPacket{}, e
	}
	b := c.aead.Seal(nonce, nonce, raw, []byte("VI-HU1|reply|"+id))
	return localPacket{id, base64.RawURLEncoding.EncodeToString(b)}, nil
}
func (s *service) authenticatedLocal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.localChannel == nil {
		http.Error(w, "local credentials unavailable", 503)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	var p localPacket
	if json.NewDecoder(io.LimitReader(r.Body, 24000)).Decode(&p) != nil {
		http.Error(w, "invalid packet", 400)
		return
	}
	raw, e := s.localChannel.open(p)
	if e != nil {
		http.Error(w, "unauthorized", 401)
		return
	}
	clone := r.Clone(r.Context())
	clone.Body = io.NopCloser(bytes.NewReader(raw))
	recorder := httptest.NewRecorder()
	s.local(recorder, clone)
	reply, e := s.localChannel.seal(p.ID, recorder.Code, recorder.Body.Bytes())
	if e != nil {
		http.Error(w, "failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reply)
}

// A public boot nonce prevents captured authenticated requests surviving a
// service restart. It is NOT a trust anchor; the pre-provisioned key is.
func (s *service) localChallenge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.localChannel == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"boot": s.localChannel.boot})
}
