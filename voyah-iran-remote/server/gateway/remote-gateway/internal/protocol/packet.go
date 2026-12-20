package protocol

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

type Pairing struct {
	RootCA  string `json:"root_ca,omitempty"`
	RelayIP string `json:"relay_ip,omitempty"`
	Private string `json:"private"`
	Peer    string `json:"peer"`
	Token   string `json:"token"`
	URL     string `json:"url"`
	Role    string `json:"role"`
	Phone   string `json:"phone,omitempty"`
}
type Packet struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

func ID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func ValidID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for _, i := range []int{8, 13, 18, 23} {
		if s[i] != '-' {
			return false
		}
	}
	_, e := hex.DecodeString(s[:8] + s[9:13] + s[14:18] + s[19:23] + s[24:])
	return e == nil
}
