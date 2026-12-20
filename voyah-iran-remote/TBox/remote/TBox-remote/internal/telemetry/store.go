package telemetry

import (
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
	"voyah/remote/TBox/remote/TBox-remote/internal/departure"
)

type Device struct {
	LastAccessAt      int64    `json:"lastAccessAt,omitempty"`
	LastExpiryReplyAt int64    `json:"lastExpiryReplyAt,omitempty"`
	ExpiresAt         int64    `json:"expiresAt"`
	Platform          string   `json:"platform,omitempty"`
	InvitationID      string   `json:"invitationId,omitempty"`
	WakeNumbers       []string `json:"wakeNumbers,omitempty"`
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Key               string   `json:"key,omitempty"`
}
type Invitation struct {
	WakeNumbers []string `json:"wakeNumbers,omitempty"`
	ID          string   `json:"id"`
	Secret      string   `json:"secret"`
	Expires     int64    `json:"expires"`
	Name        string   `json:"name"`
}

// Presence state survives agent restarts; only a fresh signed proof renews it.
type Presence struct {
	MinimumVersion int    `json:"minimumVersion,omitempty"`
	LastClock      int64  `json:"lastClock,omitempty"`
	PublicKey      string `json:"publicKey,omitempty"`
	LastVerified   int64  `json:"lastVerified,omitempty"`
	CheckSince     int64  `json:"checkSince,omitempty"`
	Awake          bool   `json:"awake,omitempty"`
	Suspended      bool   `json:"suspended,omitempty"`
}
type NoticeHistory struct {
	Ready    bool `json:"ready,omitempty"`
	Pending  bool `json:"pending,omitempty"`
	Reminder bool `json:"reminder,omitempty"`
	Closed   bool `json:"closed,omitempty"`
	Failures int  `json:"failures,omitempty"`
}
type VehicleLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	At        int64   `json:"at"`
	Accuracy  float64 `json:"accuracy,omitempty"`
}

type State struct {
	LastLocation      *VehicleLocation `json:"lastLocation,omitempty"`
	Departure         departure.State
	NoticeHistory     NoticeHistory    `json:"noticeHistory,omitempty"`
	VIN               string           `json:"vin,omitempty"`
	SubscriptionToken string           `json:"subscriptionToken,omitempty"`
	Presence          Presence         `json:"presence"`
	RelayToken        string           `json:"relayToken"`
	Vehicle           string           `json:"vehicle"`
	Private           string           `json:"private"`
	Public            string           `json:"public"`
	RemoteAccess      bool             `json:"remoteAccess"`
	Expires           int64            `json:"expires"`
	Devices           []Device         `json:"devices"`
	Invitations       []Invitation     `json:"invitations"`
	Seen              map[string]int64 `json:"seen"`
}
type Store struct {
	seal  cipher.AEAD
	Mu    sync.Mutex
	State State
	Path  string
}

func Load(path string) (*Store, error) {
	return load(path, nil)
}
func load(path string, seal cipher.AEAD) (*Store, error) {
	s := &Store{Path: path, seal: seal}
	var b []byte
	var e error
	if seal != nil {
		b, e = privateRead(path)
	} else {
		b, e = os.ReadFile(path)
	}
	if e == nil {
		e = s.decode(b, &s.State)
		if e != nil {
			return nil, e
		}
	} else if os.IsNotExist(e) {
		k, e := GenerateKey()
		if e != nil {
			return nil, e
		}
		token := Random()
		hash := sha256.Sum256([]byte(token))
		s.State = State{RelayToken: token, Vehicle: hex.EncodeToString(hash[:]), Private: Encoding.EncodeToString(k.Bytes()), Public: Encoding.EncodeToString(k.PublicKey().Bytes()), Devices: []Device{}, Seen: map[string]int64{}}
		if e = s.Save(); e != nil {
			return nil, e
		}
	} else {
		return nil, e
	}
	if s.State.Seen == nil {
		s.State.Seen = map[string]int64{}
	}
	return s, nil
}

