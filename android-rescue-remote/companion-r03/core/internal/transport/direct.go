// Package transport provides the paths between phone and desktop: a direct
// ICE + QUIC path (pion/ice for NAT traversal with free STUN, quic-go for
// the transport) and the opaque relay room. Both yield a net.Conn. The
// recovery protocol and its end-to-end security sit above (packages proto,
// phone, desktop, secure) and do not depend on the path.
package transport

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/pion/ice/v4"
	tpt "github.com/pion/transport/v5"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/icequic"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// DirectConfig configures the direct path.
type DirectConfig struct {
	manual          bool
	STUN            []string // e.g. "stun:stun.cloudflare.com:3478"
	Net             tpt.Net  // nil: OS network; vnet in simulations
	Interfaces      []string // optional interface allow-list
	IncludeLoopback bool
	GatherTimeout   time.Duration
	ConnectTimeout  time.Duration
	// MaxCandidates caps the candidates sent in one offer (0 = all). The
	// R0.7 mailbox keeps each sealed message below 4,000 bytes.
	MaxCandidates int
	// R0.8. TCPMux (Mac) offers passive ICE-TCP candidates on a listener,
	// so a peer whose network drops UDP can still connect by TCP (RFC 6544).
	TCPMux ice.TCPMux
	// ActiveTCP (phone) enables active ICE-TCP toward passive candidates.
	ActiveTCP bool
	// Augment adds candidates after gathering, for example the external
	// address of a router port mapping. It must return quickly.
	Augment func(ctx context.Context, off *icequic.Offer)
	// Networks overrides the gathered network types (tests that model a
	// network dropping UDP).
	Networks []ice.NetworkType
}

func (c *DirectConfig) defaults() {
	if c.GatherTimeout <= 0 {
		c.GatherTimeout = 3 * time.Second
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = 10 * time.Second
	}
}

func (c *DirectConfig) peer(id *secure.Identity) (*icequic.Peer, error) {
	var opts []ice.AgentOption
	if c.Net != nil {
		opts = append(opts, ice.WithNet(c.Net))
	}
	if len(c.Interfaces) > 0 {
		allow := map[string]bool{}
		for _, i := range c.Interfaces {
			allow[i] = true
		}
		opts = append(opts, ice.WithInterfaceFilter(func(n string) bool { return allow[n] }))
	}
	opts = append(opts, ice.WithSTUNGatherTimeout(c.GatherTimeout))
	// Keep the IPv4-only virtual topology reproducible. Real adapters can
	// also gather IPv6 host candidates when the OS exposes them.
	// Real adapters gather IPv4 and IPv6. Simulated networks gather IPv6
	// only when the topology has it (R0.8 dual-stack cells).
	var networks []ice.NetworkType
	v6, ok := c.Net.(interface{ HasIPv6() bool })
	dual := c.Net == nil || (ok && v6.HasIPv6())
	if dual {
		networks = []ice.NetworkType{ice.NetworkTypeUDP4, ice.NetworkTypeUDP6}
	}
	if c.TCPMux != nil || c.ActiveTCP {
		if networks == nil {
			networks = []ice.NetworkType{ice.NetworkTypeUDP4}
		}
		networks = append(networks, ice.NetworkTypeTCP4)
		if dual {
			networks = append(networks, ice.NetworkTypeTCP6)
		}
	}
	if c.TCPMux != nil {
		opts = append(opts, ice.WithTCPMux(c.TCPMux))
	}
	if len(c.Networks) > 0 {
		networks = c.Networks
	}
	var failed time.Duration
	if c.manual {
		failed = 5 * time.Minute
		opts = append(opts, ice.WithMaxBindingRequests(1500))
	}
	cert := id.Cert
	return icequic.NewPeer(icequic.Config{FailedTimeout: failed, NetworkTypes: networks, STUNURLs: c.STUN, IncludeLoopback: c.IncludeLoopback,
		Certificate: &cert, ExtraAgentOptions: opts})
}

// ErrICEFailed means ICE found no working candidate pair.
var ErrICEFailed = errors.New("ICE failed: no working candidate pair")

// directConn is the QUIC stream. It implements secure.Channel: QUIC ran
// TLS 1.3 with both endpoints' session identities, pinned via signaling and,
// on the desktop, against the invite.
type directConn struct {
	net.Conn
	sess *icequic.Session
	peer secure.Fingerprint
}

func (d *directConn) PeerFingerprint() secure.Fingerprint { return d.peer }

// OpenLane opens an extra QUIC connection on the same ICE pair (desktop).
func (d *directConn) OpenLane(ctx context.Context) (net.Conn, error) {
	l, err := d.sess.OpenLane(ctx)
	if err != nil {
		return nil, err
	}
	return laneChannel(l)
}

// LaneOpener is implemented by direct-path connections.
type LaneOpener interface {
	OpenLane(ctx context.Context) (net.Conn, error)
}

type laneConn struct {
	net.Conn
	cs   tls.ConnectionState
	peer secure.Fingerprint
}

func (l *laneConn) PeerFingerprint() secure.Fingerprint { return l.peer }
func (l *laneConn) ExportKeyingMaterial(label string, ctx []byte, n int) ([]byte, error) {
	return l.cs.ExportKeyingMaterial(label, ctx, n)
}

