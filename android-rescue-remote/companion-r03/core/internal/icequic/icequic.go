// Package icequic establishes a direct, mutually authenticated QUIC
// connection over a path found by ICE (pion/ice v4) and returns one
// bidirectional QUIC stream as a net.Conn.
//
// Roles (fixed by this package):
//
//	Dial   = ICE controlling agent (agent.Dial)   = QUIC client  (desktop)
//	Accept = ICE controlled agent  (agent.Accept) = QUIC server  (phone)
//
// Signaling is out of band: each side calls NewPeer, then LocalOffer, sends
// its Offer (JSON: ufrag, pwd, candidates, SPKI pin) to the other side over any
// channel, then calls Dial or Accept with the remote Offer.
//
// Security: TLS 1.3 inside QUIC, ALPN "arr-r03", ephemeral self-signed
// Ed25519 certificates. Each side pins the peer's SubjectPublicKeyInfo
// SHA-256 from the remote Offer; the server requires a client certificate
// (mutual auth). The signaling channel must therefore be authentic (it
// carries the pins); it need not be confidential.
//
// The QUIC stack only ever sees one fixed peer address: ICE owns path
// selection (including switching to a new remote address after a NAT
// rebinding, see Config.SwitchOnStale), so no QUIC connection migration is
// involved.
package icequic

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/stun/v4"
	"github.com/quic-go/quic-go"
)

// ALPN is the application protocol negotiated inside QUIC.
const ALPN = "arr-r03"

// preamble is written by Dial on the new stream so that Accept returns as
// soon as the stream exists (QUIC streams are announced by their first byte).
var preamble = []byte("ARR3")

// Offer is one side's signaling message.
type Offer struct {
	Ufrag      string   `json:"ufrag"`
	Pwd        string   `json:"pwd"`
	Candidates []string `json:"candidates"`  // ice.Candidate.Marshal() strings
	SPKI       string   `json:"spki_sha256"` // hex SHA-256 of the certificate's SubjectPublicKeyInfo
}

// Config configures a Peer.
type Config struct {
	// STUNURLs, e.g. "stun:stun.cloudflare.com:3478". Adds srflx candidates.
	STUNURLs []string
	// PacketConn: optional pre-bound UDP socket shared through an ICE UDPMux
	// (fixed port). nil lets the agent bind ephemeral ports per interface.
	PacketConn net.PacketConn
	// NetworkTypes defaults to UDP4.
	NetworkTypes []ice.NetworkType
	// CandidateTypes defaults to host, plus srflx when STUNURLs is set.
	CandidateTypes  []ice.CandidateType
	IncludeLoopback bool
	// ICE liveness. Defaults: disconnected 5 s, failed 10 s (failed fires
	// after disconnected+failed = 15 s of silence), keepalive 500 ms,
	// check interval 200 ms.
	DisconnectedTimeout time.Duration
	FailedTimeout       time.Duration
	KeepaliveInterval   time.Duration
	CheckInterval       time.Duration
	// SwitchOnStale: when the selected pair has received nothing for this
	// long and an authenticated binding request arrives on a different pair
	// (e.g. the peer's NAT rebinding), select that pair. 0 disables.
	// Default 1 s; set negative to disable.
	SwitchOnStale time.Duration
	// Certificate: nil generates an ephemeral Ed25519 self-signed cert.
	Certificate *tls.Certificate
	// QUIC: nil uses DefaultQUICConfig().
	QUIC *quic.Config
	// ExtraAgentOptions are appended to the ice agent options.
	ExtraAgentOptions []ice.AgentOption
}

// DefaultQUICConfig is tuned for bulk transfer on long fat paths.
func DefaultQUICConfig() *quic.Config {
	return &quic.Config{
		HandshakeIdleTimeout:           10 * time.Second,
		MaxIdleTimeout:                 15 * time.Second,
		KeepAlivePeriod:                time.Second,
		InitialStreamReceiveWindow:     16 << 20,
		MaxStreamReceiveWindow:         64 << 20,
		InitialConnectionReceiveWindow: 16 << 20,
		MaxConnectionReceiveWindow:     64 << 20,
		MaxIncomingStreams:             4,
		MaxIncomingUniStreams:          -1,
	}
}

// Peer is one side before the connection exists.
type Peer struct {
	cfg   Config
	agent *ice.Agent
	cert  tls.Certificate
	spki  string

	gathered chan struct{}
	selMu    sync.Mutex
	selRem   ice.Candidate
	switches atomic.Int64
}

