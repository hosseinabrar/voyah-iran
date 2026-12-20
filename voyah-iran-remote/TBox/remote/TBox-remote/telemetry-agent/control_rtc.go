package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/oem"
)

// OEM set_rtc(sii)->(bs) takes absolute Unix seconds on both X and C.
// X RTCManager compares the argument with time(NULL); C is also verified live.
// See docs/tbox-rtc-contract-20261202.txt for binary offsets and provenance.
// One app-owned named alarm wakes Linux before the earliest pending command.
// Never touch any other factory RTC item.
func (s *service) armControlRTC() error {
	var due int64
	for _, v := range s.controls.scheduled {
		if !v.Claimed && !v.Waiting && v.Due > 0 && (due == 0 || v.Due < due) {
			due = v.Due
		}
	}
	return armNamedRTC("vi-remote-controls", due)
}
func armNamedRTC(name string, due int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := []string{"--address=" + oem.Address(), "--no-pager", "--timeout=2", "call", "gdbus.hcommon.powermanager", "/gdbus/hcommon/powermanager", "gdbus.hcommon.powermanager"}
	if due == 0 {
		args = append(args, "cancel_rtc", "s", name)
	} else {
		seconds := (due - 20000 + 999) / 1000
		if seconds <= time.Now().Unix() {
			seconds = time.Now().Unix() + 1
		}
		args = append(args, "set_rtc", "sii", name, strconv.Itoa(os.Getpid()), strconv.FormatInt(seconds, 10))
	}
	out, err := exec.CommandContext(ctx, "busctl", args...).CombinedOutput()
	if due == 0 {
		return nil
	} // Already fired/nonexistent is harmless when clearing our alarm.
	if err != nil {
		return fmt.Errorf("RTC registration: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 3 || fields[0] != "bs" || fields[1] != "true" || strings.Trim(fields[2], "\"") != name {
		return fmt.Errorf("RTC registration rejected")
	}
	return nil
}
