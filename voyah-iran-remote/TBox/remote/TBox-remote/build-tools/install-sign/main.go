// Offline release authority. Private keys must stay outside APK/ZIP outputs; repository storage is owner-managed.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/installbundle"
	"voyah/remote/TBox/remote/TBox-remote/internal/release"
)

func main() {
	appRelease := release.Current
	action := flag.String("action", "", "init, public, permit or sign")
	authority := flag.String("authority", "", "private release authority file")
	dest := flag.String("output", "", "new operator credential file")
	root := flag.String("payload", "", "payload directory")
	release := flag.String("release", "", "release identifier")
	days := flag.Int("days", 30, "operator permit validity in days")
	flag.Parse()
	fail := func(e error) {
		if e != nil {
			fmt.Fprintln(os.Stderr, "Installation signing failed:", e)
			os.Exit(1)
		}
	}
	if *authority == "" {
		fail(fmt.Errorf("authority path required"))
	}
	writeNew := func(name string, b []byte) {
		f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		fail(e)
		_, e = f.Write(b)
		fail(e)
		fail(f.Sync())
		fail(f.Close())
	}
	if *action == "init" {
		_, k, e := ed25519.GenerateKey(rand.Reader)
		fail(e)
		writeNew(*authority, k)
		return
	}
	k, e := os.ReadFile(*authority)
	fail(e)
	if len(k) != ed25519.PrivateKeySize {
		fail(fmt.Errorf("invalid authority"))
	}
	key := ed25519.PrivateKey(k)
	if *action == "public" {
		fmt.Print(base64.RawStdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
		return
	}
	switch *action {
	case "permit":
		if *dest == "" || *days < 1 || *days > 365 {
			fail(fmt.Errorf("output and validity 1..365 days required"))
		}
		pub, private, e := ed25519.GenerateKey(rand.Reader)
		fail(e)
		now := time.Now()
		raw, e := json.Marshal(installbundle.Permit{Format: 1, Key: base64.RawStdEncoding.EncodeToString(pub), NotBefore: now.Add(-time.Minute).Unix(), Expires: now.Add(time.Duration(*days) * 24 * time.Hour).Unix(), Purpose: "usb-install"})
		fail(e)
		credential := struct {
			Private   []byte          `json:"private"`
			Permit    json.RawMessage `json:"permit"`
			Signature []byte          `json:"signature"`
		}{private, raw, ed25519.Sign(key, append([]byte("VI-USB-PERMIT-1\n"), raw...))}
		b, e := json.Marshal(credential)
		fail(e)
		writeNew(*dest, b)
	case "sign":
		if *root == "" || *release == "" {
			fail(fmt.Errorf("payload and release required"))
		}
		entries, e := os.ReadDir(*root)
		fail(e)
		m := installbundle.Manifest{Format: 1, Release: *release, VersionCode: appRelease.Code, VersionName: appRelease.Name, Versions: []string{"2.0.7", "2.2.2"}}
		for _, entry := range entries {
			name := entry.Name()
			if name == "manifest.json" || name == "manifest.sig" || name == "SHA256SUMS" || name[0] == '.' {
				continue
			}
			info, e := entry.Info()
			fail(e)
			if !info.Mode().IsRegular() {
				fail(fmt.Errorf("nonregular payload entry"))
			}
			b, e := os.ReadFile(filepath.Join(*root, name))
			fail(e)
			h := sha256.Sum256(b)
			m.Files = append(m.Files, installbundle.File{Name: name, SHA256: hex.EncodeToString(h[:]), Size: int64(len(b))})
		}
		raw, e := json.Marshal(m)
		fail(e)
		sig := ed25519.Sign(key, append([]byte("VI-INSTALL-1\n"), raw...))
		_, e = installbundle.Verify(*root, raw, sig, key.Public().(ed25519.PublicKey))
		fail(e)
		fail(os.WriteFile(filepath.Join(*root, "manifest.json"), raw, 0644))
		fail(os.WriteFile(filepath.Join(*root, "manifest.sig"), sig, 0644))
	default:
		fail(fmt.Errorf("unknown action"))
	}
}
