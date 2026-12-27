package transport

import (
	"context"

	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Strategy is the desktop's path selection: race direct P2P against the
// relay; prefer P2P when it connects within Grace of the relay.
type Strategy struct {
	Route string
	P2P   *DirectConfig      // nil: no direct attempt
	Me    *secure.Identity   // desktop session identity (direct path QUIC TLS)
	Phone secure.Fingerprint // phone key from the invite
	Relay *RelayConfig       // nil: no relay data path
	// Signal supplies a signaler for each P2P attempt. Nil with Relay set
	// uses the relay room; a manual/out-of-band signaler can be injected.
	Signal     func(ctx context.Context) (Signaler, error)
	P2PTimeout time.Duration
	Grace      time.Duration
	// Control is the relay used for the desktop's control socket (Watch);
	// nil uses Relay.
	Control *RelayConfig
	Logf    func(string, ...any)

	mu          sync.Mutex
	lastP2PFail time.Time

	// The relay room allows one desktop signaling socket: the control
	// watch yields it while a dial uses signaling.
	wmu        sync.Mutex
	dialing    int
	watchStop  context.CancelFunc
	watchReady chan struct{}
}

func (s *Strategy) beginDial() {
	s.wmu.Lock()
	s.dialing++
	if s.watchStop != nil {
		s.watchStop()
		s.watchStop = nil
	}
	s.wmu.Unlock()
}

func (s *Strategy) endDial() {
	s.wmu.Lock()
	s.dialing--
	if s.dialing == 0 && s.watchReady != nil {
		close(s.watchReady)
		s.watchReady = nil
	}
	s.wmu.Unlock()
}

// watchSlot waits until no dial is running and returns a context that a
// later dial cancels.
func (s *Strategy) watchSlot(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	for {
		s.wmu.Lock()
		if s.dialing == 0 {
			wctx, cancel := context.WithCancel(ctx)
			s.watchStop = cancel
			s.wmu.Unlock()
			return wctx, cancel, true
		}
		if s.watchReady == nil {
			s.watchReady = make(chan struct{})
		}
		ready := s.watchReady
		s.wmu.Unlock()
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, nil, false
		}
	}
}

// stickyFailure: after P2P failed, the next reconnects within this window
// take the relay as soon as it is ready instead of waiting Grace, while
// still racing P2P (which wins if it is faster).
const stickyFailure = 60 * time.Second

// Path labels.
const (
	PathP2P   = "p2p"
	PathRelay = "relay"
)

type attempt struct {
	kind   string
	conn   net.Conn
	detail string
	err    error
	at     time.Duration
}

// DialResult records timing for evidence.
type DialResult struct {
	Kind     string        `json:"kind"`
	Detail   string        `json:"detail"`
	Elapsed  time.Duration `json:"elapsed_ns"`
	P2PErr   string        `json:"p2p_err,omitempty"`
	RelayErr string        `json:"relay_err,omitempty"`
}

// ErrNoPath means neither path could be established.
var ErrNoPath = errors.New("no path to phone")

func newID() string { b := make([]byte, 8); _, _ = rand.Read(b); return hex.EncodeToString(b) }

