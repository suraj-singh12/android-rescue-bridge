// Package mobile is the gomobile-facing API of the Android Rescue Companion
// core (R0.3). Java sees it as com.androidrescue.core.mobile.* when bound with
//
//	gomobile bind -javapkg com.androidrescue.core ./mobile
//
// The contract is spec/mobile_api.go (R0.3). The core serves owner-selected
// SAF folders read-only to one approved desktop for a limited time, over a
// direct ICE+QUIC path or the opaque relay. There is no write, shell, ADB or
// install capability anywhere in this package.
package mobile

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/paircode"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// FileSource is implemented in Java over the Storage Access Framework (SAF).
// See spec/mobile_api.go for the JSON formats.
type FileSource interface {
	ListJSON(scope string, path string) (string, error)
	StatJSON(scope string, path string) (string, error)
	OpenFd(scope string, path string) (int, error)
}

// FileManager is implemented in Java over the Storage Access Framework for
// folders the owner opened for changes (R0.10). It is passed only to
// NewManageSession, after the owner approved a change session on the
// phone. Paths follow FileSource; name is one plain component already
// validated by the core. Descriptors are detached and owned by Go.
type FileManager interface {
	CreateFd(scope string, dir string, name string) (int, error)
	AppendFd(scope string, path string) (int, error)
	Mkdir(scope string, dir string, name string) error
	Rename(scope string, path string, name string) error
	Move(scope string, path string, dstScope string, dstDir string, name string) error
	Copy(scope string, path string, dstScope string, dstDir string, name string) error
	Remove(scope string, path string) error
	// SpaceJSON returns {"free":123,"total":456} for the storage behind scope.
	SpaceJSON(scope string) (string, error)
}

// Listener receives events for the UI. It must return quickly.
type Listener interface {
	OnApprovalRequest(requestID int, desktopName string, desktopKey string, sas string)
	OnEvent(json string)
}

// Session is one owner-started, time-limited sharing session.
type Session struct {
	pairCode   string
	codeClosed atomic.Bool
	cfg        config
	agent      *phone.Agent
	listener   *transport.PhoneListener
	ui         Listener
	ctx        context.Context
	cancel     context.CancelFunc

	started atomic.Bool
	reqID   atomic.Int64
	mu      sync.Mutex
	pending map[int]chan bool
	path    atomic.Value // string
	stopped atomic.Bool

	// R0.7 ongoing recovery: sealed mailbox channel and job.
	mbox     *rendezvous.Channel
	endCause atomic.Value // string
}

type config struct {
	Request    string                `json:"direct_request"`
	Window     *phone.PersonalWindow `json:"personal_window"`
	Scopes     []string              `json:"scopes"`
	TTLSeconds int                   `json:"ttl_seconds"`
	RelayURL   string                `json:"relay_url"`
	STUN       *[]string             `json:"stun"` // absent: DefaultSTUN; [] disables STUN
	P2P        *bool                 `json:"p2p"`
	ApprovalS  int                   `json:"approval_timeout_seconds"`
	// Loopback restricts ICE to loopback candidates (single-host tests).
	Loopback bool `json:"loopback_candidates"`
	// AllowLANWs (debug builds only) permits ws:// to a private LAN IPv4
	// relay for physical acceptance tests before any relay is deployed.
	AllowLANWs bool `json:"allow_lan_ws"`
	// R0.7: mailbox servers for pairing or ongoing recovery, the job being
	// served and where the session runs (foreground service or job).
	Mailbox []string `json:"mailbox"`
	Job     string   `json:"job"`
	Host    string   `json:"host"`
	// IdleServeS ends a persistent serving window when no computer is
	// connected for this long (default 300 s), saving battery.
	IdleServeS int `json:"idle_serve_seconds"`
	// R0.8: the owner allowed the slow mailbox fallback on this phone, and
	// the budget already used (persisted by the app).
	Fallback bool               `json:"fallback"`
	FbBudget *personal.FbBudget `json:"fallback_budget"`
	// R0.10: storage behind each scope, measured by the app when the
	// window started (read-only sessions), and the owner's approval for
	// changes (NewManageSession only).
	Space  map[string]phone.SpaceInfo `json:"space"`
	Manage *manageConfig              `json:"manage"`
	// R0.11: broad access to the phone's shared storage, approved by the
	// owner on the phone for this window only (NewBroadSession only).
	Broad *broadConfig `json:"broad"`
	// Unknown keys (e.g. "demo", "relay_token") are ignored.
}

