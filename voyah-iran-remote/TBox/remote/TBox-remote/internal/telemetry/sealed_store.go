package telemetry

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

var errStorage = errors.New("R201")

// LoadProtected uses a per-install random wrapping key, never a shared build key.
// Both the state and its per-install key are encrypted. The software-held
// wrapping root can still be recovered by reverse engineering the release binary.
func LoadProtected(path, keyPath string) (*Store, error) {
	root := storageRoot()
	defer clear(root)
	return loadProtectedWithRoot(path, keyPath, root)
}

func loadProtectedWithRoot(path, keyPath string, root []byte) (*Store, error) {
	if len(root) != 32 {
		return nil, errStorage
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0700); err != nil {
		return nil, err
	}
	wrapped, err := privateRead(keyPath)
	var key []byte
	defer func() { clear(key) }()
	if os.IsNotExist(err) {
		// Missing key must never silently discard an existing identity.
		if _, e := os.Lstat(path); !os.IsNotExist(e) {
			return nil, errStorage
		}
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		wrapped, err = wrapStorageKey(root, key)
		if err != nil {
			return nil, err
		}
		f, e := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		_, err = f.Write(wrapped)
		if err == nil {
			err = f.Sync()
		}
		ce := f.Close()
		if err == nil {
			err = ce
		}
		if err != nil {
			return nil, err
		}
		d, e := os.Open(filepath.Dir(keyPath))
		if e != nil {
			return nil, e
		}
		err = d.Sync()
		d.Close()
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		key, err = unwrapStorageKey(root, wrapped)
		if err != nil {
			return nil, err
		}
	}
	if len(key) != 32 {
		return nil, errStorage
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return load(path, a)
}
func privateRead(path string) ([]byte, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return nil, errStorage
	}
	return os.ReadFile(path)
}
func (s *Store) decode(raw []byte, target *State) error {
	if s.seal != nil {
		n := s.seal.NonceSize()
		if len(raw) < n+s.seal.Overhead() {
			return errStorage
		}
		var e error
		raw, e = s.seal.Open(nil, raw[:n], raw[n:], []byte("VI-S4"))
		if e != nil {
			return errStorage
		}
	}
	return json.Unmarshal(raw, target)
}
func (s *Store) encode() ([]byte, error) {
	raw, e := json.Marshal(s.State)
	if e != nil {
		return nil, e
	}
	if s.seal == nil {
		return raw, nil
	}
	nonce := make([]byte, s.seal.NonceSize())
	if _, e = io.ReadFull(rand.Reader, nonce); e != nil {
		return nil, e
	}
	return s.seal.Seal(nonce, nonce, raw, []byte("VI-S4")), nil
}
