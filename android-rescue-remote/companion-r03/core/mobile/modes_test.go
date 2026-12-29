package mobile

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// Exercise the same JSON boundary as the Android foreground service. Simulated
// credential stores. One phone process per window, a fresh local relay each time.
func TestPersonalMobileWindows(t *testing.T) {
	w := phone.PersonalWindow{Seed: make([]byte, 32), Secret: make([]byte, 16)}
	seed := make([]byte, 32)
	rand.Read(w.Seed)
	rand.Read(w.Secret)
	rand.Read(seed)
	var inv secure.Invite
	for i := 0; i < 2; i++ {
		r := startRelay(t)
		b, _ := json.Marshal(w)
		s, u, _ := newPhone(t, r.URL, `,"p2p":false,"personal_window":`+string(b))
		if i == 0 {
			if !strings.HasPrefix(s.Invite(), "ARRP-") {
				t.Fatal("missing personal prefix")
			}
			var err error
			inv, err = secure.ParseInvite("ARR1-" + s.Invite()[5:])
			if err != nil {
				t.Fatal(err)
			}
		} else if s.Invite() != "" {
			t.Fatal("a trusted window emitted an invite")
		}
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		key, _ := transport.ParseRelayKey(relayproc.TestRelayKey)
		strat := &transport.Strategy{Route: inv.Route(), Phone: inv.PhoneFP, Relay: &transport.RelayConfig{BaseURL: r.URL, Token: transport.TokenSource(key)}}
		c, err := desktop.New(desktop.Config{Invite: inv, PersonalSeed: seed, Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
			conn, result, err := strat.Dial(ctx)
			return conn, desktop.PathInfo{Kind: result.Kind}, err
		}})
		if err != nil {
			t.Fatal(err)
		}
		strat.Me = c.Identity()
		t.Cleanup(c.Close)
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		if err = c.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		if u.requests.Load() != int32(1-i) {
			t.Fatal("wrong prompt count")
		}
		pin := c.Fingerprint()
		w.Pin = pin[:]
		if i == 1 {
			verifyModeFile(t, ctx, c)
		}
		c.Close()
		s.Stop()
		r.Stop()
	}
}

func TestPrivateMobileExchange(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	id, err := secure.NewIdentity("helper", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var owner *ui
	exchange, stop := context.WithTimeout(ctx, 30*time.Second)
	raw, inv, err := transport.RequestDirect(exchange, transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}, id, func(req string) (string, error) {
		s, u, _ := newPhone(t, "", `,"direct_request":"`+req+`"`)
		owner = u
		if s.Invite() != "" {
			return "", errors.New("unexpected invitation")
		}
		if err := s.Start(); err != nil {
			return "", err
		}
		for {
			u.mu.Lock()
			var reply string
			for _, e := range u.events {
				if e["type"] == "direct_reply" {
					reply, _ = e["reply"].(string)
				}
			}
			u.mu.Unlock()
			if reply != "" {
				return reply, nil
			}
			select {
			case <-exchange.Done():
				return "", exchange.Err()
			case <-time.After(20 * time.Millisecond):
			}
		}
	})
	stop()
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
	owner.mu.Lock()
	same := owner.requests.Load() == 1 && c.SAS != "" && c.SAS == owner.sas
	owner.mu.Unlock()
	if !same {
		t.Fatal("approval code mismatch")
	}
	verifyModeFile(t, ctx, c)
}

func verifyModeFile(t *testing.T, ctx context.Context, c *desktop.Client) {
	t.Helper()
	res, err := c.Download(ctx, "DCIM", "Camera/IMG_0001.jpg", t.TempDir())
	if err != nil || !res.Verified {
		t.Fatal("copy failed", err)
	}
}
