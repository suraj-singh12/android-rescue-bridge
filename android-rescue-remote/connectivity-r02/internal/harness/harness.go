// Package harness wires simulated phone and desktop endpoints together for
// tests and the qualification runner.
package harness

import (
	"context"
	"net"
	"path/filepath"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/transport"
)

// Mode selects which paths an experiment may use.
type Mode string

const (
	ModeSTUNOnly  Mode = "p2p-stun-only"     // R0.1-like: direct only, public STUN, no relay
	ModeSTUNTURN  Mode = "p2p-stun+turn"     // WebRTC with a TURN server (would need paid/self-hosted TURN)
	ModeProduct   Mode = "p2p+wss-relay"     // candidate architecture: direct preferred, DO relay fallback
	ModeRelayOnly Mode = "wss-relay-only"    // relay path alone
	ModeManualP2P Mode = "p2p-manual-signal" // relay down: offer/answer by copy-paste
)

// Pair is one phone+desktop session.
type Pair struct {
	Agent    *phone.Agent
	Client   *desktop.Client
	Scopes   map[string]string
	Dest     string
	Cancel   context.CancelFunc
	Dials    []transport.DialResult
	PhoneP2P *transport.WebRTCConfig
	mu       sync.Mutex
}

// DialLog returns a copy of the desktop's dial results.
func (p *Pair) DialLog() []transport.DialResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]transport.DialResult(nil), p.Dials...)
}

// Options for a pair.
type Options struct {
	Mode            Mode
	Sim             *netsim.Sim // nil: host network (loopback)
	RelayURL        string      // ws://127.0.0.1:8787 (or a netem proxy in front)
	PhoneRelayURL   string      // optional: the phone reaches the relay through a different proxy
	ReconnectWindow time.Duration
	PhoneDir        string // synthetic storage root
	DestDir         string
	TTL             time.Duration
	Idle            time.Duration
	Grace           time.Duration
	P2PTimeout      time.Duration
	Logf            func(string, ...any)
}

func iceServers(sim *netsim.Sim, mode Mode) []webrtc.ICEServer {
	if sim == nil {
		return nil
	}
	s := []webrtc.ICEServer{{URLs: []string{sim.STUNURL}}}
	if mode == ModeSTUNTURN {
		s = append(s, webrtc.ICEServer{URLs: []string{sim.TURNURL}, Username: sim.TURNUser, Credential: sim.TURNPass})
	}
	return s
}

func p2pConfig(o Options, side string) *transport.WebRTCConfig {
	c := &transport.WebRTCConfig{ICEServers: iceServers(o.Sim, o.Mode)}
	if o.Sim != nil {
		if side == "phone" {
			c.Net = o.Sim.Phone
		} else {
			c.Net = o.Sim.Desktop
		}
	} else {
		c.IncludeLoopback = true
		c.Interfaces = []string{"lo"}
	}
	return c
}

