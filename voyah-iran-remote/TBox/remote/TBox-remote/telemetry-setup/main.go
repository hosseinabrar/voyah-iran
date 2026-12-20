package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"voyah/remote/TBox/remote/TBox-remote/internal/hardening"
	"voyah/remote/TBox/remote/TBox-remote/internal/installbundle"
)

var installAuthority string

func main() {
	hardening.Process()
	if len(os.Args) == 3 && os.Args[1] == "--guard-check" {
		guardCheck(os.Args[2])
		return
	}
	prepare := len(os.Args) == 3 && os.Args[1] == "--prepare"
	if prepare {
		os.Args = []string{os.Args[0], os.Args[2]}
	}
	if len(os.Args) != 2 {
		fail("I100")
	}
	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		fail("I104")
	}
	key, e := base64.RawStdEncoding.DecodeString(installAuthority)
	if e != nil || len(key) != 32 {
		fail("I102")
	}
	raw, e := os.ReadFile(filepath.Join(root, "manifest.json"))
	if e != nil {
		fail("I102")
	}
	sig, e := os.ReadFile(filepath.Join(root, "manifest.sig"))
	if e != nil {
		fail("I102")
	}
	if prepare {
		if installbundle.VerifyPreparation(root, raw, sig, ed25519.PublicKey(key)) != nil {
			fail("I102")
		}
		command := exec.Command("/bin/sh", filepath.Join(root, "install-guard.sh"), "start")
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
		if command.Run() != nil {
			fail("I106")
		}
		fmt.Println("VI_INSTALL_PREPARED")
		return
	}
	m, e := installbundle.Verify(root, raw, sig, ed25519.PublicKey(key))
	if e != nil {
		fail("I102")
	}
	// A signature, not an editable SHA256SUMS file, authorizes execution.
	var sums strings.Builder
	for _, f := range m.Files {
		fmt.Fprintf(&sums, "%s  %s\n", f.SHA256, f.Name)
	}
	if os.WriteFile(filepath.Join(root, "SHA256SUMS"), []byte(sums.String()), 0600) != nil {
		fail("I104")
	}
	lock, e := os.OpenFile("/run/vi-setup.lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		fail("I105")
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		fail("I105")
	}
	command := exec.Command("/bin/sh", filepath.Join(root, "install.sh"))
	command.Dir = root
	command.Env = append(os.Environ(), "VI_INSTALL_STAGE="+root, "PYTHONDONTWRITEBYTECODE=1")
	output := &installOutput{destination: os.Stdout}
	command.Stdout = output
	command.Stderr = output
	if command.Run() != nil {
		fail(output.failureCode())
	}
	before, _ := os.ReadFile("/data/vi-remote/radio/reboot-from")
	boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if len(before) > 0 && strings.TrimSpace(string(before)) == strings.TrimSpace(string(boot)) {
		fmt.Println("VI_INSTALL_REBOOT")
		os.Stdout.Sync()
		if exec.Command("/bin/sh", "-c", "(sleep 3; /sbin/reboot) >/dev/null 2>&1 </dev/null &").Run() != nil {
			fail("I316")
		}
		return
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"complete": true, "versionCode": m.VersionCode})
}
func fail(code string) { fmt.Println("VI_INSTALL_ERROR " + code); os.Exit(1) }
