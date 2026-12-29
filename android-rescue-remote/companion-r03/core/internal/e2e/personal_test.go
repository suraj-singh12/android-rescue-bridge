package e2e

import (
	"context"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

func randomBytes(n int) []byte { b := make([]byte, n); rand.Read(b); return b }

func TestPersonalRestartAndRevocation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	w := &phone.PersonalWindow{Seed: randomBytes(32), Secret: randomBytes(16)}
	seed := randomBytes(32)
	start := func() *env {
		a, err := phone.New(phone.Config{Window: w, Scopes: map[string]string{"Docs": root}, Approver: func(ctx context.Context, r phone.ApprovalRequest) bool {
			return w.Pin == nil && len(r.DesktopKey) == 64
		}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(a.Revoke)
		return &env{agent: a}
	}
	e := start()
	inv := e.agent.Invite()
	connect := func(key []byte, want bool) *desktop.Client {
		c, err := desktop.New(desktop.Config{Invite: inv, PersonalSeed: key, Dial: e.dialer(nil)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		if err = c.Connect(t.Context()); (err == nil) != want {
			t.Fatalf("want access %v, got %v", want, err)
		}
		return c
	}
	connect(nil, false)
	c := connect(seed, true)
	fp := c.Fingerprint()
	e.agent.Revoke()
	w.Pin = fp[:]
	e = start()
	connect(randomBytes(32), false)
	c = connect(seed, true)
	if r, err := c.Download(t.Context(), "Docs", "a", t.TempDir()); err != nil || !r.Verified || e.agent.Stats.Prompts.Load() != 0 {
		t.Fatal("trusted read", err)
	}
	e.agent.Revoke()
	if _, err := c.List(t.Context(), "Docs", ""); err == nil {
		t.Fatal("revoked")
	}
	w.Seed = randomBytes(32)
	e = start()
	connect(seed, false)
}

func TestPrivateExchange(t *testing.T) {
	cfg := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	privateExchange(t, cfg, cfg)
}
func TestPrivateExchangeNAT(t *testing.T) {
	sim, err := netsim.New(netsim.PortRestricted, netsim.PortRestricted, netsim.Impair{OneWayDelay: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	privateExchange(t, transport.DirectConfig{Net: sim.Phone, STUN: []string{sim.STUNURL}}, transport.DirectConfig{Net: sim.Desktop, STUN: []string{sim.STUNURL}})
}
func privateExchange(t *testing.T, phoneCfg, cfg transport.DirectConfig) {
	e := newEnv(t, true, time.Minute)
	id, err := secure.NewIdentity("helper", time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	raw, inv, err := transport.RequestDirect(ctx, cfg, id, func(request string) (string, error) {
		answers := make(chan string, 1)
		fail := make(chan error, 1)
		go func() {
			c, err := transport.ReplyDirect(ctx, phoneCfg, e.agent.Identity(), e.agent.Invite(), request, func(ans string) { answers <- ans })
			if err != nil {
				fail <- err
				return
			}
			e.agent.ServeConn(ctx, c)
		}()
		select {
		case a := <-answers:
			time.Sleep(time.Second)
			return a, nil
		case err := <-fail:
			return "", err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := desktop.New(desktop.Config{Invite: inv, AssistedIdentity: id, Dial: func(context.Context) (net.Conn, desktop.PathInfo, error) {
		return raw, desktop.PathInfo{Kind: "p2p"}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err = c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := c.Download(ctx, "DCIM", "Camera/IMG_0001.jpg", t.TempDir())
	if err != nil || !res.Verified {
		t.Fatal("direct", err)
	}
}

func TestDestinationEscape(t *testing.T) {
	e := newEnv(t, true, time.Minute)
	c := e.client(t, e.agent.Invite(), nil)
	if err := c.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	dest := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dest, "DCIM")); err != nil {
		t.Skip(err)
	}
	if _, err := c.Download(t.Context(), "DCIM", "Camera/IMG_0001.jpg", dest); err == nil {
		t.Fatal("escaped")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("outside write")
	}
}
