// Package secure provides the end-to-end channel used on every path
// (direct WebRTC or relayed WebSocket): mutually authenticated TLS 1.3 with
// pinned Ed25519 keys, a short authentication string (SAS) bound to the TLS
// session via RFC 8446/5705 keying-material export, and the pairing invite.
//
// No custom cryptography: only Go standard-library TLS 1.3, Ed25519,
// SHA-256 and HKDF are used.
package secure

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// Fingerprint is SHA-256 over a certificate's SubjectPublicKeyInfo.
type Fingerprint [32]byte

func (f Fingerprint) String() string { return hex.EncodeToString(f[:]) }

// Short returns a human-comparable prefix shown in approval prompts.
func (f Fingerprint) Short() string {
	h := hex.EncodeToString(f[:6])
	return strings.ToUpper(h[0:4] + "-" + h[4:8] + "-" + h[8:12])
}

// Identity is an ephemeral endpoint key pair with a self-signed certificate.
// Assisted identities are generated per session. My Devices can reissue from a protected seed.
type Identity struct {
	Cert        tls.Certificate
	Fingerprint Fingerprint
}

// NewIdentity creates an Ed25519 identity valid for the given lifetime.
func NewIdentity(commonName string, lifetime time.Duration) (*Identity, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return certificate(commonName, lifetime, pub, priv)
}

// FromSeed issues a fresh certificate for an explicitly paired device.
// Never serialize the private key into invitations, reports or logs.
func FromSeed(name string, lifetime time.Duration, seed []byte) (*Identity, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("invalid device key")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return certificate(name, lifetime, priv.Public().(ed25519.PublicKey), priv)
}

func certificate(commonName string, lifetime time.Duration, pub ed25519.PublicKey, priv ed25519.PrivateKey) (*Identity, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(lifetime + 5*time.Minute),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &Identity{
		Cert:        tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv, Leaf: leaf},
		Fingerprint: FingerprintOf(leaf),
	}, nil
}

// FingerprintOf returns SHA-256(SPKI) of a certificate.
func FingerprintOf(c *x509.Certificate) Fingerprint {
	return sha256.Sum256(c.RawSubjectPublicKeyInfo)
}

func peerFingerprint(rawCerts [][]byte) (Fingerprint, *x509.Certificate, error) {
	if len(rawCerts) != 1 {
		return Fingerprint{}, nil, errors.New("expected exactly one peer certificate")
	}
	c, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return Fingerprint{}, nil, err
	}
	if _, ok := c.PublicKey.(ed25519.PublicKey); !ok {
		return Fingerprint{}, nil, errors.New("peer key is not Ed25519")
	}
	now := time.Now()
	if now.Before(c.NotBefore) || now.After(c.NotAfter) {
		return Fingerprint{}, nil, errors.New("peer certificate outside validity window")
	}
	return FingerprintOf(c), c, nil
}

// ErrPinMismatch indicates the peer is not the key named in the invite.
var ErrPinMismatch = errors.New("peer key does not match the pinned fingerprint")

// ServerConfig is used by the phone. Every desktop must present a
// certificate; acceptClient decides whether that key may proceed
// (for example: it must equal the key the owner already approved).
func ServerConfig(id *Identity, acceptClient func(Fingerprint) error) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{id.Cert},
		ClientAuth:   tls.RequireAnyClientCert,
		NextProtos:   []string{ALPN},
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			fp, _, err := peerFingerprint(raw)
			if err != nil {
				return err
			}
			return acceptClient(fp)
		},
	}
}

// ClientConfig is used by the desktop. The phone's key is pinned from the
// invite. Standard chain verification is replaced by the pin, which is the
// documented Go pattern for self-signed peers: TLS 1.3 CertificateVerify
// still proves possession of the pinned private key.
func ClientConfig(id *Identity, phone Fingerprint) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS13,
		MaxVersion:         tls.VersionTLS13,
		Certificates:       []tls.Certificate{id.Cert},
		InsecureSkipVerify: true, // replaced by VerifyPeerCertificate pin below
		ServerName:         "arr-phone",
		NextProtos:         []string{ALPN},
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			fp, _, err := peerFingerprint(raw)
			if err != nil {
				return err
			}
			if subtle.ConstantTimeCompare(fp[:], phone[:]) != 1 {
				return ErrPinMismatch
			}
			return nil
		},
	}
}