func laneChannel(l *icequic.Lane) (net.Conn, error) {
	cs := l.TLSConnectionState()
	if len(cs.PeerCertificates) != 1 || cs.Version != tls.VersionTLS13 {
		_ = l.NetConn().Close()
		return nil, errors.New("lane: unexpected TLS state")
	}
	return &laneConn{Conn: l.NetConn(), cs: cs, peer: secure.FingerprintOf(cs.PeerCertificates[0])}, nil
}

// MaxExtraLanes caps concurrent extra lanes per direct session on the phone
// (the desktop uses at most 4 lanes in total: the session stream plus 3).
// Further lanes are closed at once, so a misbehaving desktop cannot make
// the phone hold unbounded QUIC connections and goroutines.
const MaxExtraLanes = 3

// AcceptLanes serves extra lanes on the phone until the session closes.
func AcceptLanes(ctx context.Context, c net.Conn, serve func(net.Conn)) {
	d, ok := c.(*directConn)
	if !ok {
		return
	}
	slots := make(chan struct{}, MaxExtraLanes)
	for ctx.Err() == nil {
		l, err := d.sess.AcceptLane(ctx)
		if err != nil {
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = l.Conn.CloseWithError(2, "lane limit")
			continue
		}
		lc, err := laneChannel(l)
		if err != nil {
			<-slots
			continue
		}
		go func() {
			defer func() { <-slots }()
			serve(lc)
		}()
	}
}
func (d *directConn) ExportKeyingMaterial(label string, ctx []byte, n int) ([]byte, error) {
	return d.sess.ExportKeyingMaterial(label, ctx, n)
}

func wrap(sess *icequic.Session) (net.Conn, string, error) {
	cs := sess.TLSConnectionState()
	if len(cs.PeerCertificates) != 1 || cs.Version != tls.VersionTLS13 {
		_ = sess.Close()
		return nil, "", errors.New("direct path: unexpected TLS state")
	}
	detail := "unknown"
	if p, err := sess.Agent().GetSelectedCandidatePair(); err == nil && p != nil {
		detail = p.Local.Type().String() + "/" + p.Remote.Type().String()
		if p.Local.NetworkType().IsTCP() {
			detail += "/tcp"
		} else if p.Local.NetworkType() == ice.NetworkTypeUDP6 {
			detail += "/ipv6"
		}
	}
	return &directConn{Conn: sess.NetConn(), sess: sess, peer: secure.FingerprintOf(cs.PeerCertificates[0])}, detail, nil
}

func gatherOffer(ctx context.Context, p *icequic.Peer, timeout time.Duration, max int, augment func(context.Context, *icequic.Offer)) (string, error) {
	gctx, cancel := context.WithTimeout(ctx, timeout+2*time.Second)
	defer cancel()
	off, err := p.LocalOffer(gctx)
	if err != nil {
		return "", err
	}
	if augment != nil {
		actx, acancel := context.WithTimeout(ctx, 3*time.Second)
		augment(actx, &off)
		acancel()
	}
	off.Candidates = TrimOffer(off.Candidates, max)
	b, err := json.Marshal(off)
	return string(b), err
}

// DialDirect is the desktop side (ICE controlling, QUIC client).
func DialDirect(ctx context.Context, cfg DirectConfig, sig Signaler, id string, me *secure.Identity, phone secure.Fingerprint) (net.Conn, string, error) {
	cfg.defaults()
	p, err := cfg.peer(me)
	if err != nil {
		return nil, "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = p.Close()
		}
	}()
	off, err := gatherOffer(ctx, p, cfg.GatherTimeout, cfg.MaxCandidates, cfg.Augment)
	if err != nil {
		return nil, "", err
	}
	if err := sig.Send(ctx, SigMsg{T: "offer", ID: id, SDP: off}); err != nil {
		return nil, "", fmt.Errorf("signaling: %w", err)
	}
	actx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	var remote icequic.Offer
	for {
		m, err := sig.Recv(actx)
		if err != nil {
			return nil, "", fmt.Errorf("signaling: %w", err)
		}
		if m.T == "answer" && m.ID == id && json.Unmarshal([]byte(m.SDP), &remote) == nil {
			break
		}
	}
	// The answer must come from the phone named in the invite.
	if remote.SPKI != phone.String() {
		return nil, "", secure.ErrPinMismatch
	}
	sess, err := p.Dial(actx, remote)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrICEFailed, err)
	}
	ok = true
	return wrap(sess)
}

// AnswerDirect is the phone side for one offer (ICE controlled, QUIC server).
func AnswerDirect(ctx context.Context, cfg DirectConfig, offer SigMsg, sig Signaler, me *secure.Identity) (net.Conn, string, error) {
	cfg.defaults()
	var remote icequic.Offer
	if err := json.Unmarshal([]byte(offer.SDP), &remote); err != nil {
		return nil, "", errors.New("malformed offer")
	}
	p, err := cfg.peer(me)
	if err != nil {
		return nil, "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = p.Close()
		}
	}()
	ans, err := gatherOffer(ctx, p, cfg.GatherTimeout, cfg.MaxCandidates, cfg.Augment)
	if err != nil {
		return nil, "", err
	}
	if err := sig.Send(ctx, SigMsg{T: "answer", ID: offer.ID, SDP: ans}); err != nil {
		return nil, "", err
	}
	actx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	sess, err := p.Accept(actx, remote)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrICEFailed, err)
	}
	ok = true
	return wrap(sess)
}
