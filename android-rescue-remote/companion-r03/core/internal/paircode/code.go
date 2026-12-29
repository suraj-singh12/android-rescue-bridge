// Package paircode transfers the existing high-entropy invitation once.
// The public mailbox sees a three-symbol routing prefix and CPace messages.
// Neither the password nor the invitation is sent in the clear.
package paircode

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"filippo.io/cpace"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

const Server = "https://ntfy.sh"
const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
const Lifetime = 2 * time.Minute

var ErrCode = errors.New("Pairing code incorrect, used or expired. Start pairing again on the phone.")
var ErrMailbox = errors.New("No pairing reply. Check both internet connections and start pairing again.")

func New() string {
	var b [8]byte
	for {
		rand.Read(b[:])
		for i, c := range b {
			b[i] = alphabet[c&31]
		}
		if s, ok := Normalize(string(b[:])); ok {
			return s
		}
	}
}
func Normalize(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 9 && s[4] == '-' {
		s = s[:4] + s[5:]
	}
	if len(s) != 8 {
		return "", false
	}
	for i := range len(s) {
		if s[i] >= 128 {
			return "", false
		}
	}
	s = strings.ToUpper(s)
	digits := 0
	for _, c := range s {
		if !strings.ContainsRune(alphabet, c) {
			return "", false
		}
		if c <= '9' {
			digits++
		}
	}
	if digits == 0 || digits == 8 {
		return "", false
	}
	return s[:4] + "-" + s[4:], true
}

func route(code string) string { return "arrpc1" + strings.ToLower(code[:3]) }
func reply(a []byte) string    { sum := sha256.Sum256(a); return "arrr1" + hex.EncodeToString(sum[:20]) }
func info(code string) *cpace.ContextInfo {
	return cpace.NewContextInfo("ARR Mac", "ARR phone", []byte(route(code)))
}
func envelope(key []byte) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, key, nil, "ARR invitation v1", 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(b)
}

var wire = base64.RawURLEncoding

// Receive exactly one candidate, including cached delivery across startup races.
// A bad attempt consumes the exchange. Never try multiple responses with one state.
func receive(ctx context.Context, box rendezvous.Mailbox, topic string, since int64, size int) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var data []byte
	err := box.Stream(ctx, []string{topic}, since, func(m rendezvous.Raw) {
		if data != nil || m.Topic != topic || len(m.Text) > 2048 || ctx.Err() != nil {
			return
		}
		b, e := wire.DecodeString(m.Text)
		if e != nil || (size > 0 && len(b) != size) || (size == 0 && len(b) <= 32) {
			return
		}
		data = b
		cancel()
	})
	if data != nil {
		return data, nil
	}
	if err != nil {
		return nil, ErrMailbox
	}
	return nil, ErrCode
}

func Offer(ctx context.Context, box rendezvous.Mailbox, code, invite string) error {
	code, ok := Normalize(code)
	if !ok {
		return ErrCode
	}
	ctx, cancel := context.WithTimeout(ctx, Lifetime)
	defer cancel()
	a, err := receive(ctx, box, route(code), time.Now().Add(-10*time.Second).Unix(), 48)
	if err != nil {
		return err
	}
	b, key, err := cpace.Exchange(code, info(code), a)
	if err != nil {
		return ErrCode
	}
	g, err := envelope(key)
	if err != nil {
		return ErrCode
	}
	if ctx.Err() != nil {
		return ErrCode
	}
	return box.Post(ctx, reply(a), wire.EncodeToString(g.Seal(b, nil, []byte(invite), a)))
}

func Resolve(ctx context.Context, box rendezvous.Mailbox, code string) (string, error) {
	code, ok := Normalize(code)
	if !ok {
		return "", ErrCode
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	a, state, err := cpace.Start(code, info(code))
	if err != nil {
		return "", ErrCode
	}
	if ctx.Err() != nil || box.Post(ctx, route(code), wire.EncodeToString(a)) != nil {
		return "", ErrMailbox
	}
	response, err := receive(ctx, box, reply(a), 0, 0)
	if err != nil {
		return "", ErrMailbox
	}
	key, err := state.Finish(response[:32])
	if err != nil {
		return "", ErrCode
	}
	g, err := envelope(key)
	if err != nil {
		return "", ErrCode
	}
	plain, err := g.Open(nil, nil, response[32:], a)
	if err != nil || ctx.Err() != nil {
		return "", ErrCode
	}
	return string(plain), nil
}
