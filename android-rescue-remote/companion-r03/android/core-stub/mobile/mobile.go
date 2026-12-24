// Package mobile is a STUB of the Android Rescue Companion core (R0.3).
//
// It implements exactly the exported API of r03/spec/mobile_api.go with fake
// behaviour so the Android app shell can be built and exercised without the
// real networking core. It performs NO networking at all.
//
// Fake behaviour:
//   - Invite() returns a fixed-format fake "ARR1-STUB-..." string.
//   - Start() emits {"type":"state","state":"waiting"}.
//   - If the config has "demo":true, ~2 s after Start a fake approval request
//     (id 1, "Demo Desktop (stub)", "87E7-1B18-CD99", "557 059") is delivered.
//     Approve -> state connected/p2p, then the stub lists the first scope via
//     FileSource.ListJSON, opens the first file via OpenFd, reads and closes it
//     and reports bytes_served. Deny -> state ended/denied.
//     Unanswered for approval_timeout_seconds (default 60) -> denied, a log
//     event, approval_closed (R0.4) and state waiting again.
//   - TTL expiry -> state ended/expired. Stop() -> state ended/revoked.
package mobile

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// FileSource is implemented in Java over the Storage Access Framework (SAF).
type FileSource interface {
	ListJSON(scope string, path string) (string, error)
	StatJSON(scope string, path string) (string, error)
	OpenFd(scope string, path string) (int, error)
}

// Listener receives events for the UI. It must return quickly.
type Listener interface {
	OnApprovalRequest(requestID int, desktopName string, desktopKey string, sas string)
	OnEvent(json string)
}

// Session is one owner-started, time-limited sharing session.
type Session struct{ impl any }

type config struct {
	Scopes                 []string `json:"scopes"`
	TTLSeconds             int      `json:"ttl_seconds"`
	RelayURL               string   `json:"relay_url"`
	RelayToken             string   `json:"relay_token"`
	STUN                   []string `json:"stun"`
	P2P                    bool     `json:"p2p"`
	Demo                   bool     `json:"demo"`
	ApprovalTimeoutSeconds int      `json:"approval_timeout_seconds"`
}

type stub struct {
	mu        sync.Mutex
	cfg       config
	fs        FileSource
	l         Listener
	invite    string
	state     string // active|revoked|expired|denied
	started   bool
	expiresAt time.Time
	pending   map[int]*time.Timer
	nextID    int
	served    int64
	timers    []*time.Timer
}

// NewSession validates the config and creates the session (not yet reachable).
func NewSession(configJSON string, fs FileSource, l Listener) (*Session, error) {
	var c config
	dec := json.NewDecoder(strings.NewReader(configJSON))
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("stub: bad config json: %w", err)
	}
	if len(c.Scopes) == 0 {
		return nil, errors.New("stub: config needs at least one scope")
	}
	seen := map[string]bool{}
	for _, s := range c.Scopes {
		if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\\x00") {
			return nil, fmt.Errorf("stub: invalid scope name %q", s)
		}
		if seen[s] {
			return nil, fmt.Errorf("stub: duplicate scope name %q", s)
		}
		seen[s] = true
	}
	if c.TTLSeconds <= 0 || c.TTLSeconds > 4*3600 {
		return nil, errors.New("stub: ttl_seconds must be in 1..14400")
	}
	if c.RelayURL != "" && !(strings.HasPrefix(c.RelayURL, "wss://") || strings.HasPrefix(c.RelayURL, "ws://127.0.0.1") || strings.HasPrefix(c.RelayURL, "ws://10.0.2.2")) {
		return nil, errors.New("stub: relay_url must be wss:// (ws:// only for 127.0.0.1/10.0.2.2)")
	}
	if fs == nil || l == nil {
		return nil, errors.New("stub: FileSource and Listener are required")
	}
	if c.ApprovalTimeoutSeconds <= 0 {
		c.ApprovalTimeoutSeconds = 60
	}
	b := make([]byte, 15)
	_, _ = rand.Read(b)
	inv := "ARR1-STUB-" + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	st := &stub{
		cfg: c, fs: fs, l: l, invite: inv, state: "active",
		expiresAt: time.Now().Add(time.Duration(c.TTLSeconds) * time.Second),
		pending:   map[int]*time.Timer{}, nextID: 1,
	}
	return &Session{impl: st}, nil
}

func (s *Session) st() *stub {
	if s == nil {
		return nil
	}
	st, _ := s.impl.(*stub)
	return st
}

func (st *stub) emit(v map[string]any) {
	b, _ := json.Marshal(v)
	st.l.OnEvent(string(b))
}

func (st *stub) emitState(state, path, reason string) {
	st.emit(map[string]any{"type": "state", "state": state, "path": path, "reason": reason})
}

func (st *stub) log(format string, a ...any) {
	st.emit(map[string]any{"type": "log", "msg": fmt.Sprintf(format, a...)})
}

// Invite returns the invite string ("ARR1-...") the owner shares with the helper.
func (s *Session) Invite() string {
	st := s.st()
	if st == nil {
		return ""
	}
	return st.invite
}

