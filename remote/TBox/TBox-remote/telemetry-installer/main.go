package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"voyah/remote/internal/installbundle"
)

func main() {
	credential := flag.String("credential", os.Getenv("VI_TBOX_USB_CREDENTIAL"), "private signed installer credential (never package it)")
	resetPresence := flag.Bool("reset-presence", false, "trusted USB recovery; revoke phones and re-enroll headunit")
	uninstall := flag.Bool("uninstall", false, "disable remote and retain user data")
	channelKey := flag.String("channel-key", "", "private per-vehicle credential file for trusted USB provisioning")
	provisionHU := flag.Bool("provision-headunit", false, "provision the connected headunit only")
	huSerial := flag.String("serial", "", "headunit ADB serial for provisioning")
	root := flag.String("root", ".", "package root")
	flag.Parse()
	public, authErr := authorizeInstaller(*credential)
	if authErr != nil {
		fmt.Println("ERROR: I101")
		os.Exit(1)
	}
	manifest, packageErr := verifyInstallerPayload(*root, public)
	if packageErr != nil {
		fmt.Println("ERROR: I102")
		os.Exit(1)
	}
	platform, name := "macos", "adb"
	if runtime.GOOS == "windows" {
		platform, name = "windows", "adb.exe"
	}
	adb := filepath.Join(*root, "tools", platform, name)
	if _, err := os.Stat(adb); os.IsNotExist(err) {
		// Source-tree compatibility; tester archives carry their own tools.
		adb = filepath.Join(*root, "..", "TBox-antenna", "tools", platform, name)
	}
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		b, e := exec.CommandContext(ctx, adb, args...).CombinedOutput()
		return string(b), e
	}
	fail := func(s string) { fmt.Println("ERROR:", s); os.Exit(1) }
	if *provisionHU {
		if *channelKey == "" || *huSerial == "" {
			fail("Headunit provisioning requires --channel-key and --serial")
		}
		if err := provisionChannel(adb, *huSerial, *channelKey, true); err != nil {
			fail(err.Error())
		}
		fmt.Println("DONE: Headunit channel provisioned")
		return
	}
	out, e := run("devices")
	if e != nil {
		fail(out)
	}
	serial := ""
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[1] != "device" {
			continue
		}
		if s, e := run("-s", f[0], "shell", "{ test -f /mnt/hirain_app/etc/software_versions.xml || test -f /mnt/hirain_app/usr/etc/software_versions.xml; } && echo VI_TBOX"); e == nil && strings.Contains(s, "VI_TBOX") {
			if serial != "" {
				fail("Connect only one T-box")
			}
			serial = f[0]
		}
	}
	if serial == "" {
		fail("No authorized T-box connected")
	}
	fmt.Println("DONE: T-box detected")
	versionXML, versionErr := run("-s", serial, "shell", "cat /mnt/hirain_app/usr/etc/software_versions.xml 2>/dev/null || cat /mnt/hirain_app/etc/software_versions.xml")
	if versionErr != nil {
		fail("I103")
	}
	if _, versionErr = installbundle.Version([]byte(versionXML)); versionErr != nil {
		fail("I103")
	}
	if *uninstall {
		out, err := run("-s", serial, "shell", "test -f /data/vi-remote/bin/uninstall.sh && /bin/sh /data/vi-remote/bin/uninstall.sh")
		fmt.Print(out)
		if err != nil {
			fail("Uninstall failed; inspect the error above")
		}
		return
	}

	if *resetPresence {
		if *channelKey == "" {
			fail("Presence recovery requires a newly provisioned --channel-key")
		}
		// Stop the only state writer before resetting. Failure leaves it stopped.
		if _, err := run("-s", serial, "shell", "systemctl stop vi-remote-agent.service && ! systemctl is-active --quiet vi-remote-agent.service && /data/vi-remote/bin/r1 --reset-presence"); err != nil {
			fail("Presence recovery failed")
		}
	}
	if *channelKey != "" {
		if err := provisionChannel(adb, serial, *channelKey, false); err != nil {
			fail(err.Error())
		}
	}
	// Create a per-vehicle channel on first trusted installation. Keep it on updates.
	if _, err := run("-s", serial, "shell", "test -f /usr/local/lib/vi-remote/.c8 && test $(wc -c < /usr/local/lib/vi-remote/.c8) -eq 64"); err != nil {
		key := make([]byte, 32)
		if _, e := rand.Read(key); e != nil {
			fail("I305")
		}
		file, e := os.CreateTemp("", "vi-channel-")
		if e != nil {
			fail("I305")
		}
		path := file.Name()
		defer os.Remove(path)
		if _, e = file.WriteString(hex.EncodeToString(key)); e != nil {
			file.Close()
			fail("I305")
		}
		file.Close()
		if e = provisionChannel(adb, serial, path, false); e != nil {
			fail("I305")
		}
		os.Remove(path)
	}

	if s, e := run("-s", serial, "shell", "mkdir -p /tmp/vi-remote-install"); e != nil {
		fail(s)
	}
	// The same early guard is used by macOS, Windows and headunit installation.
	for _, name := range []string{"vi-setup", "install-guard.sh", "manifest.json", "manifest.sig"} {
		if _, e := run("-s", serial, "push", filepath.Join(*root, "telemetry-payload", name), "/tmp/vi-remote-install/"+name); e != nil {
			fail("I104")
		}
	}
	if out, e := run("-s", serial, "shell", "chmod 700 /tmp/vi-remote-install/vi-setup && /tmp/vi-remote-install/vi-setup --prepare /tmp/vi-remote-install"); e != nil || !strings.Contains(out, "VI_INSTALL_PREPARED") {
		fail("I106")
	}
	for _, f := range manifest.Files {
		if _, e := run("-s", serial, "push", filepath.Join(*root, "telemetry-payload", f.Name), "/tmp/vi-remote-install/"+f.Name); e != nil {
			fail("I104")
		}
	}
	// Derive checksums from the authenticated manifest, never a mutable sidecar.
	checksums := ""
	for _, f := range manifest.Files {
		checksums += f.SHA256 + "  " + f.Name + "\n"
	}
	checksumFile, err := os.CreateTemp("", "vi-install-checksums-")
	if err != nil {
		fail("I104")
	}
	defer os.Remove(checksumFile.Name())
	if _, err = checksumFile.WriteString(checksums); err != nil {
		checksumFile.Close()
		fail("I104")
	}
	checksumFile.Close()
	if _, err = run("-s", serial, "push", checksumFile.Name(), "/tmp/vi-remote-install/SHA256SUMS"); err != nil {
		fail("I104")
	}
	fmt.Println("DONE: Package transferred")
	for _, name := range []string{"manifest.json", "manifest.sig"} {
		if _, e := run("-s", serial, "push", filepath.Join(*root, "telemetry-payload", name), "/tmp/vi-remote-install/"+name); e != nil {
			fail("I104")
		}
	}
	s, e := run("-s", serial, "shell", "chmod 700 /tmp/vi-remote-install/vi-setup && /tmp/vi-remote-install/vi-setup /tmp/vi-remote-install")
	fmt.Print(s)
	if strings.Contains(s, "VI_INSTALL_REBOOT") {
		ready := false
		for n := 0; n < 90; n++ {
			time.Sleep(2 * time.Second)
			out, err := run("-s", serial, "shell", "/bin/sh /data/vi-remote/bin/install-status.sh")
			if err == nil && strings.Contains(out, "complete I299") {
				ready = true
				break
			}
		}
		if !ready {
			fail("I208")
		}
		return
	}
	if e != nil || !strings.Contains(s, "SUCCESS: Installation complete;") {
		fail("Installation failed; inspect the error above")
	}
}
