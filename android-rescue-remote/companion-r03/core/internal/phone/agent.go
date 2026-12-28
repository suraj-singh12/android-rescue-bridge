// Package phone simulates the Android endpoint of Android Rescue Remote.
//
// It is a user-visible, owner-started session that serves owner-selected
// folders read-only. Security properties enforced here:
//   - every connection runs mutually authenticated TLS 1.3 (package secure);
//   - the desktop must prove the one-time invite secret inside TLS;
//   - the owner explicitly approves the specific desktop key (SAS shown);
//   - only that approved key may reconnect for the rest of the session;
//   - the session expires at its TTL and can be revoked at any time, which
//     closes live connections immediately and refuses new ones;
//   - access is confined to the approved scopes (os.Root) and read-only;
//   - R0.10: changes (put, mkdir, rename, copy, move, trash) exist only in
//     a session with the paired computer that the owner approved for
//     changes, only in the scopes and until the time the owner chose
//     (agent_write.go). There is no shell, ADB, install or permanent delete.
//
// On Android the same core would be backed by Storage Access Framework tree
// URIs instead of os.Root; this simulation uses host directories with
// synthetic data only.
package phone

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netutil"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// ApprovalRequest is what the phone UI shows the owner.
type ApprovalRequest struct {
	DesktopName string
	DesktopKey  string // short fingerprint
	SAS         string
	Scopes      []string
	ExpiresAt   time.Time
}

// Approver asks the owner. It must return false on timeout or dismissal.
type Approver func(ctx context.Context, r ApprovalRequest) bool

// Config for a session.
// PersonalWindow is supplied only by the owner-started My Devices flow.
// A missing pin requires interactive enrolment, never automatic approval.
type PersonalWindow struct {
	Seed   []byte `json:"seed"`
	Secret []byte `json:"secret"`
	Pin    []byte `json:"pin"`
}
type Config struct {
	Window          *PersonalWindow
	Scopes          map[string]string // scope name -> host directory (simulation); ignored if Source is set
	Source          Source            // owner-selected scopes (Android: SAF bridge)
	TTL             time.Duration
	Relay           string
	Approver        Approver
	ApprovalTimeout time.Duration
	ChunkSize       int
	IdleTimeout     time.Duration
	MaxListEntries  int
	Logf            func(format string, args ...any)
	// Events, if set, receives "connected", "transfer" and "change" notifications (UI).
	Events func(kind string, fields map[string]any)
	// Change, if set, is the owner's approval for file management in this
	// session (R0.10). Only for the paired computer (Window with Pin).
	Change *Change
}

// State of the session.
type State string

const (
	StateActive  State = "active"
	StateRevoked State = "revoked"
	StateExpired State = "expired"
	StateDenied  State = "denied"
)

// Stats are counters for qualification evidence.
type Stats struct {
	Prompts        atomic.Int32
	Connections    atomic.Int32
	BadSecrets     atomic.Int32
	RejectedKeys   atomic.Int32
	BytesServed    atomic.Int64
	ActiveConns    atomic.Int32
	RefusedInState atomic.Int32
	Changes        atomic.Int32 // R0.10 completed changes
	BytesReceived  atomic.Int64 // R0.10 uploaded bytes saved
	RefusedWrites  atomic.Int32 // R0.10 changes refused (read-only, scope, expired)
}

type liveConn struct {
	raw net.Conn
	pc  *proto.Conn
}

// Agent is one owner-approved session.
type Agent struct {
	cfg Config
	id  *secure.Identity
	inv secure.Invite
	src Source

	mu       sync.Mutex
	state    State
	approved *secure.Fingerprint
	conns    map[*liveConn]struct{}
	done     chan struct{}

	approvalMu sync.Mutex
	writeMu    sync.Mutex // R0.10: one change at a time keeps names collision-free
	upMu       sync.Mutex
	uploads    map[string]chan struct{} // R0.11: one handler per upload id at a time
	timer      *time.Timer
	Stats      Stats
}