type manageConfig struct {
	Scopes  []string `json:"scopes"`
	UntilMs int64    `json:"until_ms"`
}

type broadConfig struct {
	Roots   []phone.SharedRoot `json:"roots"`
	Changes bool               `json:"changes"` // false: view and download only
	UntilMs int64              `json:"until_ms"`
}

// MaxBroadMinutes bounds an approval for broad access.
const MaxBroadMinutes = 60

// DefaultSTUN is used when the config names none (free, no account).
var DefaultSTUN = []string{"stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"}

// Bounds enforced regardless of what the UI sends.
const (
	minTTL = 60
	maxTTL = 2 * 3600
)

func privateLAN(h string) bool {
	ip := net.ParseIP(h)
	return ip != nil && ip.To4() != nil && ip.IsPrivate()
}

func validRelayURL(s string, allowLAN bool) error {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil {
		return errors.New("relay URL is not a URL")
	}
	switch u.Scheme {
	case "wss":
		return nil
	case "ws":
		// Plain WebSocket only for local testing (host loopback / emulator host).
		h := u.Hostname()
		if h == "127.0.0.1" || h == "localhost" || h == "10.0.2.2" || h == "::1" || (allowLAN && privateLAN(h)) {
			return nil
		}
		return errors.New("relay URL must use wss:// (ws:// only for local testing)")
	}
	return errors.New("relay URL must use wss://")
}

// NewSession validates the config and creates the session (not yet reachable).
func NewSession(configJSON string, fs FileSource, l Listener) (*Session, error) {
	return newSession(configJSON, fs, nil, l)
}

// NewManageSession creates a file-management window for the paired
// computer after the owner approved it on the phone (R0.10). The config
// must name the folders opened for changes and when the approval ends
// ("manage"); changes stop then even if the window lasts longer.
func NewManageSession(configJSON string, fs FileSource, fm FileManager, l Listener) (*Session, error) {
	if fm == nil {
		return nil, errors.New("file manager is required")
	}
	return newSession(configJSON, fs, fm, l)
}

// NewBroadSession creates a window over the phone's shared storage after
// the owner approved broad access on the phone (R0.11). Files are reached
// by path (the app holds Android's all-files access); Android's protected
// folders stay refused. With "changes" false the window is view-only.
func NewBroadSession(configJSON string, l Listener) (*Session, error) {
	return newSession(configJSON, nil, nil, l)
}

