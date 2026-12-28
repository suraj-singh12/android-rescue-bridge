// Package desktop is the helper's endpoint: it connects over any path,
// authenticates the phone by its pinned key, waits for owner approval and
// downloads files with resume, SHA-256 verification and no-clobber saving.
package desktop

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netutil"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// PathInfo describes the transport path a connection uses.
type PathInfo struct {
	Kind   string `json:"kind"`   // "p2p" | "relay"
	Detail string `json:"detail"` // e.g. selected ICE candidate pair types
}

// Dialer opens one transport connection to the phone.
type Dialer func(ctx context.Context) (net.Conn, PathInfo, error)

// Config for a client.
type Config struct {
	OnFile           func(verified bool)
	OnRetry          func()
	StopOnFailure    bool
	AssistedIdentity *secure.Identity
	PersonalSeed     []byte
	Invite           secure.Invite
	Name             string
	Dial             Dialer
	IdleTimeout      time.Duration
	PingInterval     time.Duration
	ReconnectWindow  time.Duration // give up after this long without a working connection
	Logf             func(format string, args ...any)
	// OnSAS, if set, receives the 6-digit code of a connection that still
	// needs the owner's approval, as soon as the TLS handshake completes and
	// before the client waits for the owner. The helper reads it to the
	// owner, who must see the same code on the phone before allowing.
	OnSAS func(sas string)
	// OnProgress, if set, receives the bytes held so far of the file
	// being downloaded (R0.10 transfer queue).
	OnProgress func(scope, rel string, have int64)
}

type frame struct {
	t   byte
	b   []byte
	err error
}

// Client is one desktop session with one phone.
type Client struct {
	cfg Config
	id  *secure.Identity

	conn    net.Conn
	pc      *proto.Conn
	frames  chan frame
	pongs   chan time.Duration
	stopPin chan struct{}
	Path    PathInfo
	SAS     string
	Scopes  []string
	// R0.10: scopes the owner opened for changes, and until when (unix s).
	Write      []string
	WriteUntil int64
	// R0.11: optional phone features (proto.Cap*) and "shared" when the
	// scopes are the phone's whole shared storage.
	Caps    []string
	Storage string

	mu       sync.Mutex
	paths    []PathInfo
	live     net.Conn
	raw      net.Conn // path connection under the watchdog (lane opener)
	approved bool     // the owner approved this desktop key (no further prompts)
}

// New creates a client with an ephemeral desktop key.
func New(cfg Config) (*Client, error) {
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 10 * time.Second
	}
	if cfg.PingInterval <= 0 {
		cfg.PingInterval = 2 * time.Second
	}
	if cfg.ReconnectWindow <= 0 {
		cfg.ReconnectWindow = 60 * time.Second
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Name == "" {
		cfg.Name = "desktop"
	}
	id, err := secure.NewIdentity("arr-desktop", 24*time.Hour)
	if err != nil {
		return nil, err
	}
	if cfg.AssistedIdentity != nil {
		id = cfg.AssistedIdentity
	}
	if cfg.PersonalSeed != nil {
		id, err = secure.FromSeed("arr-personal-desktop", 24*time.Hour, cfg.PersonalSeed)
		if err != nil {
			return nil, err
		}
	}
	return &Client{cfg: cfg, id: id}, nil
}

// Fingerprint of this desktop's key (shown to the owner as a short form).
func (c *Client) Fingerprint() secure.Fingerprint { return c.id.Fingerprint }

// Identity is the desktop's ephemeral key (used by the direct path's QUIC TLS).
func (c *Client) Identity() *secure.Identity { return c.id }

// PathsUsed lists every path a connection was established on.
func (c *Client) PathsUsed() []PathInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]PathInfo(nil), c.paths...)
}

