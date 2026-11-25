package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"voyah/remote/internal/oem"
)

// OEM libhcommon set_rtc(sii)->(bs); pm_set_rtc receives relative seconds.
// One app-owned named alarm wakes Linux before the earliest pending command.
// Never touch any other factory RTC item.
func (s *service) armControlRTC() error {
	var due int64
	for _, v := range s.controls.scheduled {
		if !v.Claimed && !v.Waiting && v.Due > 0 && (due == 0 || v.Due < due) {
			due = v.Due
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := []string{"--address=" + oem.Address(), "--no-pager", "--timeout=2", "call", "gdbus.hcommon.powermanager", "/gdbus/hcommon/powermanager", "gdbus.hcommon.powermanager"}
	if due == 0 {
		args = append(args, "cancel_rtc", "s", "vi-remote-controls")
	} else {
		seconds := (due - time.Now().UnixMilli() - 20000 + 999) / 1000
		if seconds < 1 {
			seconds = 1
		}
		args = append(args, "set_rtc", "sii", "vi-remote-controls", strconv.Itoa(os.Getpid()), strconv.FormatInt(seconds, 10))
	}
	out, err := exec.CommandContext(ctx, "busctl", args...).CombinedOutput()
	if due == 0 {
		return nil
	} // Already fired/nonexistent is harmless when clearing our alarm.
	if err != nil {
		return fmt.Errorf("RTC registration: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 3 || fields[0] != "bs" || fields[1] != "true" || strings.Trim(fields[2], "\"") != "vi-remote-controls" {
		return fmt.Errorf("RTC registration rejected")
	}
	return nil
}
