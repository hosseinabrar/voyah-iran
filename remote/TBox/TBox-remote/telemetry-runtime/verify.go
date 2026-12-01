package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

var runtimeInventory string

func verifyRuntime(root string) error {
	var entries map[string]struct {
		Hash string `json:"hash"`
		Link string `json:"link"`
	}
	if json.Unmarshal([]byte(runtimeInventory), &entries) != nil || len(entries) == 0 {
		return errors.New("R103")
	}
	seen := 0
	err := filepath.Walk(root, func(p string, st os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if st.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		v, ok := entries[filepath.ToSlash(rel)]
		if !ok {
			return errors.New("R103")
		}
		if v.Link != "" {
			if st.Mode()&os.ModeSymlink == 0 {
				return errors.New("R103")
			}
			to, e := os.Readlink(p)
			if e != nil || to != v.Link {
				return errors.New("R103")
			}
		} else {
			if !st.Mode().IsRegular() {
				return errors.New("R103")
			}
			f, e := os.Open(p)
			if e != nil {
				return e
			}
			h := sha256.New()
			_, e = io.Copy(h, f)
			f.Close()
			if e != nil || hex.EncodeToString(h.Sum(nil)) != v.Hash {
				return errors.New("R103")
			}
		}
		seen++
		return nil
	})
	if err != nil {
		return err
	}
	if seen != len(entries) {
		return errors.New("R103")
	}
	return nil
}
