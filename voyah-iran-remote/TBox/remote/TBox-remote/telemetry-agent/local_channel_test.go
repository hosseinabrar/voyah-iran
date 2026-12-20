package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testChannel(t *testing.T) *localChannel {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key")
	os.WriteFile(path, []byte(strings.Repeat("12", 32)), 0600)
	c, e := loadLocalChannel(path)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func localRequest(c *localChannel, at int64) localPacket {
	id := strings.Repeat("34", 32)
	nonce := make([]byte, 12)
	rand.Read(nonce)
	raw, _ := json.Marshal(map[string]any{"at": at, "boot": c.boot, "body": map[string]string{"action": "list"}})
	b := c.aead.Seal(nonce, nonce, raw, []byte("VI-HU1|request|"+id))
	return localPacket{id, base64.RawURLEncoding.EncodeToString(b)}
}
func TestLocalAuthenticatedReplayTamperFreshness(t *testing.T) {
	c := testChannel(t)
	p := localRequest(c, time.Now().UnixMilli())
	if _, e := c.open(p); e != nil {
		t.Fatal(e)
	}
	if _, e := c.open(p); e == nil {
		t.Fatal("replay")
	}
	c = testChannel(t)
	if _, e := c.open(p); e == nil {
		t.Fatal("request replayed across restart")
	}
	p = localRequest(c, time.Now().UnixMilli())
	bad := p
	bad.ID = strings.Repeat("56", 32)
	if _, e := c.open(bad); e == nil {
		t.Fatal("identity not bound")
	}
	bad = p
	raw, _ := base64.RawURLEncoding.DecodeString(bad.Data)
	raw[len(raw)-1] ^= 1
	bad.Data = base64.RawURLEncoding.EncodeToString(raw)
	if _, e := c.open(bad); e == nil {
		t.Fatal("tamper")
	}
	if _, e := c.open(localRequest(c, time.Now().Add(-time.Minute).UnixMilli())); e == nil {
		t.Fatal("stale")
	}
	if _, e := c.open(localRequest(c, time.Now().Add(time.Minute).UnixMilli())); e == nil {
		t.Fatal("future")
	}
	reply, e := c.seal(p.ID, 200, []byte("[]"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.open(reply); e == nil {
		t.Fatal("reflection")
	}
}
func TestLocalNoPlaintextOrMissingKeyFallback(t *testing.T) {
	for _, c := range []*localChannel{nil, testChannel(t)} {
		s := service{localChannel: c}
		r := httptest.NewRequest("POST", "/local", strings.NewReader(`{"action":"list"}`))
		w := httptest.NewRecorder()
		s.authenticatedLocal(w, r)
		if w.Code == 200 {
			t.Fatal("unauthenticated list accepted")
		}
	}
}

func TestLocalCredentialsRejectPublicFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	if e := os.WriteFile(path, []byte(strings.Repeat("12", 32)), 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := loadLocalChannel(path); e == nil {
		t.Fatal("world-readable credential accepted")
	}
}
