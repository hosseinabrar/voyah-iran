package vehicle

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

const radioBase = Base + "/radio"
const radioWork = "/mnt/ota/vi-remote-radio"

func copyFile(src, dst string, mode os.FileMode) error {
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	out, e := os.CreateTemp(filepath.Dir(dst), ".w-")
	if e != nil {
		return e
	}
	defer os.Remove(out.Name())
	if e = out.Chmod(mode); e == nil {
		_, e = io.Copy(out, f)
	}
	if e == nil {
		e = out.Sync()
	}
	ce := out.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(out.Name(), dst)
}
func replacePrepared(src, dst string) error {
	for _, p := range []string{dst, dst + ".old"} {
		if s, e := os.Lstat(p); e == nil && s.Mode()&os.ModeSymlink != 0 {
			return fail("I311")
		}
	}
	// Avoid replacing an unchanged live image (and creating needless backups).
	if current, e := digest(dst); e == nil {
		if wanted, e := digest(src); e == nil && current == wanted {
			return nil
		}
	}
	if exists(dst) && !exists(dst+".old") {
		if e := copyFile(dst, dst+".old", 0700); e != nil {
			return e
		}
	}
	return copyFile(src, dst, 0700)
}

type RadioSlot struct {
	Logical, Actual string
	Capacity        int64
}

var mtdPattern = regexp.MustCompile(`mtd(\d+):\s+([0-9a-f]+)\s+[0-9a-f]+\s+"([^"]+)"`)

func RadioPartitions(text, active string) ([]RadioSlot, error) {
	type row struct {
		id       string
		capacity int64
	}
	rows := map[string]row{}
	system := ""
	for _, m := range mtdPattern.FindAllStringSubmatch(text, -1) {
		cap, e := strconv.ParseInt(m[2], 16, 64)
		if e != nil {
			return nil, fail("I312")
		}
		rows[m[3]] = row{m[1], cap}
		if m[1] == strings.TrimSpace(active) {
			if system != "" {
				return nil, fail("I312")
			}
			system = m[3]
		}
	}
	suffix := ""
	if system == "system_b" {
		suffix = "_b"
	} else if system != "system" {
		return nil, fail("I312")
	}
	var slots []RadioSlot
	for _, name := range []string{"md1img", "md1dsp"} {
		r, ok := rows[name+suffix]
		if !ok {
			return nil, fail("I312")
		}
		slots = append(slots, RadioSlot{name, name + suffix, r.capacity})
	}
	return slots, nil
}
func unpackRadio(src, dst string) error {
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	var total int64
	for {
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		name := h.Name
		if h.Typeflag != tar.TypeReg || filepath.IsAbs(name) || strings.Contains(name, "\\") || seen[name] {
			return fail("I102")
		}
		for _, part := range strings.Split(name, "/") {
			if part == ".." {
				return fail("I102")
			}
		}
		total += h.Size
		if h.Size < 0 || total > 128<<20 {
			return fail("I102")
		}
		seen[name] = true
		path := filepath.Join(dst, name)
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return e
		}
		out, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			return e
		}
		_, e = io.Copy(out, tr)
		ce := out.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			return e
		}
	}
}

type RadioImage struct {
	Partition string `json:"partition"`
	File      string `json:"file"`
	Hash      string `json:"sha256"`
	Size      int64  `json:"size"`
}

