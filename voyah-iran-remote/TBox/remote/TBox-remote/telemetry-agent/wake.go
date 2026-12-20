package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/oem"
)

const wakeLeaseSeconds = 30
const wakeRenewInterval = 10 * time.Second

type wakeLeaser struct {
	mu          sync.Mutex
	last        time.Time
	sequence    uint64
	run         func(context.Context, ...string) ([]byte, error)
	vehicleKind func() string
}

// Resolve the installed OEM XML profile without requiring fresh CAN or opening VNS.
// Cache only a recognized result; a temporarily unavailable profile can recover.
var wakeProfile struct {
	sync.Mutex
	kind string
}

func installedVehicleWakeKind() string {
	wakeProfile.Lock()
	defer wakeProfile.Unlock()
	if wakeProfile.kind != "" {
		return wakeProfile.kind
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := nativeControl(ctx, nil, "--wake-profile")
	k, ok := r["vehicleWakeKind"].(float64)
	if r["status"] == "ok" && ok && (k == 2 || k == 3) {
		wakeProfile.kind = strconv.Itoa(int(k))
		log.Printf("Vehicle wake profile=%v kind=%s", r["profile"], wakeProfile.kind)
	}
	return wakeProfile.kind
}

var activeWake = wakeLeaser{run: func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "busctl", args...).Output()
}}

func (s *service) keepAwake() {
	if s.wake != nil {
		s.wake()
		return
	}
	activeWake.renew(time.Now())
}

// Active-page leases and the independently bounded SMS window share this OEM contract.
// Every lease expires even if our process crashes.
func (w *wakeLeaser) renew(now time.Time) { w.renewFor(now, wakeLeaseSeconds) }
func (w *wakeLeaser) renewFor(now time.Time, seconds int) {
	if seconds < 1 || seconds > wakeLeaseSeconds {
		return
	}
	if !w.mu.TryLock() {
		return
	}
	defer w.mu.Unlock()
	if !w.last.IsZero() && now.Sub(w.last) < wakeRenewInterval {
		return
	}
	w.last = now // Rate-limit retries on failure too.
	w.sequence++
	// VT/C returns success for the same name/PID without extending its deadline.
	// Distinct overlapping finite leases avoid that trap without a release gap.
	name := fmt.Sprintf("vi-remote-%d-%d", now.UnixNano(), w.sequence)
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	// X profiles use VEHICLE_ONCE; C profiles retain VEHICLE_PERIOD.
	resolve := w.vehicleKind
	if resolve == nil {
		resolve = installedVehicleWakeKind
	}
	kind := resolve()
	kinds := []string{"0", "1"}
	if kind == "2" || kind == "3" {
		kinds = append(kinds, kind)
	} else {
		log.Print("Vehicle wake profile unavailable; no guessed vehicle lease")
	}
	for _, kind := range kinds {
		remaining := int((time.Until(deadline) + time.Second - 1) / time.Second)
		if remaining < 1 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		out, err := w.run(ctx, "--address="+oem.Address(), "--no-pager", "--timeout=2", "call", "gdbus.hcommon.powermanager", "/gdbus/hcommon/powermanager", "gdbus.hcommon.powermanager", "apply_wakelock", "iisi", kind, strconv.Itoa(os.Getpid()), name, strconv.Itoa(remaining))
		cancel()
		if err != nil {
			log.Printf("Telemetry wake kind=%s unavailable: %v", kind, err)
			continue
		}
		if strings.TrimSpace(string(out)) != "b true" {
			log.Printf("Telemetry wake kind=%s rejected or invalid reply", kind)
		} else {
			log.Printf("Telemetry wake kind=%s accepted seconds=%d", kind, remaining)
		}
	}
}