// Dial establishes one connection.
func (s *Strategy) Dial(ctx context.Context) (net.Conn, DialResult, error) {
	s.beginDial()
	defer s.endDial()
	start := time.Now()
	if s.P2PTimeout <= 0 {
		s.P2PTimeout = 12 * time.Second
	}
	if s.Grace <= 0 {
		s.Grace = 1500 * time.Millisecond
	}
	logf := s.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	graceDur := s.Grace
	s.mu.Lock()
	if !s.lastP2PFail.IsZero() && time.Since(s.lastP2PFail) < stickyFailure {
		graceDur = time.Millisecond
	}
	s.mu.Unlock()
	markFail := func() { s.mu.Lock(); s.lastP2PFail = time.Now(); s.mu.Unlock() }
	actx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan attempt, 2)
	pending := 0
	if s.P2P != nil {
		pending++
		go func() {
			pctx, pcancel := context.WithTimeout(actx, s.P2PTimeout)
			defer pcancel()
			a := attempt{kind: PathP2P}
			sigf := s.Signal
			if sigf == nil && s.Relay != nil {
				rc := *s.Relay
				sigf = func(c context.Context) (Signaler, error) { return DialSignal(c, rc, s.Route, "desktop", true) }
			}
			if sigf == nil {
				a.err = errors.New("no signaling channel")
			} else if sig, err := sigf(pctx); err != nil {
				a.err = fmt.Errorf("signaling: %w", err)
			} else {
				a.conn, a.detail, a.err = DialDirect(pctx, *s.P2P, sig, newID(), s.Me, s.Phone)
				_ = sig.Close()
			}
			a.at = time.Since(start)
			results <- a
		}()
	}
	if s.Relay != nil {
		pending++
		go func() {
			a := attempt{kind: PathRelay, detail: "wss-relay"}
			rctx, rcancel := context.WithTimeout(actx, s.P2PTimeout)
			defer rcancel()
			for {
				a.conn, a.err = DialRelay(rctx, *s.Relay, s.Route, "desktop")
				// The phone's previous socket may still be closing; it
				// re-joins within milliseconds, so retry briefly.
				if a.err == nil || !(errors.Is(a.err, ErrPeerLeft) || errors.Is(a.err, ErrReplaced)) || rctx.Err() != nil {
					break
				}
				sleepCtx(rctx, 150*time.Millisecond)
			}
			a.at = time.Since(start)
			results <- a
		}()
	}
	if pending == 0 {
		return nil, DialResult{}, errors.New("no path enabled")
	}

	var res DialResult
	var relayConn net.Conn
	var grace <-chan time.Time
	var mu sync.Mutex
	closeLate := func() {
		// Close any connection that completes after the decision.
		go func(n int) {
			for i := 0; i < n; i++ {
				if a := <-results; a.conn != nil {
					_ = a.conn.Close()
				}
			}
		}(pending)
	}
	for pending > 0 || relayConn != nil {
		select {
		case a := <-results:
			pending--
			mu.Lock()
			switch {
			case a.err != nil && a.kind == PathP2P:
				res.P2PErr = a.err.Error()
				markFail()
			case a.err != nil:
				res.RelayErr = a.err.Error()
			case a.kind == PathP2P:
				if relayConn != nil {
					_ = relayConn.Close()
				}
				mu.Unlock()
				cancel()
				closeLate()
				res.Kind, res.Detail, res.Elapsed = PathP2P, a.detail, a.at
				logf("dial: p2p %s in %s", a.detail, a.at)
				return a.conn, res, nil
			default:
				relayConn = a.conn
				res.Detail = a.detail
				if pending > 0 {
					t := time.NewTimer(graceDur)
					defer t.Stop()
					grace = t.C
				}
			}
			mu.Unlock()
			if relayConn != nil && pending == 0 {
				res.Kind, res.Elapsed = PathRelay, time.Since(start)
				return relayConn, res, nil
			}
		case <-grace:
			cancel()
			closeLate()
			res.Kind, res.Elapsed = PathRelay, time.Since(start)
			res.P2PErr = "p2p not ready within grace period"
			markFail()
			logf("dial: relay after grace in %s", res.Elapsed)
			return relayConn, res, nil
		case <-ctx.Done():
			if relayConn != nil {
				_ = relayConn.Close()
			}
			closeLate()
			if res.RelayErr != "" {
				return nil, res, fmt.Errorf("%w (relay: %s)", ctx.Err(), res.RelayErr)
			}
			return nil, res, ctx.Err()
		}
	}
	res.Elapsed = time.Since(start)
	return nil, res, fmt.Errorf("%w (p2p: %s; relay: %s)", ErrNoPath, orNone(res.P2PErr), orNone(res.RelayErr))
}

func orNone(s string) string {
	if s == "" {
		return "disabled"
	}
	return s
}

