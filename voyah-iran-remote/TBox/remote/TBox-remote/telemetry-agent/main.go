package main

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/departure"
	"voyah/remote/TBox/remote/TBox-remote/internal/hardening"
	"voyah/remote/TBox/remote/TBox-remote/internal/pairing"
	"voyah/remote/TBox/remote/TBox-remote/internal/release"
	"voyah/remote/TBox/remote/TBox-remote/internal/sms"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

type service struct {
	departureProgress             atomic.Int64 // count of completed notification scheduler ticks
	guardNext                     time.Time    // protected by store.Mu
	route                         routeRequest
	pairingAuthority              *rsa.PublicKey
	localChannel                  *localChannel
	presenceGuard                 bool
	integrityGuard                bool
	presence                      presenceRuntime
	ownerGuard                    bool
	ownerNotice                   ownerNotice
	smsWake                       smsWakeWindow
	locationWake                  smsWakeWindow
	smsSessionGuard               bool
	smsLocation                   smsLocationRequests
	controls                      controlState
	commandMu                     sync.Mutex
	security                      securityService
	messages                      *sms.Store
	smsSend                       func(context.Context, string, string) error
	ctx                           context.Context
	wake                          func()
	nativeRun                     func(context.Context, []byte) ([]byte, error)
	store                         *t.Store
	snapshotPath, relay, headunit string
	client                        *http.Client
}

