package mobile

import (
	"context"
	"fmt"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// dirFS imitates the Java SafFileSource over host directories: same JSON,
// same path rules, and OpenFd hands over a detached descriptor.
type dirFS struct {
	roots map[string]string
	opens atomic.Int32
}

func (d *dirFS) resolve(scope, p string) (string, error) {
	root, ok := d.roots[scope]
	if !ok {
		return "", errors.New("invalid path: unknown scope")
	}
	if p == "" {
		return root, nil
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "\\\x00") {
			return "", errors.New("invalid path")
		}
	}
	return filepath.Join(root, filepath.FromSlash(path.Clean(p))), nil
}

func (d *dirFS) ListJSON(scope, p string) (string, error) {
	dir, err := d.resolve(scope, p)
	if err != nil {
		return "", err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", errors.New("not found")
	}
	var out []jsonEntry
	for _, e := range ents {
		if e.Type()&os.ModeSymlink != 0 {
			continue // SAF never exposes host symlinks
		}
		info, _ := e.Info()
		out = append(out, jsonEntry{Name: e.Name(), Dir: e.IsDir(), Size: info.Size(), Mtime: info.ModTime().UnixMilli()})
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

func (d *dirFS) StatJSON(scope, p string) (string, error) {
	f, err := d.resolve(scope, p)
	if err != nil {
		return "", err
	}
	st, err := os.Lstat(f)
	if err != nil || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("not found")
	}
	b, _ := json.Marshal(jsonEntry{Name: st.Name(), Dir: st.IsDir(), Size: st.Size(), Mtime: st.ModTime().UnixMilli()})
	return string(b), nil
}

func (d *dirFS) OpenFd(scope, p string) (int, error) {
	f, err := d.resolve(scope, p)
	if err != nil {
		return -1, err
	}
	h, err := os.Open(f)
	if err != nil {
		return -1, errors.New("not found")
	}
	defer h.Close()
	fd, err := syscall.Dup(int(h.Fd())) // like ParcelFileDescriptor.detachFd()
	d.opens.Add(1)
	return fd, err
}

type ui struct {
	mu       sync.Mutex
	events   []map[string]any
	sas      string
	deny     bool
	sess     *Session
	requests atomic.Int32
}

func (u *ui) OnApprovalRequest(id int, name, key, sas string) {
	u.requests.Add(1)
	u.mu.Lock()
	u.sas = sas
	u.mu.Unlock()
	go func() {
		time.Sleep(50 * time.Millisecond) // owner reads the code
		if u.deny {
			u.sess.Deny(id)
		} else {
			u.sess.Approve(id)
		}
	}()
}

func (u *ui) OnEvent(js string) {
	var m map[string]any
	_ = json.Unmarshal([]byte(js), &m)
	u.mu.Lock()
	u.events = append(u.events, m)
	u.mu.Unlock()
}

func (u *ui) has(kind, state string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, e := range u.events {
		if e["type"] == kind && (state == "" || e["state"] == state) {
			return true
		}
	}
	return false
}

func startRelay(t *testing.T) *relayproc.Relay {
	t.Helper()
	r, err := relayproc.Start(context.Background(), nil)
	if err != nil {
		t.Skipf("relay unavailable: %v", err)
	}
	t.Cleanup(r.Stop)
	return r
}

func newPhone(t *testing.T, relay string, extra string) (*Session, *ui, map[string]string) {
	t.Helper()
	scopes, err := synth.Phone(filepath.Join(t.TempDir(), "phone"))
	if err != nil {
		t.Fatal(err)
	}
	u := &ui{}
	cfg := `{"scopes":["DCIM","Documents"],"ttl_seconds":600,"relay_url":"` + relay + `","stun":[],"loopback_candidates":true,"demo":true` + extra + `}`
	s, err := NewSession(cfg, &dirFS{roots: scopes}, u)
	if err != nil {
		t.Fatal(err)
	}
	u.sess = s
	t.Cleanup(s.Stop)
	return s, u, scopes
}

func newDesktop(t *testing.T, invite, relay string, p2p bool) *desktop.Client {
	t.Helper()
	inv, err := secure.ParseInvite(invite)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := transport.ParseRelayKey(relayproc.TestRelayKey)
	strat := &transport.Strategy{Route: inv.Route(), Phone: inv.PhoneFP,
		Relay: &transport.RelayConfig{BaseURL: relay, Token: transport.TokenSource(key)}}
	if p2p {
		strat.P2P = &transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	}
	c, err := desktop.New(desktop.Config{Invite: inv, Name: "test-desktop", IdleTimeout: 6 * time.Second, ReconnectWindow: 30 * time.Second,
		Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
			conn, r, err := strat.Dial(ctx)
			return conn, desktop.PathInfo{Kind: r.Kind, Detail: r.Detail}, err
		}})
	if err != nil {
		t.Fatal(err)
	}
	strat.Me = c.Identity()
	t.Cleanup(c.Close)
	return c
}