// New creates a session and its invite.
func New(cfg Config) (*Agent, error) {
	if cfg.TTL <= 0 {
		cfg.TTL = 30 * time.Minute
	}
	if cfg.ApprovalTimeout <= 0 {
		cfg.ApprovalTimeout = 2 * time.Minute
	}
	if cfg.ChunkSize <= 0 {
		cfg.ChunkSize = 64 * 1024
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 15 * time.Second
	}
	if cfg.MaxListEntries <= 0 {
		cfg.MaxListEntries = 10000
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Approver == nil {
		return nil, errors.New("an owner approver is required")
	}
	if cfg.Source == nil {
		if len(cfg.Scopes) == 0 {
			return nil, errors.New("at least one owner-selected scope is required")
		}
		ds, err := NewDirSource(cfg.Scopes)
		if err != nil {
			return nil, err
		}
		cfg.Source = ds
	}
	if len(cfg.Source.Scopes()) == 0 {
		return nil, errors.New("at least one owner-selected scope is required")
	}
	id, err := secure.NewIdentity("arr-phone", cfg.TTL)
	if err != nil {
		return nil, err
	}
	a := &Agent{cfg: cfg, id: id, src: cfg.Source, state: StateActive,
		conns: map[*liveConn]struct{}{}, done: make(chan struct{})}
	a.inv = secure.Invite{PhoneFP: id.Fingerprint, Expires: time.Now().Add(cfg.TTL), Relay: cfg.Relay}
	if _, err := rand.Read(a.inv.Secret[:]); err != nil {
		return nil, err
	}
	if w := cfg.Window; w != nil {
		if len(w.Secret) != 16 || (w.Pin != nil && len(w.Pin) != 32) {
			return nil, errors.New("invalid device record")
		}
		a.id, err = secure.FromSeed("arr-personal", cfg.TTL, w.Seed)
		if err != nil {
			return nil, err
		}
		a.inv.PhoneFP = a.id.Fingerprint
		copy(a.inv.Secret[:], w.Secret)
		if w.Pin != nil {
			fp := secure.Fingerprint(w.Pin)
			a.approved = &fp
		}
	}
	if c := cfg.Change; c != nil {
		if cfg.Window == nil || cfg.Window.Pin == nil {
			return nil, errors.New("file management needs the paired computer")
		}
		if c.Writer == nil || len(c.Scopes) == 0 {
			return nil, errors.New("file management needs at least one folder opened for changes")
		}
		known := map[string]bool{}
		for _, n := range cfg.Source.Scopes() {
			known[n] = true
		}
		for _, n := range c.Scopes {
			if !known[n] {
				return nil, errors.New("folders opened for changes must be shared folders")
			}
		}
		if limit := time.Now().Add(cfg.TTL); c.Until.After(limit) || c.Until.IsZero() {
			c.Until = limit
		}
	}
	a.timer = time.AfterFunc(cfg.TTL, func() { a.end(StateExpired) })
	return a, nil
}

// Identity is the phone's session key (direct path QUIC TLS).
func (a *Agent) Identity() *secure.Identity { return a.id }

// Invite returns the session invite to share with the helper.
func (a *Agent) Invite() secure.Invite { return a.inv }

// Done is closed when the session ends for any reason.
func (a *Agent) Done() <-chan struct{} { return a.done }

// State returns the current state.
func (a *Agent) State() State { a.mu.Lock(); defer a.mu.Unlock(); return a.state }

// Revoke ends the session now: live connections close and new ones are refused.
func (a *Agent) Revoke() { a.end(StateRevoked) }

func (a *Agent) end(s State) { a.endAfter(s, 0) }

// endAfter marks the session ended immediately (new connections are
// refused at once) and closes live connections after delay.
func (a *Agent) endAfter(s State, delay time.Duration) {
	a.mu.Lock()
	if a.state != StateActive {
		a.mu.Unlock()
		return
	}
	a.state = s
	conns := make([]*liveConn, 0, len(a.conns))
	for c := range a.conns {
		conns = append(conns, c)
	}
	a.timer.Stop()
	close(a.done)
	a.mu.Unlock()
	a.cfg.Logf("phone: session %s; closing %d connection(s)", s, len(conns))
	if delay > 0 {
		time.Sleep(delay)
	}
	code := map[State]string{StateRevoked: proto.ErrRevoked, StateExpired: proto.ErrExpired, StateDenied: proto.ErrDenied}[s]
	for _, c := range conns {
		c := c
		// Best effort notice, never blocking revocation.
		sent := make(chan struct{})
		go func() { _ = c.pc.WriteJSON(proto.TClose, proto.Error{Code: code}); close(sent) }()
		select {
		case <-sent:
		case <-time.After(100 * time.Millisecond):
		}
		_ = c.raw.Close()
	}
	_ = a.src.Close()
}

func (a *Agent) active() *proto.Error {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch a.state {
	case StateActive:
		return nil
	case StateExpired:
		return &proto.Error{Code: proto.ErrExpired}
	case StateDenied:
		return &proto.Error{Code: proto.ErrDenied}
	default:
		return &proto.Error{Code: proto.ErrRevoked}
	}
}

func (a *Agent) acceptClient(fp secure.Fingerprint) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.approved != nil && *a.approved != fp {
		a.Stats.RejectedKeys.Add(1)
		return errors.New("session is bound to a different desktop")
	}
	return nil
}

