package rendezvous

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// Roles. A message is accepted only from the opposite, pinned role.
const (
	RolePhone = "phone"
	RoleMac   = "mac"
)

// Message types and the longest validity each may claim.
const (
	TPresence = "presence" // phone -> mac: availability and restrictions
	TRequest  = "request"  // mac -> phone: recover or back up (job)
	TServing  = "serving"  // phone -> mac: listening for offers for a job
	TSignal   = "signal"   // both: ICE offer, answer or moved notice
	TEnded    = "ended"    // phone -> mac: serving window ended (reason)
	TDone     = "done"     // mac -> phone: job complete, do not serve again
	TStopped  = "stopped"  // phone -> mac: the owner pressed Stop for a job
	TForget   = "forget"   // mac -> phone: this computer removed the pairing
	TRevoked  = "revoked"  // phone -> mac: the phone removed this computer
	// R0.8 store-and-forward fallback through mailbox attachments.
	TFbList    = "fb_list"    // mac -> phone: list the job's folders by mailbox
	TFbListing = "fb_listing" // phone -> mac: encrypted listing attached
	TFbGet     = "fb_get"     // mac -> phone: send these files from offsets
	TFbChunk   = "fb_chunk"   // phone -> mac: one encrypted chunk attached
	TFbError   = "fb_error"   // phone -> mac: one file cannot be sent
	TFbPause   = "fb_pause"   // phone -> mac: budget or pacing reached
	TWake      = "wake"       // phone -> mac: UnifiedPush endpoint for instant wake
	// R0.12 integrated synchronisation setup (see types.go).
	TSyncOffer = "sync_offer" // phone -> mac: its engine and the folders the owner chose
	TSyncLink  = "sync_link"  // mac -> phone: the computer's engine (empty: stopped receiving)
)

var maxTTL = map[string]time.Duration{
	TPresence:  7 * 24 * time.Hour,
	TRequest:   7 * 24 * time.Hour,
	TServing:   2 * time.Hour,
	TSignal:    5 * time.Minute,
	TEnded:     24 * time.Hour,
	TDone:      7 * 24 * time.Hour,
	TStopped:   7 * 24 * time.Hour,
	TForget:    30 * 24 * time.Hour,
	TRevoked:   30 * 24 * time.Hour,
	TFbList:    time.Hour,
	TFbListing: 3 * time.Hour,
	TFbGet:     time.Hour,
	TFbChunk:   3 * time.Hour, // ntfy.sh attachments expire after 3 h
	TFbError:   3 * time.Hour,
	TFbPause:   24 * time.Hour,
	TWake:      30 * 24 * time.Hour,
	TSyncOffer: 30 * 24 * time.Hour,
	TSyncLink:  30 * 24 * time.Hour,
}

// MaxWire is below ntfy's default 4,096-byte message limit; larger bodies
// would become attachments, which this package never uses.
const MaxWire = 4000

// ClockSkew tolerated for timestamps from the future.
const ClockSkew = 5 * time.Minute

const wirePrefix = "A7"

// Header is the signed content of one message.
type Header struct {
	V    int             `json:"v"`
	Type string          `json:"t"`
	From string          `json:"f"`
	ID   string          `json:"id"`
	TS   int64           `json:"ts"`
	Exp  int64           `json:"exp"`
	Job  string          `json:"job,omitempty"`
	Body json.RawMessage `json:"b,omitempty"`
}

// Message is an opened, verified message.
type Message struct {
	Header
	Topic string
	// Attachment URL from the mailbox (untrusted; check the signed hash).
	Attachment string
}

type inner struct {
	H   string `json:"h"`
	PK  string `json:"pk"`
	Sig string `json:"sig"`
}

// Errors returned by Open. They never include message content.
var (
	ErrMalformed = errors.New("rendezvous: malformed message")
	ErrAuth      = errors.New("rendezvous: message failed authentication")
	ErrStale     = errors.New("rendezvous: message expired or from the future")
	ErrTooLarge  = errors.New("rendezvous: message too large for the mailbox")
	// ErrDirection: a validly signed message from the reader's own role
	// (its own post, or a reflection). Not counted as an attack.
	ErrDirection = errors.New("rendezvous: message from the wrong direction")
)

