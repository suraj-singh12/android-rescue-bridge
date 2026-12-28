// Security and integrity tests for the end-to-end session, independent of
// the network path (in-memory pipes). Network-path tests live in cmd/arr-qualify.
package e2e

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

type env struct {
	agent  *phone.Agent
	scopes map[string]string
	dest   string
	root   string
}

// tcpPair returns a connected loopback TCP pair (buffered, unlike net.Pipe).
func tcpPair() (net.Conn, net.Conn, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	defer ln.Close()
	ch := make(chan net.Conn, 1)
	go func() { c, _ := ln.Accept(); ch <- c }()
	c1, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		return nil, nil, err
	}
	return c1, <-ch, nil
}

func newEnv(t *testing.T, approve bool, ttl time.Duration) *env {
	t.Helper()
	root := t.TempDir()
	scopes, err := synth.Phone(filepath.Join(root, "phone"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := phone.New(phone.Config{
		Scopes:   scopes,
		TTL:      ttl,
		Approver: func(ctx context.Context, r phone.ApprovalRequest) bool { return approve },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Revoke)
	return &env{agent: a, scopes: scopes, dest: filepath.Join(root, "desktop"), root: root}
}

func (e *env) dialer(wrap func(net.Conn) net.Conn) desktop.Dialer {
	return func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
		c1, c2, err := tcpPair()
		if err != nil {
			return nil, desktop.PathInfo{}, err
		}
		go e.agent.ServeConn(context.Background(), c2)
		if wrap != nil {
			return wrap(c1), desktop.PathInfo{Kind: "pipe"}, nil
		}
		return c1, desktop.PathInfo{Kind: "pipe"}, nil
	}
}

func (e *env) client(t *testing.T, inv secure.Invite, wrap func(net.Conn) net.Conn) *desktop.Client {
	t.Helper()
	c, err := desktop.New(desktop.Config{Invite: inv, Name: "helper-laptop", Dial: e.dialer(wrap),
		IdleTimeout: 3 * time.Second, ReconnectWindow: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func protoCode(err error) string {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func TestApprovedDownloadVerifiedAndNoClobber(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	c := e.client(t, e.agent.Invite(), nil)
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	want, _ := synth.SHA256File(filepath.Join(e.scopes["DCIM"], "Camera", "IMG_0001.jpg"))
	r1, err := c.Download(ctx, "DCIM", "Camera/IMG_0001.jpg", e.dest)
	if err != nil || !r1.Verified || r1.SHA256 != want {
		t.Fatalf("download: %v %+v", err, r1)
	}
	// Plant a different file where the second copy would go.
	planted := filepath.Join(e.dest, "DCIM", "Camera", "IMG_0001 (1).jpg")
	if err := os.WriteFile(planted, []byte("existing user file"), 0o600); err != nil {
		t.Fatal(err)
	}
	r2, err := c.Download(ctx, "DCIM", "Camera/IMG_0001.jpg", e.dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(r2.SavedAs, "IMG_0001 (2).jpg") {
		t.Fatalf("no-clobber name: %s", r2.SavedAs)
	}
	if b, _ := os.ReadFile(planted); string(b) != "existing user file" {
		t.Fatal("existing file was modified")
	}
	if got, _ := synth.SHA256File(r1.SavedAs); got != want {
		t.Fatal("first copy changed")
	}
	if e.agent.Stats.Prompts.Load() != 1 {
		t.Fatalf("prompts = %d", e.agent.Stats.Prompts.Load())
	}
	// Zero-length file.
	if r, err := c.Download(ctx, "Documents", "empty.bin", e.dest); err != nil || r.Size != 0 || !r.Verified {
		t.Fatalf("empty file: %v %+v", err, r)
	}
}

func TestOwnerDenialEndsSession(t *testing.T) {
	e := newEnv(t, false, time.Minute)
	c := e.client(t, e.agent.Invite(), nil)
	err := c.Connect(context.Background())
	if protoCode(err) != proto.ErrDenied {
		t.Fatalf("want denied, got %v", err)
	}
	if e.agent.State() != phone.StateDenied {
		t.Fatal("session should end after denial")
	}
	c2 := e.client(t, e.agent.Invite(), nil)
	if err := c2.Connect(context.Background()); err == nil {
		t.Fatal("connection after denial accepted")
	}
}

func TestWrongSecretRejectedWithoutPrompt(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	inv := e.agent.Invite()
	inv.Secret[0] ^= 0xff
	for i := 0; i < 5; i++ {
		c := e.client(t, inv, nil)
		if err := c.Connect(context.Background()); protoCode(err) != proto.ErrBadSecret && i < 4 {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if e.agent.Stats.Prompts.Load() != 0 {
		t.Fatal("owner was prompted for an unauthenticated desktop")
	}
	if e.agent.State() != phone.StateRevoked {
		t.Fatal("brute-force guard did not end the session")
	}
}

func TestImpostorPhoneRejectedByPin(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	impostor := newEnv(t, true, time.Minute)
	inv := e.agent.Invite()
	// Desktop holds the real invite, but the path delivers the impostor.
	c, _ := desktop.New(desktop.Config{Invite: inv, Dial: impostor.dialer(nil), IdleTimeout: 2 * time.Second})
	defer c.Close()
	err := c.Connect(context.Background())
	if err == nil || !strings.Contains(err.Error(), secure.ErrPinMismatch.Error()) {
		t.Fatalf("want pin mismatch, got %v", err)
	}
	if impostor.agent.Stats.Prompts.Load() != 0 {
		t.Fatal("impostor obtained an approval prompt")
	}
}

func TestSessionBoundToApprovedDesktop(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	a := e.client(t, e.agent.Invite(), nil)
	if err := a.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	b := e.client(t, e.agent.Invite(), nil) // same invite, different desktop key
	if err := b.Connect(context.Background()); err == nil {
		t.Fatal("second desktop accepted")
	}
	if e.agent.Stats.Prompts.Load() != 1 || e.agent.Stats.RejectedKeys.Load() < 1 {
		t.Fatalf("prompts=%d rejected=%d", e.agent.Stats.Prompts.Load(), e.agent.Stats.RejectedKeys.Load())
	}
}

func TestScopeConfinementAndReadOnly(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	c := e.client(t, e.agent.Invite(), nil)
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	cases := []proto.Request{
		{Op: "list", Scope: "DCIM", Path: "../"},
		{Op: "list", Scope: "DCIM", Path: "/etc"},
		{Op: "list", Scope: "Android-data-private", Path: ""},
		{Op: "get", Scope: "Documents", Path: "../Android-data-private/secret.db"},
		{Op: "get", Scope: "Documents", Path: "escape-link.db"}, // symlink pointing outside scope
		{Op: "get", Scope: "DCIM", Path: "Camera/../../Documents/notes.txt"},
	}
	for _, r := range cases {
		err := c.Raw(ctx, r)
		code := protoCode(err)
		if code != proto.ErrScope && code != proto.ErrNotFound {
			t.Fatalf("%+v: want scope/not_found, got %v", r, err)
		}
	}
	for _, op := range []string{"write", "delete", "shell", "exec", "adb", "install", "chmod"} {
		if code := protoCode(c.Raw(ctx, proto.Request{Op: op, Scope: "DCIM", Path: "x"})); code != proto.ErrUnsupported {
			t.Fatalf("op %s: want unsupported, got %q", op, code)
		}
	}
	// R0.10 defines a closed set of change operations; a session without
	// the owner's approval for changes refuses every one of them.
	for op := range proto.WriteOps {
		if code := protoCode(c.Raw(ctx, proto.Request{Op: op, Scope: "DCIM", Path: "x", Name: "y"})); code != proto.ErrReadOnly {
			t.Fatalf("op %s: want read_only, got %q", op, code)
		}
	}
	if ls, err := c.List(ctx, "DCIM", "Camera"); err != nil || len(ls.Entries) != 3 {
		t.Fatalf("list: %v %+v", err, ls)
	}
	if e.agent.Stats.BytesServed.Load() != 0 {
		t.Fatal("bytes served for refused requests")
	}
}

// throttle slows the desktop's reads so a transfer is in flight long enough.
type throttle struct {
	net.Conn
	per time.Duration
}

func (t throttle) Read(b []byte) (int, error) {
	time.Sleep(t.per)
	if len(b) > 32<<10 {
		b = b[:32<<10]
	}
	return t.Conn.Read(b)
}

func TestRevocationIsImmediate(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	c := e.client(t, e.agent.Invite(), func(n net.Conn) net.Conn { return throttle{n, 2 * time.Millisecond} })
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	var revokedAt atomic.Int64
	go func() {
		for e.agent.Stats.BytesServed.Load() < 1<<20 {
			time.Sleep(time.Millisecond)
		}
		revokedAt.Store(time.Now().UnixNano())
		e.agent.Revoke()
	}()
	_, err := c.Download(ctx, "DCIM", "Camera/VID_0001.mp4", e.dest)
	lat := time.Duration(time.Now().UnixNano() - revokedAt.Load())
	if protoCode(err) != proto.ErrRevoked {
		t.Fatalf("want revoked, got %v", err)
	}
	t.Logf("revocation observed by desktop after %s", lat)
	if lat > time.Second {
		t.Fatalf("revocation too slow: %s", lat)
	}
	if _, err := os.Stat(filepath.Join(e.dest, "DCIM", "Camera", "VID_0001.mp4")); err == nil {
		t.Fatal("partial file was published")
	}
}

func TestExpiryClosesSession(t *testing.T) {
	e := newEnv(t, true, 1500*time.Millisecond)
	c := e.client(t, e.agent.Invite(), nil)
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	if e.agent.State() != phone.StateExpired {
		t.Fatal("not expired")
	}
	c2 := e.client(t, e.agent.Invite(), nil)
	if err := c2.Connect(ctx); err == nil {
		t.Fatal("connection accepted after expiry")
	}
}

// killer breaks the connection once after n bytes.
type killer struct {
	net.Conn
	n    *atomic.Int64
	at   int64
	done *atomic.Bool
}

func (k killer) Read(b []byte) (int, error) {
	n, err := k.Conn.Read(b)
	if !k.done.Load() && k.n.Add(int64(n)) > k.at {
		k.done.Store(true)
		k.Conn.Close()
		return n, errors.New("simulated path loss")
	}
	return n, err
}

func TestResumeAfterPathLossWithoutReprompt(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	var cnt atomic.Int64
	var done atomic.Bool
	c := e.client(t, e.agent.Invite(), func(n net.Conn) net.Conn { return killer{n, &cnt, 3 << 20, &done} })
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	want, _ := synth.SHA256File(filepath.Join(e.scopes["DCIM"], "Camera", "VID_0001.mp4"))
	r, err := c.Download(ctx, "DCIM", "Camera/VID_0001.mp4", e.dest)
	if err != nil || r.SHA256 != want || r.Reconnects != 1 || len(r.ResumedFrom) != 2 || r.ResumedFrom[1] == 0 {
		t.Fatalf("resume: %v %+v", err, r)
	}
	if e.agent.Stats.Prompts.Load() != 1 {
		t.Fatal("owner re-prompted on reconnect")
	}
	t.Logf("resumed from offset %d after %v", r.ResumedFrom[1], r.ReconnectTimes)
}

// tamper flips one byte of the phone->desktop stream once.
type tamper struct {
	net.Conn
	n    *atomic.Int64
	done *atomic.Bool
}

func (t tamper) Read(b []byte) (int, error) {
	n, err := t.Conn.Read(b)
	if n > 0 && !t.done.Load() && t.n.Add(int64(n)) > 1<<20 {
		t.done.Store(true)
		b[n/2] ^= 0x01
	}
	return n, err
}

func TestTamperingDetectedAndRecovered(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	var cnt atomic.Int64
	var done atomic.Bool
	c := e.client(t, e.agent.Invite(), func(n net.Conn) net.Conn { return tamper{n, &cnt, &done} })
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	want, _ := synth.SHA256File(filepath.Join(e.scopes["DCIM"], "Camera", "VID_0001.mp4"))
	r, err := c.Download(ctx, "DCIM", "Camera/VID_0001.mp4", e.dest)
	if err != nil || r.SHA256 != want || r.Reconnects != 1 {
		t.Fatalf("tamper: %v %+v", err, r)
	}
}

func TestSourceChangeDuringResumeRestarts(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	var cnt atomic.Int64
	var done atomic.Bool
	src := filepath.Join(e.scopes["DCIM"], "Camera", "VID_0001.mp4")
	base := e.dialer(func(n net.Conn) net.Conn { return killer{n, &cnt, 2 << 20, &done} })
	dials := 0
	dial := func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
		dials++
		if dials == 2 {
			// The owner's phone changes the file while the path is down.
			tmp := src + ".new"
			if _, err := synth.WriteFile(tmp, 5<<20, 99); err != nil {
				return nil, desktop.PathInfo{}, err
			}
			if err := os.Rename(tmp, src); err != nil {
				return nil, desktop.PathInfo{}, err
			}
		}
		return base(ctx)
	}
	c, _ := desktop.New(desktop.Config{Invite: e.agent.Invite(), Dial: dial, IdleTimeout: 3 * time.Second})
	defer c.Close()
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := c.Download(ctx, "DCIM", "Camera/VID_0001.mp4", e.dest)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := synth.SHA256File(src)
	if r.SHA256 != want || r.Size != 5<<20 || r.ResumedFrom[len(r.ResumedFrom)-1] != 0 {
		t.Fatalf("restart after source change: %+v", r)
	}
}

func TestInviteRoundTrip(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	inv := e.agent.Invite()
	inv.Relay = "wss://relay.example.workers.dev"
	got, err := secure.ParseInvite(inv.Encode())
	if err != nil || got.PhoneFP != inv.PhoneFP || got.Secret != inv.Secret || got.Relay != inv.Relay {
		t.Fatalf("invite: %v", err)
	}
	if got.Route() == "" || strings.Contains(inv.Encode(), got.Route()) {
		t.Fatal("route must be derived, not embedded")
	}
	if _, err := secure.ParseInvite("ARR1-" + strings.Repeat("A", 20)); err == nil {
		t.Fatal("malformed invite accepted")
	}
}
