// Package rendezvous lets an enrolled phone and its trusted computer find
// each other through a public store-and-forward mailbox (R0.7).
//
// The mailbox only carries small sealed messages: availability, recovery
// requests and ICE offers. It never carries file data and cannot authorise
// anything. Every message is encrypted with a key derived from the pairing
// secret and both pinned key fingerprints, and signed with the sender's
// pinned Ed25519 device key. Topics are derived from the same secret and
// rotate daily, so the operator sees unlinkable random names, sizes, times
// and IP addresses, but no content.
//
// No custom cryptography: Go standard-library HKDF-SHA256, AES-256-GCM,
// Ed25519 and HMAC-SHA256 only.
package rendezvous

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// Pair is the long-lived material both enrolled endpoints already hold
// after an explicit, code-compared pairing.
type Pair struct {
	Secret [16]byte
	Phone  secure.Fingerprint
	Mac    secure.Fingerprint
}

// Keys are derived once per pairing.
type Keys struct {
	enc       [32]byte
	topicSeed [32]byte
	prefix    string
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func derive(secret []byte, salt []byte, info string, n int) []byte {
	k, err := hkdf.Key(sha256.New, secret, salt, info, n)
	if err != nil {
		panic(err) // only on invalid lengths, which are constants here
	}
	return k
}

// PairKeys derives the enrolled channel keys. The salt binds both pinned
// keys, so a copied secret without the exact pair cannot open messages.
func PairKeys(p Pair) Keys {
	salt := append(append([]byte{}, p.Phone[:]...), p.Mac[:]...)
	var k Keys
	copy(k.enc[:], derive(p.Secret[:], salt, "arr-r07 mailbox key v1", 32))
	copy(k.topicSeed[:], derive(p.Secret[:], salt, "arr-r07 topic seed v1", 32))
	k.prefix = "arr7"
	return k
}

// PairingKeys derives the keys used before the computer's key is known:
// the one-time invite secret and the phone pin only. They protect ICE
// offers during first pairing; the TLS session and code comparison still
// decide who is trusted.
func PairingKeys(secret [16]byte, phone secure.Fingerprint) Keys {
	var k Keys
	copy(k.enc[:], derive(secret[:], phone[:], "arr-r07 pairing key v1", 32))
	copy(k.topicSeed[:], derive(secret[:], phone[:], "arr-r07 pairing topic v1", 32))
	k.prefix = "arr7p"
	return k
}

// Day is the UTC day number used for topic rotation.
func Day(t time.Time) int64 { return t.UTC().Unix() / 86400 }

// Topic returns the mailbox topic for one UTC day. ntfy accepts
// [-_A-Za-z0-9]{1,64}; this is the prefix plus 26 base32 characters
// (128 bits).
func (k Keys) Topic(day int64) string {
	var d [8]byte
	for i := 0; i < 8; i++ {
		d[7-i] = byte(day >> (8 * i))
	}
	t := derive(k.topicSeed[:], d[:], "arr-r07 day topic v1", 16)
	return k.prefix + strings.ToLower(b32.EncodeToString(t))
}

// Topics returns today's topic and the previous day's, newest first, so a
// reader near midnight or with a skewed clock still finds recent messages.
func (k Keys) Topics(now time.Time) []string {
	d := Day(now)
	return []string{k.Topic(d), k.Topic(d - 1)}
}

// ValidTopic reports whether s is a topic name this package could produce.
func ValidTopic(s string) bool {
	if len(s) < 8 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

var errKeys = errors.New("rendezvous: keys not initialised")

func (k Keys) ready() error {
	if k.prefix == "" {
		return errKeys
	}
	return nil
}