// Drop closes the current connection (the phone reported a network change);
// a running Download reconnects and resumes at once.
func (c *Client) Drop() {
	c.mu.Lock()
	conn := c.live
	c.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// Connected reports whether a session connection is live.
func (c *Client) Connected() bool { return c.pc != nil }

// Connect establishes one authenticated, approved connection.
func (c *Client) Connect(ctx context.Context) error {
	raw, info, err := c.cfg.Dial(ctx)
	if err != nil {
		return err
	}
	wd := netutil.NewWatchdog(raw, c.cfg.IdleTimeout)
	var pc *proto.Conn
	if ch, ok := raw.(secure.Channel); ok {
		// Direct path: QUIC already ran TLS 1.3 with our identity and the
		// phone key pinned from the invite. Check the pin again here.
		if ch.PeerFingerprint() != c.cfg.Invite.PhoneFP {
			_ = wd.Close()
			return secure.ErrPinMismatch
		}
		sas, err := secure.SASFrom(ch.ExportKeyingMaterial)
		if err != nil {
			_ = wd.Close()
			return err
		}
		c.SAS = sas
		pc = proto.NewConn(wd)
	} else {
		tc := tls.Client(wd, secure.ClientConfig(c.id, c.cfg.Invite.PhoneFP))
		hctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err = tc.HandshakeContext(hctx)
		cancel()
		if err != nil {
			_ = wd.Close()
			return fmt.Errorf("tls: %w", err)
		}
		sas, err := secure.SAS(tc.ConnectionState())
		if err != nil {
			_ = wd.Close()
			return err
		}
		c.SAS = sas
		pc = proto.NewConn(tc)
	}
	c.mu.Lock()
	needsApproval := !c.approved
	c.mu.Unlock()
	if needsApproval && c.cfg.OnSAS != nil {
		// Shown before waiting: the owner compares this code with the phone's.
		c.cfg.OnSAS(c.SAS)
	}
	version := 1
	if c.cfg.PersonalSeed != nil {
		version = 2
	}
	if err := pc.WriteJSON(proto.THello, proto.Hello{Version: version, Secret: c.cfg.Invite.Secret[:], Name: c.cfg.Name}); err != nil {
		_ = wd.Close()
		return err
	}
	c.mu.Lock()
	c.conn, c.pc, c.Path = wd, pc, info
	c.live, c.raw = wd, raw
	c.mu.Unlock()
	c.frames = make(chan frame, 64)
	c.pongs = make(chan time.Duration, 8)
	// No application bytes are expected during human comparison. Retain
	// handshake/write timeouts and the ordinary idle limit on reconnect.
	wait := c.cfg.IdleTimeout
	if needsApproval {
		wait = min(125*time.Second, time.Until(c.cfg.Invite.Expires))
		if wait <= 0 {
			c.drop()
			return &proto.Error{Code: proto.ErrExpired}
		}
		wd.AwaitDecision(true)
	}
	go c.reader(pc, c.frames, c.pongs)
	f, err := c.next(ctx, wait)
	wd.AwaitDecision(false)
	if err != nil {
		c.drop()
		return err
	}
	if f.t != proto.THelloOK {
		c.drop()
		return fmt.Errorf("unexpected frame %d", f.t)
	}
	var ok proto.HelloOK
	if json.Unmarshal(f.b, &ok) != nil || !ok.Approved || len(ok.Scopes) == 0 {
		c.drop()
		return errors.New("invalid approval response")
	}
	c.Scopes = ok.Scopes
	c.Write, c.WriteUntil, c.Caps, c.Storage = ok.Write, ok.WriteUntil, ok.Caps, ok.Storage
	c.stopPin = make(chan struct{})
	go c.pinger(pc, c.stopPin)
	c.mu.Lock()
	c.paths = append(c.paths, info)
	c.approved = true
	c.mu.Unlock()
	c.cfg.Logf("desktop: connected via %s (%s)", info.Kind, info.Detail)
	return nil
}

func (c *Client) reader(pc *proto.Conn, out chan<- frame, pongs chan<- time.Duration) {
	for {
		t, b, err := pc.Read()
		if err != nil {
			out <- frame{err: err}
			close(out)
			return
		}
		switch t {
		case proto.TPong:
			if len(b) == 9 && b[8] == 1 {
				sent := int64(binary.BigEndian.Uint64(b[:8]))
				select {
				case pongs <- time.Duration(time.Now().UnixNano() - sent):
				default:
				}
			}
			continue
		case proto.TClose, proto.TErr:
			var pe proto.Error
			_ = json.Unmarshal(b, &pe)
			out <- frame{t: t, err: &pe}
			if t == proto.TClose {
				close(out)
				return
			}
			continue
		}
		out <- frame{t: t, b: append([]byte(nil), b...)}
	}
}

func (c *Client) pinger(pc *proto.Conn, stop <-chan struct{}) {
	t := time.NewTicker(c.cfg.PingInterval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			var p [9]byte
			binary.BigEndian.PutUint64(p[:8], uint64(time.Now().UnixNano()))
			if pc.Write(proto.TPing, p[:]) != nil {
				return
			}
		}
	}
}

