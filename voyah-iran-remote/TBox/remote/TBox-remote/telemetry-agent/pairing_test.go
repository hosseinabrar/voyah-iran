package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/pairing"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func signPairTest(test *testing.T, k *rsa.PrivateKey, purpose string, claims any) string {
	test.Helper()
	b, _ := json.Marshal(claims)
	input := purpose + "." + base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(input))
	sig, e := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, h[:])
	if e != nil {
		test.Fatal(e)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}
func pairingFixture(test *testing.T, s *service) *rsa.PrivateKey {
	test.Helper()
	k, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		test.Fatal(e)
	}
	s.pairingAuthority = &k.PublicKey
	s.store.State.VIN = "L123456789012345A"
	s.store.State.SubscriptionToken = signPairTest(test, k, base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`)), map[string]any{"sub": s.store.State.VIN, "iss": "voyahiran.ir", "aud": "com.abrar.voyahiran", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "remote_access": true})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/pairing/invitation" || r.Header.Get("Authorization") != "Bearer "+s.store.State.RelayToken {
			w.WriteHeader(403)
			return
		}
		var req struct {
			Invitation string
			TboxPublic string
			Expires    int64
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		ticket := signPairTest(test, k, "VI-PAIR-INVITE1", pairing.Claims{VIN: s.store.State.VIN, Vehicle: s.store.State.Vehicle, Invitation: req.Invitation, TBoxPublic: req.TboxPublic, Expires: req.Expires})
		json.NewEncoder(w).Encode(map[string]string{"vin": s.store.State.VIN, "ticket": ticket})
	}))
	test.Cleanup(server.Close)
	s.relay = server.URL
	s.client = server.Client()
	return k
}
func testPairGrant(test *testing.T, s *service, k *rsa.PrivateKey, inv t.Invitation, phone string) string {
	return signPairTest(test, k, "VI-PAIR-GRANT1", pairing.Claims{VIN: s.store.State.VIN, Vehicle: s.store.State.Vehicle, Invitation: inv.ID, TBoxPublic: s.store.State.Public, PhonePublic: phone, Expires: inv.Expires})
}
func TestPairingProofCannotBeSkippedOrMoved(test *testing.T) {
	for _, kind := range []string{"missing", "other-phone", "other-vin", "other-invite", "other-vehicle", "expired", "tampered", "valid"} {
		test.Run(kind, func(test *testing.T) {
			s := sessionFixture(test)
			k := pairingFixture(test, s)
			inv, e := s.store.Invite("third", time.Now())
			if e != nil {
				test.Fatal(e)
			}
			phone, _ := t.GenerateKey()
			pub := t.Encoding.EncodeToString(phone.PublicKey().Bytes())
			c := pairing.Claims{VIN: s.store.State.VIN, Vehicle: s.store.State.Vehicle, Invitation: inv.ID, TBoxPublic: s.store.State.Public, PhonePublic: pub, Expires: inv.Expires}
			switch kind {
			case "other-phone":
				c.PhonePublic = t.Random()
			case "other-vin":
				c.VIN = "L223456789012345A"
			case "other-invite":
				c.Invitation = t.Random()
			case "other-vehicle":
				c.Vehicle = t.Random()
			case "expired":
				c.Expires = time.Now().Unix() - 1
			}
			grant := signPairTest(test, k, "VI-PAIR-GRANT1", c)
			if kind == "missing" {
				grant = ""
			}
			if kind == "tampered" {
				grant = grant[:len(grant)-5] + "AAAAA"
			}
			secret, _ := t.Encoding.DecodeString(inv.Secret)
			q := t.Envelope{Vehicle: s.store.State.Vehicle, Device: inv.ID, ID: t.Random()}
			q, _ = t.Seal(secret, q, "request", map[string]any{"id": q.ID, "sentAt": time.Now().UnixMilli(), "public": pub, "grant": grant})
			out, e := s.handle(q)
			if e != nil {
				test.Fatal(e)
			}
			var result map[string]string
			if e = t.Open(secret, out, "reply", &result); e != nil {
				test.Fatal(e)
			}
			if kind == "valid" {
				if result["status"] != "paired" {
					test.Fatal(result)
				}
				if _, e = s.handle(q); e == nil {
					test.Fatal("replay accepted")
				}
			} else {
				if result["status"] != "pairing_authorization_required" || len(s.store.State.Devices) != 2 {
					test.Fatal(result)
				}
			}
		})
	}
}
