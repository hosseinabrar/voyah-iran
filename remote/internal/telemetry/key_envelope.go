package telemetry

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"io"
)

// Vehicle-control credentials require owner-authorized handling. Unauthorized
// extraction or use can endanger occupants and compromise vehicle security.
// This notice does not prohibit authorized defensive review or enforce access.

// Release generation supplies this function from a separately held storage root.
// No environment fallback, signing-key reuse or constant development key.
// Missing release material fails closed. Root is software-held, not hardware-bound.
var storageRoot = func() []byte { return nil }

const wrappedKeySize = 4 + 32 + 12 + 32 + 16

var wrappedKeyHeader = [4]byte{0x53, 0x35, 0, 1}

func wrappingCipher(root, salt []byte) (cipher.AEAD, error) {
	if len(root) != 32 || len(salt) != 32 {
		return nil, errStorage
	}
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte("VI-S5-WRAP\x00"))
	mac.Write(salt)
	derived := mac.Sum(nil)
	defer clear(derived)
	block, e := aes.NewCipher(derived)
	if e != nil {
		return nil, errStorage
	}
	return cipher.NewGCM(block)
}
func wrapStorageKey(root, key []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, errStorage
	}
	out := make([]byte, 4+32+12, wrappedKeySize)
	copy(out, wrappedKeyHeader[:])
	if _, e := io.ReadFull(rand.Reader, out[4:]); e != nil {
		return nil, e
	}
	a, e := wrappingCipher(root, out[4:36])
	if e != nil {
		return nil, e
	}
	return a.Seal(out, out[36:48], key, out[:36]), nil
}
func unwrapStorageKey(root, raw []byte) ([]byte, error) {
	if len(raw) != wrappedKeySize || !hmac.Equal(raw[:4], wrappedKeyHeader[:]) {
		return nil, errStorage
	}
	a, e := wrappingCipher(root, raw[4:36])
	if e != nil {
		return nil, errStorage
	}
	key, e := a.Open(nil, raw[36:48], raw[48:], raw[:36])
	if e != nil || len(key) != 32 {
		clear(key)
		return nil, errStorage
	}
	return key, nil
}