// NewPeer creates the ICE agent and starts candidate gathering.
func NewPeer(cfg Config) (*Peer, error) {
	if len(cfg.NetworkTypes) == 0 {
		cfg.NetworkTypes = []ice.NetworkType{ice.NetworkTypeUDP4}
	}
	if len(cfg.CandidateTypes) == 0 {
		cfg.CandidateTypes = []ice.CandidateType{ice.CandidateTypeHost}
		if len(cfg.STUNURLs) > 0 {
			cfg.CandidateTypes = append(cfg.CandidateTypes, ice.CandidateTypeServerReflexive)
		}
	}
	def := func(d *time.Duration, v time.Duration) {
		if *d == 0 {
			*d = v
		}
	}
	def(&cfg.DisconnectedTimeout, 5*time.Second)
	def(&cfg.FailedTimeout, 10*time.Second)
	def(&cfg.KeepaliveInterval, 500*time.Millisecond)
	def(&cfg.CheckInterval, 200*time.Millisecond)
	def(&cfg.SwitchOnStale, time.Second)

	p := &Peer{cfg: cfg, gathered: make(chan struct{})}
	if cfg.Certificate != nil {
		p.cert = *cfg.Certificate
	} else {
		c, err := GenerateCertificate()
		if err != nil {
			return nil, err
		}
		p.cert = c
	}
	leaf, err := x509.ParseCertificate(p.cert.Certificate[0])
	if err != nil {
		return nil, err
	}
	p.spki = SPKIHash(leaf)

	var urls []*stun.URI
	for _, u := range cfg.STUNURLs {
		uri, err := stun.ParseURI(u)
		if err != nil {
			return nil, fmt.Errorf("stun url %q: %w", u, err)
		}
		urls = append(urls, uri)
	}
	opts := []ice.AgentOption{
		ice.WithNetworkTypes(cfg.NetworkTypes),
		ice.WithCandidateTypes(cfg.CandidateTypes),
		ice.WithMulticastDNSMode(ice.MulticastDNSModeDisabled),
		ice.WithDisconnectedTimeout(cfg.DisconnectedTimeout),
		ice.WithFailedTimeout(cfg.FailedTimeout),
		ice.WithKeepaliveInterval(cfg.KeepaliveInterval),
		ice.WithCheckInterval(cfg.CheckInterval),
	}
	if len(urls) > 0 {
		opts = append(opts, ice.WithUrls(urls))
	}
	if cfg.IncludeLoopback {
		opts = append(opts, ice.WithIncludeLoopback())
	}
	if cfg.PacketConn != nil {
		opts = append(opts, ice.WithUDPMux(ice.NewUDPMuxDefault(ice.UDPMuxParams{UDPConn: cfg.PacketConn})))
	}
	if cfg.SwitchOnStale > 0 {
		opts = append(opts, ice.WithBindingRequestHandler(p.onBindingRequest))
	}
	opts = append(opts, cfg.ExtraAgentOptions...)
	a, err := ice.NewAgentWithOptions(opts...)
	if err != nil {
		return nil, err
	}
	p.agent = a
	var once sync.Once
	if err := a.OnCandidate(func(c ice.Candidate) {
		if c == nil {
			once.Do(func() { close(p.gathered) })
		}
	}); err != nil {
		return nil, err
	}
	_ = a.OnSelectedCandidatePairChange(func(_, remote ice.Candidate) {
		p.selMu.Lock()
		p.selRem = remote
		p.selMu.Unlock()
	})
	if err := a.GatherCandidates(); err != nil {
		_ = a.Close()
		return nil, err
	}
	return p, nil
}

// onBindingRequest implements SwitchOnStale. Called on the agent loop for
// authenticated requests on an existing pair.
func (p *Peer) onBindingRequest(_ *stun.Message, _, remote ice.Candidate, pair *ice.CandidatePair) bool {
	p.selMu.Lock()
	sel := p.selRem
	p.selMu.Unlock()
	if sel == nil || pair == nil || remote.Equal(sel) {
		return false
	}
	if time.Since(sel.LastReceived()) < p.cfg.SwitchOnStale {
		return false
	}
	p.switches.Add(1)
	return true
}

// PairSwitches counts SwitchOnStale switches so far.
func (p *Peer) PairSwitches() int64 { return p.switches.Load() }

// Agent exposes the underlying ICE agent (stats, restarts).
func (p *Peer) Agent() *ice.Agent { return p.agent }