func newSession(configJSON string, fs FileSource, fm FileManager, l Listener) (*Session, error) {
	var c config
	if err := json.Unmarshal([]byte(configJSON), &c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if (fs == nil) != (c.Broad != nil) || l == nil {
		return nil, errors.New("file source and listener are required")
	}
	if c.Broad != nil {
		if fm != nil || c.Manage != nil || c.Window == nil || c.Window.Pin == nil || len(c.Mailbox) == 0 || c.Job == "" ||
			len(c.Broad.Roots) == 0 || c.Broad.UntilMs <= time.Now().UnixMilli() ||
			c.Broad.UntilMs > time.Now().Add((MaxBroadMinutes+1)*time.Minute).UnixMilli() {
			return nil, errors.New("invalid broad storage approval")
		}
		c.Scopes = nil
		for _, r := range c.Broad.Roots {
			c.Scopes = append(c.Scopes, r.Name)
		}
	}
	if len(c.Scopes) == 0 {
		return nil, errors.New("select at least one folder")
	}
	if c.TTLSeconds < minTTL || c.TTLSeconds > maxTTL {
		return nil, fmt.Errorf("session length must be between %d and %d seconds", minTTL, maxTTL)
	}
	if err := validRelayURL(c.RelayURL, c.AllowLANWs); err != nil {
		return nil, err
	}
	if c.ApprovalS <= 0 || c.ApprovalS > 600 {
		c.ApprovalS = 120
	}
	p2p := c.P2P == nil || *c.P2P
	if c.Request != "" && (!p2p || c.RelayURL != "" || c.Window != nil || len(c.Request) > 16384) {
		return nil, errors.New("invalid request mode")
	}
	if len(c.Mailbox) > 0 && (c.Window == nil || c.RelayURL != "" || c.Request != "" || !p2p ||
		(c.Window.Pin != nil) != (c.Job != "") || len(c.Job) > 32) {
		return nil, errors.New("invalid mailbox mode")
	}
	if c.Job != "" && len(c.Mailbox) == 0 {
		return nil, errors.New("invalid mailbox mode")
	}
	if !p2p && c.RelayURL == "" {
		return nil, errors.New("enable direct connections or set a relay URL")
	}
	stun := DefaultSTUN
	if c.STUN != nil {
		stun = *c.STUN
	}
	s := &Session{cfg: c, ui: l, pending: map[int]chan bool{}}
	s.path.Store("")
	s.endCause.Store("")
	relayForInvite := c.RelayURL
	if len(c.Mailbox) > 0 && c.Window.Pin == nil {
		relayForInvite = "mbox:" + c.Mailbox[0]
	}
	if (c.Manage != nil) != (fm != nil) {
		return nil, errors.New("file management needs both an approval and a file manager")
	}
	if c.Manage != nil && (c.Window == nil || c.Window.Pin == nil || len(c.Mailbox) == 0 || len(c.Manage.Scopes) == 0 ||
		c.Manage.UntilMs <= time.Now().UnixMilli()) {
		return nil, errors.New("invalid file-management approval")
	}
	var src phone.Source
	var change *phone.Change
	if c.Broad != nil {
		shared, err := phone.NewSharedSource(c.Broad.Roots)
		if err != nil {
			return nil, err
		}
		src = shared
		if c.Broad.Changes {
			change = &phone.Change{Writer: shared, Scopes: c.Scopes, Until: time.UnixMilli(c.Broad.UntilMs)}
		}
	} else {
		saf, err := newSAFSource(fs, c.Scopes)
		if err != nil {
			return nil, err
		}
		saf.space, saf.fm = c.Space, fm
		src = saf
		if c.Manage != nil {
			change = &phone.Change{Writer: saf, Scopes: c.Manage.Scopes, Until: time.UnixMilli(c.Manage.UntilMs)}
		}
	}
	agent, err := phone.New(phone.Config{
		Change: change,
		Source: src, Window: c.Window,
		TTL:             time.Duration(c.TTLSeconds) * time.Second,
		Relay:           relayForInvite,
		Approver:        s.approve,
		ApprovalTimeout: time.Duration(c.ApprovalS) * time.Second,
		IdleTimeout:     12 * time.Second,
		Logf:            func(f string, a ...any) { s.event(map[string]any{"type": "log", "msg": f}) },
		Events:          s.onAgentEvent,
	})
	if err != nil {
		return nil, err
	}
	s.agent = agent
	inv := agent.Invite()
	s.listener = &transport.PhoneListener{Route: inv.Route(), Me: agent.Identity(),
		Logf: func(f string, a ...any) { s.event(map[string]any{"type": "log", "msg": f}) },
		Serve: func(ctx context.Context, c net.Conn, kind, detail string) {
			s.path.Store(kind)
			_ = s.agent.ServeConn(ctx, c)
			if s.agent.State() == phone.StateActive {
				s.state("waiting", "")
			}
		}}
	if p2p {
		s.listener.P2P = &transport.DirectConfig{STUN: stun}
		if c.Loopback {
			s.listener.P2P.IncludeLoopback, s.listener.P2P.Interfaces = true, []string{"lo", "lo0"}
		}
	}
	if c.RelayURL != "" {
		s.listener.Relay = &transport.RelayConfig{BaseURL: c.RelayURL}
	}
	if len(c.Mailbox) > 0 {
		box, err := rendezvous.OpenServers(c.Mailbox)
		if err != nil {
			return nil, err
		}
		job := c.Job
		if c.Window.Pin == nil {
			// First pairing: keys from the invite secret and phone pin. The
			// computer's key is unknown until the owner compares the code.
			s.mbox = &rendezvous.Channel{Box: box, Keys: rendezvous.PairingKeys(inv.Secret, inv.PhoneFP),
				Self: rendezvous.RolePhone, Signer: ed25519.NewKeyFromSeed(c.Window.Seed)}
			job = "pair"
			if len(c.Mailbox) == 1 && c.Mailbox[0] == paircode.Server {
				s.pairCode = paircode.New()
			}
		} else {
			e := personal.Enrolment{Seed: c.Window.Seed, Secret: c.Window.Secret, MacPin: c.Window.Pin, Servers: c.Mailbox}
			if s.mbox, err = e.Channel(box); err != nil {
				return nil, err
			}
		}
		s.listener.P2P.MaxCandidates = 12
		s.listener.P2P.ActiveTCP = true // reach a Mac's passive ICE-TCP if UDP is blocked
		s.listener.P2P.ConnectTimeout = 25 * time.Second
		s.listener.SignalDial = func(ctx context.Context) (transport.Signaler, error) {
			return transport.DialMailboxSignal(ctx, s.mbox, job)
		}
	}
	return s, nil
}

// Invite returns the display code for standard My Devices or a legacy invitation.
func (s *Session) Invite() string {
	if s.cfg.Request != "" {
		return ""
	}
	if s.pairCode != "" {
		if s.codeClosed.Load() || s.stopped.Load() {
			return ""
		}
		return s.pairCode
	}
	return s.fullInvite()
}
func (s *Session) fullInvite() string {
	inv := s.agent.Invite().Encode()
	if s.cfg.Window != nil {
		if s.cfg.Window.Pin != nil {
			return ""
		}
		return "ARRP-" + strings.TrimPrefix(inv, "ARR1-")
	}
	return inv
}

// Start makes the phone reachable on the enabled paths. Non-blocking.
func (s *Session) Start() error {
	if s.agent.State() != phone.StateActive {
		return errors.New("session already ended")
	}
	if !s.started.CompareAndSwap(false, true) {
		return nil
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if s.cfg.Request != "" {
		go s.exchangeDirect()
	} else if s.cfg.RelayURL == "" && s.mbox == nil {
		// Without a relay there is no signaling channel: direct connections
		// need the relay room (or a future manual exchange).
		s.event(map[string]any{"type": "log", "msg": "no relay URL: the desktop cannot reach this phone over the internet"})
	}
	if s.cfg.Request == "" {
		go s.listener.Run(s.ctx)
		if s.pairCode != "" {
			go func() {
				ctx, cancel := context.WithDeadline(s.ctx, s.agent.Invite().Expires)
				defer cancel()
				err := paircode.Offer(ctx, s.mbox.Box, s.pairCode, s.fullInvite())
				s.codeClosed.Store(true)
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					s.Stop()
					return
				}
				s.event(map[string]any{"type": "pair_code_used"})
			}()
		}
	}
	go s.progress()
	go func() {
		<-s.agent.Done()
		s.finish()
	}()
	if s.mbox != nil && s.cfg.Job != "" {
		go s.announce()
	}
	s.state("waiting", "")
	return nil
}

// announce tells the trusted computer that this job is being served and
// ends the window when no computer uses it (Mac asleep or offline).
func (s *Session) announce() {
	announce := func() {
		ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
		err := s.mbox.Send(ctx, rendezvous.TServing, s.cfg.Job, rendezvous.Serving{Until: s.ExpiresAtUnixMs(),
			Scopes: s.cfg.Scopes, Host: s.cfg.Host}, time.Until(s.agent.Invite().Expires)+time.Minute)
		cancel()
		if err != nil {
			s.event(map[string]any{"type": "log", "msg": "mailbox: could not announce availability"})
		}
	}
	announce()
	// End at once when the computer reports the job complete; pass
	// fallback requests to the fallback only if the owner allowed it.
	var fb *personal.Fallback
	if s.cfg.Fallback {
		fb = &personal.Fallback{Agent: s.agent, Ch: s.mbox, Job: s.cfg.Job, Event: s.event}
		if s.cfg.FbBudget != nil {
			fb.Budget = *s.cfg.FbBudget
		}
		fb.Start(s.ctx)
	}
	go s.mbox.Subscribe(s.ctx, time.Now().Add(-5*time.Second).Unix(), func(m rendezvous.Message) {
		if m.Job != s.cfg.Job {
			return
		}
		switch m.Type {
		case rendezvous.TDone:
			s.StopWithReason("done")
		case rendezvous.TFbList, rendezvous.TFbGet:
			if fb != nil {
				fb.Offer(m)
			} else {
				_ = s.mbox.Send(s.ctx, rendezvous.TFbError, s.cfg.Job, rendezvous.FbError{Code: "fallback_off"}, time.Hour)
			}
		}
	})
	idle := time.Duration(s.cfg.IdleServeS) * time.Second
	if idle <= 0 {
		idle = 5 * time.Minute
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	last, lastBytes := time.Now(), int64(-1)
	for {
		select {
		case <-s.agent.Done():
			return
		case <-t.C:
			b := s.agent.Stats.BytesServed.Load()
			if s.agent.Stats.ActiveConns.Load() > 0 || b != lastBytes {
				last, lastBytes = time.Now(), b
				continue
			}
			// A lost announcement must not strand the computer: repeat it
			// every minute while nobody is connected (at most five times).
			if idleFor := time.Since(last); idleFor > 0 && int(idleFor.Seconds())%60 == 59 {
				go announce()
			}
			if time.Since(last) > idle {
				s.StopWithReason("idle")
				return
			}
		}
	}
}

func (s *Session) exchangeDirect() {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	go func() {
		select {
		case <-s.agent.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	c, err := transport.ReplyDirect(ctx, *s.listener.P2P, s.agent.Identity(), s.agent.Invite(), s.cfg.Request, func(answer string) {
		s.event(map[string]any{"type": "direct_reply", "reply": answer})
	})
	if err == nil {
		s.listener.Serve(ctx, c, transport.PathP2P, "private exchange")
		c.Close()
	}
	if s.agent.State() == phone.StateActive {
		s.event(map[string]any{"type": "direct_closed"})
		s.Stop()
	}
}

func (s *Session) finish() {
	reason := map[phone.State]string{phone.StateRevoked: "revoked", phone.StateExpired: "expired", phone.StateDenied: "denied"}[s.agent.State()]
	if reason == "" {
		reason = "error"
	}
	if s.mbox != nil && s.cfg.Job != "" {
		cause, _ := s.endCause.Load().(string)
		if cause == "" {
			cause = map[string]string{"revoked": "stopped", "expired": "window"}[reason]
			if cause == "" {
				cause = "error"
			}
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = s.mbox.Send(ctx, rendezvous.TEnded, s.cfg.Job, rendezvous.Ended{Reason: cause}, 24*time.Hour)
			if cause == "stopped" {
				_ = s.mbox.Send(ctx, rendezvous.TStopped, s.cfg.Job, nil, 7*24*time.Hour)
			}
		}()
	}
	s.mu.Lock()
	for id, ch := range s.pending {
		close(ch)
		delete(s.pending, id)
	}
	s.mu.Unlock()
	s.state("ended", reason)
	// Keep answering reconnects briefly with an authenticated refusal, then
	// release every socket. Nothing keeps running after this.
	time.AfterFunc(5*time.Second, func() {
		if s.cancel != nil {
			s.cancel()
		}
	})
}

// Approve / Deny answer an approval request. Stale IDs are ignored.
func (s *Session) Approve(requestID int) { s.answer(requestID, true) }
func (s *Session) Deny(requestID int)    { s.answer(requestID, false) }

func (s *Session) answer(id int, ok bool) {
	s.mu.Lock()
	ch := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if ch != nil {
		ch <- ok
	}
}

// approve is called by the agent (one request at a time).
func (s *Session) approve(ctx context.Context, r phone.ApprovalRequest) bool {
	id := int(s.reqID.Add(1))
	ch := make(chan bool, 1)
	s.mu.Lock()
	s.pending[id] = ch
	s.mu.Unlock()
	go s.ui.OnApprovalRequest(id, r.DesktopName, r.DesktopKey, r.SAS)
	select {
	case ok, open := <-ch:
		return open && ok
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		s.event(map[string]any{"type": "approval_closed", "request_id": id, "reason": "timeout"})
		return false
	}
}

// StopWithReason ends a persistent serving window and reports why to the
// trusted computer: stopped (owner), system (Android ended the work),
// conditions (Wi-Fi or charging preference), revoked, idle or error.
func (s *Session) StopWithReason(reason string) {
	switch reason {
	case "stopped", "system", "conditions", "revoked", "idle", "error", "window", "done":
	default:
		reason = "error"
	}
	if s.endCause.Load() == "" {
		s.endCause.Store(reason)
	}
	s.Stop()
}

// EndCause is the reason recorded for a persistent window ("" otherwise).
func (s *Session) EndCause() string { c, _ := s.endCause.Load().(string); return c }

// Stop ends the session immediately (owner tapped Stop). Idempotent.
func (s *Session) Stop() {
	if s.stopped.CompareAndSwap(false, true) {
		go s.agent.Revoke()
		if !s.started.Load() {
			go s.finish()
		}
	}
}

// NetworkChanged is called from ConnectivityManager callbacks so live
// connections are re-established at once instead of after a timeout.
func (s *Session) NetworkChanged() {
	if !s.started.Load() || s.agent.State() != phone.StateActive {
		return
	}
	go func() {
		s.listener.Kick()
		n := s.agent.DropConnections()
		s.event(map[string]any{"type": "log", "msg": fmt.Sprintf("network changed: reconnecting (%d connection(s) dropped)", n)})
	}()
}

// ExpiresAtUnixMs returns the session expiry time.
func (s *Session) ExpiresAtUnixMs() int64 { return s.agent.Invite().Expires.UnixMilli() }

// State returns "active", "revoked", "expired" or "denied".
func (s *Session) State() string { return string(s.agent.State()) }

// Version identifies the core build.
func Version() string { return "r08-core-0.8.0" }

func (s *Session) onAgentEvent(kind string, f map[string]any) {
	switch kind {
	case "connected":
		s.state("connected", "")
	case "transfer":
		s.event(map[string]any{"type": "state", "state": "transferring", "path": s.path.Load(), "file": f["file"]})
	case "change":
		// R0.10: the kind of change only, never names (activity history).
		s.event(map[string]any{"type": "change", "op": f["op"]})
	}
}

func (s *Session) state(st, reason string) {
	s.event(map[string]any{"type": "state", "state": st, "path": s.path.Load(), "reason": reason})
}

func (s *Session) event(m map[string]any) {
	b, _ := json.Marshal(m)
	s.ui.OnEvent(string(b))
}

func (s *Session) progress() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var last int64 = -1
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			if n := s.agent.Stats.BytesServed.Load(); n != last {
				last = n
				s.event(map[string]any{"type": "progress", "bytes_served": n})
			}
		}
	}
}

// --- SAF bridge ---

type safSource struct {
	fs     FileSource
	fm     FileManager // nil outside approved change sessions
	space  map[string]phone.SpaceInfo
	scopes []string
}

func newSAFSource(fs FileSource, scopes []string) (*safSource, error) {
	seen := map[string]bool{}
	for _, n := range scopes {
		if n == "" || strings.ContainsAny(n, "/\\\x00") || n == "." || n == ".." || seen[n] {
			return nil, fmt.Errorf("invalid folder name %q", n)
		}
		seen[n] = true
	}
	return &safSource{fs: fs, scopes: append([]string(nil), scopes...)}, nil
}

func (s *safSource) Scopes() []string { return append([]string(nil), s.scopes...) }

// javaPath maps the agent's cleaned path ("." = root) to the contract's ("" = root).
func javaPath(rel string) string {
	if rel == "." {
		return ""
	}
	return rel
}

// FileSource calls cross into Java and may block on slow providers.
// A variable only so tests can shorten it.
var fsTimeout = 30 * time.Second

func call[T any](f func() (T, error)) (T, error) {
	type res struct {
		v   T
		err error
	}
	ch := make(chan res, 1)
	go func() { v, err := f(); ch <- res{v, err} }()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-time.After(fsTimeout):
		var zero T
		return zero, errors.New("storage provider did not answer in time")
	}
}

