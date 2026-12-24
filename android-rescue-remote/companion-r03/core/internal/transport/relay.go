package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// Relay errors, mapped from HTTP status and WebSocket close codes produced
// by relay-worker/src/index.js and by the Cloudflare platform.
var (
	ErrRelayUnavailable = errors.New("relay unavailable")
	ErrRelayQuota       = errors.New("relay quota exhausted")
	ErrRelayBudget      = errors.New("relay room byte budget exhausted")
	ErrRelayExpired     = errors.New("relay room expired")
	ErrPeerLeft         = errors.New("peer left the relay room")
	ErrReplaced         = errors.New("relay socket replaced by a newer connection")
	ErrRelayDisabled    = errors.New("relay disabled by its operator")
	ErrRelayRateLimited = errors.New("relay rate limit")
	ErrRelayBadToken    = errors.New("relay refused the admission token")
)

// RelayError carries the relay's advice on when to retry.
type RelayError struct {
	Err        error
	RetryAfter time.Duration
	Code       string
}

func (e *RelayError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("%v (%s, retry in %s)", e.Err, e.Code, e.RetryAfter.Round(time.Second))
	}
	return fmt.Sprintf("%v (%s)", e.Err, e.Code)
}
func (e *RelayError) Unwrap() error { return e.Err }

// RetryAfter returns the relay's retry advice, if any.
func RetryAfter(err error) time.Duration {
	var re *RelayError
	if errors.As(err, &re) {
		return re.RetryAfter
	}
	return 0
}

// RelayConfig locates the rendezvous relay.
type RelayConfig struct {
	BaseURL    string        // ws://127.0.0.1:8787 or wss://<worker>.workers.dev
	Window     int           // max unacknowledged bytes in flight (bounds relay memory)
	MsgSize    int           // max binary message size
	PairWait   time.Duration // how long to wait for the peer to join
	HTTPClient *http.Client
	// Token returns the admission token for a route (desktop role only;
	// relay v0.3 requires it). nil sends none.
	Token func(route string) string
}

// Defaults; ARR_RELAY_WINDOW_KIB / ARR_RELAY_MSG_KIB override them for
// tuning against a real deployment's memory and request limits.
func envKiB(name string, dflt int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v << 10
	}
	return dflt
}

func (c *RelayConfig) defaults() {
	if c.Window <= 0 {
		c.Window = envKiB("ARR_RELAY_WINDOW_KIB", 4<<20)
	}
	if c.MsgSize <= 0 {
		c.MsgSize = envKiB("ARR_RELAY_MSG_KIB", 256<<10)
	}
	if c.PairWait <= 0 {
		c.PairWait = 15 * time.Second
	}
}

type ctrl struct {
	T string `json:"t"`
	N int    `json:"n,omitempty"`
}

func classifyClose(err error) error {
	switch websocket.CloseStatus(err) {
	case 4002:
		return ErrPeerLeft
	case 4004:
		return ErrRelayExpired
	case 4008:
		return ErrRelayBudget
	case 4009:
		return ErrReplaced
	case 4029:
		return ErrRelayQuota
	case websocket.StatusNormalClosure:
		return io.EOF
	}
	if err == nil {
		return io.EOF
	}
	return fmt.Errorf("%w: %v", ErrRelayUnavailable, err)
}

// classifyHTTP maps relay v0.3 JSON errors (and the platform's own
// "error code: 1027" daily-limit page) to client errors.
func classifyHTTP(status int, hdr http.Header, body []byte) error {
	var j struct {
		Error      string  `json:"error"`
		RetryAfter float64 `json:"retry_after_s"`
	}
	_ = json.Unmarshal(body, &j)
	ra := time.Duration(j.RetryAfter * float64(time.Second))
	if ra == 0 {
		if v, err := strconv.Atoi(hdr.Get("Retry-After")); err == nil {
			ra = time.Duration(v) * time.Second
		}
	}
	mk := func(e error, code string) error { return &RelayError{Err: e, RetryAfter: ra, Code: code} }
	switch {
	case strings.Contains(string(body), "1027"):
		return mk(ErrRelayQuota, "platform_1027")
	case j.Error == "quota_exhausted" || j.Error == "quota_unavailable":
		return mk(ErrRelayQuota, j.Error)
	case j.Error == "relay_disabled" || j.Error == "relay_misconfigured":
		return mk(ErrRelayDisabled, j.Error)
	case j.Error == "rate_limited":
		return mk(ErrRelayRateLimited, j.Error)
	case j.Error == "bad_token":
		return mk(ErrRelayBadToken, j.Error)
	case j.Error == "room_budget":
		return mk(ErrRelayBudget, j.Error)
	case j.Error == "room_expired" || status == http.StatusGone:
		return mk(ErrRelayExpired, "room_expired")
	case status == http.StatusTooManyRequests:
		return mk(ErrRelayBudget, "http_429")
	}
	return fmt.Errorf("%w: HTTP %d %s", ErrRelayUnavailable, status, j.Error)
}

