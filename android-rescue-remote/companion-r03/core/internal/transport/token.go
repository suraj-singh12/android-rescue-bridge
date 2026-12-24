package transport

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strconv"
	"time"
)

// MintRelayToken creates a relay v0.3 admission token for the desktop role:
//
//	base64url_nopad( u64_be(exp) || HMAC-SHA256(key, "arr-relay-v1|" + route + "|" + decimal(exp)) )
//
// The relay accepts now < exp <= now+24h. key is the relay operator's
// RELAY_KEY (>= 32 bytes). Standard HMAC; no custom cryptography.
func MintRelayToken(key []byte, route string, exp time.Time) string {
	e := uint64(exp.Unix())
	m := hmac.New(sha256.New, key)
	m.Write([]byte("arr-relay-v1|" + route + "|" + strconv.FormatUint(e, 10)))
	b := binary.BigEndian.AppendUint64(nil, e)
	return base64.RawURLEncoding.EncodeToString(m.Sum(b))
}

// ParseRelayKey decodes a base64url RELAY_KEY.
func ParseRelayKey(s string) ([]byte, error) {
	k, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		k, err = base64.URLEncoding.DecodeString(s)
	}
	if err != nil || len(k) < 32 {
		return nil, errors.New("relay key must be base64url and at least 32 bytes")
	}
	return k, nil
}

// TokenSource mints fresh 2-hour tokens from a relay key.
func TokenSource(key []byte) func(route string) string {
	return func(route string) string { return MintRelayToken(key, route, time.Now().Add(2*time.Hour)) }
}