// LocalOffer waits for gathering to complete and returns this side's Offer.
func (p *Peer) LocalOffer(ctx context.Context) (Offer, error) {
	select {
	case <-p.gathered:
	case <-ctx.Done():
		return Offer{}, ctx.Err()
	}
	ufrag, pwd, err := p.agent.GetLocalUserCredentials()
	if err != nil {
		return Offer{}, err
	}
	cands, err := p.agent.GetLocalCandidates()
	if err != nil {
		return Offer{}, err
	}
	o := Offer{Ufrag: ufrag, Pwd: pwd, SPKI: p.spki}
	for _, c := range cands {
		o.Candidates = append(o.Candidates, c.Marshal())
	}
	return o, nil
}

// HostCandidate returns a host candidate string for addr (used to replace
// candidates when the peer must be reached through a known address).
func HostCandidate(addr netip.AddrPort) (string, error) {
	c, err := ice.NewCandidateHost(&ice.CandidateHostConfig{
		Network: "udp", Address: addr.Addr().String(), Port: int(addr.Port()), Component: ice.ComponentRTP,
	})
	if err != nil {
		return "", err
	}
	return c.Marshal(), nil
}

func (p *Peer) addRemote(remote Offer) error {
	for _, s := range remote.Candidates {
		c, err := ice.UnmarshalCandidate(s)
		if err != nil {
			return fmt.Errorf("remote candidate %q: %w", s, err)
		}
		if err := p.agent.AddRemoteCandidate(c); err != nil {
			return err
		}
	}
	return nil
}

// Dial is the desktop side: ICE controlling, QUIC client. It opens one
// bidirectional stream.
func (p *Peer) Dial(ctx context.Context, remote Offer) (*Session, error) {
	if err := p.addRemote(remote); err != nil {
		return nil, err
	}
	ic, err := p.agent.Dial(ctx, remote.Ufrag, remote.Pwd)
	if err != nil {
		return nil, fmt.Errorf("ice dial: %w", err)
	}
	pc := newPacketConn(ic)
	tr := &quic.Transport{Conn: pc}
	tlsConf := &tls.Config{
		MinVersion:            tls.VersionTLS13,
		Certificates:          []tls.Certificate{p.cert},
		NextProtos:            []string{ALPN},
		ServerName:            "arr-r03",
		InsecureSkipVerify:    true, // replaced by SPKI pinning below
		VerifyPeerCertificate: pinVerifier(remote.SPKI),
	}
	qc, err := tr.Dial(ctx, pc.remote, tlsConf, p.quicConfig())
	if err != nil {
		_ = tr.Close()
		return nil, fmt.Errorf("quic dial: %w", err)
	}
	st, err := qc.OpenStreamSync(ctx)
	if err != nil {
		_ = qc.CloseWithError(1, "stream")
		_ = tr.Close()
		return nil, err
	}
	if _, err := st.Write(preamble); err != nil {
		_ = qc.CloseWithError(1, "stream")
		_ = tr.Close()
		return nil, err
	}
	return &Session{peer: p, ice: ic, tr: tr, Conn: qc, Stream: st, tlsConf: tlsConf, raddr: pc.remote}, nil
}

// Accept is the phone side: ICE controlled, QUIC server. It accepts one
// connection from the pinned client and its first bidirectional stream.
func (p *Peer) Accept(ctx context.Context, remote Offer) (*Session, error) {
	if err := p.addRemote(remote); err != nil {
		return nil, err
	}
	ic, err := p.agent.Accept(ctx, remote.Ufrag, remote.Pwd)
	if err != nil {
		return nil, fmt.Errorf("ice accept: %w", err)
	}
	pc := newPacketConn(ic)
	tr := &quic.Transport{Conn: pc}
	tlsConf := &tls.Config{
		MinVersion:            tls.VersionTLS13,
		Certificates:          []tls.Certificate{p.cert},
		NextProtos:            []string{ALPN},
		ClientAuth:            tls.RequireAnyClientCert,
		VerifyPeerCertificate: pinVerifier(remote.SPKI),
	}
	ln, err := tr.Listen(tlsConf, p.quicConfig())
	if err != nil {
		_ = tr.Close()
		return nil, err
	}
	qc, err := ln.Accept(ctx)
	if err != nil {
		_ = tr.Close()
		return nil, fmt.Errorf("quic accept: %w", err)
	}
	st, err := qc.AcceptStream(ctx)
	if err != nil {
		_ = tr.Close()
		return nil, err
	}
	var pre [4]byte
	if _, err := io.ReadFull(st, pre[:]); err != nil || subtle.ConstantTimeCompare(pre[:], preamble) != 1 {
		_ = qc.CloseWithError(1, "preamble")
		_ = tr.Close()
		return nil, fmt.Errorf("bad stream preamble: %v", err)
	}
	return &Session{peer: p, ice: ic, tr: tr, ln: ln, Conn: qc, Stream: st}, nil
}