func (s *service) snapshot() *t.Snapshot {
	b, e := os.ReadFile(s.snapshotPath)
	if e != nil {
		return nil
	}
	var v t.Snapshot
	if json.Unmarshal(b, &v) != nil || v.ObservedAt <= 0 || v.ObservedAt > time.Now().Add(5*time.Second).UnixMilli() {
		return nil
	}
	return &v
}
func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
func (s *service) handle(q t.Envelope) (t.Envelope, error) {
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	st := &s.store.State
	now := time.Now()
	if q.Vehicle != st.Vehicle || len(q.ID) != 43 {
		return q, fmt.Errorf("invalid route")
	}
	for _, i := range st.Invitations {
		if i.ID == q.Device && i.Expires > now.Unix() {
			key, _ := t.Encoding.DecodeString(i.Secret)
			var req struct {
				ID       string             `json:"id"`
				Public   string             `json:"public"`
				Grant    string             `json:"grant"`
				Push     departure.Settings `json:"push"`
				Platform string             `json:"platform"`
				SentAt   int64              `json:"sentAt"`
			}
			if e := t.Open(key, q, "request", &req); e != nil {
				return q, e
			}
			if req.ID != q.ID || abs(now.UnixMilli()-req.SentAt) > 15000 {
				return q, fmt.Errorf("expired")
			}
			if e := pairing.Verify(s.pairAuthority(), req.Grant, "VI-PAIR-GRANT1", pairing.Claims{VIN: st.VIN, Vehicle: st.Vehicle, Invitation: i.ID, TBoxPublic: st.Public, PhonePublic: req.Public, Expires: i.Expires}, now); e != nil {
				return t.Seal(key, q, "reply", map[string]string{"status": "pairing_authorization_required", "id": q.ID})
			}
			d, e := s.store.PairWithPlatform(i.ID, i.Secret, req.Public, req.Platform, now, req.Push)
			if e != nil {
				return t.Seal(key, q, "reply", map[string]string{"status": e.Error(), "id": q.ID})
			}
			return t.Seal(key, q, "reply", map[string]string{"status": "paired", "device": d.ID, "name": d.Name, "id": q.ID})
		}
	}
	if s.smsSessionGuard && !s.smsSessionAllowsLocked(q.Device, now) {
		return q, fmt.Errorf("SMS session required")
	}
	for _, d := range st.Devices {
		if d.ID != q.Device {
			continue
		}
		key, e := t.Encoding.DecodeString(d.Key)
		if e != nil {
			return q, e
		}
		var req t.Request
		if e = t.Open(key, q, "request", &req); e != nil {
			return q, e
		}
		if req.ID != q.ID || abs(now.UnixMilli()-req.SentAt) > 15000 {
			return q, fmt.Errorf("expired")
		}
		if _, ok := st.Seen[q.ID]; ok {
			return q, fmt.Errorf("replay")
		}
		for id, at := range st.Seen {
			if now.UnixMilli()-at > 60000 {
				delete(st.Seen, id)
			}
		}
		st.Seen[q.ID] = now.UnixMilli()
		if e = s.store.Save(); e != nil {
			return q, e
		}
		reply := t.Reply{ID: q.ID, Status: "ok"}
		if !d.Active(now) {
			reply.Status = "device_expired"
		} else if !s.store.Allowed(now) {
			reply.Status = "subscription_expired"
		} else if !s.presenceAllowed(now) {
			reply.Status = "headunit_unavailable"
		} else if !s.remoteAllowed(now) {
			reply.Status = "owner_notice_required"
		} else if req.Kind == "navigation" {
			s.phoneRoute(d.ID, req, &reply, now)
		} else if req.Kind == "alerts" {
			s.alertSettings(d, req, &reply)
		} else if req.Kind == "snapshot" {
			reply.Snapshot = s.pageSnapshot(req.Page)
			if req.Page == "battery" {
				batteryCapabilities(reply.Snapshot)
			}
			if reply.Snapshot == nil {
				reply.Status = "data_unavailable"
			}
		} else if req.Kind == "security" && req.Action == "set-guard" {
			reply.Status, reply.Security = s.setGuard(d, req, now)
		} else if req.Kind == "security" {
			if req.Action == "state" {
				s.keepAwake()
			}

			reply.Status, reply.Security = s.security.execute(d.ID, req)
			if req.Action == "state" && reply.Security != nil {
				reply.Security["guard"] = guardView(st.Departure.Phones[d.ID].Guard)
			}
		} else if req.Kind == "sms" {
			reply.Status, reply.SMS = s.executeSMS(req)
		} else if req.Kind == "vehicle-command" {
			reply.Status, reply.Control = s.executeControl(d.ID, req)
		} else if req.Kind == "battery-command" {
			reply.Status = s.executeBattery(req)
			if reply.Status == "confirmed" {
				reply.Snapshot = s.pageSnapshot("battery")
				batteryCapabilities(reply.Snapshot)
			}
		} else if req.Kind != "ping" {
			reply.Status = "unsupported"
		}
		reply.WakeRemainingMS = s.smsWakeRemainingLocked(time.Now())
		if s.smsSessionGuard && !s.smsSessionAllowsLocked(q.Device, time.Now()) {
			return q, fmt.Errorf("SMS session ended")
		}
		out, err := t.Seal(key, q, "reply", reply)
		if err == nil && (reply.Status == "ok" || reply.Status == "confirmed" || reply.Status == "accepted") {
			err = s.store.RecordAccess(d.ID, time.Now())
		}
		return out, err
	}
	return q, fmt.Errorf("unpaired")
}
func (s *service) local(w http.ResponseWriter, r *http.Request) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if host != s.headunit && host != "127.0.0.1" {
		http.Error(w, "forbidden", 403)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Query().Has("security") {
		// A headunit must never supply vehicle position or complete a camera job.
		http.Error(w, "unsupported", http.StatusNotFound)
		return
	}
	var req struct {
		Action            string   `json:"action"`
		SubscriptionToken string   `json:"subscriptionToken"`
		Name              string   `json:"name"`
		ID                string   `json:"id"`
		Challenge         string   `json:"challenge"`
		Digest            string   `json:"digest"`
		PublicKey         string   `json:"publicKey"`
		Signature         string   `json:"signature"`
		Visible           bool     `json:"visible"`
		WakeNumbers       []string `json:"wakeNumbers"`
		RemoteAccess      bool     `json:"remoteAccess"`
		Expires           int64    `json:"expires"`
		MinimumVersion    int      `json:"minimumVersion"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	st := &s.store.State
	if req.Action == "installation-info" {
		json.NewEncoder(w).Encode(map[string]any{"installed": true, "versionCode": release.Current.Code, "versionName": release.Current.Name, "complete": applicationIntactFresh()})
		return
	}
	if req.Action == "presence-minimum" {
		if req.MinimumVersion < 1 || req.MinimumVersion > 1000000000 {
			http.Error(w, "invalid version", 400)
			return
		}
		previous := st.Presence.MinimumVersion
		if req.MinimumVersion > previous {
			st.Presence.MinimumVersion = req.MinimumVersion
		}
		if err := s.store.Save(); err != nil {
			st.Presence.MinimumVersion = previous
			http.Error(w, "save failed", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		return
	}
	if req.Action == "presence-challenge" {
		result, err := s.presenceChallenge(req.PublicKey, time.Now())
		if err != nil {
			http.Error(w, "presence unavailable", 409)
			return
		}
		json.NewEncoder(w).Encode(result)
		return
	}
	if req.Action == "presence-proof" {
		if err := s.presenceProof(req.Challenge, req.Signature, time.Now()); err != nil {
			http.Error(w, "presence rejected", 403)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		return
	}
	if req.Action == "entitlement" {
		if req.SubscriptionToken != "" {
			vin, e := pairing.Subscription(s.pairAuthority(), req.SubscriptionToken, time.Now())
			if e != nil || (st.VIN != "" && st.VIN != vin) {
				http.Error(w, "vehicle_identity_mismatch", 403)
				return
			}
			st.VIN = vin
			st.SubscriptionToken = req.SubscriptionToken
		}

		st.RemoteAccess = req.RemoteAccess
		if !req.RemoteAccess {
			s.security.revoke("")
		}
		st.Expires = req.Expires
		if e := s.store.Save(); e != nil {
			http.Error(w, "save failed", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		return
	}
	if !s.store.Allowed(time.Now()) {
		http.Error(w, "subscription_expired", 403)
		return
	}
	switch req.Action {
	case "navigation-next", "navigation-ack":
		json.NewEncoder(w).Encode(s.localRoute(req.Action, req.ID, req.Name, time.Now()))
	case "management-check":
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "edit", "wake-numbers":
		if req.Action == "edit" && (len([]rune(req.Name)) < 1 || len([]rune(req.Name)) > 40) {
			http.Error(w, "invalid name", 400)
			return
		}
		numbers, err := t.WakeNumbers(req.WakeNumbers)
		if err != nil {
			http.Error(w, "invalid wake numbers", 400)
			return
		}
		for n, device := range st.Devices {
			if device.ID != req.ID {
				continue
			}
			name := device.Name
			if req.Action == "edit" {
				name = req.Name
			}
			if err := s.store.EditWakeNumbers(n, name, numbers, time.Now()); err != nil {
				http.Error(w, "save failed", 500)
				return
			}
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			return
		}
		http.Error(w, "not found", 404)
	case "renew":
		if err := s.store.RenewDevice(req.ID, time.Now()); err != nil {
			http.Error(w, "renew failed", 409)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "notice-renew", "notice-revoke", "notice-dismiss":
		now := time.Now()
		s.updateNotice(now)
		n := &s.ownerNotice
		if !n.reminder || req.Challenge != n.challenge || req.Digest != n.digest || n.lastBeat.IsZero() || now.Sub(n.lastBeat) > time.Second || !n.ready {
			http.Error(w, "notice changed", 409)
			return
		}
		if req.Action == "notice-dismiss" {
			n.closed = true
			n.approved = true
			n.failures = 0
			s.saveNoticeHistory()
			if n.persistFailed {
				http.Error(w, "save failed", 500)
				return
			}
		} else if req.Action == "notice-renew" {
			if err := s.store.RenewDevice(req.ID, now); err != nil {
				http.Error(w, "renew failed", 409)
				return
			}
		} else {
			for i, d := range st.Devices {
				if d.ID == req.ID {
					previous := append([]t.Device(nil), st.Devices...)
					st.Devices = append(st.Devices[:i], st.Devices[i+1:]...)
					if err := s.store.Save(); err != nil {
						st.Devices = previous
						http.Error(w, "save failed", 500)
						return
					}
					s.security.revoke(req.ID)
					break
				}
			}
		}
		json.NewEncoder(w).Encode(s.noticeState(now))
	case "notice-state":
		json.NewEncoder(w).Encode(s.noticeState(time.Now()))
	case "notice-beat":
		approved := s.noticeBeat(req.Challenge, req.Digest, req.Visible, time.Now())
		json.NewEncoder(w).Encode(map[string]bool{"approved": approved})
	case "list":
		out := []t.Device{}
		for _, d := range st.Devices {
			d.Key = ""
			out = append(out, d)
		}
		json.NewEncoder(w).Encode(out)
	case "invite":
		if len([]rune(req.Name)) < 1 || len([]rune(req.Name)) > 40 {
			http.Error(w, "invalid name", 400)
			return
		}
		i, e := s.store.InviteWithNumbers(req.Name, req.WakeNumbers, time.Now())
		if e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		_, err := s.pairingTicket(i)
		if err != nil {
			_ = s.store.CancelInvite(i.ID)
			http.Error(w, "pairing_authority_unavailable", 503)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"v": 3, "vin": st.VIN, "vehicle": st.Vehicle, "invitation": i.ID, "secret": i.Secret, "public": st.Public, "expires": i.Expires, "validForSeconds": 60, "relay": s.relay})
	case "cancel-invite":
		if err := s.store.CancelInvite(req.ID); err != nil {
			http.Error(w, "save failed", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "rename", "delete":
		found := false
		for n, d := range st.Devices {
			if d.ID == req.ID {
				found = true
				if req.Action == "delete" {
					s.security.revoke(req.ID)
					st.Devices = append(st.Devices[:n], st.Devices[n+1:]...)
				} else {
					if len([]rune(req.Name)) < 1 || len([]rune(req.Name)) > 40 {
						http.Error(w, "invalid name", 400)
						return
					}
					st.Devices[n].Name = req.Name
				}
				break
			}
		}
		if !found {
			if req.Action == "delete" {
				json.NewEncoder(w).Encode(map[string]bool{"ok": true})
				return
			}
			http.Error(w, "not found", 404)
			return
		}
		if e := s.store.Save(); e != nil {
			http.Error(w, "save failed", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	default:
		http.Error(w, "unsupported", 400)
	}
}
func (s *service) post(path string, v any, out any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	req, e := http.NewRequest("POST", s.relay+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	s.store.Mu.Lock()
	token := s.store.State.RelayToken
	s.store.Mu.Unlock()
	req.Header.Set("Authorization", "Bearer "+token)
	res, e := s.client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("relay HTTP %d", res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(out)
	}
	return nil
}
func main() {
	hardening.Process()
	resetPresence := flag.Bool("reset-presence", false, "trusted offline recovery; revoke phones and clear headunit identity")
	state := flag.String("state", "/data/vi-remote/.d4", "persistent state")
	listen := flag.String("listen", "127.0.0.1:18782", "bind vehicle LAN only")
	headunit := flag.String("headunit", "", "trusted headunit IP")
	relay := flag.String("relay", "https://remote.voyah-iran.ir", "HTTPS relay")
	snapshot := flag.String("snapshot", "/data/vi-remote/snapshot.json", "verified collector output")
	flag.Parse()
	if !strings.HasPrefix(*relay, "https://") {
		log.Fatal("HTTPS required")
	}
	st, e := t.LoadProtected(*state, filepath.Join(filepath.Dir(*state), ".b6"))
	if e != nil {
		log.Fatal(e)
	}
	if *resetPresence {
		if os.Geteuid() != 0 {
			log.Fatal("root required")
		}
		st.State.Presence = t.Presence{}
		st.State.Devices = []t.Device{}
		st.State.Invitations = []t.Invitation{}
		if err := st.Save(); err != nil {
			log.Fatal("presence recovery failed")
		}
		return
	}
	enableDiagnosticLog(*state)
	defer func() {
		if value := recover(); value != nil {
			log.Printf("FATAL main panic value=%v\n%s", value, debug.Stack())
			os.Exit(70)
		}
	}()
	s := &service{store: st, snapshotPath: *snapshot, relay: strings.TrimRight(*relay, "/"), headunit: *headunit, client: &http.Client{Timeout: 7 * time.Second}}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s.localChannel, e = loadLocalChannel("/usr/local/lib/vi-remote/.c8")
	if e != nil {
		log.Print("Local authentication unavailable; provision headunit credentials")
	}
	s.ownerGuard = true
	s.presenceGuard = true
	s.integrityGuard = true
	s.smsSessionGuard = true
	s.ctx = ctx
	s.departureProgress.Store(1)
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.store.Mu.Lock()
				s.updatePresence(now)
				s.updateNotice(now)
				s.store.Mu.Unlock()
			}
		}
	}()
	s.initControlSchedule()
	s.restoreLocation(time.Now())
	defer func() { s.checkpointLocation(time.Now(), true) }()
	go s.persistLocations(ctx)
	s.initSMSWake(ctx)
	go s.security.runLocation(ctx)
	inbox, err := sms.Load(filepath.Join(filepath.Dir(*state), "messages.json"))
	if err != nil {
		// Preserve the inbox and blocklist; systemd retries transient storage errors.
		// Do not run indefinitely with wake reception permanently disabled.
		log.Fatal("SMS storage unavailable; restart required")
	} else {
		s.messages = inbox
		inbox.Intercept = s.receiveWakeSMS
		smsBus := sms.NewBus(inbox)
		s.smsSend = smsBus.Send
		go smsBus.Run(ctx)
	}
	go s.runDeparture(ctx)
	go s.runWatchdog(ctx)
	go s.runStreams(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("/local", s.authenticatedLocal)
	mux.HandleFunc("/local/challenge", s.localChallenge)
	log.Printf("VI Remote telemetry started pid=%d version=%s", os.Getpid(), release.Current.Name)
	server := &http.Server{Addr: *listen, Handler: restartOnHandlerPanic(mux), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
