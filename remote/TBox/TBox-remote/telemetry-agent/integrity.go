package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"os/exec"
	"sync"
	"time"
	"voyah/remote/internal/installbundle"
)

// Public authority only. The release signing key never enters the vehicle.
var installAuthority string
var integrityState struct {
	sync.Mutex
	checked time.Time
	valid   bool
}

func applicationIntact() bool {
	integrityState.Lock()
	defer integrityState.Unlock()
	if time.Since(integrityState.checked) < 30*time.Second {
		return integrityState.valid
	}
	key, e := base64.RawStdEncoding.DecodeString(installAuthority)
	integrityState.valid = false
	if e == nil && len(key) == 32 {
		_, e = installbundle.Installed("/data/vi-remote", ed25519.PublicKey(key))
		integrityState.valid = e == nil
		if integrityState.valid {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			integrityState.valid = exec.CommandContext(ctx, "/bin/sh", "/data/vi-remote/bin/install-status.sh").Run() == nil
			cancel()
		}
	}
	integrityState.checked = time.Now()
	return integrityState.valid
}
