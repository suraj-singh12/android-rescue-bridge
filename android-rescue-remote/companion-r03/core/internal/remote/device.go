// Package remote is the trusted computer's side of R0.7 ongoing personal
// recovery: the device store, availability tracking through the sealed
// mailbox, recovery and backup jobs with persistent journals, and the
// pairing flow that does not need a local listener.
package remote

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// Device is one paired phone as stored on the computer. The JSON names of
// Seed, Pin and Secret match the R0.6 Keychain record so an existing
// pairing can be imported explicitly.
type Device struct {
	Seed    []byte             `json:"Seed"`
	Pin     secure.Fingerprint `json:"Pin"`
	Secret  [16]byte           `json:"Secret"`
	ID      string             `json:"id"`
	Name    string             `json:"name"`
	Servers []string           `json:"servers"`
	Paired  int64              `json:"paired"`
	Source  string             `json:"source,omitempty"` // "r07" or "r06-import"
}

// Validate checks key lengths and servers.
func (d Device) Validate() error {
	if len(d.Seed) != ed25519.SeedSize || d.Pin == (secure.Fingerprint{}) || d.Secret == [16]byte{} {
		return errors.New("device record is incomplete")
	}
	if _, err := rendezvous.OpenServers(d.Servers); err != nil {
		return err
	}
	if !validID(d.ID) {
		return errors.New("device id is invalid")
	}
	return nil
}

func validID(s string) bool {
	if len(s) != 12 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// DeviceID is a stable local identifier derived from the phone pin.
func DeviceID(pin secure.Fingerprint) string { return hex.EncodeToString(pin[:6]) }

// Signer is this computer's pinned key for the pairing.
func (d Device) Signer() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(d.Seed) }

// MacPin is this computer's key fingerprint as pinned by the phone.
func (d Device) MacPin() secure.Fingerprint {
	fp, _ := rendezvous.KeyFingerprint(d.Signer().Public().(ed25519.PublicKey))
	return fp
}

// Channel opens the computer's end of the sealed conversation.
func (d Device) Channel(box rendezvous.Mailbox) *rendezvous.Channel {
	pin := d.Pin
	k := rendezvous.PairKeys(rendezvous.Pair{Secret: d.Secret, Phone: d.Pin, Mac: d.MacPin()})
	return &rendezvous.Channel{Box: box, Keys: k, Self: rendezvous.RoleMac, Signer: d.Signer(), Peer: &pin}
}

// Invite reconstructs the personal hello parameters (no relay).
func (d Device) Invite() secure.Invite {
	return secure.Invite{PhoneFP: d.Pin, Secret: d.Secret, Expires: time.Now().Add(24 * time.Hour)}
}

// Store keeps paired devices. Implementations: the macOS Keychain helper
// and an explicit, insecure evaluation file for hosts without a keychain.
type Store interface {
	List() ([]Device, error)
	Add(Device) error
	Remove(id string) error
	Kind() string
}

// ErrExists means a pairing with that phone is already stored; it is
// never silently replaced.
var ErrExists = errors.New("this phone is already paired; remove it first")

// FileStore is a 0600 JSON file. It protects nothing beyond file
// permissions and exists for Linux evaluation and automated tests only.
type FileStore struct {
	Path string
	mu   sync.Mutex
}

func (f *FileStore) Kind() string { return "insecure-file" }

func (f *FileStore) List() ([]Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read()
}

func (f *FileStore) read() ([]Device, error) {
	b, err := os.ReadFile(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ds []Device
	if err := json.Unmarshal(b, &ds); err != nil {
		return nil, errors.New("device store is damaged")
	}
	return ds, nil
}

func (f *FileStore) write(ds []Device) error {
	b, _ := json.Marshal(ds)
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return err
	}
	tmp := f.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.Path)
}

func (f *FileStore) Add(d Device) error {
	if err := d.Validate(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ds, err := f.read()
	if err != nil {
		return err
	}
	for _, x := range ds {
		if x.ID == d.ID {
			return ErrExists
		}
	}
	return f.write(append(ds, d))
}

func (f *FileStore) Remove(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	ds, err := f.read()
	if err != nil {
		return err
	}
	out := ds[:0]
	for _, x := range ds {
		if x.ID != id {
			out = append(out, x)
		}
	}
	return f.write(out)
}

// HelperStore talks to the compiled macOS Keychain helper (device.swift)
// over standard input and output only. Secrets never appear in arguments.
type HelperStore struct{ Helper string }

func (h *HelperStore) Kind() string { return "keychain" }

func (h *HelperStore) List() ([]Device, error) {
	out, err := exec.Command(h.Helper, "list").Output()
	if err != nil {
		return nil, errors.New("keychain helper could not list devices")
	}
	var ds []Device
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(out, &ds); err != nil {
		return nil, errors.New("keychain helper returned damaged data")
	}
	return ds, nil
}

func (h *HelperStore) Add(d Device) error {
	if err := d.Validate(); err != nil {
		return err
	}
	b, _ := json.Marshal(d)
	c := exec.Command(h.Helper, "add", d.ID)
	c.Stdin = bytes.NewReader(b)
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 4 {
			return ErrExists
		}
		return errors.New("keychain helper could not save the pairing")
	}
	return nil
}

func (h *HelperStore) Remove(id string) error {
	if !validID(id) {
		return errors.New("device id is invalid")
	}
	if err := exec.Command(h.Helper, "remove", id).Run(); err != nil {
		return errors.New("keychain helper could not remove the pairing")
	}
	return nil
}

// ImportR06 reads the single R0.6 record through the helper's explicit
// read-r06 command. The owner chooses to import it; it is not used
// automatically, and ongoing recovery still needs consent on the phone.
func (h *HelperStore) ImportR06(name string) (Device, error) {
	out, err := exec.Command(h.Helper, "read-r06").Output()
	if err != nil {
		return Device{}, errors.New("no R0.6 pairing found")
	}
	var d Device
	if json.Unmarshal(out, &d) != nil {
		return Device{}, errors.New("R0.6 pairing is damaged")
	}
	d.ID, d.Name, d.Servers, d.Source = DeviceID(d.Pin), name, rendezvous.DefaultServers, "r06-import"
	d.Paired = time.Now().Unix()
	return d, d.Validate()
}

// Find returns the device with id.
func Find(s Store, id string) (Device, error) {
	ds, err := s.List()
	if err != nil {
		return Device{}, err
	}
	for _, d := range ds {
		if d.ID == id {
			return d, nil
		}
	}
	return Device{}, fmt.Errorf("no paired phone %q", id)
}

// SortDevices orders devices by name for display.
func SortDevices(ds []Device) {
	sort.Slice(ds, func(i, j int) bool { return strings.ToLower(ds[i].Name) < strings.ToLower(ds[j].Name) })
}