func dialWS(ctx context.Context, cfg RelayConfig, kind, route, role string) (*websocket.Conn, error) {
	u := strings.TrimRight(cfg.BaseURL, "/") + "/v1/" + kind + "/" + route + "?role=" + role
	tok := ""
	if role == "desktop" && cfg.Token != nil {
		if tok = cfg.Token(route); tok != "" {
			u += "&tok=" + tok
		}
	}
	ws, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: cfg.HTTPClient})
	if err != nil {
		if resp != nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, classifyHTTP(resp.StatusCode, resp.Header, body)
		}
		// Dial errors quote the request URL; never let the admission
		// token reach logs or result reports.
		return nil, fmt.Errorf("%w: %s", ErrRelayUnavailable, redact(err.Error(), tok))
	}
	ws.SetReadLimit(int64(cfg.MsgSize) + 4096)
	return ws, nil
}

// redact removes an admission token from an error message.
func redact(msg, tok string) string {
	if tok == "" {
		return msg
	}
	return strings.ReplaceAll(msg, tok, "REDACTED")
}

func waitPaired(ctx context.Context, ws *websocket.Conn, wait time.Duration) error {
	pctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		typ, b, err := ws.Read(pctx)
		if err != nil {
			if pctx.Err() != nil && ctx.Err() == nil {
				return fmt.Errorf("%w: peer did not join within %s", ErrRelayUnavailable, wait)
			}
			return classifyClose(err)
		}
		if typ != websocket.MessageText {
			continue
		}
		var m ctrl
		if json.Unmarshal(b, &m) == nil && m.T == "paired" {
			return nil
		}
	}
}

// DialRelay opens the opaque data channel through the relay room and waits
// until the peer is present. The returned conn carries the endpoints' TLS.
func DialRelay(ctx context.Context, cfg RelayConfig, route, role string) (net.Conn, error) {
	cfg.defaults()
	ws, err := dialWS(ctx, cfg, "data", route, role)
	if err != nil {
		return nil, err
	}
	if err := waitPaired(ctx, ws, cfg.PairWait); err != nil {
		ws.CloseNow()
		return nil, err
	}
	return newRelayConn(ws, cfg), nil
}

// relayConn adapts a WebSocket into a byte stream with credit-based flow
// control. The receiver acknowledges consumed bytes, so the relay never
// buffers more than Window bytes per direction (the relay has no
// backpressure of its own and its memory is capped at 128 MB).
type relayConn struct {
	ws      *websocket.Conn
	ctx     context.Context
	cancel  context.CancelFunc
	cfg     RelayConfig
	in      chan []byte
	left    []byte
	unacked int
	ackAt   atomic.Int64 // ack threshold: a quarter of the peer's advertised window

	mu       sync.Mutex
	cond     *sync.Cond
	inflight int
	wbuf     []byte // pending outbound bytes, coalesced into large messages
	err      error
	closed   bool
	closing  bool
	once     sync.Once
	flushed  chan struct{}
}

func newRelayConn(ws *websocket.Conn, cfg RelayConfig) *relayConn {
	ctx, cancel := context.WithCancel(context.Background())
	c := &relayConn{ws: ws, ctx: ctx, cancel: cancel, cfg: cfg, in: make(chan []byte, 256), flushed: make(chan struct{})}
	c.cond = sync.NewCond(&c.mu)
	c.ackAt.Store(int64(cfg.Window / 4))
	// Advertise our send window so the receiver acknowledges in time even
	// when the two ends are configured differently.
	win, _ := json.Marshal(ctrl{T: "win", N: cfg.Window})
	_ = ws.Write(ctx, websocket.MessageText, win)
	go c.readLoop()
	go c.writeLoop()
	return c
}

