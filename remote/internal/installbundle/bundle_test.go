package installbundle

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVersion(t *testing.T) {
	for _, v := range []string{"2.0.7", "2.2.2", "2.0.6", "2.2.2VTR1.9", ""} {
		_, e := Version([]byte(`<versions><Item name="TBOX_Software_Version" value="` + v + `"/></versions>`))
		if (e == nil) != (v == "2.0.7" || v == "2.2.2") {
			t.Fatal(v, e)
		}
	}
	if _, e := Version([]byte(`<versions><Item name="TBOX_Software_Version" value="2.0.7"/><Item name="TBOX_Software_Version" value="2.2.2"/></versions>`)); e == nil {
		t.Fatal("ambiguous version")
	}
}
func TestPackageTamper(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	content := []byte("#!/bin/sh\nexit 0\n")
	h := sha256.Sum256(content)
	os.WriteFile(filepath.Join(dir, "install.sh"), content, 0600)
	m := Manifest{VersionCode: 1, VersionName: "1.0.0", Format: 1, Release: "test", Versions: []string{"2.0.7", "2.2.2"}, Files: []File{{"install.sh", hex.EncodeToString(h[:]), int64(len(content))}}}
	raw, _ := json.Marshal(m)
	sig := ed25519.Sign(key, append([]byte("VI-INSTALL-1\n"), raw...))
	if _, e := Verify(dir, raw, sig, pub); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(dir, "install.sh"), []byte("modified"), 0600)
	if _, e := Verify(dir, raw, sig, pub); e == nil {
		t.Fatal("tamper accepted")
	}
	os.Remove(filepath.Join(dir, "install.sh"))
	other := filepath.Join(t.TempDir(), "other")
	os.WriteFile(other, content, 0600)
	os.Symlink(other, filepath.Join(dir, "install.sh"))
	if _, e := Verify(dir, raw, sig, pub); e == nil {
		t.Fatal("symlink accepted")
	}
}
func TestOperator(t *testing.T) {
	pub, authority, _ := ed25519.GenerateKey(rand.Reader)
	operator, key, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Unix(1000, 0)
	p := Permit{1, base64.RawStdEncoding.EncodeToString(operator), 900, 1100, "usb-install"}
	raw, _ := json.Marshal(p)
	sig := ed25519.Sign(authority, append([]byte("VI-USB-PERMIT-1\n"), raw...))
	if e := Authorize(raw, sig, pub, key, now); e != nil {
		t.Fatal(e)
	}
	for _, n := range []int64{899, 1100, 1200} {
		if Authorize(raw, sig, pub, key, time.Unix(n, 0)) == nil {
			t.Fatal("invalid time accepted")
		}
	}
	_, wrong, _ := ed25519.GenerateKey(rand.Reader)
	forged := append(ed25519.PrivateKey{}, wrong...)
	copy(forged[32:], operator)
	if Authorize(raw, sig, pub, forged, now) == nil {
		t.Fatal("fabricated private key accepted")
	}
	if Authorize(raw, sig, pub, wrong, now) == nil {
		t.Fatal("wrong installer")
	}
	raw[0] ^= 1
	if Authorize(raw, sig, pub, key, now) == nil {
		t.Fatal("modified permit")
	}
}

func TestInstalledRejectsChangedHelpersAndBytecode(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "bin"), 0700)
	m := Manifest{VersionCode: 1, VersionName: "1.0.0", Format: 1, Release: "test", Versions: []string{"2.0.7", "2.2.2"}}
	for _, name := range []string{"install.sh", "r1", "r2", "r3", "r4", "r7", "run-service", "r5", "install-status.sh"} {
		data := []byte("signed-" + name)
		sum := sha256.Sum256(data)
		m.Files = append(m.Files, File{name, hex.EncodeToString(sum[:]), int64(len(data))})
		if name != "install.sh" {
			os.WriteFile(filepath.Join(root, "bin", name), data, 0600)
		}
	}
	raw, _ := json.Marshal(m)
	os.WriteFile(filepath.Join(root, "package-manifest.json"), raw, 0600)
	os.WriteFile(filepath.Join(root, "package-manifest.sig"), ed25519.Sign(key, append([]byte("VI-INSTALL-1\n"), raw...)), 0600)
	if _, e := Installed(root, pub); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "bin", "vns-control.pyc"), []byte("unsigned"), 0600)
	if _, e := Installed(root, pub); e == nil {
		t.Fatal("bytecode shadow accepted")
	}
	os.Remove(filepath.Join(root, "bin", "vns-control.pyc"))
	os.WriteFile(filepath.Join(root, "bin", "r7"), []byte("altered"), 0600)
	if _, e := Installed(root, pub); e == nil {
		t.Fatal("changed helper accepted")
	}
}

func TestPreparationAuthenticatesGuardWithoutRemainingPayload(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	root := t.TempDir()
	m := Manifest{VersionCode: 1, VersionName: "1", Format: 1, Release: "test", Versions: []string{"2.0.7", "2.2.2"}}
	for _, name := range []string{"vi-setup", "install-guard.sh", "install.sh"} {
		data := []byte("signed-" + name)
		sum := sha256.Sum256(data)
		m.Files = append(m.Files, File{name, hex.EncodeToString(sum[:]), int64(len(data))})
		if name != "install.sh" {
			os.WriteFile(filepath.Join(root, name), data, 0600)
		}
	}
	raw, _ := json.Marshal(m)
	sig := ed25519.Sign(key, append([]byte("VI-INSTALL-1\n"), raw...))
	if err := VerifyPreparation(root, raw, sig, pub); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(root, raw, sig, pub); err == nil {
		t.Fatal("partial bundle accepted for installation")
	}
	os.WriteFile(filepath.Join(root, "install-guard.sh"), []byte("altered"), 0600)
	if VerifyPreparation(root, raw, sig, pub) == nil {
		t.Fatal("altered guard accepted")
	}
	sig[0] ^= 1
	if VerifyPreparation(root, raw, sig, pub) == nil {
		t.Fatal("altered signature accepted")
	}
}