func TestConfigValidation(t *testing.T) {
	fs := &dirFS{roots: map[string]string{"A": t.TempDir()}}
	bad := []string{
		`{"scopes":[],"ttl_seconds":600}`,
		`{"scopes":["A"],"ttl_seconds":5}`,
		`{"scopes":["A"],"ttl_seconds":99999}`,
		`{"scopes":["A"],"ttl_seconds":600,"relay_url":"ws://relay.example.com"}`,
		`{"scopes":["A"],"ttl_seconds":600,"relay_url":"https://relay.example.com"}`,
		`{"scopes":["../x"],"ttl_seconds":600}`,
		`{"scopes":["A","A"],"ttl_seconds":600}`,
		`{"scopes":["A"],"ttl_seconds":600,"p2p":false}`,
		`{"scopes":["A"],"ttl_seconds":600,"relay_url":"ws://192.168.1.20:8787"}`,
		`{"scopes":["A"],"ttl_seconds":600,"relay_url":"ws://8.8.8.8:8787","allow_lan_ws":true}`,
	}
	for _, c := range bad {
		if _, err := NewSession(c, fs, &ui{}); err == nil {
			t.Errorf("accepted %s", c)
		}
	}
	if _, err := NewSession(`{"scopes":["A"],"ttl_seconds":600,"relay_url":"ws://192.168.1.20:8787","allow_lan_ws":true}`, fs, &ui{}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSession(`{"scopes":["A"],"ttl_seconds":600,"relay_url":"wss://r.example.workers.dev","unknown":1}`, fs, &ui{}); err != nil {
		t.Fatal(err)
	}
}

// Full mobile API path: SAF-style source, approval via request IDs, both
// paths, verification, network change and owner Stop.
func TestMobileSessionEndToEnd(t *testing.T) {
	r := startRelay(t)
	for _, p2p := range []bool{true, false} {
		s, u, scopes := newPhone(t, r.URL, "")
		if s.ExpiresAtUnixMs() <= time.Now().UnixMilli() {
			t.Fatal("expiry not set")
		}
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		c := newDesktop(t, s.Invite(), r.URL, p2p)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		if err := c.Connect(ctx); err != nil {
			t.Fatalf("p2p=%v connect: %v", p2p, err)
		}
		u.mu.Lock()
		sas := u.sas
		u.mu.Unlock()
		if sas == "" || sas != c.SAS {
			t.Fatalf("SAS mismatch phone %q desktop %q", sas, c.SAS)
		}
		want := "relay"
		if p2p {
			want = "p2p"
		}
		if c.Path.Kind != want {
			t.Fatalf("path %s want %s", c.Path.Kind, want)
		}
		ls, err := c.List(ctx, "DCIM", "Camera")
		if err != nil || len(ls.Entries) != 3 {
			t.Fatalf("list %v %+v", err, ls)
		}
		// Symlink escape is invisible and unreachable through SAF semantics.
		if err := c.Raw(ctx, transportReq("Documents", "escape-link.db")); err == nil {
			t.Fatal("symlink escape served")
		}
		// Network change mid-transfer: connections drop and the copy resumes.
		go func() {
			for s.agent.Stats.BytesServed.Load() < 2<<20 {
				time.Sleep(2 * time.Millisecond)
			}
			s.NetworkChanged()
		}()
		res, err := c.Download(ctx, "DCIM", "Camera/VID_0001.mp4", t.TempDir())
		wantSHA, _ := synth.SHA256File(filepath.Join(scopes["DCIM"], "Camera", "VID_0001.mp4"))
		if err != nil || res.SHA256 != wantSHA || res.Reconnects < 1 || res.ResumedFrom[len(res.ResumedFrom)-1] == 0 {
			t.Fatalf("p2p=%v download after network change: %v %+v", p2p, err, res)
		}
		t.Logf("p2p=%v: path %s (%s), network change resumed from %d after %v", p2p, c.Path.Kind, c.Path.Detail, res.ResumedFrom[len(res.ResumedFrom)-1], res.ReconnectTimes)
		// Parallel lanes (direct path only): 8 burst photos, no extra prompt.
		var items []desktop.Item
		for i := 1; i <= 8; i++ {
			items = append(items, desktop.Item{Scope: "DCIM", Path: fmt.Sprintf("Burst/BURST_%04d.jpg", i)})
		}
		lanesUsed := map[int]bool{}
		for _, x := range c.DownloadMany(ctx, items, t.TempDir(), 4) {
			want, _ := synth.SHA256File(filepath.Join(scopes["DCIM"], filepath.FromSlash(x.Item.Path)))
			if x.Err != "" || x.Result.SHA256 != want {
				t.Fatalf("p2p=%v lanes: %+v", p2p, x)
			}
			lanesUsed[x.Lane] = true
		}
		if p2p && len(lanesUsed) < 2 {
			t.Fatalf("expected several lanes on the direct path, used %v", lanesUsed)
		}
		if !p2p && len(lanesUsed) != 1 {
			t.Fatalf("relay path must use one lane, used %v", lanesUsed)
		}
		if u.requests.Load() != 1 {
			t.Fatalf("owner prompted %d times", u.requests.Load())
		}
		s.Stop()
		deadline := time.Now().Add(3 * time.Second)
		for !u.has("state", "ended") && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if !u.has("state", "ended") || s.State() != "revoked" {
			t.Fatalf("stop: state %s", s.State())
		}
		if _, err := c.List(ctx, "DCIM", ""); err == nil {
			t.Fatal("listing after Stop succeeded")
		}
		cancel()
	}
}

func TestMobileDenial(t *testing.T) {
	r := startRelay(t)
	s, u, _ := newPhone(t, r.URL, "")
	u.deny = true
	_ = s.Start()
	c := newDesktop(t, s.Invite(), r.URL, false)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err == nil {
		t.Fatal("denied desktop connected")
	}
	deadline := time.Now().Add(3 * time.Second)
	for s.State() != "denied" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s.State() != "denied" {
		t.Fatalf("state %s", s.State())
	}
}

func transportReq(scope, p string) proto.Request { return proto.Request{Op: "get", Scope: scope, Path: p} }
