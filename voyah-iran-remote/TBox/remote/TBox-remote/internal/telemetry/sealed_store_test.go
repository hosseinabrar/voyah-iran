package telemetry

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedStore(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".d4")
	k := filepath.Join(dir, ".b6")
	s, e := loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0xa7}, 32))
	if e != nil {
		t.Fatal(e)
	}
	s.State.Devices = []Device{{ID: "private-phone", Key: "secret-key"}}
	if e = s.Save(); e != nil {
		t.Fatal(e)
	}
	sealedKey, _ := os.ReadFile(k)
	if len(sealedKey) != wrappedKeySize {
		t.Fatal("unencrypted key file")
	}
	raw, _ := os.ReadFile(p)
	if bytes.Contains(raw, []byte("private-phone")) || bytes.Contains(raw, []byte(s.State.RelayToken)) {
		t.Fatal("plaintext state")
	}
	restored, e := loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0xa7}, 32))
	if e != nil || restored.State.Devices[0].Key != "secret-key" {
		t.Fatal(e)
	}
	raw[len(raw)-1] ^= 1
	os.WriteFile(p, raw, 0600)
	if _, e = loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0xa7}, 32)); e == nil {
		t.Fatal("tamper accepted")
	}
	os.Remove(k)
	if _, e = loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0xa7}, 32)); e == nil {
		t.Fatal("missing key reset existing identity")
	}
}
func TestProtectedStoreRejectsUnsafeKey(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".d4")
	k := filepath.Join(dir, ".b6")
	os.WriteFile(k, make([]byte, 32), 0644)
	if _, e := loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0xa7}, 32)); e == nil {
		t.Fatal("unsafe mode")
	}
	os.Remove(k)
	os.WriteFile(filepath.Join(dir, "target"), make([]byte, 32), 0600)
	os.Symlink(filepath.Join(dir, "target"), k)
	if _, e := loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0xa7}, 32)); e == nil {
		t.Fatal("symlink")
	}
}

func TestWrappedStorageKey(t *testing.T) {
	root := bytes.Repeat([]byte{0x71}, 32)
	key := bytes.Repeat([]byte{0xc3}, 32)
	a, e := wrapStorageKey(root, key)
	if e != nil {
		t.Fatal(e)
	}
	b, e := wrapStorageKey(root, key)
	if e != nil {
		t.Fatal(e)
	}
	if len(a) != wrappedKeySize || bytes.Equal(a, b) || bytes.Contains(a, key) {
		t.Fatal("raw or deterministic key envelope")
	}
	got, e := unwrapStorageKey(root, a)
	if e != nil || !bytes.Equal(got, key) {
		t.Fatal("key recovery failed", e)
	}
	for i := range a {
		changed := append([]byte(nil), a...)
		changed[i] ^= 1
		if _, e = unwrapStorageKey(root, changed); e == nil {
			t.Fatalf("tamper accepted at %d", i)
		}
	}
	for _, bad := range [][]byte{nil, key, a[:len(a)-1], append(append([]byte(nil), a...), 0)} {
		if _, e = unwrapStorageKey(root, bad); e == nil {
			t.Fatal("invalid or legacy envelope accepted")
		}
	}
	if _, e = unwrapStorageKey(bytes.Repeat([]byte{0x72}, 32), a); e == nil {
		t.Fatal("wrong wrapping root accepted")
	}
}
func TestProtectedStoreCrossInstallKeySwap(t *testing.T) {
	root := bytes.Repeat([]byte{0x71}, 32)
	dir := t.TempDir()
	p, k := filepath.Join(dir, "a"), filepath.Join(dir, "ak")
	q, l := filepath.Join(dir, "b"), filepath.Join(dir, "bk")
	a, e := loadProtectedWithRoot(p, k, root)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.Save(); e != nil {
		t.Fatal(e)
	}
	b, e := loadProtectedWithRoot(q, l, root)
	if e != nil {
		t.Fatal(e)
	}
	if e = b.Save(); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(l)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(k, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = loadProtectedWithRoot(p, k, root); e == nil {
		t.Fatal("swapped key accepted")
	}
}
func TestProtectedStoreNeedsBuildRoot(t *testing.T) {
	dir := t.TempDir()
	p, k := filepath.Join(dir, "state"), filepath.Join(dir, "key")
	for _, root := range [][]byte{nil, make([]byte, 31)} {
		if _, e := loadProtectedWithRoot(p, k, root); e == nil {
			t.Fatal("missing build root accepted")
		}
	}
	if _, e := os.Stat(k); !os.IsNotExist(e) {
		t.Fatal("created unusable key")
	}
}
func TestProtectedStoreRejectsRawKey(t *testing.T) {
	dir := t.TempDir()
	p, k := filepath.Join(dir, "state"), filepath.Join(dir, "key")
	raw := bytes.Repeat([]byte{0x37}, 32)
	if e := os.WriteFile(k, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := loadProtectedWithRoot(p, k, bytes.Repeat([]byte{0x71}, 32)); e == nil {
		t.Fatal("raw-key downgrade accepted")
	}
	got, _ := os.ReadFile(k)
	if !bytes.Equal(got, raw) {
		t.Fatal("legacy key overwritten")
	}
}

func TestReleaseStorageRecovery(t *testing.T) {
	root := storageRoot()
	defer clear(root)
	if len(root) == 0 {
		t.Skip("release material not generated")
	}
	if len(root) != 32 {
		t.Fatal("invalid release material")
	}
	dir := t.TempDir()
	p, k := filepath.Join(dir, "state"), filepath.Join(dir, "key")
	s, e := LoadProtected(p, k)
	if e != nil {
		t.Fatal(e)
	}
	s.State.Devices = []Device{{ID: "fixture", Key: "secret-fixture"}}
	if e = s.Save(); e != nil {
		t.Fatal(e)
	}
	restored, e := LoadProtected(p, k)
	if e != nil || len(restored.State.Devices) != 1 || restored.State.Devices[0].Key != "secret-fixture" {
		t.Fatal("release recovery failed", e)
	}
}