// next returns the next data/control frame or an error.
func (c *Client) next(ctx context.Context, timeout time.Duration) (frame, error) {
	var tc <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		tc = t.C
	}
	select {
	case f, ok := <-c.frames:
		if !ok {
			return f, io.ErrUnexpectedEOF
		}
		return f, f.err
	case <-ctx.Done():
		return frame{}, ctx.Err()
	case <-tc:
		return frame{}, errors.New("response timeout")
	}
}

func (c *Client) drop() {
	if c.stopPin != nil {
		close(c.stopPin)
		c.stopPin = nil
	}
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.conn, c.pc = nil, nil
}

// Close ends the client session.
func (c *Client) Close() { c.drop() }

// Ping measures one application-level round trip through the full stack.
func (c *Client) Ping(ctx context.Context) (time.Duration, error) {
	if c.pc == nil {
		return 0, errors.New("not connected")
	}
	var p [9]byte
	binary.BigEndian.PutUint64(p[:8], uint64(time.Now().UnixNano()))
	p[8] = 1
	if err := c.pc.Write(proto.TPing, p[:]); err != nil {
		return 0, err
	}
	select {
	case d := <-c.pongs:
		return d, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-time.After(c.cfg.IdleTimeout):
		return 0, errors.New("ping timeout")
	}
}

// List lists a directory inside an approved scope.
func (c *Client) List(ctx context.Context, scope, p string) (proto.ListResp, error) {
	return c.listAt(ctx, scope, p, 0)
}

func (c *Client) listAt(ctx context.Context, scope, p string, offset int64) (proto.ListResp, error) {
	var resp proto.ListResp
	if c.pc == nil {
		return resp, errors.New("not connected")
	}
	if err := c.pc.WriteJSON(proto.TReq, proto.Request{Op: "list", Scope: scope, Path: p, Offset: offset}); err != nil {
		return resp, err
	}
	f, err := c.next(ctx, c.cfg.IdleTimeout)
	if err != nil {
		return resp, err
	}
	err = json.Unmarshal(f.b, &resp)
	return resp, err
}

// Raw sends an arbitrary request and returns the phone's answer; used by
// tests to prove that operations outside the read-only set are refused.
func (c *Client) Raw(ctx context.Context, req proto.Request) error {
	if err := c.pc.WriteJSON(proto.TReq, req); err != nil {
		return err
	}
	_, err := c.next(ctx, c.cfg.IdleTimeout)
	return err
}

// Result of a download.
type Result struct {
	SavedAs        string          `json:"saved_as"`
	Size           int64           `json:"size"`
	SHA256         string          `json:"sha256"`
	Verified       bool            `json:"verified"`
	Attempts       int             `json:"attempts"`
	Reconnects     int             `json:"reconnects"`
	ReconnectTimes []time.Duration `json:"reconnect_ns"`
	ReconnectedAt  []int64         `json:"reconnected_at_unix_ms"`
	ResumedFrom    []int64         `json:"resumed_from"`
	Paths          []string        `json:"paths"`
	Elapsed        time.Duration   `json:"elapsed_ns"`
}

type partMeta struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
}

// ErrGaveUp means no connection could be re-established within the window.
var ErrGaveUp = errors.New("connection could not be re-established; partial download kept for resume")

