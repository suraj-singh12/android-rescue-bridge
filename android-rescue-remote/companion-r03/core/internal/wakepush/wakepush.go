// Package wakepush sends an optional instant-wake hint to an enrolled
// phone through its UnifiedPush endpoint (R0.8). The message is encrypted
// as RFC 8291 requires (aes128gcm, RFC 8188) with Go standard-library
// ECDH P-256, HKDF-SHA256 and AES-128-GCM. It carries no instruction: the
// phone only treats a delivery as a reason to run its normal, authenticated
// check-in sooner.
package wakepush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

var b64 = base64.RawURLEncoding

// Encrypt implements RFC 8291 section 3.4 for a single record.
func Encrypt(plain, uaPublic, auth []byte) ([]byte, error) {
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(plain, uaPublic, auth, as, salt)
}

func encrypt(plain, uaPublic, auth []byte, as *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(auth) != 16 || len(salt) != 16 {
		return nil, errors.New("wakepush: bad auth or salt")
	}
	ua, err := ecdh.P256().NewPublicKey(uaPublic) // validates the point
	if err != nil {
		return nil, fmt.Errorf("wakepush: invalid phone key: %w", err)
	}
	secret, err := as.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPub := as.PublicKey().Bytes()
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPublic...), asPub...)
	ikm, err := hkdf.Key(sha256.New, secret, auth, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	rec := append(append([]byte(nil), plain...), 0x02) // last-record delimiter
	var hdr bytes.Buffer
	hdr.Write(salt)
	_ = binary.Write(&hdr, binary.BigEndian, uint32(4096))
	hdr.WriteByte(byte(len(asPub)))
	hdr.Write(asPub)
	return g.Seal(hdr.Bytes(), nonce, rec, nil), nil
}

// Target is a phone's registration as sent in its sealed wake message.
type Target struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// Validate refuses endpoints that are not plain https to a public host
// (loopback http is accepted only for local tests).
func (t Target) Validate() error {
	u, err := url.Parse(t.Endpoint)
	if err != nil || u.Host == "" || u.User != nil || len(t.Endpoint) > 1000 {
		return errors.New("wakepush: invalid endpoint")
	}
	h := u.Hostname()
	ip := net.ParseIP(h)
	switch {
	case u.Scheme == "http" && ip != nil && ip.IsLoopback():
	case u.Scheme != "https":
		return errors.New("wakepush: endpoint must use https")
	case ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()):
		return errors.New("wakepush: endpoint must be public")
	}
	if p, err := b64.DecodeString(t.P256dh); err != nil || len(p) != 65 {
		return errors.New("wakepush: invalid key")
	}
	if a, err := b64.DecodeString(t.Auth); err != nil || len(a) != 16 {
		return errors.New("wakepush: invalid auth")
	}
	return nil
}

// Send posts one wake. Urgency high asks the distributor to deliver even on
// battery; TTL keeps it only while the request is fresh.
func Send(ctx context.Context, client *http.Client, t Target, ttl time.Duration) error {
	if err := t.Validate(); err != nil {
		return err
	}
	pub, _ := b64.DecodeString(t.P256dh)
	auth, _ := b64.DecodeString(t.Auth)
	body, err := Encrypt([]byte("w"), pub, auth)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", fmt.Sprint(int(ttl/time.Second)))
	req.Header.Set("Urgency", "high")
	if client == nil {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := client.Do(req)
	if err != nil {
		// The endpoint is a capability URL: keep it out of errors and logs.
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("wakepush: %s endpoint: %w", ue.Op, ue.Err)
		}
		return errors.New("wakepush: endpoint unreachable")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("wakepush: endpoint returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// NewKeys returns a fresh P-256 public key and auth secret (base64url) for
// a registration. The phone does not need the private key: it never reads
// the content, so the key is discarded.
func NewKeys() (p256dh, auth string, err error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	a := make([]byte, 16)
	if _, err := rand.Read(a); err != nil {
		return "", "", err
	}
	return b64.EncodeToString(k.PublicKey().Bytes()), b64.EncodeToString(a), nil
}