func (p *Peer) quicConfig() *quic.Config {
	if p.cfg.QUIC != nil {
		return p.cfg.QUIC.Clone()
	}
	return DefaultQUICConfig()
}

// Close releases the agent (only needed if Dial/Accept was not reached).
func (p *Peer) Close() error { return p.agent.Close() }

// Session is an established connection with its single stream.
type Session struct {
	peer   *Peer
	ice    *ice.Conn
	tr     *quic.Transport
	ln     *quic.Listener
	Conn   *quic.Conn
	Stream *quic.Stream
	once   sync.Once

	tlsConf *tls.Config // client side: reused for extra lanes
	raddr   net.Addr
}

// Lane is an additional QUIC connection over the same ICE pair. Each lane
// has its own congestion controller, so k lanes recover k times faster
// from random (non-congestive) loss. Lanes share the ICE session.
type Lane struct {
	Conn   *quic.Conn
	Stream *quic.Stream
}

// NetConn returns the lane's stream; Close closes only this lane.
func (l *Lane) NetConn() net.Conn { return &laneConn{l: l} }

// TLSConnectionState returns the lane's TLS 1.3 state.
func (l *Lane) TLSConnectionState() tls.ConnectionState { return l.Conn.ConnectionState().TLS }

// OpenLane (desktop/client side) dials one more QUIC connection.
func (s *Session) OpenLane(ctx context.Context) (*Lane, error) {
	if s.tlsConf == nil {
		return nil, errors.New("only the dialing side opens lanes")
	}
	qc, err := s.tr.Dial(ctx, s.raddr, s.tlsConf.Clone(), s.peer.quicConfig())
	if err != nil {
		return nil, err
	}
	st, err := qc.OpenStreamSync(ctx)
	if err == nil {
		_, err = st.Write(preamble)
	}
	if err != nil {
		_ = qc.CloseWithError(1, "lane")
		return nil, err
	}
	return &Lane{Conn: qc, Stream: st}, nil
}

// AcceptLane (phone/server side) waits for the next lane.
func (s *Session) AcceptLane(ctx context.Context) (*Lane, error) {
	if s.ln == nil {
		return nil, errors.New("only the accepting side accepts lanes")
	}
	qc, err := s.ln.Accept(ctx)
	if err != nil {
		return nil, err
	}
	st, err := qc.AcceptStream(ctx)
	if err != nil {
		_ = qc.CloseWithError(1, "lane")
		return nil, err
	}
	var pre [4]byte
	if _, err := io.ReadFull(st, pre[:]); err != nil || subtle.ConstantTimeCompare(pre[:], preamble) != 1 {
		_ = qc.CloseWithError(1, "preamble")
		return nil, errors.New("bad lane preamble")
	}
	return &Lane{Conn: qc, Stream: st}, nil
}

type laneConn struct{ l *Lane }

func (c *laneConn) Read(p []byte) (int, error)         { return c.l.Stream.Read(p) }
func (c *laneConn) Write(p []byte) (int, error)        { return c.l.Stream.Write(p) }
func (c *laneConn) Close() error                       { return c.l.Conn.CloseWithError(0, "close") }
func (c *laneConn) LocalAddr() net.Addr                { return c.l.Conn.LocalAddr() }
func (c *laneConn) RemoteAddr() net.Addr               { return c.l.Conn.RemoteAddr() }
func (c *laneConn) SetDeadline(t time.Time) error      { return c.l.Stream.SetDeadline(t) }
func (c *laneConn) SetReadDeadline(t time.Time) error  { return c.l.Stream.SetReadDeadline(t) }
func (c *laneConn) SetWriteDeadline(t time.Time) error { return c.l.Stream.SetWriteDeadline(t) }

// NetConn returns the stream as a net.Conn. Close closes the whole session.
func (s *Session) NetConn() net.Conn { return &streamConn{s: s} }

