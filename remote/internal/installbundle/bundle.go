// Package installbundle defines the same authenticated installation contract for
// USB and headunit callers. Protection/obfuscation is not an authenticity check.
package installbundle

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var ErrPackage = errors.New("I102")
var ErrVersion = errors.New("I103")
var ErrOperator = errors.New("I101")

type File struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type Manifest struct {
	VersionCode int      `json:"versionCode"`
	VersionName string   `json:"versionName"`
	Format      int      `json:"format"`
	Release     string   `json:"release"`
	Versions    []string `json:"versions"`
	Files       []File   `json:"files"`
}

// Version intentionally selects by reported version, not source binary hashes.
// No substring match: 2.2.2VTR1.9 is not the official 2.2.2 installation profile.
func Version(raw []byte) (string, error) {
	var doc struct {
		Items []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value,attr"`
		} `xml:"Item"`
	}
	if xml.Unmarshal(raw, &doc) != nil {
		return "", ErrVersion
	}
	found := ""
	for _, item := range doc.Items {
		if item.Name == "TBOX_Software_Version" {
			if found != "" {
				return "", ErrVersion
			}
			found = item.Value
		}
	}
	if found != "2.0.7" && found != "2.2.2" {
		return "", ErrVersion
	}
	return found, nil
}

func Verify(root string, raw, signature []byte, public ed25519.PublicKey) (*Manifest, error) {
	m, err := Metadata(raw, signature, public)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{"manifest.json": true, "manifest.sig": true, "SHA256SUMS": true, "result.log": true, ".gitignore": true}
	for _, f := range m.Files {
		allowed[f.Name] = true
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, ErrPackage
	}
	for _, entry := range entries {
		if !allowed[entry.Name()] {
			return nil, ErrPackage
		}
	}
	for _, f := range m.Files {
		if !matches(filepath.Join(root, f.Name), f) {
			return nil, ErrPackage
		}
	}
	return m, nil
}

// VerifyPreparation authenticates only the bounded, temporary reboot guard before
// transferring the rest of the bundle. Full Verify remains mandatory for install.
func VerifyPreparation(root string, raw, signature []byte, public ed25519.PublicKey) error {
	m, err := Metadata(raw, signature, public)
	if err != nil {
		return err
	}
	for _, name := range []string{"vi-setup", "install-guard.sh"} {
		found := false
		for _, f := range m.Files {
			if f.Name == name {
				found = matches(filepath.Join(root, name), f)
				break
			}
		}
		if !found {
			return ErrPackage
		}
	}
	return nil
}

func matches(p string, f File) bool {
	s, e := os.Lstat(p)
	if e != nil || !s.Mode().IsRegular() || s.Size() != f.Size {
		return false
	}
	input, e := os.Open(p)
	if e != nil {
		return false
	}
	defer input.Close()
	h := sha256.New()
	_, e = io.Copy(h, input)
	return e == nil && hex.EncodeToString(h.Sum(nil)) == f.SHA256
}
func Metadata(raw, signature []byte, public ed25519.PublicKey) (*Manifest, error) {
	if len(raw) > 1<<20 || len(public) != ed25519.PublicKeySize || !ed25519.Verify(public, append([]byte("VI-INSTALL-1\n"), raw...), signature) {
		return nil, ErrPackage
	}
	var m Manifest
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF || m.Format != 1 || m.VersionCode < 1 || m.VersionName == "" || m.Release == "" || len(m.Files) == 0 || len(m.Files) > 256 {
		return nil, ErrPackage
	}
	if len(m.Versions) != 2 || m.Versions[0] != "2.0.7" || m.Versions[1] != "2.2.2" {
		return nil, ErrPackage
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		if f.Name == "" || path.Base(f.Name) != f.Name || strings.ContainsAny(f.Name, "\\\r\n\x00") || f.Name == "." || f.Name == ".." || seen[f.Name] || f.Size <= 0 || f.Size > 256<<20 {
			return nil, ErrPackage
		}
		seen[f.Name] = true
	}
	if !seen["install.sh"] {
		return nil, ErrPackage
	}
	return &m, nil
}

// Verify the installed app, not OEM firmware. An altered helper must not be used
// to execute commands. Factory and vehicle calibration files are out of scope.
func Installed(base string, public ed25519.PublicKey) (*Manifest, error) {
	raw, e := os.ReadFile(filepath.Join(base, "package-manifest.json"))
	if e != nil {
		return nil, ErrPackage
	}
	sig, e := os.ReadFile(filepath.Join(base, "package-manifest.sig"))
	if e != nil {
		return nil, ErrPackage
	}
	m, e := Metadata(raw, sig, public)
	if e != nil {
		return nil, e
	}
	files := map[string]File{}
	for _, f := range m.Files {
		files[f.Name] = f
	}
	entries, e := os.ReadDir(filepath.Join(base, "bin"))
	if e != nil {
		return nil, ErrPackage
	}
	for _, name := range []string{"r1", "r2", "r3", "r4", "r7", "run-service", "r5", "install-status.sh"} {
		if _, e := os.Stat(filepath.Join(base, "bin", name)); e != nil {
			return nil, ErrPackage
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".old") || strings.HasSuffix(name, ".new") {
			continue
		}
		f, ok := files[name]
		if !ok || !matches(filepath.Join(base, "bin", name), f) {
			return nil, ErrPackage
		}
	}
	return m, nil
}

// A trusted operator receives a signed, expiring certificate for their private
// installation key. Neither that key nor the authority key belongs in releases.
type Permit struct {
	Format    int    `json:"format"`
	Key       string `json:"key"`
	NotBefore int64  `json:"notBefore"`
	Expires   int64  `json:"expires"`
	Purpose   string `json:"purpose"`
}

func Authorize(raw, signature []byte, authority ed25519.PublicKey, private ed25519.PrivateKey, now time.Time) error {
	if len(authority) != 32 || len(private) != 64 || !ed25519.Verify(authority, append([]byte("VI-USB-PERMIT-1\n"), raw...), signature) {
		return ErrOperator
	}
	// Public() alone reads the trailing 32 bytes; it does not prove possession
	// of the corresponding seed. Reject a fabricated seed+public-key tuple.
	if !bytes.Equal(ed25519.NewKeyFromSeed(private.Seed()), private) {
		return ErrOperator
	}
	var p Permit
	if json.Unmarshal(raw, &p) != nil || p.Format != 1 || p.Purpose != "usb-install" || p.NotBefore > now.Unix() || p.Expires <= now.Unix() || p.Expires <= p.NotBefore {
		return ErrOperator
	}
	key, e := base64.RawStdEncoding.DecodeString(p.Key)
	if e != nil || !bytes.Equal(key, private.Public().(ed25519.PublicKey)) {
		return ErrOperator
	}
	return nil
}