// Start makes the phone reachable on the enabled paths. Non-blocking.
func (s *Session) Start() error {
	st := s.st()
	if st == nil {
		return errors.New("stub: nil session")
	}
	st.mu.Lock()
	if st.state != "active" {
		st.mu.Unlock()
		return fmt.Errorf("stub: session is %s", st.state)
	}
	if st.started {
		st.mu.Unlock()
		return nil
	}
	st.started = true
	st.expiresAt = time.Now().Add(time.Duration(st.cfg.TTLSeconds) * time.Second)
	ttl := time.Until(st.expiresAt)
	st.timers = append(st.timers, time.AfterFunc(ttl, func() { st.end("expired") }))
	demo := st.cfg.Demo
	st.mu.Unlock()

	go func() {
		st.emitState("waiting", "", "")
		st.log("stub core %s started (no networking)", Version())
	}()
	if demo {
		st.mu.Lock()
		st.timers = append(st.timers, time.AfterFunc(2*time.Second, st.fakeRequest))
		st.mu.Unlock()
	}
	return nil
}

func (st *stub) fakeRequest() {
	st.mu.Lock()
	if st.state != "active" {
		st.mu.Unlock()
		return
	}
	id := st.nextID
	st.nextID++
	timeout := time.Duration(st.cfg.ApprovalTimeoutSeconds) * time.Second
	st.pending[id] = time.AfterFunc(timeout, func() {
		st.mu.Lock()
		_, ok := st.pending[id]
		delete(st.pending, id)
		active := st.state == "active"
		st.mu.Unlock()
		if ok && active {
			st.log("approval request %d timed out (denied)", id)
			st.emit(map[string]any{"type": "approval_closed", "request_id": id, "reason": "timeout"})
			st.emitState("waiting", "", "")
		}
	})
	st.mu.Unlock()
	st.l.OnApprovalRequest(id, "Demo Desktop (stub)", "87E7-1B18-CD99", "557 059")
}

func (st *stub) takePending(id int) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	t, ok := st.pending[id]
	if ok {
		t.Stop()
		delete(st.pending, id)
	}
	return ok && st.state == "active"
}

// Approve answers an approval request.
func (s *Session) Approve(requestID int) {
	st := s.st()
	if st == nil || !st.takePending(requestID) {
		return
	}
	go st.fakeTransfer()
}

// Deny answers an approval request.
func (s *Session) Deny(requestID int) {
	st := s.st()
	if st == nil || !st.takePending(requestID) {
		return
	}
	st.end("denied")
}

type entry struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
}

// fakeTransfer exercises the Java FileSource: list the first scope root,
// open the first regular file, read it fully and close it.
func (st *stub) fakeTransfer() {
	st.emitState("connected", "p2p", "")
	scope := st.cfg.Scopes[0]
	js, err := st.fs.ListJSON(scope, "")
	if err != nil {
		st.log("ListJSON(%q) failed: %v", scope, err)
		return
	}
	var list []entry
	if err := json.Unmarshal([]byte(js), &list); err != nil {
		st.log("ListJSON returned invalid JSON: %v", err)
		return
	}
	st.log("scope %q has %d entries", scope, len(list))
	for _, e := range list {
		if e.Dir {
			continue
		}
		if _, err := st.fs.StatJSON(scope, e.Name); err != nil {
			st.log("StatJSON(%q) failed: %v", e.Name, err)
			return
		}
		fd, err := st.fs.OpenFd(scope, e.Name)
		if err != nil {
			st.log("OpenFd(%q) failed: %v", e.Name, err)
			return
		}
		f := os.NewFile(uintptr(fd), e.Name)
		st.emitState("transferring", "p2p", "")
		n, err := io.Copy(io.Discard, f)
		f.Close() // Go owns the detached fd.
		if err != nil {
			st.log("read %q failed after %d bytes: %v", e.Name, n, err)
		}
		st.mu.Lock()
		st.served += n
		total := st.served
		st.mu.Unlock()
		st.emit(map[string]any{"type": "progress", "bytes_served": total, "file": scope + "/" + e.Name})
		break
	}
	st.emitState("connected", "p2p", "")
}

func (st *stub) end(reason string) {
	st.mu.Lock()
	if st.state != "active" {
		st.mu.Unlock()
		return
	}
	switch reason {
	case "revoked", "expired", "denied":
		st.state = reason
	default:
		st.state = "revoked"
	}
	for id, t := range st.pending {
		t.Stop()
		delete(st.pending, id)
	}
	for _, t := range st.timers {
		t.Stop()
	}
	st.mu.Unlock()
	st.emitState("ended", "", reason)
}

// Stop ends the session immediately (owner tapped Stop). Idempotent.
func (s *Session) Stop() {
	if st := s.st(); st != nil {
		st.end("revoked")
	}
}

// NetworkChanged is called from ConnectivityManager callbacks.
func (s *Session) NetworkChanged() {
	st := s.st()
	if st == nil {
		return
	}
	st.mu.Lock()
	active := st.state == "active"
	st.mu.Unlock()
	if active {
		go st.log("network changed (stub: nothing to re-establish)")
	}
}

// ExpiresAtUnixMs returns the session expiry time.
func (s *Session) ExpiresAtUnixMs() int64 {
	st := s.st()
	if st == nil {
		return 0
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.expiresAt.UnixMilli()
}

// State returns "active", "revoked", "expired" or "denied".
func (s *Session) State() string {
	st := s.st()
	if st == nil {
		return ""
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.state
}

// Version identifies the core build.
func Version() string { return "r03-stub" }
