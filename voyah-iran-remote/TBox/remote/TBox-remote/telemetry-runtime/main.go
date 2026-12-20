// Protected carrier for the audited Python 2/3 OEM ABI adapters. No source extraction.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"voyah/remote/TBox/remote/TBox-remote/internal/hardening"
)

var protectedBody, protectedKey, loader string // generated at build time
func unpack() ([]byte, error) {
	key, e := base64.StdEncoding.DecodeString(protectedKey)
	if e != nil {
		return nil, e
	}
	raw, e := base64.StdEncoding.DecodeString(protectedBody)
	if e != nil {
		return nil, e
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	g, e := cipher.NewGCM(b)
	if e != nil {
		return nil, e
	}
	if len(raw) < g.NonceSize() {
		return nil, fmt.Errorf("R101")
	}
	raw, e = g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], []byte("r7"))
	if e != nil {
		return nil, e
	}
	z, e := gzip.NewReader(bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	defer z.Close()
	return io.ReadAll(io.LimitReader(z, 8<<20))
}
func execute(interpreter string, args []string, body []byte) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, w, e := os.Pipe()
	if e != nil {
		return e
	}
	defer r.Close()
	cmd := exec.Command(interpreter, append([]string{"-S", "-s", "-B", "-c", loader}, args...)...)
	// No source in argv, environment or temporary files. fd3 is a bounded private pipe.
	childPolicy(cmd)
	cmd.ExtraFiles = []*os.File{r}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "PYTHON") && !strings.HasPrefix(v, "LD_PRELOAD=") && !strings.HasPrefix(v, "LD_AUDIT=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "PYTHONHOME=/data/vi-remote/python/usr")
	if e = cmd.Start(); e != nil {
		w.Close()
		return e
	}
	r.Close()
	_, writeErr := w.Write(body)
	w.Close()
	e = cmd.Wait()
	if e != nil {
		return e
	}
	return writeErr
}
func main() {
	hardening.Process()
	if len(os.Args) < 2 {
		os.Exit(2)
	}
	switch os.Args[1] {
	case "r00", "r01", "r02", "r03", "r04", "r05", "r06":
	default:
		os.Exit(2)
	}
	if verifyRuntime("/data/vi-remote/python") != nil {
		fmt.Fprintln(os.Stderr, "R103")
		os.Exit(1)
	}
	body, e := unpack()
	if e != nil {
		fmt.Fprintln(os.Stderr, "R101")
		os.Exit(1)
	}
	// Always use the packaged interpreter; no OEM/site Python injection fallback.
	e = execute("/data/vi-remote/python/usr/bin/python2.7", os.Args[1:], body)
	if e != nil {
		if x, ok := e.(*exec.ExitError); ok {
			os.Exit(x.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "R102")
		os.Exit(1)
	}
}
