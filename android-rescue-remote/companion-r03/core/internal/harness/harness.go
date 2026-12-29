// Package harness wires simulated phone and desktop endpoints together for
// tests and the qualification runner.
package harness

import (
	"context"
	"net"
	"path/filepath"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// Mode selects which paths an experiment may use.
type Mode string

const (
	ModeDirectOnly Mode = "direct-only"          // ICE+QUIC with STUN, relay used for signaling only
	ModeProduct    Mode = "direct+relay"         // candidate architecture: direct preferred, relay fallback
	ModeRelayOnly  Mode = "relay-only"           // relay path alone
	ModeManual     Mode = "direct-manual-signal" // relay down: offer/answer by copy-paste
)

// TestRelayKey is the RELAY_KEY used for local workerd runs (test only).
const TestRelayKey = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"

// Pair is one phone+desktop session.
type Pair struct {
	Agent    *phone.Agent
	Client   *desktop.Client
	Listener *transport.PhoneListener
	Scopes   map[string]string
	Dest     string
	Cancel   context.CancelFunc
	Dials    []transport.DialResult
	PhoneP2P *transport.DirectConfig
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
	RelayKey        string      // base64url RELAY_KEY for desktop tokens ("" = TestRelayKey)
	PhoneDir        string      // synthetic storage root
	DestDir         string
	TTL             time.Duration
	Idle            time.Duration
	Grace           time.Duration
	P2PTimeout      time.Duration
	ReconnectWindow time.Duration
	Logf            func(string, ...any)
}

func directConfig(o Options, side string) *transport.DirectConfig {
	c := &transport.DirectConfig{}
	if o.Sim != nil {
		c.STUN = []string{o.Sim.STUNURL}
		if side == "phone" {
			c.Net = o.Sim.Phone
		} else {
			c.Net = o.Sim.Desktop
		}
	} else {
		c.IncludeLoopback = true
		c.Interfaces = []string{"lo", "lo0"}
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
	if o.RelayKey == "" {
		o.RelayKey = TestRelayKey
	}
	key, err := transport.ParseRelayKey(o.RelayKey)
	if err != nil {
		return nil, err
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
	tokens := transport.TokenSource(key)
	var deskRelay, phoneRelay *transport.RelayConfig
	if o.RelayURL != "" && o.Mode != ModeManual {
		deskRelay = &transport.RelayConfig{BaseURL: o.RelayURL, Token: tokens}
		phoneRelay = &transport.RelayConfig{BaseURL: phoneURL}
	}
	var phoneP2P, deskP2P *transport.DirectConfig
	if o.Mode != ModeRelayOnly {
		phoneP2P, deskP2P = directConfig(o, "phone"), directConfig(o, "desktop")
	}
	p.PhoneP2P = phoneP2P

	lst := &transport.PhoneListener{Route: inv.Route(), P2P: phoneP2P, Me: agent.Identity(), Logf: o.Logf,
		Serve: func(ctx context.Context, c net.Conn, kind, detail string) { _ = agent.ServeConn(ctx, c) }}
	p.Listener = lst
	strat := &transport.Strategy{Route: inv.Route(), P2P: deskP2P, Grace: o.Grace, P2PTimeout: o.P2PTimeout, Logf: o.Logf,
		Phone: inv.PhoneFP}
	switch o.Mode {
	case ModeManual:
		ps, ds := transport.NewPipeSignalers()
		lst.Signal = ps
		strat.Signal = func(context.Context) (transport.Signaler, error) { return noClose{ds}, nil }
	case ModeDirectOnly:
		// Relay carries signaling only; the phone keeps no relay data socket.
		go runSigOnly(pctx, lst, phoneRelay)
		sr := *deskRelay
		strat.Signal = func(c context.Context) (transport.Signaler, error) {
			return transport.DialSignal(c, sr, inv.Route(), "desktop", true)
		}
	default:
		lst.Relay = phoneRelay
		strat.Relay = deskRelay
	}
	if o.Mode != ModeDirectOnly {
		go lst.Run(pctx)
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
	strat.Me = client.Identity()
	p.Client = client
	if deskRelay != nil {
		strat.Control = deskRelay
		go strat.Watch(pctx, client.Drop)
	}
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
		l2 := &transport.PhoneListener{Route: l.Route, P2P: l.P2P, Me: l.Me, Serve: l.Serve, Logf: l.Logf, Signal: s}
		l2.Run(ctx)
		_ = s.Close()
	}
}

// NetworkChanged is what the Android app calls from ConnectivityManager:
// drop live connections and abandon waiting sockets so everything redials.
func (p *Pair) NetworkChanged() {
	p.Listener.Kick()
	p.Agent.DropConnections()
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
