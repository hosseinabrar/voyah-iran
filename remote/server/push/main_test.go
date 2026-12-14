package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	push "github.com/SherClockHolmes/webpush-go"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInvitation(t *testing.T) {
	t.Chdir(t.TempDir())
	_, pub, e := push.GenerateVAPIDKeys()
	if e != nil {
		t.Fatal(e)
	}
	var sub push.Subscription
	sub.Keys.P256dh = pub
	sub.Keys.Auth = base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	code := "123456789012"
	if e = save("invite.json", invitation{sha256.Sum256([]byte(code)), time.Now().Unix() + 60}); e != nil {
		t.Fatal(e)
	}
	sent := 0
	h := handler(keys{}, func(r registration) { sent++ })
	post := func(host, pin string) int {
		sub.Endpoint = "https://" + host + "/abc"
		b, _ := json.Marshal(map[string]any{"subscription": sub, "code": pin, "label": strings.Repeat("x", 43)})
		r := httptest.NewRequest("POST", "/v2/push/register", strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if post("127.0.0.1", code) != 400 || post("web.push.apple.com", "000000000000") != 403 || post("web.push.apple.com", code) != 202 || post("web.push.apple.com", code) != 403 || sent != 1 {
		t.Fatal("invitation validation failed")
	}
}