// Download fetches scope/p into destDir with resume and verification.
// Existing files are never overwritten: a free name is chosen instead.
func (c *Client) Download(ctx context.Context, scope, p, destDir string) (Result, error) {
	var res Result
	start := time.Now()
	rel, err := safeRel(p)
	if err != nil {
		return res, err
	}
	if err := safeScope(scope); err != nil {
		return res, err
	}
	if err := os.MkdirAll(destDir, 0700); err != nil {
		return res, err
	}
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return res, err
	}
	defer root.Close()
	partDir := ".arr-partial"
	if err := root.MkdirAll(partDir, 0o700); err != nil {
		return res, err
	}
	k := sha256.Sum256([]byte(c.cfg.Invite.PhoneFP.String() + "\x00" + scope + "\x00" + rel))
	key := hex.EncodeToString(k[:16])
	partPath := filepath.Join(partDir, key+".part")
	metaPath := filepath.Join(partDir, key+".json")
	// Parallel lanes may be asked for the same file twice: one writer per
	// partial file, the second request then saves its own verified copy.
	defer lockPart(filepath.Join(destDir, partPath))()
	for _, p := range []string{partPath, metaPath} {
		if st, err := root.Lstat(p); err == nil && !st.Mode().IsRegular() {
			return res, errors.New("invalid partial file")
		}
	}

	var failedAt time.Time
	var lastErr error
	restarts := 0
	for {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if c.pc == nil {
			if failedAt.IsZero() {
				failedAt = time.Now()
			}
			if time.Since(failedAt) > c.cfg.ReconnectWindow {
				if lastErr != nil {
					return res, fmt.Errorf("%w (last error: %v)", ErrGaveUp, lastErr)
				}
				return res, ErrGaveUp
			}
			attempt, cancel := context.WithDeadline(ctx, failedAt.Add(c.cfg.ReconnectWindow))
			err := c.Connect(attempt)
			cancel()
			if err != nil {
				lastErr = err
				var pe *proto.Error
				if errors.As(err, &pe) && pe.Fatal() {
					return res, err
				}
				c.cfg.Logf("desktop: reconnect failed: %v", err)
				sleep(ctx, backoff(time.Since(failedAt)))
				continue
			}
			if res.Attempts > 0 {
				res.Reconnects++
				res.ReconnectTimes = append(res.ReconnectTimes, time.Since(failedAt))
				res.ReconnectedAt = append(res.ReconnectedAt, time.Now().UnixMilli())
			}
			failedAt = time.Time{}
		}
		if res.Attempts >= 16 {
			c.drop()
			return res, ErrGaveUp
		}
		res.Attempts++
		res.Paths = append(res.Paths, c.Path.Kind)
		done, err := c.getOnce(ctx, root, scope, rel, destDir, partPath, metaPath, &res)
		if done {
			res.Elapsed = time.Since(start)
			return res, nil
		}
		var pe *proto.Error
		if errors.As(err, &pe) {
			if pe.Code == proto.ErrSourceChanged && restarts == 0 {
				restarts++
				_ = root.Remove(partPath)
				_ = root.Remove(metaPath)
				continue
			}
			if pe.Fatal() || pe.Code == proto.ErrSourceChanged {
				c.drop()
				return res, err
			}
		}
		var diskErr *fs.PathError
		if errors.As(err, &diskErr) || errors.Is(err, errIntegrity) {
			c.drop()
			return res, err
		}
		if c.cfg.OnRetry != nil {
			c.cfg.OnRetry()
		}
		c.cfg.Logf("desktop: transfer interrupted: %v", err)
		lastErr = err
		c.drop()
		failedAt = time.Now()
	}
}

var errIntegrity = errors.New("SHA-256 mismatch; file quarantined, not saved")

func (c *Client) getOnce(ctx context.Context, root *os.Root, scope, rel, destDir, partPath, metaPath string, res *Result) (bool, error) {
	var meta partMeta
	var offset int64
	if b, err := root.ReadFile(metaPath); err == nil && json.Unmarshal(b, &meta) == nil && meta.Scope == scope && meta.Path == rel {
		if st, err := root.Stat(partPath); err == nil {
			offset = st.Size()
		}
	} else {
		meta = partMeta{}
	}
	req := proto.Request{Op: "get", Scope: scope, Path: rel, Offset: offset, ExpectSize: meta.Size, ExpectMtime: meta.Mtime}
	if err := c.pc.WriteJSON(proto.TReq, req); err != nil {
		return false, err
	}
	f, err := c.next(ctx, c.cfg.IdleTimeout)
	if err != nil {
		return false, err
	}
	var gs proto.GetStart
	if f.t != proto.TResp || json.Unmarshal(f.b, &gs) != nil {
		return false, errors.New("unexpected get response")
	}
	if gs.Offset != offset {
		return false, errors.New("phone resumed at an unexpected offset")
	}
	if offset == 0 {
		meta = partMeta{Scope: scope, Path: rel, Size: gs.Size, Mtime: gs.Mtime}
		b, _ := json.Marshal(meta)
		if err := root.WriteFile(metaPath, b, 0o600); err != nil {
			return false, err
		}
	}
	res.ResumedFrom = append(res.ResumedFrom, offset)
	out, err := root.OpenFile(partPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return false, err
	}
	defer out.Close()
	if err := out.Truncate(offset); err != nil {
		return false, err
	}
	h := sha256.New()
	if offset > 0 {
		if _, err := io.CopyN(h, out, offset); err != nil {
			return false, err
		}
	}
	if _, err := out.Seek(offset, io.SeekStart); err != nil {
		return false, err
	}
	return c.receive(ctx, root, out, h, offset, gs, destDir, rel, partPath, metaPath, scope, res)
}