func (c *relayConn) fail(err error) {
	c.mu.Lock()
	if c.err == nil {
		c.err = err
	}
	c.closed = true
	c.cond.Broadcast()
	c.mu.Unlock()
}

func (c *relayConn) readLoop() {
	defer close(c.in)
	for {
		typ, b, err := c.ws.Read(c.ctx)
		if err != nil {
			c.fail(classifyClose(err))
			return
		}
		if typ == websocket.MessageBinary {
			select {
			case c.in <- b:
			case <-c.ctx.Done():
				return
			}
			continue
		}
		var m ctrl
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.T {
		case "win":
			if m.N > 0 {
				c.ackAt.Store(int64(max(1, m.N/4)))
			}
		case "ack":
			c.mu.Lock()
			c.inflight -= m.N
			if c.inflight < 0 {
				c.inflight = 0
			}
			c.cond.Broadcast()
			c.mu.Unlock()
		case "peer_left":
			c.fail(ErrPeerLeft)
			c.ws.CloseNow()
			return
		}
	}
}

func (c *relayConn) Read(p []byte) (int, error) {
	if len(c.left) == 0 {
		b, ok := <-c.in
		if !ok {
			c.mu.Lock()
			err := c.err
			c.mu.Unlock()
			if err == nil {
				err = io.EOF
			}
			return 0, err
		}
		c.left = b
	}
	n := copy(p, c.left)
	c.left = c.left[n:]
	c.unacked += n
	if int64(c.unacked) >= c.ackAt.Load() {
		ack, _ := json.Marshal(ctrl{T: "ack", N: c.unacked})
		c.unacked = 0
		if err := c.ws.Write(c.ctx, websocket.MessageText, ack); err != nil {
			c.fail(classifyClose(err))
		}
	}
	return n, nil
}

// Write queues p. A single writer goroutine sends whatever accumulated
// while the previous message was in flight (up to MsgSize per message).
// TLS emits ~16 KiB records; without coalescing each record would become
// one relay message, multiplying per-message cost and Free-plan request
// usage (incoming messages are billed at 20:1) by about 16x.
func (c *relayConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for !c.closed && !c.closing && len(c.wbuf) >= 2*c.cfg.MsgSize {
		c.cond.Wait()
	}
	if c.closed || c.closing {
		if c.err != nil {
			return 0, c.err
		}
		return 0, net.ErrClosed
	}
	c.wbuf = append(c.wbuf, p...)
	c.cond.Broadcast()
	return len(p), nil
}

func (c *relayConn) writeLoop() {
	defer close(c.flushed)
	for {
		c.mu.Lock()
		for !c.closed && len(c.wbuf) == 0 && !c.closing {
			c.cond.Wait()
		}
		if c.closed || (c.closing && len(c.wbuf) == 0) {
			c.mu.Unlock()
			return
		}
		// Send at most the remaining window. Waiting for room for a full
		// message could deadlock: the receiver only acknowledges after a
		// quarter of the window, which a small in-flight remainder never
		// reaches. With this cap the sender only blocks when the window is
		// full, and a full window always triggers an acknowledgement.
		for !c.closed && c.inflight >= c.cfg.Window {
			c.cond.Wait()
		}
		if c.closed {
			c.mu.Unlock()
			return
		}
		n := min(len(c.wbuf), c.cfg.MsgSize, c.cfg.Window-c.inflight)
		msg := make([]byte, n)
		copy(msg, c.wbuf[:n])
		c.wbuf = append(c.wbuf[:0], c.wbuf[n:]...)
		c.inflight += n
		c.cond.Broadcast()
		c.mu.Unlock()
		if err := c.ws.Write(c.ctx, websocket.MessageBinary, msg); err != nil {
			c.fail(classifyClose(err))
			return
		}
	}
}

func (c *relayConn) Close() error {
	c.once.Do(func() {
		// Flush queued bytes (bounded), then close.
		c.mu.Lock()
		c.closing = true
		c.cond.Broadcast()
		c.mu.Unlock()
		select {
		case <-c.flushed:
		case <-time.After(300 * time.Millisecond):
		}
		c.fail(net.ErrClosed)
		go func() {
			// Graceful close with a short bound, then hard close.
			_ = c.ws.Close(websocket.StatusNormalClosure, "bye")
		}()
		time.AfterFunc(500*time.Millisecond, func() { c.ws.CloseNow(); c.cancel() })
	})
	return nil
}

