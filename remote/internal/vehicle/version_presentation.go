package vehicle

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"voyah/remote/internal/firmwareversion"
)

func versionOperation(restore bool) error {
	if e := os.MkdirAll(filepath.Join(Base, "version-presentation"), 0700); e != nil {
		return e
	}
	lock, e := os.OpenFile(filepath.Join(Base, "version-presentation", "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return e
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if e = versionPresentation(restore); e != nil {
		return e
	}
	return syncPresentedVersion(!restore)
}
func versionPath() (string, error) {
	for _, p := range []string{"/mnt/hirain_app/usr/etc/software_versions.xml", "/mnt/hirain_app/etc/software_versions.xml"} {
		if exists(p) {
			return p, nil
		}
	}
	return "", fail("I103")
}
func versionPresentation(restore bool) error {
	target, e := versionPath()
	if e != nil {
		return e
	}
	raw, e := os.ReadFile(target)
	if e != nil {
		return e
	}
	v, e := firmwareversion.Version(raw)
	if e != nil {
		return fail("I103")
	}
	dir := filepath.Join(Base, "version-presentation", v)
	file := filepath.Join(dir, "software_versions.xml")
	if restore {
		own, e := os.ReadFile(file)
		if e != nil {
			return nil
		}
		if !bytes.Equal(raw, own) {
			return nil
		}
		if e = run("mountpoint", "-q", target); e != nil {
			return nil
		}
		return run("umount", target)
	}
	masked, e := firmwareversion.Mask(raw)
	if e != nil {
		return fail("I103")
	}
	if bytes.Equal(raw, masked) {
		return nil
	}
	if run("mountpoint", "-q", target) == nil {
		own, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(raw, own) {
			return fmt.Errorf("version config already mounted; refusing foreign overlay")
		}
		if err = run("umount", target); err != nil {
			return err
		}
		// If replacing our overlay fails, restore the previous presentation.
		defer func() {
			if run("mountpoint", "-q", target) != nil {
				if atomicWrite(file, raw, 0644) == nil {
					_ = run("mount", "--bind", file, target)
				}
			}
		}()
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	old := filepath.Join(dir, "software_versions.xml.old")
	if !exists(old) {
		if e = atomicWrite(old, raw, 0600); e != nil {
			return e
		}
	}
	if e = atomicWrite(file, masked, 0644); e != nil {
		return e
	}
	if e = run("mount", "--bind", file, target); e != nil {
		return e
	}
	actual, e := os.ReadFile(target)
	if e != nil || !bytes.Equal(actual, masked) {
		_ = run("umount", target)
		return fmt.Errorf("version overlay verification failed")
	}
	return nil
}

// Refresh the OEM system-variable cache as well as the file; modemanager may
// already have read the file before the serial-autologin boot hook runs.
func syncPresentedVersion(present bool) error {
	target, e := versionPath()
	if e != nil {
		return e
	}
	raw, e := os.ReadFile(target)
	if e != nil {
		return e
	}
	realOEM, e := firmwareversion.Value(raw, firmwareversion.OEM)
	if e != nil {
		return e
	}
	realVersion, e := firmwareversion.Version(raw)
	if e != nil {
		return e
	}
	realPart, e := firmwareversion.Value(raw, firmwareversion.Part)
	if e != nil {
		return e
	}
	path := "/mnt/hirain_app/usr/lib/libhframework.so"
	hash, e := digest(path)
	if e != nil {
		return e
	}
	kind := map[string]string{"9a876f8a7fd957b87575a2866ba76ee35aed90980a9cd4aba09584df533dde3b": "16SystemParamProxy", "c4c1aa8a816f62a4a37294500d3d9e7f487c72ef015f183916ef0bd304d70ec4": "15SysManagerProxy"}[hash]
	if kind == "" {
		return fail("profile_unavailable")
	}
	lib := openLibrary(path)
	obj := lib.call("_ZN6hirain9SingletonI" + kind + "E11getInstanceEv")
	if obj == 0 {
		return fail("native_unavailable")
	}
	a := newArena()
	displayOEM, displayVersion, displayPart := realOEM, realVersion, realPart
	if present {
		displayOEM = "H97X3630812AF"
		displayVersion = "2.0.7"
		displayPart = firmwareversion.XPart
	}
	for _, pair := range [][2]string{{firmwareversion.OEM + "_orig", realOEM}, {firmwareversion.TBox + "_orig", realVersion}, {firmwareversion.Part + "_orig", realPart}, {firmwareversion.Part, displayPart}, {firmwareversion.OEM, displayOEM}, {firmwareversion.TBox, displayVersion}} {
		key, value := a.text(pair[0]), a.text(pair[1])
		if int32(lib.call("_ZN"+kind+"17setSystemVariableERKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEES7_", obj, key, value)) != 1 {
			return fmt.Errorf("OEM version cache update failed")
		}
		result := a.text("")
		if int32(lib.call("_ZN"+kind+"17getSystemVariableERKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEERS5_", obj, key, result)) != 1 {
			return fmt.Errorf("OEM version cache read failed")
		}
		size := u64(result + 8)
		if size > 128 || string(nativeBytes(u64(result), int(size))) != pair[1] {
			return fmt.Errorf("OEM version cache verification failed")
		}
	}
	return nil
}
