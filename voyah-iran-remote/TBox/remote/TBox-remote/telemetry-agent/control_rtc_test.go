package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRTCUsesAbsoluteUnixDeadline(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "args")
	t.Setenv("VI_RTC_TEST_ARGS", output)
	os.WriteFile(filepath.Join(dir, "busctl"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$VI_RTC_TEST_ARGS\"\nprintf 'bs true \"vi-remote-controls\"\\n'\n"), 0700)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, delta := range []time.Duration{10 * time.Minute, 24 * time.Hour, 7 * 24 * time.Hour, 5 * time.Second} {
		due := time.Now().Add(delta).UnixMilli()
		s := service{}
		s.controls.scheduled = []scheduledControl{{Due: due + 60000}, {Due: due - 30000, Waiting: true}, {Due: due - 40000, Claimed: true}, {Due: due}}
		before := time.Now().Unix()
		if err := s.armControlRTC(); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(output)
		args := strings.Fields(string(b))
		at, err := strconv.ParseInt(args[len(args)-1], 10, 64)
		if err != nil || at <= before || at > due/1000+1 {
			t.Fatalf("invalid RTC epoch %d: %s", at, b)
		}
		if delta > 20*time.Second && at != (due-20000+999)/1000 {
			t.Fatal("wrong early wake", at)
		}
	}
}
