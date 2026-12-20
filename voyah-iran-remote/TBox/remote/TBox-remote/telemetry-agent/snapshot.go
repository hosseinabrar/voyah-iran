package main

import (
	"context"
	"strings"
	"time"
	t "voyah/remote/TBox/remote/TBox-remote/internal/telemetry"
)

var batteryFields = map[string]bool{}

func init() {
	for _, k := range strings.Fields("battery chargeAcState chargeDcState chargeBmsState charging chargeConnected chargeComplete chargeWaiting chargeFlap chargeScheduled chargeStart chargeEnd chargeNextStartAt chargePowerKW chargeRemainingMinutes chargeLimit chargeCurrentLimit chargeForm batteryVoltage batteryCurrent batteryTemperature batteryHealth auxVoltage auxSOC") {
		batteryFields[k] = true
	}
}
func (s *service) pageSnapshot(page string) *t.Snapshot {
	s.keepAwake()
	snap := s.snapshot()
	// A cumulative count alone cannot detect sleep: no recent CAN messages can.
	if snap == nil || snap.CANMessages == 0 || time.Now().UnixMilli()-snap.LastCANAt >= 5000 {
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			snap = s.snapshot()
			if snap != nil && snap.CANMessages > 0 && time.Now().UnixMilli()-snap.LastCANAt < 5000 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if snap == nil || snap.CANMessages == 0 || time.Now().UnixMilli()-snap.LastCANAt >= 5000 {
		return nil
	}
	if page != "battery" && page != "vehicle" && page != "climate" {
		page = "vehicle"
	}
	for k := range snap.Values {
		keep := batteryFields[k]
		if page == "climate" {
			keep = strings.Contains(" battery windowFL windowFR windowRL windowRR sunroof climateMode hvacHeat hvacOn hvacCool hvacTemperature hvacDefrost driverHeat driverVent passengerHeat passengerVent cabin outside ", " "+k+" ")
		}
		if page == "vehicle" {
			keep = !batteryFields[k] || k == "battery" || k == "charging" || k == "chargeConnected" || k == "chargeComplete" || k == "chargeWaiting" || k == "chargeFlap" || k == "chargeScheduled" || k == "chargeStart"
		}
		if !keep {
			delete(snap.Values, k)
			delete(snap.FieldTimes, k)
		}
	}
	if page == "vehicle" {
		parent := s.ctx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(parent, 2*time.Second)
		result := nativeControl(ctx, nil, "--availability")
		cancel()
		if snap.Values == nil {
			snap.Values = map[string]any{}
		}
		if snap.FieldTimes == nil {
			snap.FieldTimes = map[string]int64{}
		}
		a, ok := result["availability"].(map[string]any)
		if !ok {
			a = map[string]any{"observedAt": time.Now().UnixMilli(), "commands": map[string]any{}, "reason": result["status"]}
		}
		if s.commandMu.TryLock() {
			s.commandMu.Unlock()
		} else {
			a["busy"] = true
		}
		snap.Values["homeAvailability"] = a
		snap.FieldTimes["homeAvailability"] = time.Now().UnixMilli()
	}
	return snap
}