func (a *Agent) track(c *liveConn, add bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if add {
		if a.state != StateActive {
			return false
		}
		a.conns[c] = struct{}{}
		a.Stats.ActiveConns.Add(1)
		return true
	}
	if _, ok := a.conns[c]; ok {
		delete(a.conns, c)
		a.Stats.ActiveConns.Add(-1)
	}
	return true
}

// ServeConn runs the protocol on one transport connection (any path).
func (a *Agent) ServeConn(ctx context.Context, raw net.Conn) error {
	a.Stats.Connections.Add(1)
	var rw io.ReadWriter
	var fp secure.Fingerprint
	var sas func() (string, error)
	var closer net.Conn
	if ch, ok := raw.(secure.Channel); ok {
		// Path already provides mutually pinned TLS 1.3 (QUIC on the direct path).
		fp = ch.PeerFingerprint()
		if err := a.acceptClient(fp); err != nil {
			_ = raw.Close()
			return err
		}
		wd := netutil.NewWatchdog(raw, a.cfg.IdleTimeout)
		defer wd.Close()
		rw, closer = wd, wd
		sas = func() (string, error) { return secure.SASFrom(ch.ExportKeyingMaterial) }
	} else {
		wd := netutil.NewWatchdog(raw, a.cfg.IdleTimeout)
		defer wd.Close()
		tconn := tlsServer(wd, a)
		hctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := tconn.HandshakeContext(hctx)
		cancel()
		if err != nil {
			return fmt.Errorf("tls: %w", err)
		}
		cs := tconn.ConnectionState()
		fp = secure.FingerprintOf(cs.PeerCertificates[0])
		rw, closer = tconn, wd
		sas = func() (string, error) { return secure.SAS(cs) }
	}
	pc := proto.NewConn(rw)

	// Read hello before answering, so neither side blocks writing.
	t, payload, err := pc.Read()
	if err != nil {
		return err
	}
	var hello proto.Hello
	if t != proto.THello || json.Unmarshal(payload, &hello) != nil {
		return errors.New("expected hello")
	}
	lc := &liveConn{raw: closer, pc: pc}
	if !a.track(lc, true) {
		a.Stats.RefusedInState.Add(1)
		perr := a.active()
		_ = pc.WriteJSON(proto.TErr, perr)
		return perr
	}
	defer a.track(lc, false)
	if (a.cfg.Window != nil) != (hello.Version == 2) {
		_ = pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrNotApproved})
		return errors.New("wrong session mode")
	}
	if !secure.SecretEqual(hello.Secret, a.inv.Secret[:]) {
		if a.Stats.BadSecrets.Add(1) >= 5 {
			a.end(StateRevoked) // brute-force guard
		}
		_ = pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrBadSecret})
		return errors.New("bad invite secret")
	}
	if perr := a.active(); perr != nil {
		_ = pc.WriteJSON(proto.TErr, perr)
		return perr
	}
	if err := a.approve(ctx, fp, hello, sas); err != nil {
		var perr *proto.Error
		if errors.As(err, &perr) {
			_ = pc.WriteJSON(proto.TErr, perr)
		}
		return err
	}
	ws, wu := a.writeScopes()
	storage := ""
	if _, ok := a.src.(*SharedSource); ok {
		storage = "shared"
	}
	if err := pc.WriteJSON(proto.THelloOK, proto.HelloOK{Scopes: a.scopeNames(), ExpiresAt: a.inv.Expires.Unix(), Approved: true,
		Write: ws, WriteUntil: wu, Caps: []string{proto.CapListOffset, proto.CapReplaceCopy, proto.CapRestore}, Storage: storage}); err != nil {
		return err
	}
	a.emit("connected", nil)
	for {
		t, payload, err := pc.Read()
		if err != nil {
			return err
		}
		switch t {
		case proto.TPing:
			if err := pc.Write(proto.TPong, payload); err != nil {
				return err
			}
		case proto.TReq:
			var req proto.Request
			if json.Unmarshal(payload, &req) != nil {
				return errors.New("malformed request")
			}
			if perr := a.active(); perr != nil {
				_ = pc.WriteJSON(proto.TErr, perr)
				return perr
			}
			if err := a.handle(pc, req); err != nil {
				return err
			}
		default:
			_ = pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrUnsupported, Message: "unknown frame"})
			return errors.New("unknown frame type")
		}
	}
}

