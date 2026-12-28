package rendezvous

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

// Presence is what the phone reports at a check-in. It contains no file
// names, no addresses and no identifiers beyond the sealed channel.
type Presence struct {
	State        string   `json:"state"` // available | paused | restricted | serving | off
	Restrictions []string `json:"restrictions,omitempty"`
	Battery      int      `json:"battery"` // percent, -1 unknown
	Charging     bool     `json:"charging"`
	Network      string   `json:"network,omitempty"` // wifi | cellular | other
	Unmetered    bool     `json:"unmetered"`
	CheckinS     int      `json:"checkin_s"` // scheduled check-in interval
	Folders      int      `json:"folders"`   // number of authorised folders
	Backup       *Backup  `json:"backup,omitempty"`
	Version      string   `json:"version,omitempty"`
	// R0.8 availability hints for the computer.
	Fast     bool  `json:"fast,omitempty"`     // checking every few minutes (charging)
	Wake     bool  `json:"wake,omitempty"`     // instant wake registered
	Fallback bool  `json:"fallback,omitempty"` // owner allowed the mailbox fallback
	Until    int64 `json:"until,omitempty"`    // enrolment end (unix ms)
}

// Backup are owner preferences for scheduled preventive copies, enforced
// on the phone before serving a backup request.
type Backup struct {
	Enabled      bool `json:"enabled"`
	WifiOnly     bool `json:"wifi_only"`
	ChargingOnly bool `json:"charging_only"`
}

// SavedCopy is carried in the body of a backup job's "done" message
// (R0.9): what the computer now keeps for the phone's owner to see.
// Counts and times only, never file names. Older phones ignore it.
type SavedCopy struct {
	At       int64 `json:"at"` // unix ms: every file verified on the computer
	Files    int   `json:"files"`
	Bytes    int64 `json:"bytes"`
	Complete bool  `json:"complete"`
	Versions bool  `json:"versions,omitempty"` // earlier versions kept, encrypted
	OffMac   bool  `json:"off_mac,omitempty"`  // an encrypted copy is also kept off the computer
}

// Job kinds.
const (
	KindRecover = "recover"
	KindBackup  = "backup"
	// KindManage asks for a file-management window (R0.10). The phone
	// never serves it by itself: its owner must approve it on the phone.
	KindManage = "manage"
	// KindSync asks the phone to run one synchronisation window now
	// (R0.12). Served only while its owner keeps synchronisation on and
	// within their Wi-Fi and charging choices; it serves no files itself.
	KindSync = "sync"
)

// R0.12 synchronisation setup over the paired channel (TSyncOffer,
// TSyncLink). Both messages are sealed and signed like every other one,
// so a device ID only ever comes from the paired phone or computer.

// Bounds keep an offer inside one mailbox message.
const (
	MaxSyncFolders = 12
	MaxSyncID      = 32
	MaxSyncLabel   = 48
)

// SyncFolder is one folder the phone's owner chose to keep synchronised:
// an opaque id and a display label, never a path.
type SyncFolder struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SyncOffer: the phone's Syncthing device ID and its folders. No folders
// means synchronisation is off: the computer stops receiving and keeps
// what it has.
type SyncOffer struct {
	Device    string       `json:"device"`
	Folders   []SyncFolder `json:"folders"`
	Addresses []string     `json:"addresses,omitempty"` // tests and LAN hints; empty = discovery and relays
	At        int64        `json:"at"`
}

// SyncLink: the computer's Syncthing device ID.
type SyncLink struct {
	Device    string   `json:"device"`
	Addresses []string `json:"addresses,omitempty"`
	At        int64    `json:"at"`
}

// Validate bounds what a peer may send.
func (o SyncOffer) Validate() error {
	if len(o.Device) < 50 || len(o.Device) > 80 || len(o.Folders) > MaxSyncFolders || len(o.Addresses) > 4 {
		return errors.New("rendezvous: invalid sync offer")
	}
	for _, f := range o.Folders {
		if f.ID == "" || len(f.ID) > MaxSyncID || len(f.Label) > MaxSyncLabel || strings.ContainsAny(f.ID, "/\\\x00") {
			return errors.New("rendezvous: invalid sync folder")
		}
	}
	return nil
}

