// Package pairing verifies server approval independently of the phone UI.
package pairing

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"
	"time"
)

//go:embed authority.pem
var authority []byte
var vinPattern = regexp.MustCompile(`^[A-HJ-NPR-Z0-9]{17}$`)

func Authority() *rsa.PublicKey {
	b, _ := pem.Decode(authority)
	if b == nil {
		panic("pairing authority missing")
	}
	v, e := x509.ParsePKIXPublicKey(b.Bytes)
	if e != nil {
		panic(e)
	}
	return v.(*rsa.PublicKey)
}

type Claims struct {
	VIN         string `json:"vin"`
	Vehicle     string `json:"vehicle"`
	Invitation  string `json:"invitation"`
	TBoxPublic  string `json:"tboxPublic"`
	PhonePublic string `json:"phonePublic"`
	Expires     int64  `json:"expires"`
}

func verified(key *rsa.PublicKey, token, purpose string, out any) error {
	if len(token) > 6000 {
		return errors.New("invalid pairing proof")
	}
	p := strings.Split(token, ".")
	if len(p) != 3 || p[0] != purpose {
		return errors.New("invalid pairing purpose")
	}
	signature, e := base64.RawURLEncoding.DecodeString(p[2])
	if e != nil {
		return e
	}
	h := sha256.Sum256([]byte(p[0] + "." + p[1]))
	if e = rsa.VerifyPKCS1v15(key, crypto.SHA256, h[:], signature); e != nil {
		return e
	}
	body, e := base64.RawURLEncoding.DecodeString(p[1])
	if e != nil {
		return e
	}
	return json.Unmarshal(body, out)
}
func Verify(key *rsa.PublicKey, token, purpose string, want Claims, now time.Time) error {
	var got Claims
	if e := verified(key, token, purpose, &got); e != nil {
		return e
	}
	if got != want || !vinPattern.MatchString(got.VIN) || got.Expires <= now.Unix() || got.Expires > now.Unix()+60 {
		return errors.New("pairing binding or expiry mismatch")
	}
	return nil
}
func Subscription(key *rsa.PublicKey, token string, now time.Time) (string, error) {
	p := strings.Split(token, ".")
	if len(p) != 3 || len(token) > 6000 {
		return "", errors.New("invalid entitlement")
	}
	var header struct {
		Alg string `json:"alg"`
	}
	b, e := base64.RawURLEncoding.DecodeString(p[0])
	if e != nil {
		return "", e
	}
	if json.Unmarshal(b, &header) != nil || header.Alg != "RS256" {
		return "", errors.New("invalid entitlement algorithm")
	}
	var c struct {
		Sub    string `json:"sub"`
		Iss    string `json:"iss"`
		Aud    string `json:"aud"`
		Exp    int64  `json:"exp"`
		Iat    int64  `json:"iat"`
		Remote bool   `json:"remote_access"`
	}
	if e = verified(key, token, p[0], &c); e != nil {
		return "", e
	}
	if !vinPattern.MatchString(c.Sub) || c.Iss != "voyahiran.ir" || c.Aud != "com.abrar.voyahiran" || c.Exp <= now.Unix() || c.Iat > now.Unix()+30 || !c.Remote {
		return "", errors.New("entitlement unavailable")
	}
	return c.Sub, nil
}
