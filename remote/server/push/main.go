// One-way Web Push service. The invitation pilot is isolated from departure alerts.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"voyah/remote/internal/departure"

	"encoding/json"
	"fmt"
	push "github.com/SherClockHolmes/webpush-go"
	"log"
	"math/big"
	"net/http"

	"os"
	"strings"
	"sync"
	"time"
)

const origin = "https://remote.voyah-iran.ir"

type keys struct{ Private, Public string }
type registration struct {
	Label        string
	Subscription push.Subscription
}
type invitation struct {
	Hash  [32]byte
	Until int64
}

var lock sync.Mutex

func save(path string, x any) error {
	b, e := json.Marshal(x)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".new", b, 0600); e != nil {
		return e
	}
	return os.Rename(path+".new", path)
}
func read(path string, x any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, x)
}
func valid(s push.Subscription) bool { return departure.Valid(s) }
func send(k keys, r registration) error {
	if !valid(r.Subscription) {
		return fmt.Errorf("invalid subscription")
	}
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := push.SendNotification([]byte(`{"type":"test"}`), &r.Subscription, &push.Options{HTTPClient: client, Subscriber: origin, VAPIDPublicKey: k.Public, VAPIDPrivateKey: k.Private, TTL: 120, Urgency: push.UrgencyHigh})
	if e != nil {
		return fmt.Errorf("push transport failed")
	}
	defer res.Body.Close()
	log.Printf("test provider status=%d", res.StatusCode)
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("provider rejected test: %d", res.StatusCode)
	}
	return nil
}
func handler(k keys, dispatch func(registration)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/push/map", mapHandler)
	mux.HandleFunc("POST /v2/push/departure", departureHandler(k))
	mux.HandleFunc("GET /v2/push/key", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, k.Public)
	})
	mux.HandleFunc("POST /v2/push/register", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var in struct {
			Code, Label  string
			Subscription push.Subscription
		}
		if r.Header.Get("Origin") != origin || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in) != nil || len(in.Code) != 12 || len(in.Label) != 43 || !valid(in.Subscription) {
			w.WriteHeader(400)
			return
		}
		lock.Lock()
		defer lock.Unlock()
		var invite invitation
		hash := sha256.Sum256([]byte(in.Code))
		if read("invite.json", &invite) != nil || invite.Until <= time.Now().Unix() || subtle.ConstantTimeCompare(hash[:], invite.Hash[:]) != 1 {
			w.WriteHeader(403)
			return
		}
		record := registration{in.Label, in.Subscription}
		if save("pilot.json", record) != nil || os.Remove("invite.json") != nil {
			w.WriteHeader(500)
			return
		}
		dispatch(record)
		w.WriteHeader(202)
	})
	return mux
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "invite" {
		n, e := rand.Int(rand.Reader, big.NewInt(1000000000000))
		if e != nil {
			log.Fatal(e)
		}
		code := fmt.Sprintf("%012d", n)
		if e = save("invite.json", invitation{sha256.Sum256([]byte(code)), time.Now().Add(time.Hour).Unix()}); e != nil {
			log.Fatal(e)
		}
		fmt.Println(code)
		return
	}
	var k keys
	if e := read("keys.json", &k); os.IsNotExist(e) {
		k.Private, k.Public, e = push.GenerateVAPIDKeys()
		if e != nil {
			log.Fatal(e)
		}
		if e = save("keys.json", k); e != nil {
			log.Fatal(e)
		}
	} else if e != nil || strings.TrimSpace(k.Private) == "" || k.Public == "" {
		log.Fatal("invalid keys")
	}
	if len(os.Args) == 2 && os.Args[1] == "test" {
		var r registration
		if e := read("pilot.json", &r); e != nil {
			log.Fatal(e)
		}
		if e := send(k, r); e != nil {
			log.Fatal(e)
		}
		return
	}
	srv := http.Server{Addr: "127.0.0.1:18781", ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, Handler: handler(k, func(r registration) {
		log.Print("pilot registered")
		time.AfterFunc(12*time.Second, func() {
			if err := send(k, r); err != nil {
				log.Print(err)
			}
		})
	})}
	log.Fatal(srv.ListenAndServe())
}