// Request asks the phone to become reachable for one job.
type Request struct {
	Kind    string   `json:"kind"`
	Scopes  []string `json:"scopes,omitempty"` // subset of authorised folders; empty = all
	Created int64    `json:"created"`
	// Fallback: the computer may use the slow mailbox fallback for this
	// job if the phone's owner also allowed it (R0.8).
	Fallback bool `json:"fallback,omitempty"`
}

// Serving tells the computer that offers for Job are being answered.
type Serving struct {
	Until  int64    `json:"until"` // unix ms
	Scopes []string `json:"scopes"`
	Host   string   `json:"host"` // foreground | job
}

// Ended reports why a serving window closed.
type Ended struct {
	Reason string `json:"reason"` // window | stopped | revoked | system | error | idle | conditions
}

// Validate checks a recovery request body.
func (r Request) Validate() error {
	if r.Kind != KindRecover && r.Kind != KindBackup && r.Kind != KindManage && r.Kind != KindSync {
		return errors.New("rendezvous: unknown job kind")
	}
	if len(r.Scopes) > 64 {
		return errors.New("rendezvous: too many folders")
	}
	return nil
}

// ---- emergency stop code -------------------------------------------------

// The emergency stop code lets the owner end ongoing recovery from any
// computer after losing the trusted one. The phone shows it once at
// enrolment. The phone stores only a derived verification key and topic;
// the trusted computer never learns it.

const codeGroups = 5

// NewStopCode returns a random 100-bit code in five groups of four
// base32 characters, e.g. "K7QD-2MXA-...".
func NewStopCode() string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	s := strings.ToUpper(b32.EncodeToString(b))[:codeGroups*4]
	var g []string
	for i := 0; i < codeGroups; i++ {
		g = append(g, s[i*4:i*4+4])
	}
	return strings.Join(g, "-")
}

func normaliseCode(code string) (string, error) {
	c := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
	if len(c) != codeGroups*4 {
		return "", errors.New("emergency stop code has the wrong length")
	}
	for _, r := range c {
		if !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') {
			return "", errors.New("emergency stop code contains invalid characters")
		}
	}
	return c, nil
}

// StopKeys is what the phone keeps for the emergency stop code.
type StopKeys struct {
	Topic string `json:"topic"`
	Key   []byte `json:"key"`
}

// DeriveStopKeys derives the phone-side check material from a code.
func DeriveStopKeys(code string) (StopKeys, error) {
	c, err := normaliseCode(code)
	if err != nil {
		return StopKeys{}, err
	}
	t := derive([]byte(c), nil, "arr-r07 stop topic v1", 16)
	k := derive([]byte(c), nil, "arr-r07 stop key v1", 32)
	return StopKeys{Topic: "arr7s" + strings.ToLower(b32.EncodeToString(t)), Key: k}, nil
}

func stopMAC(key []byte, ts int64) []byte {
	m := hmac.New(sha256.New, key)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(ts))
	m.Write([]byte("arr-r07 emergency stop v1|"))
	m.Write(b[:])
	return m.Sum(nil)
}

// PostStop publishes an emergency stop for the code. Anyone holding the
// code may stop recovery; that is its purpose. It cannot start anything.
func PostStop(ctx context.Context, box Mailbox, code string, now time.Time) error {
	k, err := DeriveStopKeys(code)
	if err != nil {
		return err
	}
	ts := now.Unix()
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(ts))
	msg := "S7" + base64.RawURLEncoding.EncodeToString(append(b[:], stopMAC(k.Key, ts)...))
	return box.Post(ctx, k.Topic, msg)
}

// CheckStop reports whether any raw item is a valid emergency stop made
// after notBefore (unix seconds).
func CheckStop(k StopKeys, raws []Raw, notBefore int64) bool {
	for _, r := range raws {
		if r.Topic != k.Topic || !strings.HasPrefix(r.Text, "S7") {
			continue
		}
		b, err := base64.RawURLEncoding.DecodeString(r.Text[2:])
		if err != nil || len(b) != 8+32 {
			continue
		}
		ts := int64(binary.BigEndian.Uint64(b[:8]))
		if ts < notBefore || ts > time.Now().Add(ClockSkew).Unix() {
			continue
		}
		if hmac.Equal(b[8:], stopMAC(k.Key, ts)) {
			return true
		}
	}
	return false
}