// DropConnections closes live connections without ending the session, so
// the desktop reconnects at once on the new network (Android network change).
func (a *Agent) DropConnections() int {
	a.mu.Lock()
	conns := make([]*liveConn, 0, len(a.conns))
	for c := range a.conns {
		conns = append(conns, c)
	}
	a.mu.Unlock()
	for _, c := range conns {
		_ = c.raw.Close()
	}
	return len(conns)
}

func (a *Agent) emit(kind string, f map[string]any) {
	if a.cfg.Events != nil {
		a.cfg.Events(kind, f)
	}
}

func (a *Agent) scopeNames() []string { return a.src.Scopes() }

func (a *Agent) approve(ctx context.Context, fp secure.Fingerprint, hello proto.Hello, sasf func() (string, error)) error {
	if !a.approvalMu.TryLock() {
		return &proto.Error{Code: proto.ErrBusy}
	}
	defer a.approvalMu.Unlock()
	if err := a.active(); err != nil {
		return err
	}
	a.mu.Lock()
	if a.approved != nil {
		ok := *a.approved == fp
		a.mu.Unlock()
		if ok {
			return nil
		}
		return &proto.Error{Code: proto.ErrNotApproved}
	}
	a.mu.Unlock()
	sas, err := sasf()
	if err != nil {
		return err
	}
	name := DisplayName(hello.Name)
	a.Stats.Prompts.Add(1)
	actx, cancel := context.WithTimeout(ctx, a.cfg.ApprovalTimeout)
	key := fp.Short()
	if a.cfg.Window != nil {
		key = fp.String()
	}
	ok := a.cfg.Approver(actx, ApprovalRequest{DesktopName: name, DesktopKey: key, SAS: sas,
		Scopes: a.scopeNames(), ExpiresAt: a.inv.Expires})
	ok = ok && actx.Err() == nil && time.Now().Before(a.inv.Expires)
	cancel()
	if !ok {
		go a.endAfter(StateDenied, 200*time.Millisecond)
		for a.State() == StateActive {
			time.Sleep(time.Millisecond)
		}
		return &proto.Error{Code: proto.ErrDenied}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state != StateActive {
		return &proto.Error{Code: proto.ErrRevoked}
	}
	f := fp
	a.approved = &f
	a.cfg.Logf("phone: owner approved desktop %q key %s", name, fp.Short())
	return nil
}

// MaxNameRunes bounds the desktop name shown in the approval prompt.
const MaxNameRunes = 40

// invisibleFiller lists printable code points that render as blank (Hangul
// fillers, Braille blank, Mongolian vowel separator, Khmer inherent vowels);
// they are treated as whitespace so a name cannot look empty or padded.
var invisibleFiller = map[rune]bool{0x115F: true, 0x1160: true, 0x3164: true, 0xFFA0: true,
	0x2800: true, 0x180E: true, 0x17B4: true, 0x17B5: true}

// DisplayName makes the helper-supplied desktop name safe to show to the
// owner: invalid UTF-8 becomes U+FFFD; control, format (including bidi
// overrides and zero-width characters), line/paragraph separators and
// private-use characters are dropped; whitespace runs collapse to one
// space; the result is at most MaxNameRunes runes. The name is a hint
// only: the owner decides on the code, not the name.
func DisplayName(n string) string {
	var b strings.Builder
	runes, space := 0, false
	for _, r := range strings.ToValidUTF8(n, string(utf8.RuneError)) {
		switch {
		case unicode.IsSpace(r) || invisibleFiller[r]:
			space = b.Len() > 0
			continue
		case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Zl, unicode.Zp) || !unicode.IsPrint(r) && r != utf8.RuneError:
			continue
		}
		if runes >= MaxNameRunes {
			break
		}
		if space {
			if runes+2 > MaxNameRunes {
				break // never end on a space
			}
			b.WriteByte(' ')
			runes++
			space = false
		}
		b.WriteRune(r)
		runes++
	}
	if b.Len() == 0 {
		return "unnamed computer"
	}
	return b.String()
}

