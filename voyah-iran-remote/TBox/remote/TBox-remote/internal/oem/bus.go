// Package oem resolves the current factory bus, including OEM process restarts.
package oem

import (
	"os"
	"path/filepath"
	"strings"
)

func validAddress(v string) bool {
	return strings.HasPrefix(v, "unix:abstract=") || strings.HasPrefix(v, "unix:path=")
}

// Factory process environments can retain a GUID that no longer matches the
// listening bus. sd-bus then rejects the connection before making the call.
// Resolve the local factory socket without pinning that stale bus identity.
func currentAddress(v string) string {
	parts := strings.Split(v, ",")
	out := parts[:0]
	for _, part := range parts {
		if !strings.HasPrefix(part, "guid=") {
			out = append(out, part)
		}
	}
	return strings.Join(out, ",")
}
func discover(root string) string {
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		name := entry.Name()
		if name == "" || name[0] < '0' || name[0] > '9' {
			continue
		}
		dir := filepath.Join(root, name)
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		switch strings.TrimSpace(string(comm)) {
		case "rild", "hrild", "vnsd", "modemanager":
		default:
			continue
		}
		env, _ := os.ReadFile(filepath.Join(dir, "environ"))
		for _, value := range strings.Split(string(env), "\x00") {
			if v, ok := strings.CutPrefix(value, "DBUS_SESSION_BUS_ADDRESS="); ok && validAddress(v) {
				return currentAddress(v)
			}
		}
	}
	return ""
}
func Address() string {
	if v := discover("/proc"); v != "" {
		return currentAddress(v)
	}
	if v := os.Getenv("VI_OEM_BUS_ADDRESS"); validAddress(v) {
		return currentAddress(v)
	}
	return "unix:path=/tmp/.hirain-dbus"
}
func Socket() string {
	s := strings.Split(Address(), ",")[0]
	if strings.HasPrefix(s, "unix:abstract=") {
		return "@" + strings.TrimPrefix(s, "unix:abstract=")
	}
	return strings.TrimPrefix(s, "unix:path=")
}

// Track process replacement even when the bus itself retains its address.
func ModemGeneration() string {
	entries, _ := os.ReadDir("/proc")
	var parts []string
	for _, entry := range entries {
		dir := filepath.Join("/proc", entry.Name())
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		switch strings.TrimSpace(string(comm)) {
		case "rild", "hrild":
		default:
			continue
		}
		stat, _ := os.ReadFile(filepath.Join(dir, "stat"))
		// starttime is field22, after the parenthesized comm (fields1/2).
		end := strings.LastIndexByte(string(stat), ')')
		if end < 0 {
			continue
		}
		fields := strings.Fields(string(stat)[end+1:])
		if len(fields) > 19 {
			parts = append(parts, entry.Name()+":"+fields[19])
		}
	}
	return strings.Join(parts, ",")
}