type jsonEntry struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
}

func (e jsonEntry) entry() phone.Entry {
	return phone.Entry{Name: e.Name, Dir: e.Dir, Size: e.Size, Mtime: time.UnixMilli(e.Mtime)}
}

func mapJavaErr(err error) error {
	if err == nil {
		return nil
	}
	m := strings.ToLower(err.Error())
	if strings.Contains(m, "not found") || strings.Contains(m, "no such") || strings.Contains(m, "filenotfound") {
		return os.ErrNotExist
	}
	if strings.Contains(m, "invalid path") || strings.Contains(m, "scope") {
		return phone.ErrScope
	}
	return err
}

func (s *safSource) List(scope, rel string) ([]phone.Entry, error) {
	js, err := call(func() (string, error) { return s.fs.ListJSON(scope, javaPath(rel)) })
	if err != nil {
		return nil, mapJavaErr(err)
	}
	var ents []jsonEntry
	if err := json.Unmarshal([]byte(js), &ents); err != nil {
		return nil, errors.New("storage provider returned an invalid listing")
	}
	out := make([]phone.Entry, 0, len(ents))
	for _, e := range ents {
		if e.Name == "" || strings.ContainsAny(e.Name, "/\\\x00") || e.Name == "." || e.Name == ".." {
			continue
		}
		out = append(out, e.entry())
	}
	return out, nil
}