// Watch keeps a desktop control socket in the relay room's signaling
// channel and calls onMoved when the phone reports a network change. The
// socket is hibernation-friendly (keepalives are answered by the relay
// without waking the room). A dial attempt temporarily replaces it.
func (s *Strategy) Watch(ctx context.Context, onMoved func()) {
	rc := s.Control
	if rc == nil {
		rc = s.Relay
	}
	if rc == nil {
		return
	}
	for ctx.Err() == nil {
		wctx, wcancel, ok := s.watchSlot(ctx)
		if !ok {
			return
		}
		sig, err := DialSignal(wctx, *rc, s.Route, "desktop", false)
		if err != nil {
			wcancel()
			if wctx.Err() == nil {
				sleepCtx(ctx, backoffFor(err, time.Second))
			}
			continue
		}
		go keepalive(wctx, sig)
		for {
			m, err := sig.Recv(wctx)
			if err != nil {
				break
			}
			if m.T == "moved" {
				onMoved()
			}
		}
		wcancel()
		_ = sig.Close()
		sleepCtx(ctx, 200*time.Millisecond)
	}
}

// --- phone side ---

// PhoneListener keeps the phone reachable on every enabled path and hands
// each established connection to serve.
type PhoneListener struct {
	Route  string
	P2P    *DirectConfig
	Me     *secure.Identity // phone session identity
	Relay  *RelayConfig
	Signal Signaler // optional out-of-band signaler (manual mode)
	// SignalDial opens a fresh signaler for each round (R0.7 mailbox). A
	// network change abandons the round and redials, like the relay.
	SignalDial func(ctx context.Context) (Signaler, error)
	Serve  func(ctx context.Context, c net.Conn, kind, detail string)
	Logf   func(string, ...any)
	// MaxP2PPending bounds concurrent un-opened peer connections.
	MaxP2PPending int

	gen     sync.Mutex
	cancels []context.CancelFunc
	moved   atomic.Bool
}

// Kick abandons waiting relay and signaling sockets so both loops redial at
// once (Android network change). Live connections are closed by the agent.
func (l *PhoneListener) Kick() {
	l.moved.Store(true)
	l.gen.Lock()
	cs := l.cancels
	l.cancels = nil
	l.gen.Unlock()
	for _, c := range cs {
		c()
	}
}

func (l *PhoneListener) round(ctx context.Context) (context.Context, context.CancelFunc) {
	c, cancel := context.WithCancel(ctx)
	l.gen.Lock()
	l.cancels = append(l.cancels, cancel)
	l.gen.Unlock()
	return c, cancel
}

func backoffFor(err error, d time.Duration) time.Duration {
	if ra := RetryAfter(err); ra > 0 {
		if ra > 5*time.Minute {
			ra = 5 * time.Minute
		}
		return ra
	}
	return d
}

// Run blocks until ctx is done.
func (l *PhoneListener) Run(ctx context.Context) {
	if l.Logf == nil {
		l.Logf = func(string, ...any) {}
	}
	if l.MaxP2PPending <= 0 {
		l.MaxP2PPending = 3
	}
	var wg sync.WaitGroup
	if l.Relay != nil {
		wg.Add(1)
		go func() { defer wg.Done(); l.relayLoop(ctx) }()
	}
	if l.P2P != nil && (l.Relay != nil || l.Signal != nil || l.SignalDial != nil) {
		wg.Add(1)
		go func() { defer wg.Done(); l.sigLoop(ctx) }()
	}
	wg.Wait()
}

