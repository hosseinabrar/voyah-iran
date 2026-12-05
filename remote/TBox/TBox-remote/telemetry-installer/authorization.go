package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
	"voyah/remote/internal/installbundle"
)

// Injected by the release build. An unsigned development installer fails closed.
var installAuthority string

func authorizeInstaller(credential string) (ed25519.PublicKey, error) {
	key, e := base64.RawStdEncoding.DecodeString(installAuthority)
	if e != nil || len(key) != 32 {
		return nil, installbundle.ErrOperator
	}
	info, e := os.Lstat(credential)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return nil, installbundle.ErrOperator
	}
	raw, e := os.ReadFile(credential)
	if e != nil {
		return nil, installbundle.ErrOperator
	}
	var c struct {
		Private   []byte          `json:"private"`
		Permit    json.RawMessage `json:"permit"`
		Signature []byte          `json:"signature"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return nil, installbundle.ErrOperator
	}
	e = installbundle.Authorize(c.Permit, c.Signature, ed25519.PublicKey(key), ed25519.PrivateKey(c.Private), time.Now())
	return ed25519.PublicKey(key), e
}
func verifyInstallerPayload(root string, key ed25519.PublicKey) (*installbundle.Manifest, error) {
	dir := filepath.Join(root, "telemetry-payload")
	raw, e := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if e != nil {
		return nil, installbundle.ErrPackage
	}
	sig, e := os.ReadFile(filepath.Join(dir, "manifest.sig"))
	if e != nil {
		return nil, installbundle.ErrPackage
	}
	return installbundle.Verify(dir, raw, sig, key)
}