func (k Keys) aead() cipher.AEAD {
	b, err := aes.NewCipher(k.enc[:])
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return g
}

func aad(topic string) []byte { return []byte("arr-r07 env v1|" + topic) }

func sigInput(topic string, h []byte) []byte {
	return append([]byte("arr-r07 sig v1\x00"+topic+"\x00"), h...)
}

// KeyFingerprint is the pin of an Ed25519 public key (SHA-256 over SPKI),
// identical to secure.FingerprintOf for that key's certificate.
func KeyFingerprint(pub ed25519.PublicKey) (secure.Fingerprint, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return secure.Fingerprint{}, err
	}
	return sha256.Sum256(der), nil
}

// NewID returns a random 16-hex-character identifier.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Seal encrypts and signs one message for topic.
func Seal(k Keys, topic string, signer ed25519.PrivateKey, h Header) (string, error) {
	if err := k.ready(); err != nil {
		return "", err
	}
	if _, ok := maxTTL[h.Type]; !ok || (h.From != RolePhone && h.From != RoleMac) {
		return "", ErrMalformed
	}
	h.V = 1
	if h.ID == "" {
		h.ID = NewID()
	}
	hb, err := json.Marshal(h)
	if err != nil {
		return "", err
	}
	in := inner{
		H:   base64.RawStdEncoding.EncodeToString(hb),
		PK:  base64.RawStdEncoding.EncodeToString(signer.Public().(ed25519.PublicKey)),
		Sig: base64.RawStdEncoding.EncodeToString(ed25519.Sign(signer, sigInput(topic, hb))),
	}
	pt, _ := json.Marshal(in)
	g := k.aead()
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := g.Seal(nonce, nonce, pt, aad(topic))
	w := wirePrefix + base64.RawURLEncoding.EncodeToString(ct)
	if len(w) > MaxWire {
		return "", ErrTooLarge
	}
	return w, nil
}

// Expect says whom a reader accepts messages from.
type Expect struct {
	From string              // required role of the sender
	Key  *secure.Fingerprint // pinned sender key; nil only for first pairing
}

// Open authenticates, decrypts and validates one message.
func Open(k Keys, topic, wire string, want Expect, now time.Time) (Message, error) {
	var m Message
	if err := k.ready(); err != nil {
		return m, err
	}
	if len(wire) > MaxWire || !strings.HasPrefix(wire, wirePrefix) {
		return m, ErrMalformed
	}
	ct, err := base64.RawURLEncoding.DecodeString(wire[len(wirePrefix):])
	g := k.aead()
	if err != nil || len(ct) < g.NonceSize()+g.Overhead() {
		return m, ErrMalformed
	}
	pt, err := g.Open(nil, ct[:g.NonceSize()], ct[g.NonceSize():], aad(topic))
	if err != nil {
		return m, ErrAuth
	}
	var in inner
	if json.Unmarshal(pt, &in) != nil {
		return m, ErrMalformed
	}
	hb, err1 := base64.RawStdEncoding.DecodeString(in.H)
	pk, err2 := base64.RawStdEncoding.DecodeString(in.PK)
	sig, err3 := base64.RawStdEncoding.DecodeString(in.Sig)
	if err1 != nil || err2 != nil || err3 != nil || len(pk) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return m, ErrMalformed
	}
	if !ed25519.Verify(ed25519.PublicKey(pk), sigInput(topic, hb), sig) {
		return m, ErrAuth
	}
	if json.Unmarshal(hb, &m.Header) != nil || m.V != 1 || len(m.ID) != 16 || len(m.Job) > 32 {
		return m, ErrMalformed
	}
	if m.From != want.From {
		return m, ErrDirection
	}
	if want.Key != nil {
		fp, err := KeyFingerprint(ed25519.PublicKey(pk))
		if err != nil || fp != *want.Key {
			return m, ErrAuth
		}
	}
	limit, ok := maxTTL[m.Type]
	if !ok {
		return m, ErrMalformed
	}
	ts, exp := time.UnixMilli(m.TS), time.UnixMilli(m.Exp)
	if ts.After(now.Add(ClockSkew)) || !exp.After(now) || exp.Sub(ts) > limit || exp.Before(ts) {
		return m, ErrStale
	}
	m.Topic = topic
	return m, nil
}