// Caller holds Mu. Atomic durable replacement precedes acceptance/revocation.
func (s *Store) Save() (err error) {
	for id := range s.State.Departure.Phones {
		found := false
		for _, d := range s.State.Devices {
			if d.ID == id {
				found = true
				break
			}
		}
		if !found {
			delete(s.State.Departure.Phones, id)
		}
	}
	defer func() {
		if err != nil {
			if b, e := os.ReadFile(s.Path); e == nil {
				var saved State
				if s.decode(b, &saved) == nil {
					s.State = saved
				}
			}
		}
	}()

	if e := os.MkdirAll(filepath.Dir(s.Path), 0700); e != nil {
		return e
	}
	b, e := s.encode()
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(s.Path), ".w-*")
	if e == nil {
		defer os.Remove(f.Name())
	}
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), s.Path); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(s.Path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (s *Store) Allowed(now time.Time) bool {
	return s.State.RemoteAccess && now.Unix() < s.State.Expires
}
func (s *Store) Invite(name string, now time.Time) (Invitation, error) {
	return s.InviteWithNumbers(name, nil, now)
}
func (s *Store) InviteWithNumbers(name string, raw []string, now time.Time) (Invitation, error) {
	numbers, err := WakeNumbers(raw)
	if err != nil {
		return Invitation{}, err
	}
	active := []Invitation{}
	for _, i := range s.State.Invitations {
		if i.Expires > now.Unix() {
			active = append(active, i)
		}
	}
	if len(s.State.Devices)+len(active) >= 3 {
		return Invitation{}, errors.New("three device limit")
	}
	i := Invitation{ID: Random(), Secret: Random(), Expires: now.Add(time.Minute).Unix(), Name: name, WakeNumbers: numbers}
	s.State.Invitations = append(active, i)
	return i, s.Save()
}
func (s *Store) Pair(id, secret, public string, now time.Time) (Device, error) {
	return s.PairWithPlatform(id, secret, public, "", now)
}

func (s *Store) queueSecurityNotices(mask uint16, numbers []string, now time.Time) {
	for _, prior := range s.State.Devices {
		if !prior.Active(now) {
			continue
		}
		job := departure.Job{ID: Random(), Device: prior.ID, WakeNumbers: numbers, Mask: mask, Next: now.Unix(), Expires: now.Add(24 * time.Hour).Unix()}
		s.State.Departure.Jobs = append(s.State.Departure.Jobs, job)
		if len(prior.WakeNumbers) > 0 {
			if mask == departure.WakeNumbersChanged {
				job.PreviousRecipient = prior.WakeNumbers[0]
			}
			job.ID, job.SMSOnly = Random(), true
			s.State.Departure.Jobs = append(s.State.Departure.Jobs, job)
		}
	}
}

// Caller holds Mu and supplies validated, normalized numbers.
func (s *Store) EditWakeNumbers(index int, name string, numbers []string, now time.Time) error {
	before := s.State.Devices[index]
	jobs := s.State.Departure.Jobs
	if !slices.Equal(before.WakeNumbers, numbers) {
		s.queueSecurityNotices(departure.WakeNumbersChanged, numbers, now)
	}
	s.State.Devices[index].Name = name
	s.State.Devices[index].WakeNumbers = numbers
	if err := s.Save(); err != nil {
		s.State.Devices[index] = before
		s.State.Departure.Jobs = jobs
		return err
	}
	return nil
}

// Browser-reported display metadata, never an authentication factor.
func (s *Store) PairWithPlatform(id, secret, public, platform string, now time.Time, destination ...departure.Settings) (Device, error) {
	switch platform {
	case "iOS", "Android", "Windows", "macOS", "Linux":
	default:
		platform = ""
	}
	if !s.Allowed(now) {
		return Device{}, errors.New("subscription_expired")
	}
	for n, i := range s.State.Invitations {
		if i.ID == id && i.Secret == secret && i.Expires > now.Unix() {
			if len(s.State.Devices) >= 3 {
				return Device{}, errors.New("device limit")
			}
			sk, e := Encoding.DecodeString(s.State.Private)
			if e != nil {
				return Device{}, e
			}
			pk, e := Encoding.DecodeString(public)
			if e != nil {
				return Device{}, e
			}
			key, e := Shared(sk, pk)
			if e != nil {
				return Device{}, e
			}
			d := Device{ExpiresAt: now.Add(30 * 24 * time.Hour).Unix(), Platform: platform, ID: Random(), Name: i.Name, Key: Encoding.EncodeToString(key), WakeNumbers: i.WakeNumbers, InvitationID: i.ID}
			// Commit the security notices together with consuming the invitation.
			s.queueSecurityNotices(departure.NewPhone, nil, now)
			if len(destination) == 1 && departure.Valid(destination[0].Subscription) {
				if s.State.Departure.Phones == nil {
					s.State.Departure.Phones = map[string]departure.Settings{}
				}
				s.State.Departure.Phones[d.ID] = departure.Settings{Subscription: destination[0].Subscription}
			}
			s.State.Devices = append(s.State.Devices, d)
			s.State.Invitations = append(s.State.Invitations[:n], s.State.Invitations[n+1:]...)
			return d, s.Save()
		}
	}
	return Device{}, errors.New("invalid invitation")
}

// Caller holds Mu. Cancelling an already consumed invitation never revokes a phone.
func (s *Store) CancelInvite(id string) error {
	for n, invitation := range s.State.Invitations {
		if invitation.ID == id {
			s.State.Invitations = append(s.State.Invitations[:n], s.State.Invitations[n+1:]...)
			return s.Save()
		}
	}
	return nil
}

// Device validity is independent of subscription validity. Missing legacy dates
// are expired; this pre-release version does not silently grant a fresh lease.
func (d Device) Active(now time.Time) bool { return d.ExpiresAt > now.Unix() }
func (s *Store) RenewDevice(id string, now time.Time) error {
	for i, d := range s.State.Devices {
		if d.ID == id {
			previous := append([]Device(nil), s.State.Devices...)
			s.State.Devices[i].ExpiresAt = now.Add(30 * 24 * time.Hour).Unix()
			if err := s.Save(); err != nil {
				s.State.Devices = previous
				return err
			}
			return nil
		}
	}
	return errors.New("device not found")
}

// Caller holds Mu. Only successful authenticated data responses call this;
// management, renewal and rejected requests never count as phone activity.
func (s *Store) RecordAccess(id string, now time.Time) error {
	for i := range s.State.Devices {
		d := &s.State.Devices[i]
		if d.ID == id && d.Active(now) && now.Unix() > d.LastAccessAt {
			previous := d.LastAccessAt
			d.LastAccessAt = now.Unix()
			if err := s.Save(); err != nil {
				s.State.Devices[i].LastAccessAt = previous
				return err
			}
			return nil
		}
	}
	return nil
}