type relayAddr string

func (a relayAddr) Network() string { return "relay" }
func (a relayAddr) String() string  { return string(a) }

func (c *relayConn) LocalAddr() net.Addr                { return relayAddr("relay-local") }
func (c *relayConn) RemoteAddr() net.Addr               { return relayAddr("relay-peer") }
func (c *relayConn) SetDeadline(t time.Time) error      { return nil }
func (c *relayConn) SetReadDeadline(t time.Time) error  { return nil }
func (c *relayConn) SetWriteDeadline(t time.Time) error { return nil }

// --- signaling over the same relay room ---

// SigMsg is a signaling message (WebRTC offer/answer).
type SigMsg struct {
	T   string `json:"t"`
	ID  string `json:"id,omitempty"`
	SDP string `json:"sdp,omitempty"`
}

// Signaler exchanges SigMsgs with the peer. Implementations: the relay
// room (RelaySignaler) or any out-of-band channel (PipeSignaler models
// manual copy/paste when the relay is unavailable).
type Signaler interface {
	Send(ctx context.Context, m SigMsg) error
	Recv(ctx context.Context) (SigMsg, error)
	Close() error
}

// RelaySignaler is a signaling socket in the relay room.
type RelaySignaler struct{ ws *websocket.Conn }

// DialSignal joins the room's signaling channel. If waitPeer is set it
// returns only once the peer is present.
func DialSignal(ctx context.Context, cfg RelayConfig, route, role string, waitPeer bool) (*RelaySignaler, error) {
	cfg.defaults()
	ws, err := dialWS(ctx, cfg, "sig", route, role)
	if err != nil {
		return nil, err
	}
	s := &RelaySignaler{ws: ws}
	if waitPeer {
		if err := waitPaired(ctx, ws, cfg.PairWait); err != nil {
			ws.CloseNow()
			return nil, err
		}
	}
	return s, nil
}

func (s *RelaySignaler) Send(ctx context.Context, m SigMsg) error {
	b, _ := json.Marshal(m)
	return s.ws.Write(ctx, websocket.MessageText, b)
}

func (s *RelaySignaler) Recv(ctx context.Context) (SigMsg, error) {
	for {
		typ, b, err := s.ws.Read(ctx)
		if err != nil {
			return SigMsg{}, classifyClose(err)
		}
		if typ != websocket.MessageText || string(b) == "pong" {
			continue
		}
		var m SigMsg
		if json.Unmarshal(b, &m) == nil {
			return m, nil
		}
	}
}

// Ping sends a keepalive answered by the relay without waking the room.
func (s *RelaySignaler) Ping(ctx context.Context) error {
	return s.ws.Write(ctx, websocket.MessageText, []byte("ping"))
}

func (s *RelaySignaler) Close() error { return s.ws.CloseNow() }

// PipeSignaler is an in-memory signaler pair (manual signaling model).
type PipeSignaler struct {
	in, out chan SigMsg
	once    *sync.Once
	done    chan struct{}
}

// NewPipeSignalers returns two connected signalers.
func NewPipeSignalers() (*PipeSignaler, *PipeSignaler) {
	a, b := make(chan SigMsg, 16), make(chan SigMsg, 16)
	done := make(chan struct{})
	once := &sync.Once{}
	return &PipeSignaler{in: a, out: b, once: once, done: done}, &PipeSignaler{in: b, out: a, once: once, done: done}
}

func (p *PipeSignaler) Send(ctx context.Context, m SigMsg) error {
	select {
	case p.out <- m:
		return nil
	case <-p.done:
		return net.ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *PipeSignaler) Recv(ctx context.Context) (SigMsg, error) {
	select {
	case m := <-p.in:
		return m, nil
	case <-p.done:
		return SigMsg{}, net.ErrClosed
	case <-ctx.Done():
		return SigMsg{}, ctx.Err()
	}
}

func (p *PipeSignaler) Close() error { p.once.Do(func() { close(p.done) }); return nil }
