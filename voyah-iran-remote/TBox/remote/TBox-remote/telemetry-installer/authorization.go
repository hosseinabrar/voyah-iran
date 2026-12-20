package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"voyah/remote/TBox/remote/TBox-remote/internal/installbundle"
)

// Injected by the release build. An unsigned development installer fails closed.
var installAuthority string

func installerAuthority() (ed25519.PublicKey, error) {
	key, err := base64.RawStdEncoding.DecodeString(installAuthority)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, installbundle.ErrPackage
	}
	return ed25519.PublicKey(key), nil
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