func applyRadio(stage, version string) (reboot bool, resultErr error) {
	family, installed, profileErr := deviceProfile()
	if profileErr != nil || installed != version {
		return false, fail("I103")
	}
	if e := os.MkdirAll(radioBase, 0700); e != nil {
		return false, e
	}
	// X mounts its large storage at hirain_extdata; C uses OTA. Never create
	// the workspace on the read-only root when the expected volume is absent.
	volume := "/mnt/ota"
	volumeCode := "ota"
	if family == "H97X" {
		volume = "/mnt/hirain_extdata"
		volumeCode = "extdata"
	}
	radioWork := volume + "/vi-remote-radio"
	if e := run("mountpoint", "-q", volume); e != nil {
		fmt.Printf("VI_DIAG radio_volume=%s mounted=0\n", volumeCode)
		return false, fail("I318")
	}
	if e := os.MkdirAll(radioWork, 0700); e != nil {
		return false, e
	}
	if e := os.RemoveAll(radioBase + "/prepared"); e != nil {
		return false, e
	}
	var free syscall.Statfs_t
	if e := syscall.Statfs(radioWork, &free); e != nil {
		return false, e
	}
	fmt.Printf("VI_DIAG radio_volume=%s available_kib=%d required_kib=262144\n", volumeCode, int64(free.Bavail)*int64(free.Bsize)/1024)
	if int64(free.Bavail)*int64(free.Bsize) < 256<<20 {
		return false, fail("I319")
	}
	unpack := radioWork + "/prepared"
	defer os.RemoveAll(unpack)
	if e := os.RemoveAll(unpack); e != nil {
		return false, e
	}
	if e := os.Mkdir(unpack, 0700); e != nil {
		return false, e
	}
	if e := unpackRadio(stage+"/radio-prebuilt.tar.gz", unpack); e != nil {
		return false, e
	}
	if family == "H97X" {
		target := "/usr/local/lib/TBox-antenna"
		if e := os.MkdirAll(target, 0700); e != nil {
			return false, e
		}
		// SMS can be mounted over the antenna image and its shared mount aliases.
		// Detach it before replacing files, and restore SMS even on update failure.
		if e := restoreSMS(); e != nil {
			return false, e
		}
		defer func() {
			if e := prepareSMS(); e != nil && resultErr == nil {
				resultErr = e
			}
		}()
		source := unpack + "/2.0.7"
		if e := run("/bin/sh", source+"/preflight.sh"); e != nil {
			return false, e
		}
		entries, e := os.ReadDir(source)
		if e != nil {
			return false, e
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				return false, fail("I102")
			}
			if e = replacePrepared(source+"/"+entry.Name(), target+"/"+entry.Name()); e != nil {
				return false, e
			}
		}
		profile := "/home/root/.profile"
		text, e := readText(profile)
		if e != nil && !os.IsNotExist(e) {
			return false, e
		}
		if !strings.Contains(text, "# TBox-antenna boot hook") {
			if exists(profile) && !exists(profile+".old") {
				if e = copyFile(profile, profile+".old", 0600); e != nil {
					return false, e
				}
			}
			text += "\n# TBox-antenna boot hook\ncase \"$(tty 2>/dev/null)\" in\n /dev/ttyS0|/dev/ttyGS1) /bin/sh /usr/local/lib/TBox-antenna/bootstrap.sh >/tmp/TBox-antenna-bootstrap.log 2>&1 ;;\nesac\n"
			if e = atomicWrite(profile, []byte(text), 0600); e != nil {
				return false, e
			}
		}
		if e = atomicWrite(target+"/enabled", nil, 0600); e != nil {
			return false, e
		}
		if e = antennaHooks(); e != nil {
			return false, e
		}
		if e = run("/bin/sh", target+"/bootstrap.sh"); e != nil {
			return false, fail("I313")
		}
		if e = run("systemctl", "start", "TBox-antenna.service"); e != nil {
			return false, fail("I313")
		}
		if !exists(target + "/ready") {
			return false, fail("I313")
		}
		return false, atomicWrite(radioBase+"/ready", []byte(version), 0600)
	}
	var profiles map[string]struct {
		Images []RadioImage `json:"images"`
	}
	if e := readJSON(unpack+"/profiles.json", &profiles); e != nil {
		return false, e
	}
	mtd, e := readText("/proc/mtd")
	if e != nil {
		return false, e
	}
	active, e := readText("/sys/class/ubi/ubi0/mtd_num")
	if e != nil {
		return false, e
	}
	slots, e := RadioPartitions(mtd, active)
	if e != nil {
		return false, e
	}
	images := map[string]RadioImage{}
	for _, v := range profiles[version].Images {
		images[v.Partition] = v
	}
	var disk syscall.Statfs_t
	if e = syscall.Statfs(radioWork, &disk); e != nil {
		return false, e
	}
	required := int64(42 << 20)
	for _, s := range slots {
		if !exists(radioBackup(s.Actual)) {
			required += s.Capacity
		}
	}
	if int64(disk.Bavail)*int64(disk.Bsize) < required {
		return false, fail("I314")
	}
	type pendingImage struct {
		actual, src, backup string
		image               RadioImage
	}
	var pending []pendingImage
	for _, slot := range slots {
		image, ok := images[slot.Logical]
		if !ok || image.Size <= 0 || image.Size > slot.Capacity || filepath.IsAbs(image.File) || strings.Contains(image.File, "..") {
			return false, fail("I102")
		}
		src := unpack + "/" + image.File
		hash, e := digest(src)
		st, se := os.Stat(src)
		if e != nil || se != nil || hash != image.Hash || st.Size() != image.Size {
			return false, fail("I102")
		}
		current := radioWork + "/" + slot.Actual + ".read"
		if e = run("mtdimg", "-n", strconv.FormatInt(image.Size, 10), "--read", slot.Actual, current); e != nil {
			return false, e
		}
		h, e := digest(current)
		if e != nil {
			return false, e
		}
		if e = os.Remove(current); e != nil {
			return false, e
		}
		if h == image.Hash {
			continue
		}
		backup := radioBackup(slot.Actual)
		if !exists(backup) {
			if e = run("mtdimg", "-n", strconv.FormatInt(slot.Capacity, 10), "--read", slot.Actual, backup+".new"); e != nil {
				return false, e
			}
			info, e := os.Stat(backup + ".new")
			if e != nil || info.Size() != slot.Capacity {
				return false, fail("I314")
			}
			sum, e := digest(backup + ".new")
			if e != nil {
				return false, e
			}
			if e = os.Rename(backup+".new", backup); e != nil {
				return false, e
			}
			if e = atomicWrite(backup+".sha256", []byte(sum), 0600); e != nil {
				return false, e
			}
		}
		sum, e := digest(backup)
		expected, se := readText(backup + ".sha256")
		if e != nil || se != nil || sum != strings.TrimSpace(expected) {
			return false, fail("I314")
		}
		pending = append(pending, pendingImage{slot.Actual, src, backup, image})
	}
	var changed []pendingImage
	applyErr := func() error {
		for _, p := range pending {
			changed = append(changed, p)
			if e := run("mtdimg", "--flash", p.actual, p.src, "-s", "1"); e != nil {
				return e
			}
			check := radioWork + "/" + p.actual + ".read"
			if e := run("mtdimg", "-n", strconv.FormatInt(p.image.Size, 10), "--read", p.actual, check); e != nil {
				return e
			}
			h, e := digest(check)
			if e != nil || h != p.image.Hash {
				return fail("I315")
			}
			if e = os.Remove(check); e != nil {
				return e
			}
		}
		return nil
	}()
	if applyErr != nil {
		for i := len(changed) - 1; i >= 0; i-- {
			p := changed[i]
			if e = run("mtdimg", "--flash", p.actual, p.backup, "-s", "1"); e != nil {
				return false, fail("I317")
			}
			st, e := os.Stat(p.backup)
			if e != nil {
				return false, fail("I317")
			}
			check := radioWork + "/" + p.actual + ".restore-check"
			if e = run("mtdimg", "-n", fmt.Sprint(st.Size()), "--read", p.actual, check); e != nil {
				return false, fail("I317")
			}
			h, e := digest(check)
			want, we := digest(p.backup)
			if e != nil || we != nil || h != want {
				return false, fail("I317")
			}
			_ = os.Remove(check)
		}
		return false, applyErr
	}
	if len(pending) > 0 {
		boot, e := readText("/proc/sys/kernel/random/boot_id")
		if e != nil {
			return false, e
		}
		if e = atomicWrite(radioBase+"/reboot-from", []byte(strings.TrimSpace(boot)), 0600); e != nil {
			return false, e
		}
	}
	if e = atomicWrite(radioBase+"/ready", []byte(version), 0600); e != nil {
		return false, e
	}
	return len(pending) > 0, run("sync")
}

// Retain an existing original backup across an installer update.
func radioBackup(partition string) string {
	legacy := radioBase + "/" + partition + ".old"
	if exists(legacy) {
		return legacy
	}
	return radioWork + "/" + partition + ".old"
}
