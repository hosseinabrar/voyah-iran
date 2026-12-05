package vehicle

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPresentationSettingSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".p8")
	if enabled, err := readPresentationSetting(path); err != nil || !enabled {
		t.Fatal(enabled, err)
	}
	for _, want := range []bool{false, false, true, false} {
		if err := savePresentationSetting(path, want); err != nil {
			t.Fatal(err)
		}
		// Re-open from disk; no process/global state or uptime is consulted.
		for n := 0; n < 3; n++ {
			got, err := readPresentationSetting(path)
			if err != nil || got != want {
				t.Fatal(got, err, want)
			}
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	if err := os.WriteFile(path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if enabled, err := readPresentationSetting(path); enabled || err == nil {
		t.Fatal("corruption must not authorize Internet")
	}
}

func TestPresentationRulesLeaveLocalAndOwnTrafficAlone(t *testing.T) {
	want := [][]string{
		{"-s", "172.16.104.40/32", "-o", "ccmni+", "-j", "REJECT"},
		{"-s", "172.16.110.40/32", "-o", "ccmni+", "-j", "REJECT"},
		{"-s", "172.16.120.40/32", "-o", "ccmni+", "-j", "REJECT"},
	}
	if !reflect.DeepEqual(presentationRules(false, "eth2"), want) {
		t.Fatal("unexpected IPv4 scope")
	}
	if !reflect.DeepEqual(presentationRules(true, "eth2"), [][]string{{"-i", "eth2", "-o", "ccmni+", "-j", "REJECT"}}) {
		t.Fatal("unexpected IPv6 scope")
	}
}