// TLSConnectionState returns the negotiated TLS 1.3 state; use its
// ExportKeyingMaterial for channel binding.
func (s *Session) TLSConnectionState() tls.ConnectionState {
	return s.Conn.ConnectionState().TLS
}

// ExportKeyingMaterial is RFC 5705/8446 exporter output of the QUIC TLS session.
func (s *Session) ExportKeyingMaterial(label string, context []byte, length int) ([]byte, error) {
	st := s.TLSConnectionState()
	return st.ExportKeyingMaterial(label, context, length)
}

// SelectedPair describes the ICE pair currently in use.
func (s *Session) SelectedPair() string {
	cp, err := s.peer.agent.GetSelectedCandidatePair()
	if err != nil || cp == nil {
		return "none"
	}
	return cp.Local.String() + " <-> " + cp.Remote.String()
}

// PairSwitches counts SwitchOnStale pair switches.
func (s *Session) PairSwitches() int64 { return s.peer.PairSwitches() }

// Close closes stream, QUIC connection, transport and ICE agent.
func (s *Session) Close() error {
	s.once.Do(func() {
		_ = s.Conn.CloseWithError(0, "close")
		if s.ln != nil {
			_ = s.ln.Close()
		}
		_ = s.tr.Close()
		_ = s.ice.Close()
	})
	return nil
}

type streamConn struct{ s *Session }

func (c *streamConn) Read(p []byte) (int, error)         { return c.s.Stream.Read(p) }
func (c *streamConn) Write(p []byte) (int, error)        { return c.s.Stream.Write(p) }
func (c *streamConn) Close() error                       { return c.s.Close() }
func (c *streamConn) LocalAddr() net.Addr                { return c.s.Conn.LocalAddr() }
func (c *streamConn) RemoteAddr() net.Addr               { return c.s.Conn.RemoteAddr() }
func (c *streamConn) SetDeadline(t time.Time) error      { return c.s.Stream.SetDeadline(t) }
func (c *streamConn) SetReadDeadline(t time.Time) error  { return c.s.Stream.SetReadDeadline(t) }
func (c *streamConn) SetWriteDeadline(t time.Time) error { return c.s.Stream.SetWriteDeadline(t) }

// iceAddr is the single, stable peer address presented to quic-go.
type iceAddr struct{}

func (iceAddr) Network() string { return "ice" }
func (iceAddr) String() string  { return "ice-peer" }

// packetConn adapts *ice.Conn (connected, message-oriented) to net.PacketConn.
type packetConn struct {
	c      *ice.Conn
	remote net.Addr
}

func newPacketConn(c *ice.Conn) *packetConn { return &packetConn{c: c, remote: iceAddr{}} }

func (p *packetConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, err := p.c.Read(b)
	return n, p.remote, err
}

func (p *packetConn) WriteTo(b []byte, _ net.Addr) (int, error) { return p.c.Write(b) }
func (p *packetConn) Close() error                              { return p.c.Close() }
func (p *packetConn) LocalAddr() net.Addr                       { return p.c.LocalAddr() }
func (p *packetConn) SetDeadline(t time.Time) error             { return p.c.SetDeadline(t) }
func (p *packetConn) SetReadDeadline(t time.Time) error         { return p.c.SetReadDeadline(t) }
func (p *packetConn) SetWriteDeadline(t time.Time) error        { return p.c.SetWriteDeadline(t) }

// GenerateCertificate creates an ephemeral self-signed Ed25519 certificate.
func GenerateCertificate() (tls.Certificate, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "arr-r03"},
		DNSNames:     []string{"arr-r03"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, nil
}

// SPKIHash is the hex SHA-256 of the certificate's SubjectPublicKeyInfo.
func SPKIHash(c *x509.Certificate) string {
	h := sha256.Sum256(c.RawSubjectPublicKeyInfo)
	return hex.EncodeToString(h[:])
}

// ErrPinMismatch is returned when the peer's key does not match the pin.
var ErrPinMismatch = errors.New("icequic: peer SPKI does not match pin")

func pinVerifier(pin string) func([][]byte, [][]*x509.Certificate) error {
	return func(raw [][]byte, _ [][]*x509.Certificate) error {
		if len(raw) == 0 {
			return ErrPinMismatch
		}
		c, err := x509.ParseCertificate(raw[0])
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(SPKIHash(c)), []byte(pin)) != 1 {
			return ErrPinMismatch
		}
		return nil
	}
}

// Agent exposes the session's ICE agent (selected pair, restarts).
func (s *Session) Agent() *ice.Agent { return s.peer.agent }
