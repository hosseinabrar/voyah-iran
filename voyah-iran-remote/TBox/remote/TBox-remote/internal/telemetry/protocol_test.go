package telemetry

import (
	"path/filepath"
	"testing"
	"time"
)

func TestEncryptionAndBinding(t *testing.T) {
	a, _ := GenerateKey()
	b, _ := GenerateKey()
	ka, _ := Shared(a.Bytes(), b.PublicKey().Bytes())
	kb, _ := Shared(b.Bytes(), a.PublicKey().Bytes())
	q := Envelope{Vehicle: Random(), Device: Random(), ID: Random()}
	p, e := Seal(ka, q, "request", Request{ID: q.ID, Kind: "ping"})
	if e != nil {
		t.Fatal(e)
	}
	var r Request
	if e = Open(kb, p, "request", &r); e != nil || r.ID != q.ID {
		t.Fatal(e)
	}
	if Open(kb, p, "reply", &r) == nil {
		t.Fatal("direction reflection")
	}
	p.Device = Random()
	if Open(kb, p, "request", &r) == nil {
		t.Fatal("device substitution")
	}
}
func TestPairLimitPersistenceAndExpiry(t *testing.T) {
	s, e := Load(filepath.Join(t.TempDir(), "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	if s.Allowed(now) {
		t.Fatal("default entitlement enabled")
	}
	s.State.RemoteAccess = true
	s.State.Expires = now.Add(time.Hour).Unix()
	phone, _ := GenerateKey()
	pub := Encoding.EncodeToString(phone.PublicKey().Bytes())
	for n := 0; n < 3; n++ {
		i, e := s.Invite("Phone", now)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.Pair(i.ID, i.Secret, pub, now); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Pair(i.ID, i.Secret, pub, now); e == nil {
			t.Fatal("reused invitation")
		}
	}
	if _, e = s.Invite("fourth", now); e == nil {
		t.Fatal("fourth phone")
	}
	r, e := Load(s.Path)
	if e != nil || len(r.State.Devices) != 3 {
		t.Fatal("persistence", e)
	}
	if r.Allowed(now.Add(2 * time.Hour)) {
		t.Fatal("expired entitlement")
	}
}

func TestInvitationWakeNumbersAndCancellation(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.State.RemoteAccess = true
	s.State.Expires = now.Add(time.Hour).Unix()
	invitation, err := s.InviteWithNumbers("phone", []string{"۰۹۳۵۸۶۲۴۴۱۱", ""}, now)
	if err != nil {
		t.Fatal(err)
	}
	phone, _ := GenerateKey()
	d, err := s.Pair(invitation.ID, invitation.Secret, Encoding.EncodeToString(phone.PublicKey().Bytes()), now)
	if err != nil {
		t.Fatal(err)
	}
	if d.InvitationID != invitation.ID || len(d.WakeNumbers) != 1 || d.WakeNumbers[0] != "+989358624411" {
		t.Fatalf("pair metadata: %+v", d)
	}
	if err = s.CancelInvite(invitation.ID); err != nil || len(s.State.Devices) != 1 {
		t.Fatal("cancel consumed invitation removed phone", err)
	}
	pending, err := s.Invite("cancel", now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CancelInvite(pending.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pair(pending.ID, pending.Secret, Encoding.EncodeToString(phone.PublicKey().Bytes()), now); err == nil {
		t.Fatal("cancelled invitation accepted")
	}
	loaded, err := Load(s.Path)
	if err != nil || len(loaded.State.Invitations) != 0 || loaded.State.Devices[0].WakeNumbers[0] != d.WakeNumbers[0] {
		t.Fatal("persistence", err)
	}
}

func TestPairingPlatformIsBoundedDisplayMetadata(t *testing.T) {
	for _, platform := range []string{"iOS", "Android", "Windows", "macOS", "Linux", "", "<script>spoof</script>"} {
		t.Run(platform, func(t *testing.T) {
			s, err := Load(filepath.Join(t.TempDir(), "state.json"))
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			s.State.RemoteAccess = true
			s.State.Expires = now.Add(time.Hour).Unix()
			inv, err := s.Invite("phone", now)
			if err != nil {
				t.Fatal(err)
			}
			key, _ := GenerateKey()
			d, err := s.PairWithPlatform(inv.ID, inv.Secret, Encoding.EncodeToString(key.PublicKey().Bytes()), platform, now)
			if err != nil {
				t.Fatal(err)
			}
			want := platform
			if platform == "<script>spoof</script>" {
				want = ""
			}
			if d.Platform != want {
				t.Fatalf("got %q", d.Platform)
			}
			saved, err := Load(s.Path)
			if err != nil || saved.State.Devices[0].Platform != want {
				t.Fatal("metadata not persisted", err)
			}
		})
	}
}

func TestDeviceLeaseAndRenewal(t *testing.T) {
	now := time.Now()
	d := Device{ExpiresAt: now.Unix() + 1}
	if !d.Active(now) || d.Active(now.Add(time.Second)) || (Device{}).Active(now) {
		t.Fatal("expiry boundary")
	}
	store, e := Load(filepath.Join(t.TempDir(), "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	store.State.Devices = []Device{{ID: "phone", ExpiresAt: now.Add(40 * 24 * time.Hour).Unix()}}
	if e = store.Save(); e != nil {
		t.Fatal(e)
	}
	if e = store.RenewDevice("phone", now); e != nil {
		t.Fatal(e)
	}
	if store.State.Devices[0].ExpiresAt != now.Add(30*24*time.Hour).Unix() {
		t.Fatal("renewal accumulated validity")
	}
	restored, e := Load(store.Path)
	if e != nil || restored.State.Devices[0].ExpiresAt != store.State.Devices[0].ExpiresAt {
		t.Fatal("renewal not durable")
	}
	if store.RenewDevice("missing", now) == nil {
		t.Fatal("missing phone renewed")
	}
}

func TestPairingQueuesNoticesOnlyForPreviousActivePhones(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.State.RemoteAccess = true
	s.State.Expires = now.Add(time.Hour).Unix()
	add := func(number string) Device {
		inv, err := s.InviteWithNumbers("phone", []string{number}, now)
		if err != nil {
			t.Fatal(err)
		}
		key, _ := GenerateKey()
		public := Encoding.EncodeToString(key.PublicKey().Bytes())
		d, err := s.Pair(inv.ID, inv.Secret, public, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Pair(inv.ID, inv.Secret, public, now); err == nil {
			t.Fatal("invitation replay accepted")
		}
		return d
	}
	first := add("09121110001")
	if len(s.State.Departure.Jobs) != 0 {
		t.Fatal("unexpected recipient on first pairing")
	}
	second := add("09121110002")
	s.State.Devices[0].ExpiresAt = now.Unix() - 1
	add("09121110003")
	saved, err := Load(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	jobs := saved.State.Departure.Jobs
	if len(jobs) != 4 {
		t.Fatalf("expected four channel deliveries, got %d", len(jobs))
	}
	for i, id := range []string{first.ID, second.ID} {
		push, sms := jobs[i*2], jobs[i*2+1]
		if push.Device != id || sms.Device != id || push.SMSOnly || !sms.SMSOnly || push.ID == sms.ID {
			t.Fatal("wrong recipients or channel")
		}
	}
}

func TestWakeEditNotifiesPreviousRecipients(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old, other, newNumber := "+989121110001", "+989121110002", "+989121110003"
	s.State.Devices = []Device{{ID: "first", WakeNumbers: []string{old}, ExpiresAt: now.Unix() + 3600}, {ID: "second", WakeNumbers: []string{other}, ExpiresAt: now.Unix() + 3600}, {ID: "expired", ExpiresAt: now.Unix() - 1}}
	for _, name := range []string{"phone", "renamed"} {
		if err := s.EditWakeNumbers(0, name, []string{newNumber}, now); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := Load(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	jobs := saved.State.Departure.Jobs
	if len(jobs) != 4 {
		t.Fatalf("expected four deliveries, got %d", len(jobs))
	}
	for i, recipient := range []string{old, other} {
		push, sms := jobs[i*2], jobs[i*2+1]
		if push.SMSOnly || !sms.SMSOnly || sms.PreviousRecipient != recipient || push.Device != s.State.Devices[i].ID || sms.Device != push.Device || len(push.WakeNumbers) != 1 || push.WakeNumbers[0] != newNumber {
			t.Fatal("incorrect wake change notification")
		}
	}
}
