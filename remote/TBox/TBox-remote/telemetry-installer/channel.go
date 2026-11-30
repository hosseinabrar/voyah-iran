package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Same implementation on Windows/macOS. Never place the credential in the ZIP,
// command arguments, LAN traffic, or log output. The operator keeps ONE private
// per-vehicle file and provisions each device over trusted USB (sequentially OK).
func provisionChannel(adb, serial, path string, headunit bool) error {
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		random := make([]byte, 32)
		if _, err = rand.Read(random); err != nil {
			return err
		}
		key = []byte(hex.EncodeToString(random))
		var f *os.File
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(key)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
	}
	if err != nil {
		return fmt.Errorf("private channel file unavailable")
	}
	key = bytes.TrimSpace(key)
	decoded, err := hex.DecodeString(string(key))
	if err != nil || len(decoded) != 32 {
		return fmt.Errorf("invalid private channel file")
	}
	// Lowercase normalization also makes the Android verifier's accepted format exact.
	key = []byte(hex.EncodeToString(decoded))
	script := `set -e
 test "$(id -u)" = 0
 test -f /mnt/hirain_app/etc/software_versions.xml || test -f /mnt/hirain_app/usr/etc/software_versions.xml
 umask 077
 mkdir -p /usr/local/lib/vi-remote
 cat > /usr/local/lib/vi-remote/headunit.key.new
 test "$(wc -c < /usr/local/lib/vi-remote/headunit.key.new)" -eq 64
 chmod 600 /usr/local/lib/vi-remote/headunit.key.new
 mv /usr/local/lib/vi-remote/headunit.key.new /usr/local/lib/vi-remote/headunit.key
 sync`
	args := []string{"-s", serial, "shell", "-T", "sh", "-c"}
	if headunit {
		script = `set -e
 test "$(id -u)" = 0
 dir=/data/user/0/com.abrar.voyahiran/files
 test -d "$dir"
 owner=$(stat -c %u:%g "$dir")
 umask 077
 cat > "$dir/remote-headunit.key.new"
 test "$(wc -c < "$dir/remote-headunit.key.new")" -eq 64
 chown "$owner" "$dir/remote-headunit.key.new"
 chmod 600 "$dir/remote-headunit.key.new"
 mv "$dir/remote-headunit.key.new" "$dir/remote-headunit.key"
 restorecon "$dir/remote-headunit.key"
 sync`
		args = []string{"-s", serial, "shell", "-T", "su", "0", "sh", "-c"}
	}
	args = append(args, "'"+strings.ReplaceAll(script, "'", "'\\''")+"'")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, adb, args...)
	command.Stdin = bytes.NewReader(key)
	// Do not echo command output: credentials must never enter diagnostics.
	if command.Run() != nil {
		return fmt.Errorf("trusted USB provisioning failed")
	}
	return nil
}
