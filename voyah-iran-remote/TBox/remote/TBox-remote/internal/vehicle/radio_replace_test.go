package vehicle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreparedRadioReplacementIdempotent(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "source")
	dst := filepath.Join(d, "target")
	os.WriteFile(src, []byte("same"), 0700)
	os.WriteFile(dst, []byte("same"), 0700)
	before, _ := os.Stat(dst)
	if e := replacePrepared(src, dst); e != nil {
		t.Fatal(e)
	}
	after, _ := os.Stat(dst)
	if !os.SameFile(before, after) || exists(dst+".old") {
		t.Fatal("unchanged file replaced/backed up")
	}
	for _, value := range []string{"new", "newer"} {
		os.WriteFile(src, []byte(value), 0700)
		if e := replacePrepared(src, dst); e != nil {
			t.Fatal(e)
		}
	}
	old, _ := os.ReadFile(dst + ".old")
	if string(old) != "same" {
		t.Fatal("original backup overwritten")
	}
}
