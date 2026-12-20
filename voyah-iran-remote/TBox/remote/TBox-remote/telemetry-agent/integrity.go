package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"os/exec"
	"sync"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/installbundle"
)

// Public authority only. The release signing key never enters the vehicle.
var installAuthority string

type integrityCache struct {
	sync.Mutex
	checked time.Time
	valid   bool
}

var integrityState integrityCache

func (c *integrityCache) check(fresh bool, verify func() bool) bool {
	c.Lock()
	defer c.Unlock()
	if !fresh && time.Since(c.checked) < 30*time.Second {
		return c.valid
	}
	c.valid = verify()
	c.checked = time.Now()
	return c.valid
}

func applicationIntact() bool { return integrityState.check(false, verifyApplication) }

// Installation management must observe the completed receipt immediately.
func applicationIntactFresh() bool { return integrityState.check(true, verifyApplication) }
func verifyApplication() bool {
	key, e := base64.RawStdEncoding.DecodeString(installAuthority)
	valid := false
	if e == nil && len(key) == 32 {
		_, e = installbundle.Installed("/data/vi-remote", ed25519.PublicKey(key))
		valid = e == nil
		if valid {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			valid = exec.CommandContext(ctx, "/bin/sh", "/data/vi-remote/bin/install-status.sh").Run() == nil
			cancel()
		}
	}
	return valid
}
