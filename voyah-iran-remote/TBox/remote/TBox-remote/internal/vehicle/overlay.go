package vehicle

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/firmwareversion"
)

const overlayBase = Base + "/sms-runtime"

func run(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return exec.CommandContext(ctx, args[0], args[1:]...).Run()
}
func readText(p string) (string, error) { b, e := os.ReadFile(p); return string(b), e }
func exists(p string) bool              { s, e := os.Stat(p); return e == nil && s.Mode().IsRegular() }
func processIDs(name string) []int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "pidof", name).Output()
	if e != nil {
		return nil
	}
	var ids []int
	for _, p := range strings.Fields(string(out)) {
		id, e := strconv.Atoi(p)
		if e == nil && id > 1 {
			ids = append(ids, id)
		}
	}
	return ids
}
func restart(name string) error {
	if name != "hrild" && name != "rild" {
		return fail("I132")
	}
	for _, id := range processIDs(name) {
		if e := syscall.Kill(id, syscall.SIGTERM); e != nil && e != syscall.ESRCH {
			return e
		}
	}
	return nil
}
func runningExpected(target, hash string) bool {
	ids := processIDs(filepath.Base(target))
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		h, e := digest(fmt.Sprintf("/proc/%d/exe", id))
		if e != nil || h != hash {
			return false
		}
	}
	return true
}
func compatibleSMS() bool {
	address := os.Getenv("VI_OEM_BUS_ADDRESS")
	if address == "" {
		address = "unix:path=/tmp/.hirain-dbus"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "busctl", "--address="+address, "--no-pager", "--timeout=2", "introspect", "gdbus.hcommon.rild", "/gdbus/hcommon/rild", "gdbus.hcommon.rild.sms").Output()
	return e == nil && strings.Contains(string(out), ".sendSms") && strings.Contains(string(out), ".receiveSms")
}

type overlayState struct {
	Target     string `json:"target"`
	Patched    string `json:"patched"`
	Underlying string `json:"underlying"`
	Boot       string `json:"boot"`
}

