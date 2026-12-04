package main

import (
	"io"
	"strings"
	"testing"
)

func TestInstallErrorPreservedAcrossWrites(t *testing.T) {
	w := &installOutput{destination: io.Discard}
	for _, s := range []string{"VI_INSTALL I111 6\nERROR: I", "112\n"} {
		w.Write([]byte(s))
	}
	if w.failureCode() != "I112" {
		t.Fatal(w.failureCode())
	}
	w.Write([]byte("ERROR: I107\n"))
	if w.failureCode() != "I107" {
		t.Fatal(w.failureCode())
	}
}
func TestInstallUnknownErrorBounded(t *testing.T) {
	w := &installOutput{destination: io.Discard}
	w.Write([]byte(strings.Repeat("x", 20000)))
	if len(w.tail) > 8192 || w.failureCode() != "I190" {
		t.Fatal("unbounded or fabricated code")
	}
}
