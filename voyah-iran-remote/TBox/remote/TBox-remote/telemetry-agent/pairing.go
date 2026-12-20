package main

import (
	"bytes"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/pairing"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

func (s *service) pairAuthority() *rsa.PublicKey {
	if s.pairingAuthority != nil {
		return s.pairingAuthority
	}
	return pairing.Authority()
}
func (s *service) pairingTicket(i t.Invitation) (string, error) {
	st := &s.store.State
	vin, e := pairing.Subscription(s.pairAuthority(), st.SubscriptionToken, time.Now())
	if e != nil || vin != st.VIN {
		return "", errors.New("pairing entitlement unavailable")
	}
	body, _ := json.Marshal(map[string]any{"subscriptionToken": st.SubscriptionToken, "invitation": i.ID, "tboxPublic": st.Public, "expires": i.Expires})
	req, e := http.NewRequest("POST", s.relay+"/v2/pairing/invitation", bytes.NewReader(body))
	if e != nil {
		return "", e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+st.RelayToken)
	client := s.client
	if client == nil {
		client = &http.Client{Timeout: 7 * time.Second}
	}
	res, e := client.Do(req)
	if e != nil {
		return "", errors.New("pairing authority unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", errors.New("pairing authority rejected")
	}
	var reply struct {
		Ticket string `json:"ticket"`
		VIN    string `json:"vin"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&reply) != nil || reply.VIN != st.VIN {
		return "", errors.New("invalid pairing authority response")
	}
	e = pairing.Verify(s.pairAuthority(), reply.Ticket, "VI-PAIR-INVITE1", pairing.Claims{VIN: st.VIN, Vehicle: st.Vehicle, Invitation: i.ID, TBoxPublic: st.Public, Expires: i.Expires}, time.Now())
	return reply.Ticket, e
}