func restoreSMS() error {
	stateFile := overlayBase + "/mount.json"
	if !exists(stateFile) {
		return nil
	}
	var s overlayState
	if e := readJSON(stateFile, &s); e != nil {
		return e
	}
	if s.Target != "/mnt/hirain_app/usr/bin/hrild" && s.Target != "/mnt/hirain_app/usr/bin/rild" {
		return fail("I132")
	}
	boot, e := readText("/proc/sys/kernel/random/boot_id")
	if e != nil {
		return e
	}
	if s.Boot != "" && s.Boot != strings.TrimSpace(boot) {
		return os.Remove(stateFile)
	}
	h, e := digest(s.Target)
	if e != nil {
		return e
	}
	if h != s.Patched {
		if h == s.Underlying {
			return os.Remove(stateFile)
		}
		return fail("I132")
	}
	if e = run("umount", "-l", s.Target); e != nil {
		return e
	}
	if e = os.Remove(stateFile); e != nil {
		return e
	}
	return restart(filepath.Base(s.Target))
}
func deviceVersion() (string, error) {
	_, v, e := deviceProfile()
	return v, e
}
func deviceProfile() (string, string, error) {
	path, e := versionPath()
	if e != nil {
		return "", "", e
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		return "", "", e
	}
	family, v, e := firmwareversion.Profile(raw)
	if e != nil {
		return "", "", fail("I103")
	}
	return family, v, nil
}
func prepareSMS() error {
	if e := os.MkdirAll(overlayBase, 0700); e != nil {
		return e
	}
	var target string
	for _, p := range []string{"/mnt/hirain_app/usr/bin/hrild", "/mnt/hirain_app/usr/bin/rild"} {
		if exists(p) {
			target = p
			break
		}
	}
	if target == "" {
		return fail("I132")
	}
	version, e := deviceVersion()
	if e != nil {
		return e
	}
	var profiles map[string]struct {
		Target string `json:"target"`
		File   string `json:"file"`
		Hash   string `json:"sha256"`
	}
	if e = readJSON(Base+"/bin/sms-prebuilt.json", &profiles); e != nil {
		return e
	}
	p, ok := profiles[version]
	if !ok || filepath.Base(target) != p.Target || filepath.Base(p.File) != p.File {
		return fail("I132")
	}
	source := Base + "/bin/" + p.File
	h, e := digest(source)
	if e != nil || h != p.Hash {
		return fail("I102")
	}
	current, e := digest(target)
	if e != nil {
		return e
	}
	changed := current != h
	if changed {
		// Remove our previous bind before replacing its source inode. Stacking a
		// new bind after renaming prepared-rild can fail with ENOENT on the OEM
		// kernel, and would also leave the old overlay beneath the new one.
		if exists(overlayBase + "/mount.json") {
			if e = restoreSMS(); e != nil {
				return e
			}
			current, e = digest(target)
			if e != nil {
				return e
			}
		}
		if !exists(overlayBase + "/" + p.Target + ".old") {
			if e = copyFile(target, overlayBase+"/"+p.Target+".old", 0700); e != nil {
				return e
			}
		}
		if e = copyFile(source, overlayBase+"/prepared-rild", 0700); e != nil {
			return e
		}
		if e = run("mount", "--bind", overlayBase+"/prepared-rild", target); e != nil {
			return e
		}
		boot, err := readText("/proc/sys/kernel/random/boot_id")
		if err == nil {
			err = writeJSON(overlayBase+"/mount.json", overlayState{target, h, current, strings.TrimSpace(boot)})
		}
		if err != nil {
			_ = run("umount", "-l", target)
			return err
		}
		if e = restart(p.Target); e != nil {
			return e
		}
	}
	for i := 0; i < 20; i++ {
		if runningExpected(target, h) && compatibleSMS() {
			return nil
		}
		time.Sleep(time.Second)
	}
	if changed {
		if e = restoreSMS(); e != nil {
			return e
		}
	}
	return fail("I132")
}
func antennaHooks() error {
	root := "/usr/local/lib/TBox-antenna"
	if !exists(root + "/connect.sh") {
		return nil
	}
	updates := map[string]string{}
	for _, name := range []string{"connect.sh", "rollback.sh"} {
		text, e := readText(root + "/" + name)
		if e != nil {
			return e
		}
		if strings.Contains(text, "# VI Remote SMS lifecycle") {
			updated := migrateAntennaRuntime(text)
			if updated != text {
				updates[name] = updated
			}
			continue
		}
		anchor := ". \"$BASE/common.sh\"\n"
		if strings.Count(text, anchor) != 1 {
			return fail("I132")
		}
		hook := "# VI Remote SMS lifecycle\nif [ -f /data/vi-remote/sms-runtime/mount.json ]; then /data/vi-remote/bin/r5 r03 --restore || exit 1; fi\n"
		text = strings.Replace(text, anchor, anchor+hook, 1)
		if name == "connect.sh" {
			text += "\nif [ -f /data/vi-remote/sms-enabled ]; then /data/vi-remote/bin/r5 r03 || exit 1; fi\n"
		}
		updates[name] = text
	}
	for name, text := range updates {
		if !exists(root + "/" + name + ".before-vi-sms") {
			if e := copyFile(root+"/"+name, root+"/"+name+".before-vi-sms", 0700); e != nil {
				return e
			}
		}
		if e := atomicWrite(root+"/"+name, []byte(text), 0755); e != nil {
			return e
		}
	}
	manifest := root + "/SHA256SUMS"
	if len(updates) > 0 && exists(manifest) {
		text, e := readText(manifest)
		if e != nil {
			return e
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		for i, line := range lines {
			parts := strings.Fields(line)
			if len(parts) == 2 {
				if _, ok := updates[strings.TrimLeft(parts[1], "./")]; ok {
					h, e := digest(root + "/" + strings.TrimLeft(parts[1], "./"))
					if e != nil {
						return e
					}
					lines[i] = h + "  " + parts[1]
				}
			}
		}
		return atomicWrite(manifest, []byte(strings.Join(lines, "\n")+"\n"), 0600)
	}
	return nil
}
func smsOverlay(mode string) error {
	f, e := os.OpenFile("/run/vi-remote-sms.lock", os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); e != nil {
		return e
	}
	switch mode {
	case "--antenna-hooks":
		return antennaHooks()
	case "--restore":
		return restoreSMS()
	default:
		return prepareSMS()
	}
}

// Migrate only the known obsolete invocation; retain custom network settings.
func migrateAntennaRuntime(text string) string {
	return strings.ReplaceAll(text, "/data/vi-remote/bin/python-runtime /data/vi-remote/bin/sms-runtime.py", "/data/vi-remote/bin/r5 r03")
}
