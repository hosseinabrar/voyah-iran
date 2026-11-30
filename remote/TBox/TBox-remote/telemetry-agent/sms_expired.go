package main

import (
	"context"
	"log"
	"time"
)

const expiredSMSBody = "دسترسی این گوشی منقضی شده است. برای تمدید، از بخش ریموت کنترل در نمایشگر خودرو اقدام کنید."

// Store lock held. Reserve durably before sending: repeated modem deliveries or
// restarts cannot cause an SMS loop. No wake lease or last-access update here.
func (s *service) queueExpiredSMS(index int, number string, now time.Time) {
	d := &s.store.State.Devices[index]
	if s.smsSend == nil || (d.LastExpiryReplyAt != 0 && now.Unix()-d.LastExpiryReplyAt < 300) {
		return
	}
	owner, previous := d.ID, d.LastExpiryReplyAt
	d.LastExpiryReplyAt = now.Unix()
	if err := s.store.Save(); err != nil {
		s.store.State.Devices[index].LastExpiryReplyAt = previous
		log.Print("Expired-access SMS reservation failed")
		return
	}
	go func() {
		// Share the modem send slot with offline location replies.
		s.smsLocation.sendMu.Lock()
		defer s.smsLocation.sendMu.Unlock()
		s.store.Mu.Lock()
		expired, active := false, false
		for _, device := range s.store.State.Devices {
			for _, n := range device.WakeNumbers {
				if n == number {
					if device.Active(time.Now()) {
						active = true
					} else if device.ID == owner {
						expired = true
					}
				}
			}
		}
		s.store.Mu.Unlock()
		if !expired || active {
			return
		}
		ctx := s.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		send, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := s.smsSend(send, number, expiredSMSBody); err != nil {
			log.Print("Expired-access SMS submission failed")
		}
	}()
}