func (c *Client) receive(ctx context.Context, root *os.Root, out *os.File, h hash.Hash, offset int64, gs proto.GetStart,
	destDir, rel, partPath, metaPath, scope string, res *Result) (bool, error) {
	for {
		f, err := c.next(ctx, c.cfg.IdleTimeout)
		if err != nil {
			return false, err
		}
		switch f.t {
		case proto.TData:
			if offset+int64(len(f.b)) > gs.Size {
				return false, errors.New("phone sent more data than declared")
			}
			if _, err := out.Write(f.b); err != nil {
				return false, err
			}
			h.Write(f.b)
			offset += int64(len(f.b))
			if c.cfg.OnProgress != nil {
				c.cfg.OnProgress(scope, rel, offset)
			}
		case proto.TEnd:
			var end proto.End
			if json.Unmarshal(f.b, &end) != nil {
				return false, errors.New("malformed end")
			}
			sum := hex.EncodeToString(h.Sum(nil))
			// The file must be complete: exactly the size announced in
			// GetStart, not merely self-consistent with the End frame.
			if end.Size != offset || offset != gs.Size || end.SHA256 != sum {
				_ = out.Close()
				q := partPath + ".quarantine"
				_ = root.Rename(partPath, q)
				_ = root.Remove(metaPath)
				return false, errIntegrity
			}
			if err := out.Sync(); err != nil {
				return false, err
			}
			_ = out.Close()
			name, err := promoteNoClobber(root, partPath, filepath.Join(scope, filepath.FromSlash(rel)))
			if err != nil {
				return false, err
			}
			_ = root.Remove(metaPath)
			res.SavedAs, res.Size, res.SHA256, res.Verified = filepath.Join(destDir, name), end.Size, sum, true
			return true, nil
		default:
			return false, fmt.Errorf("unexpected frame %d", f.t)
		}
	}
}

func safeRel(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) || strings.Contains(p, "\\") || path.IsAbs(p) {
		return "", errors.New("invalid path")
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", errors.New("invalid path")
	}
	return c, nil
}

// safeScope accepts a scope only as one plain path component, so a scope
// name (typed by the helper or taken from the phone's HelloOK) can never
// place files outside destDir or inside the partial-download directory
// (compared case-insensitively: macOS volumes usually ignore case).
func safeScope(s string) error {
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\\x00") ||
		strings.HasPrefix(strings.ToLower(s), ".arr-partial") || filepath.Base(s) != s {
		return errors.New("invalid scope name")
	}
	return nil
}

// Publish publishes a verified part file under root at want without ever
// replacing an existing file (R0.8 fallback uses the same rule).
func Publish(root *os.Root, part, want string) (string, error) { return promoteNoClobber(root, part, want) }

