package vehicle

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const presentationMarker = "/run/vi-r8-off"
const presentationState = Base + "/.p8"
const presentationBase = Base + "/ivi-runtime"
const presentationTarget = "/mnt/hirain_app/usr/bin/ivi"
const presentationChain = "VI_R8"

type presentationSetting struct {
	Enabled bool `json:"enabled"`
}

func presentationEnabled() (bool, error) {
	return readPresentationSetting(presentationState)
}

func readPresentationSetting(path string) (bool, error) {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return true, nil
	}
	if e != nil {
		return false, e
	}
	var s presentationSetting
	if e = json.Unmarshal(b, &s); e != nil {
		return false, e
	}
	return s.Enabled, nil
}
func presentationLAN() (string, error) {
	interfaces, e := net.Interfaces()
	if e != nil {
		return "", e
	}
	for _, i := range interfaces {
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			if strings.HasPrefix(a.String(), "172.16.104.20/") {
				return i.Name, nil
			}
		}
	}
	return "", fmt.Errorf("headunit interface unavailable")
}
func presentationRules(ipv6 bool, iface string) [][]string {
	if ipv6 {
		return [][]string{{"-i", iface, "-o", "ccmni+", "-j", "REJECT"}}
	}
	rules := [][]string{}
	for _, ip := range []string{"172.16.104.40/32", "172.16.110.40/32", "172.16.120.40/32"} {
		rules = append(rules, []string{"-s", ip, "-o", "ccmni+", "-j", "REJECT"})
	}
	return rules
}
func presentationFirewall(enabled bool) error {
	iface, e := presentationLAN()
	if e != nil {
		return e
	}
	for _, tool := range []string{"iptables", "ip6tables"} {
		if e = run(tool, "-w", "3", "-S", "FORWARD"); e != nil {
			return e
		}
		if enabled {
			for n := 0; n < 8; n++ {
				if run(tool, "-w", "3", "-C", "FORWARD", "-j", presentationChain) != nil {
					break
				}
				if e = run(tool, "-w", "3", "-D", "FORWARD", "-j", presentationChain); e != nil {
					return e
				}
			}
			if run(tool, "-w", "3", "-S", presentationChain) == nil {
				if e = run(tool, "-w", "3", "-F", presentationChain); e != nil {
					return e
				}
				if e = run(tool, "-w", "3", "-X", presentationChain); e != nil {
					return e
				}
			}
		} else {
			if run(tool, "-w", "3", "-S", presentationChain) != nil {
				if e = run(tool, "-w", "3", "-N", presentationChain); e != nil {
					return e
				}
			}
			for _, r := range presentationRules(tool == "ip6tables", iface) {
				if run(append([]string{tool, "-w", "3", "-C", presentationChain}, r...)...) != nil {
					if e = run(append([]string{tool, "-w", "3", "-A", presentationChain}, r...)...); e != nil {
						return e
					}
				}
			}
			if run(tool, "-w", "3", "-C", "FORWARD", "-j", presentationChain) != nil {
				if e = run(tool, "-w", "3", "-I", "FORWARD", "1", "-j", presentationChain); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
func preparePresentation() error {
	version, e := deviceVersion()
	if e != nil {
		return e
	}
	var profiles map[string]struct {
		File string `json:"file"`
		Hash string `json:"sha256"`
	}
	if e = readJSON(Base+"/bin/ivi-prebuilt.json", &profiles); e != nil {
		return e
	}
	p, ok := profiles[version]
	if !ok || filepath.Base(p.File) != p.File {
		return fail("unsupported")
	}
	source := Base + "/bin/" + p.File
	h, e := digest(source)
	if e != nil || h != p.Hash {
		return fail("I102")
	}
	current, e := digest(presentationTarget)
	if e != nil {
		return e
	}
	if current == h && runningExpected(presentationTarget, h) {
		return nil
	}
	if e = os.MkdirAll(presentationBase, 0700); e != nil {
		return e
	}
	if current != h {
		if !exists(presentationBase + "/ivi.old") {
			if e = copyFile(presentationTarget, presentationBase+"/ivi.old", 0700); e != nil {
				return e
			}
		}
		if e = copyFile(source, presentationBase+"/prepared", 0700); e != nil {
			return e
		}
		if e = run("mount", "--bind", presentationBase+"/prepared", presentationTarget); e != nil {
			return e
		}
	}
	for _, pid := range processIDs("ivi") {
		if e = syscall.Kill(pid, syscall.SIGTERM); e != nil && e != syscall.ESRCH {
			return e
		}
	}
	for n := 0; n < 40; n++ {
		if runningExpected(presentationTarget, h) {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	_ = run("umount", "-l", presentationTarget)
	for _, pid := range processIDs("ivi") {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	return fail("presentation_unavailable")
}
func setPresentation(enabled bool) error {
	// Block forwarding before restarting the reporting process. A reporting
	// failure must never re-enable Internet after a saved disable request.
	if e := presentationFirewall(enabled); e != nil {
		return e
	}
	if enabled {
		e := os.Remove(presentationMarker)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		return nil
	}
	if e := atomicWrite(presentationMarker, []byte("1\n"), 0600); e != nil {
		return e
	}
	return preparePresentation()
}
func presentation(args []string) (Object, error) {
	// The helper is private. Phone authorization remains in the agent dispatcher.
	if len(args) != 1 {
		return nil, fail("invalid")
	}
	lock, e := os.OpenFile(Base+"/.p8.lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return nil, fail("busy")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	old, e := presentationEnabled()
	if e != nil {
		return nil, e
	}
	enabled := old
	switch args[0] {
	case "status":
		return Object{"status": "ok", "enabled": old}, nil
	case "restore":
	case "on":
		enabled = true
	case "off":
		enabled = false
	default:
		return nil, fail("invalid")
	}
	if e = setPresentation(enabled); e != nil {
		_ = setPresentation(old)
		return nil, e
	}
	if args[0] != "restore" {
		if e = savePresentationSetting(presentationState, enabled); e != nil {
			_ = setPresentation(old)
			return nil, e
		}
	}
	return Object{"status": "confirmed", "enabled": enabled}, nil
}

// Sync the containing directory as well as the file: a successful reply must
// survive power loss, not merely an orderly service restart.
func savePresentationSetting(path string, enabled bool) error {
	if e := writeJSON(path, presentationSetting{enabled}); e != nil {
		return e
	}
	dir, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
