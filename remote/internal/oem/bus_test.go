package oem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFactoryBusTransports(t *testing.T) {
	for _, x := range []struct{ address, socket string }{{"", "/tmp/.hirain-dbus"}, {"unix:path=/tmp/.hirain-dbus", "/tmp/.hirain-dbus"}, {"unix:abstract=/tmp/dbus-cwrMdqoyqU,guid=old", "@/tmp/dbus-cwrMdqoyqU"}, {"tcp:host=example", "/tmp/.hirain-dbus"}} {
		t.Setenv("VI_OEM_BUS_ADDRESS", x.address)
		if Socket() != x.socket {
			t.Fatalf("%s: %s", x.address, Socket())
		}
	}
}

func TestDiscoverCurrentBusAfterRestart(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "42")
	os.Mkdir(dir, 0700)
	os.WriteFile(filepath.Join(dir, "comm"), []byte("hrild\n"), 0600)
	for _, address := range []string{"unix:abstract=/tmp/first", "unix:abstract=/tmp/second"} {
		os.WriteFile(filepath.Join(dir, "environ"), []byte("A=b\x00DBUS_SESSION_BUS_ADDRESS="+address+"\x00"), 0600)
		if got := discover(root); got != address {
			t.Fatalf("got %q", got)
		}
	}
	os.WriteFile(filepath.Join(dir, "environ"), []byte("DBUS_SESSION_BUS_ADDRESS=unix:abstract=/tmp/current,guid=stale\x00"), 0600)
	if got := discover(root); got != "unix:abstract=/tmp/current" {
		t.Fatalf("factory GUID retained: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "comm"), []byte("unrelated\n"), 0600)
	if discover(root) != "" {
		t.Fatal("trusted unrelated process")
	}
}

func TestAddressDropsStaleFactoryGUID(t *testing.T) {
	for _, address := range []string{"unix:abstract=/tmp/current", "unix:path=/tmp/current"} {
		t.Setenv("VI_OEM_BUS_ADDRESS", address+",guid=stale")
		if got := Address(); got != address {
			t.Fatalf("got %q want %q", got, address)
		}
	}
}