// NewPair starts a phone session and returns a desktop client for it.
func NewPair(ctx context.Context, o Options) (*Pair, error) {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.TTL == 0 {
		o.TTL = 30 * time.Minute
	}
	if o.Idle == 0 {
		o.Idle = 8 * time.Second
	}
	scopes, err := synth.Phone(o.PhoneDir)
	if err != nil {
		return nil, err
	}
	agent, err := phone.New(phone.Config{Scopes: scopes, TTL: o.TTL, Relay: o.RelayURL, IdleTimeout: o.Idle,
		Approver: func(context.Context, phone.ApprovalRequest) bool { return true }, Logf: o.Logf})
	if err != nil {
		return nil, err
	}
	inv := agent.Invite()
	pctx, cancel := context.WithCancel(ctx)
	p := &Pair{Agent: agent, Scopes: scopes, Dest: o.DestDir, Cancel: func() { cancel(); agent.Revoke() }}

	phoneURL := o.RelayURL
	if o.PhoneRelayURL != "" {
		phoneURL = o.PhoneRelayURL
	}
	var relay, phoneRelay *transport.RelayConfig
	if o.RelayURL != "" && o.Mode != ModeSTUNOnly && o.Mode != ModeSTUNTURN && o.Mode != ModeManualP2P {
		relay = &transport.RelayConfig{BaseURL: o.RelayURL}
		phoneRelay = &transport.RelayConfig{BaseURL: phoneURL}
	}
	var sigRelay, phoneSigRelay *transport.RelayConfig // signaling channel for P2P
	if o.RelayURL != "" && o.Mode != ModeManualP2P {
		sigRelay = &transport.RelayConfig{BaseURL: o.RelayURL}
		phoneSigRelay = &transport.RelayConfig{BaseURL: phoneURL}
	}
	var phoneP2P, deskP2P *transport.WebRTCConfig
	if o.Mode != ModeRelayOnly {
		phoneP2P, deskP2P = p2pConfig(o, "phone"), p2pConfig(o, "desktop")
	}
	p.PhoneP2P = phoneP2P

	var phoneSig, deskSig *transport.PipeSignaler
	if o.Mode == ModeManualP2P {
		phoneSig, deskSig = transport.NewPipeSignalers()
	}
	lst := &transport.PhoneListener{Route: inv.Route(), P2P: phoneP2P, Relay: phoneRelay, Logf: o.Logf,
		Serve: func(ctx context.Context, c net.Conn, kind, detail string) { _ = agent.ServeConn(ctx, c) }}
	if phoneSig != nil {
		lst.Signal = phoneSig
	}
	if relay == nil && sigRelay != nil {
		// P2P-only modes still use the relay room for signaling.
		lst.Relay = nil
		lst.Signal = nil
		go runSigOnly(pctx, lst, phoneSigRelay)
	} else {
		go lst.Run(pctx)
	}

	strat := &transport.Strategy{Route: inv.Route(), P2P: deskP2P, Relay: relay, Grace: o.Grace, P2PTimeout: o.P2PTimeout, Logf: o.Logf}
	switch {
	case deskSig != nil:
		strat.Signal = func(context.Context) (transport.Signaler, error) { return noClose{deskSig}, nil }
	case relay == nil && sigRelay != nil:
		sr := *sigRelay
		strat.Signal = func(c context.Context) (transport.Signaler, error) {
			return transport.DialSignal(c, sr, inv.Route(), "desktop", true)
		}
	}
	client, err := desktop.New(desktop.Config{Invite: inv, Name: "sim-desktop", IdleTimeout: o.Idle, Logf: o.Logf, ReconnectWindow: o.ReconnectWindow,
		Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
			c, r, err := strat.Dial(ctx)
			p.mu.Lock()
			p.Dials = append(p.Dials, r)
			p.mu.Unlock()
			return c, desktop.PathInfo{Kind: r.Kind, Detail: r.Detail}, err
		}})
	if err != nil {
		cancel()
		return nil, err
	}
	p.Client = client
	return p, nil
}

// runSigOnly runs the phone listener with relay signaling but no relay data path.
func runSigOnly(ctx context.Context, l *transport.PhoneListener, sig *transport.RelayConfig) {
	for ctx.Err() == nil {
		s, err := transport.DialSignal(ctx, *sig, l.Route, "phone", false)
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		l2 := *l
		l2.Signal = s
		l2.Run(ctx)
		_ = s.Close()
	}
}

// noClose keeps a manual signaler open across dial attempts.
type noClose struct{ transport.Signaler }

func (noClose) Close() error { return nil }

// SourcePath returns the synthetic source file path.
func (p *Pair) SourcePath(scope, rel string) string {
	return filepath.Join(p.Scopes[scope], filepath.FromSlash(rel))
}

// Close tears down the pair.
func (p *Pair) Close() {
	if p.Client != nil {
		p.Client.Close()
	}
	p.Cancel()
}