// ALPN identifies the application protocol inside TLS.
const ALPN = "arr-r02/1"

// SAS derives a 6-digit short authentication string bound to this exact
// TLS session. Both sides display it; the owner compares it with what the
// helper reads out before approving.
func SAS(cs tls.ConnectionState) (string, error) {
	km, err := cs.ExportKeyingMaterial("EXPORTER-arr-r02-sas", nil, 8)
	if err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint64(km) % 1_000_000
	return fmt.Sprintf("%03d %03d", n/1000, n%1000), nil
}

// Invite carries what the desktop needs: the phone's pinned key, a one-time
// pairing secret and the rendezvous location. It is shared out of band
// (message or call) by the phone owner.
type Invite struct {
	PhoneFP Fingerprint
	Secret  [16]byte
	Expires time.Time
	Relay   string // rendezvous base URL, may be empty for manual signaling
}

const invitePrefix = "ARR1-"

// MailboxPrefix marks an R0.7 pairing invite whose rendezvous is a sealed
// mailbox (for example "mbox:https://ntfy.sh") instead of a relay room.
const MailboxPrefix = "mbox:"

// Mailbox returns the mailbox server named by a pairing invite, if any.
func (inv Invite) Mailbox() string {
	if strings.HasPrefix(inv.Relay, MailboxPrefix) {
		return strings.TrimPrefix(inv.Relay, MailboxPrefix)
	}
	return ""
}

// Route is the opaque relay room identifier derived from the secret.
// The relay learns the route but cannot derive the secret from it.
func (inv Invite) Route() string {
	k, err := hkdf.Key(sha256.New, inv.Secret[:], nil, "arr-r02 relay route v1", 16)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(k)
}

// Encode returns a copy-pasteable invite string.
func (inv Invite) Encode() string {
	b := make([]byte, 0, 32+16+8+len(inv.Relay))
	b = append(b, inv.PhoneFP[:]...)
	b = append(b, inv.Secret[:]...)
	b = binary.BigEndian.AppendUint64(b, uint64(inv.Expires.Unix()))
	b = append(b, inv.Relay...)
	return invitePrefix + base64.RawURLEncoding.EncodeToString(b)
}

// ParseInvite validates and decodes an invite string.
func ParseInvite(s string) (Invite, error) {
	var inv Invite
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, invitePrefix) {
		return inv, errors.New("not an Android Rescue Remote invite")
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, invitePrefix))
	if err != nil || len(b) < 56 || len(b) > 56+512 {
		return inv, errors.New("malformed invite")
	}
	copy(inv.PhoneFP[:], b[:32])
	copy(inv.Secret[:], b[32:48])
	inv.Expires = time.Unix(int64(binary.BigEndian.Uint64(b[48:56])), 0)
	inv.Relay = string(b[56:])
	if time.Now().After(inv.Expires) {
		return inv, errors.New("invite expired")
	}
	if inv.Relay != "" && !(strings.HasPrefix(inv.Relay, "wss://") || strings.HasPrefix(inv.Relay, "ws://") ||
		strings.HasPrefix(inv.Relay, MailboxPrefix+"https://") || strings.HasPrefix(inv.Relay, MailboxPrefix+"http://127.0.0.1:") || strings.HasPrefix(inv.Relay, MailboxPrefix+"memory://")) {
		return inv, errors.New("invite relay must be ws://, wss:// or a mailbox")
	}
	return inv, nil
}

// SecretEqual compares pairing secrets in constant time.
func SecretEqual(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// Channel is implemented by paths that already run mutually pinned TLS 1.3
// (QUIC on the direct path). The recovery protocol then runs without an
// additional TLS layer; SAS derivation and pinning stay identical.
type Channel interface {
	PeerFingerprint() Fingerprint
	ExportKeyingMaterial(label string, context []byte, length int) ([]byte, error)
}

// SASFrom derives the SAS from any TLS 1.3 exporter.
func SASFrom(export func(label string, context []byte, length int) ([]byte, error)) (string, error) {
	km, err := export("EXPORTER-arr-r02-sas", nil, 8)
	if err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint64(km) % 1_000_000
	return fmt.Sprintf("%03d %03d", n/1000, n%1000), nil
}