// cleanRel validates a client path as a relative, slash-separated path.
func cleanRel(p string) (string, *proto.Error) {
	if strings.ContainsRune(p, 0) || strings.Contains(p, "\\") {
		return "", &proto.Error{Code: proto.ErrScope, Message: "invalid path"}
	}
	if p == "" {
		return ".", nil
	}
	if path.IsAbs(p) {
		return "", &proto.Error{Code: proto.ErrScope, Message: "absolute path"}
	}
	c := path.Clean(p)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", &proto.Error{Code: proto.ErrScope, Message: "path escapes scope"}
	}
	return c, nil
}

func (a *Agent) handle(pc *proto.Conn, req proto.Request) error {
	switch req.Op {
	case "list":
		return a.list(pc, req)
	case "get":
		return a.get(pc, req)
	case "space":
		return a.space(pc)
	}
	if proto.WriteOps[req.Op] {
		if a.cfg.Change == nil {
			a.Stats.RefusedWrites.Add(1)
			return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrReadOnly, Message: "this session can only read files"})
		}
		before := a.Stats.Changes.Load()
		err := a.handleWrite(pc, req)
		if a.Stats.Changes.Load() == before {
			a.Stats.RefusedWrites.Add(1)
		}
		return err
	}
	// Closed operation set: shell/adb/install/delete do not exist.
	return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrUnsupported, Message: "operation not available"})
}

func (a *Agent) resolve(req proto.Request) (string, string, *proto.Error) {
	known := false
	for _, n := range a.src.Scopes() {
		if n == req.Scope {
			known = true
		}
	}
	if !known {
		return "", "", &proto.Error{Code: proto.ErrScope, Message: "scope not approved"}
	}
	rel, perr := cleanRel(req.Path)
	if perr != nil {
		return "", "", perr
	}
	return req.Scope, rel, nil
}

func mapFSErr(err error) *proto.Error {
	if errors.Is(err, ErrProtectedPath) {
		return &proto.Error{Code: proto.ErrProtected, Message: "protected by Android"}
	}
	if errors.Is(err, ErrScope) || strings.Contains(err.Error(), "escapes") {
		return &proto.Error{Code: proto.ErrScope, Message: "path escapes scope"}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return &proto.Error{Code: proto.ErrNotFound}
	}
	return &proto.Error{Code: proto.ErrNotFound, Message: "unavailable"}
}