func (s *safSource) Stat(scope, rel string) (phone.Entry, error) {
	js, err := call(func() (string, error) { return s.fs.StatJSON(scope, javaPath(rel)) })
	if err != nil {
		return phone.Entry{}, mapJavaErr(err)
	}
	var e jsonEntry
	if err := json.Unmarshal([]byte(js), &e); err != nil {
		return phone.Entry{}, errors.New("storage provider returned an invalid entry")
	}
	return e.entry(), nil
}

func (s *safSource) Open(scope, rel string) (phone.File, phone.Entry, error) {
	st, err := s.Stat(scope, rel)
	if err != nil {
		return nil, phone.Entry{}, err
	}
	if st.Dir {
		return nil, phone.Entry{}, os.ErrNotExist
	}
	fd, err := openFdBounded(func() (int, error) { return s.fs.OpenFd(scope, javaPath(rel)) })
	if err != nil {
		return nil, phone.Entry{}, mapJavaErr(err)
	}
	if fd < 0 {
		return nil, phone.Entry{}, errors.New("storage provider returned no descriptor")
	}
	f := os.NewFile(uintptr(fd), scope+"/"+rel) // Go owns and closes the fd
	if f == nil {
		return nil, phone.Entry{}, errors.New("invalid descriptor")
	}
	return f, st, nil
}

func (s *safSource) Close() error { return nil }

// openFdBounded is call() for OpenFd. Go owns a detached descriptor, so one
// that arrives after the timeout is closed instead of leaking for the rest
// of the process.
func openFdBounded(open func() (int, error)) (int, error) {
	type res struct {
		fd  int
		err error
	}
	ch := make(chan res, 1)
	go func() { fd, err := open(); ch <- res{fd, err} }()
	select {
	case r := <-ch:
		return r.fd, r.err
	case <-time.After(fsTimeout):
		go func() {
			if r := <-ch; r.err == nil && r.fd >= 0 {
				if f := os.NewFile(uintptr(r.fd), "late-saf-fd"); f != nil {
					_ = f.Close()
				}
			}
		}()
		return -1, errors.New("storage provider did not answer in time")
	}
}