func (l *PhoneListener) relayLoop(ctx context.Context) {
	delay := 500 * time.Millisecond
	for ctx.Err() == nil {
		cfg := *l.Relay
		cfg.PairWait = 24 * time.Hour // wait indefinitely for the desktop
		rctx, rcancel := l.round(ctx)
		c, err := DialRelay(rctx, cfg, l.Route, "phone")
		rcancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if rctx.Err() != nil { // kicked: redial now
				continue
			}
			d := backoffFor(err, delay)
			if (errors.Is(err, ErrRelayQuota) || errors.Is(err, ErrRelayBudget)) && d < 5*time.Second {
				d = 5 * time.Second
			}
			if errors.Is(err, ErrRelayDisabled) {
				l.Logf("phone: relay disabled by its operator; relay path stopped")
				return
			}
			if errors.Is(err, ErrRelayExpired) {
				l.Logf("phone: relay room expired; relay path stopped")
				return
			}
			if errors.Is(err, ErrReplaced) {
				// Another socket claimed the phone role. A stale socket of
				// ours never redials; anything else is contention, so back
				// off instead of fighting over the room.
				l.Logf("phone: relay socket replaced; backing off")
				sleepCtx(ctx, 2*time.Second)
				continue
			}
			if !errors.Is(err, ErrPeerLeft) {
				l.Logf("phone: relay: %v (retry in %s)", err, d)
				sleepCtx(ctx, d)
				if delay < 8*time.Second {
					delay *= 2
				}
			}
			continue
		}
		delay = 500 * time.Millisecond
		l.Serve(ctx, c, PathRelay, "wss-relay") // blocks for the connection's life
		_ = c.Close()
	}
}

func (l *PhoneListener) sigLoop(ctx context.Context) {
	sem := make(chan struct{}, l.MaxP2PPending)
	delay := 500 * time.Millisecond
	for ctx.Err() == nil {
		var sig Signaler = l.Signal
		var rs *RelaySignaler
		sctx, scancel := l.round(ctx)
		if sig == nil && l.SignalDial != nil {
			s, err := l.SignalDial(sctx)
			if err != nil {
				scancel()
				if ctx.Err() != nil {
					return
				}
				sleepCtx(ctx, delay)
				if delay < 8*time.Second {
					delay *= 2
				}
				continue
			}
			sig = s
			delay = 500 * time.Millisecond
			if l.moved.Swap(false) {
				_ = s.Send(sctx, SigMsg{T: "moved"})
			}
		} else if sig == nil {
			s, err := DialSignal(sctx, *l.Relay, l.Route, "phone", false)
			if err != nil {
				scancel()
				if ctx.Err() != nil {
					return
				}
				if errors.Is(err, ErrRelayExpired) || errors.Is(err, ErrRelayDisabled) {
					return
				}
				if sctx.Err() != nil {
					continue
				}
				sleepCtx(ctx, backoffFor(err, delay))
				if delay < 8*time.Second {
					delay *= 2
				}
				continue
			}
			rs, sig = s, s
			delay = 500 * time.Millisecond
			go keepalive(sctx, rs)
			if l.moved.Swap(false) {
				// Tell a watching desktop to drop its stale path now
				// instead of waiting for its idle timeout.
				_ = s.Send(sctx, SigMsg{T: "moved"})
			}
		}
		for sctx.Err() == nil {
			m, err := sig.Recv(sctx)
			if err != nil {
				break
			}
			if m.T != "offer" {
				continue
			}
			select {
			case sem <- struct{}{}:
			default:
				l.Logf("phone: too many pending P2P attempts; offer ignored")
				continue
			}
			go func(m SigMsg) {
				conn, detail, err := AnswerDirect(ctx, *l.P2P, m, sig, l.Me)
				<-sem
				if err != nil {
					l.Logf("phone: p2p answer failed: %v", err)
					return
				}
				lctx, lcancel := context.WithCancel(ctx)
				go AcceptLanes(lctx, conn, func(lc net.Conn) {
					l.Serve(lctx, lc, PathP2P, detail+"+lane")
					_ = lc.Close()
				})
				l.Serve(ctx, conn, PathP2P, detail)
				lcancel()
				_ = conn.Close()
			}(m)
		}
		scancel()
		if rs != nil {
			_ = rs.Close()
		}
		if l.SignalDial != nil && sig != nil {
			_ = sig.Close()
		}
		if l.Signal != nil {
			return
		}
	}
}

func keepalive(ctx context.Context, s *RelaySignaler) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if s.Ping(ctx) != nil {
				return
			}
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