func (a *Agent) list(pc *proto.Conn, req proto.Request) error {
	scope, rel, perr := a.resolve(req)
	if perr != nil {
		return pc.WriteJSON(proto.TErr, perr)
	}
	ents, err := a.src.List(scope, rel)
	if err != nil {
		return pc.WriteJSON(proto.TErr, mapFSErr(err))
	}
	// Unfinished uploads stay hidden until verified and named.
	kept := ents[:0]
	for _, e := range ents {
		if !strings.HasPrefix(strings.ToLower(e.Name), ".arr-") {
			kept = append(kept, e)
		}
	}
	ents = kept
	// R0.11: a stable order lets a computer page through big folders.
	sort.Slice(ents, func(i, j int) bool { return ents[i].Name < ents[j].Name })
	if req.Offset < 0 || req.Offset > int64(len(ents)) {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrNotFound, Message: "offset beyond the listing"})
	}
	ents = ents[req.Offset:]
	b, err := encodeList(ents, a.cfg.MaxListEntries, proto.MaxFrame)
	if err != nil {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrInternal, Message: "listing too large"})
	}
	return pc.Write(proto.TResp, b)
}

// encodeList returns the JSON listing with at most maxEntries entries that
// fits in maxBytes. Large folders (for example a camera folder with long
// names) are cut to the largest prefix that fits and marked Truncated
// instead of failing as a whole.
func encodeList(ents []Entry, maxEntries, maxBytes int) ([]byte, error) {
	enc := func(n int) []byte {
		resp := proto.ListResp{Entries: make([]proto.Entry, 0, n), Truncated: n < len(ents)}
		for _, e := range ents[:n] {
			resp.Entries = append(resp.Entries, proto.Entry{Name: e.Name, Dir: e.Dir, Size: e.Size, Mtime: e.Mtime.UnixNano()})
		}
		b, _ := json.Marshal(resp)
		return b
	}
	n := min(len(ents), maxEntries)
	if b := enc(n); len(b) <= maxBytes {
		return b, nil
	}
	// Largest prefix that fits: binary search over the entry count.
	lo, hi := 0, n
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if len(enc(mid)) <= maxBytes {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if b := enc(lo); len(b) <= maxBytes {
		return b, nil
	}
	return nil, errors.New("listing too large")
}

func (a *Agent) get(pc *proto.Conn, req proto.Request) error {
	scope, rel, perr := a.resolve(req)
	if perr != nil {
		return pc.WriteJSON(proto.TErr, perr)
	}
	f, st, err := a.src.Open(scope, rel) // read-only
	if err != nil {
		return pc.WriteJSON(proto.TErr, mapFSErr(err))
	}
	defer f.Close()
	size, mtime := st.Size, st.Mtime.UnixNano()
	if req.Offset < 0 || req.Offset > size {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrSourceChanged, Message: "offset beyond size"})
	}
	if req.Offset > 0 && (req.ExpectSize != size || req.ExpectMtime != mtime) {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrSourceChanged})
	}
	h := sha256.New()
	if req.Offset > 0 {
		// Re-hash the prefix the desktop already has (sources may not be seekable).
		if _, err := io.CopyN(h, f, req.Offset); err != nil {
			return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrInternal, Message: "read failed"})
		}
	}
	if err := pc.WriteJSON(proto.TResp, proto.GetStart{Size: size, Mtime: mtime, Offset: req.Offset}); err != nil {
		return err
	}
	a.emit("transfer", map[string]any{"file": scope + "/" + rel})
	buf := make([]byte, a.cfg.ChunkSize)
	sent := req.Offset
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			if sent+int64(n) > size {
				return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrSourceChanged, Message: "file grew"})
			}
			h.Write(buf[:n])
			if err := pc.Write(proto.TData, buf[:n]); err != nil {
				return err
			}
			sent += int64(n)
			a.Stats.BytesServed.Add(int64(n))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrInternal, Message: "read failed"})
		}
		if perr := a.active(); perr != nil {
			return perr
		}
	}
	if st2, err := a.src.Stat(scope, rel); err != nil || sent != size || st2.Size != size || st2.Mtime.UnixNano() != mtime {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrSourceChanged})
	}
	return pc.WriteJSON(proto.TEnd, proto.End{Size: size, SHA256: hex.EncodeToString(h.Sum(nil))})
}
