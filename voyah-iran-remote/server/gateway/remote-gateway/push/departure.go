package push

import (
	"crypto/sha256"
	"encoding/json"
	push "github.com/SherClockHolmes/webpush-go"
	"net/http"
	"strings"
	"sync"
	"time"
	a "voyah/remote/server/gateway/remote-gateway/internal/departure"
	"voyah/remote/server/gateway/remote-gateway/internal/pairing"
)

type limit struct {
	until int64
	count int
}

func departureHandler(k keys) http.HandlerFunc {
	var mu sync.Mutex
	limits := map[[32]byte]limit{}
	key := pairing.Authority()
	client := &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		now := time.Now()
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || len(token) > 8192 {
			w.WriteHeader(401)
			return
		}
		vin, e := pairing.Subscription(key, token, now)
		if e != nil {
			w.WriteHeader(401)
			return
		}
		var v a.Event
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&v) != nil || !a.Valid(v.Subscription) || len(v.ID) != 43 || v.Message() == "" {
			w.WriteHeader(400)
			return
		}
		// Only short-lived hashes for deduplication and quota. Never log the destination.
		quota := sha256.Sum256([]byte(vin))
		id := sha256.Sum256([]byte(vin + v.ID))
		mu.Lock()
		for h, x := range limits {
			if x.until <= now.Unix() {
				delete(limits, h)
			}
		}
		if x, seen := limits[id]; seen {
			mu.Unlock()
			if x.count == 1 {
				w.WriteHeader(204)
			} else {
				w.WriteHeader(503)
			}
			return
		}
		x := limits[quota]
		if x.count >= 24 || len(limits) > 10000 {
			mu.Unlock()
			w.WriteHeader(429)
			return
		}
		if x.count == 0 {
			x.until = now.Unix() + 60
		}
		x.count++
		limits[quota] = x
		limits[id] = limit{now.Unix() + 600, 0}
		mu.Unlock()
		data, _ := json.Marshal(map[string]string{"type": "departure", "text": v.Message(), "id": v.ID})
		ttl := 120
		if a.MandatoryNotice(v.Mask) {
			ttl = 86400
		}
		res, err := push.SendNotificationWithContext(r.Context(), data, &v.Subscription, &push.Options{HTTPClient: client, Subscriber: origin, VAPIDPublicKey: k.Public, VAPIDPrivateKey: k.Private, TTL: ttl, Urgency: push.UrgencyHigh})
		status := 503
		if err == nil {
			res.Body.Close()
			if res.StatusCode/100 == 2 {
				status = 204
			} else if res.StatusCode == 410 || res.StatusCode == 404 {
				status = 410
			}
		}
		mu.Lock()
		if status == 204 {
			limits[id] = limit{now.Unix() + 600, 1}
		} else {
			delete(limits, id)
		}
		mu.Unlock()
		w.WriteHeader(status)
	}
}
