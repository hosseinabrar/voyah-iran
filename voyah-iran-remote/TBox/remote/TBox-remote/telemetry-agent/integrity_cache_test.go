package main

import "testing"

func TestInstallationRefreshAfterIncompleteCache(t *testing.T) {
	var c integrityCache
	calls := 0
	ready := false
	verify := func() bool { calls++; return ready }
	if c.check(false, verify) {
		t.Fatal("incomplete accepted")
	}
	ready = true
	if c.check(false, verify) || calls != 1 {
		t.Fatal("ordinary cache changed")
	}
	if !c.check(true, verify) || calls != 2 {
		t.Fatal("installation completion stayed stale")
	}
	if !c.check(false, verify) || calls != 2 {
		t.Fatal("fresh result not cached")
	}
	ready = false
	if c.check(true, verify) {
		t.Fatal("fresh verification bypassed integrity failure")
	}
}