// promoteNoClobber publishes the verified part file at want, or at
// "name (n).ext" if want exists. os.Link fails with EEXIST rather than
// replacing, so an existing file is never overwritten, even under races.
func promoteNoClobber(root *os.Root, part, want string) (string, error) {
	if err := root.MkdirAll(filepath.Dir(want), 0o700); err != nil {
		return "", err
	}
	ext := filepath.Ext(want)
	stem := strings.TrimSuffix(want, ext)
	for i := 0; i < 1000; i++ {
		cand := want
		if i > 0 {
			cand = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		err := root.Link(part, cand)
		if err == nil {
			_ = root.Remove(part)
			return cand, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			// Never expose an incomplete copy on a filesystem without hard links.
			return "", &fs.PathError{Op: "publish", Path: cand, Err: err}
		}
	}
	return "", &fs.PathError{Op: "publish", Path: want, Err: fs.ErrExist}
}

func backoff(elapsed time.Duration) time.Duration {
	d := 100 * time.Millisecond
	for e := elapsed; e > 200*time.Millisecond && d < 2*time.Second; e /= 2 {
		d *= 2
	}
	return d
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// laneOpener is implemented by direct-path connections (QUIC over ICE).
type laneOpener interface {
	OpenLane(ctx context.Context) (net.Conn, error)
}

// ErrNoLanes means the current path cannot carry extra lanes (relay).
var ErrNoLanes = errors.New("current path does not support parallel lanes")

// NewLane returns a second client on an extra QUIC connection of the same
// direct session. The phone recognises the approved desktop key, so no new
// prompt is shown. Lanes add independent congestion controllers, which
// is what helps on randomly lossy links.
func (c *Client) NewLane(ctx context.Context) (*Client, error) {
	sub := &Client{cfg: c.cfg, id: c.id, approved: true}
	sub.cfg.ReconnectWindow = 5 * time.Second
	sub.cfg.Logf = func(string, ...any) {}
	sub.cfg.OnSAS = nil
	sub.cfg.Dial = func(ctx context.Context) (net.Conn, PathInfo, error) {
		c.mu.Lock()
		raw, path := c.raw, c.Path
		c.mu.Unlock()
		lo, ok := raw.(laneOpener)
		if !ok {
			return nil, PathInfo{}, ErrNoLanes
		}
		conn, err := lo.OpenLane(ctx)
		return conn, PathInfo{Kind: path.Kind, Detail: path.Detail + "+lane"}, err
	}
	if err := sub.Connect(ctx); err != nil {
		return nil, err
	}
	return sub, nil
}

// Item is one file to recover.
type Item struct{ Scope, Path string }

// ItemResult pairs an item with its result.
type ItemResult struct {
	Item   Item   `json:"item"`
	Result Result `json:"result"`
	Err    string `json:"error,omitempty"`
	Lane   int    `json:"lane"`
}

// DownloadMany recovers items using up to lanes parallel lanes on a direct
// path (1 on the relay). A failing extra lane returns its item to the queue
// and retires; the primary client keeps its normal resume behaviour.
func (c *Client) DownloadMany(ctx context.Context, items []Item, destDir string, lanes int) []ItemResult {
	if len(items) == 0 {
		return nil
	}
	workers := []*Client{c}
	if lanes > len(items) {
		lanes = len(items)
	}
	for i := 1; i < lanes; i++ {
		l, err := c.NewLane(ctx)
		if err != nil {
			c.cfg.Logf("desktop: lane %d unavailable: %v", i, err)
			break
		}
		workers = append(workers, l)
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	queue := make(chan Item, len(items))
	for _, it := range items {
		queue <- it
	}
	var mu sync.Mutex
	var out []ItemResult
	remaining := len(items)
	done := make(chan struct{})
	finish := func(r ItemResult) {
		mu.Lock()
		out = append(out, r)
		if c.cfg.OnFile != nil {
			c.cfg.OnFile(r.Result.Verified)
		}
		if c.cfg.StopOnFailure && r.Err != "" {
			stop()
		}
		remaining--
		if remaining == 0 {
			close(done)
		}
		mu.Unlock()
	}
	var wg sync.WaitGroup
	for i, w := range workers {
		wg.Add(1)
		go func(i int, w *Client) {
			defer wg.Done()
			if i > 0 {
				defer w.Close()
			}
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case it := <-queue:
					r, err := w.Download(ctx, it.Scope, it.Path, destDir)
					if err != nil && i > 0 {
						var pe *proto.Error
						if !errors.As(err, &pe) || !pe.Fatal() {
							queue <- it // retry on the primary lane
							return
						}
					}
					ir := ItemResult{Item: it, Result: r, Lane: i}
					if err != nil {
						ir.Err = err.Error()
					}
					finish(ir)
				}
			}
		}(i, w)
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
	wg.Wait()
	return out
}

var partLocks sync.Map // path -> *sync.Mutex

func lockPart(p string) func() {
	m, _ := partLocks.LoadOrStore(p, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
