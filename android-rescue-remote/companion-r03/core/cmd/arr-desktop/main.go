// arr-desktop is the helper's endpoint: it takes the owner's invite, connects
// (direct P2P preferred, relay fallback), waits for the owner's approval and
// downloads files with resume, SHA-256 verification and no-clobber saving.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/procstat"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

// interrupter closes the first connection once after n bytes were read,
// modelling a path drop at a chosen point of a large transfer.
type interrupter struct {
	net.Conn
	mu   *sync.Mutex
	left *int64
}

func (c interrupter) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.mu.Lock()
	defer c.mu.Unlock()
	if *c.left > 0 {
		*c.left -= int64(n)
		if *c.left <= 0 {
			*c.left = -1
			_ = c.Conn.Close()
			return n, errors.New("simulated path interruption")
		}
	}
	return n, err
}

// channelInterrupter keeps the secure.Channel of direct-path connections.
type channelInterrupter struct {
	interrupter
	ch secure.Channel
}

func (c channelInterrupter) PeerFingerprint() secure.Fingerprint { return c.ch.PeerFingerprint() }
func (c channelInterrupter) ExportKeyingMaterial(l string, x []byte, n int) ([]byte, error) {
	return c.ch.ExportKeyingMaterial(l, x, n)
}

// OpenLane keeps parallel lanes available through the test interrupter.
func (c channelInterrupter) OpenLane(ctx context.Context) (net.Conn, error) {
	lo, ok := c.interrupter.Conn.(interface {
		OpenLane(context.Context) (net.Conn, error)
	})
	if !ok {
		return nil, errors.New("no lanes on this path")
	}
	return lo.OpenLane(ctx)
}

func main() {
	var gets, stuns multi
	inviteStr := flag.String("invite", "", "invite string from the phone owner")
	inviteFile := flag.String("invite-file", "", "read the invite from a file")
	relayOverride := flag.String("relay", "", "override the relay URL from the invite (e.g. a test proxy)")
	p2p := flag.Bool("p2p", true, "try the direct WebRTC path")
	useRelay := flag.Bool("use-relay", true, "allow the relay data path")
	loop := flag.Bool("loopback", false, "loopback ICE candidates only (single-host demo)")
	flag.Var(&stuns, "stun", "STUN server URL (repeatable)")
	out := flag.String("out", "recovered", "destination folder")
	flag.Var(&gets, "get", "scope:path to download (repeatable)")
	list := flag.String("list", "", "scope:path to list")
	interruptAt := flag.Int64("interrupt-at", 0, "test: drop the first connection after this many bytes")
	window := flag.Duration("reconnect-window", 60*time.Second, "give up after this long without a path")
	relayKeyFile := flag.String("relay-key-file", "", "file with the relay operator's base64url RELAY_KEY (mints admission tokens); or set ARR_RELAY_KEY")
	lanes := flag.Int("lanes", 4, "parallel QUIC lanes for multi-file recovery on the direct path (1 on the relay)")
	relayToken := flag.String("relay-token", "", "pre-minted relay admission token (alternative to --relay-key-file)")
	waitBefore := flag.Duration("wait-before", 0, "test: after approval stay connected (keepalive pings) this long before listing or downloading, e.g. with the phone screen off")
	flag.Parse()

	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05.000 ")+f+"\n", a...) }
	s := *inviteStr
	if *inviteFile != "" {
		b, err := os.ReadFile(*inviteFile)
		must(err)
		s = string(b)
	}
	inv, err := secure.ParseInvite(s)
	must(err)
	relayURL := inv.Relay
	if *relayOverride != "" {
		relayURL = *relayOverride
	}
	strat := &transport.Strategy{Route: inv.Route(), Logf: logf, Phone: inv.PhoneFP}
	if *p2p {
		if len(stuns) == 0 && !*loop {
			stuns = []string{"stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"}
		}
		strat.P2P = &transport.DirectConfig{STUN: stuns}
		if *loop {
			strat.P2P.IncludeLoopback, strat.P2P.Interfaces = true, []string{"lo"}
		}
	}
	var tokens func(string) string
	switch {
	case *relayToken != "":
		t := *relayToken
		tokens = func(string) string { return t }
	case *relayKeyFile != "" || os.Getenv("ARR_RELAY_KEY") != "":
		k := os.Getenv("ARR_RELAY_KEY")
		if *relayKeyFile != "" {
			b, err := os.ReadFile(*relayKeyFile)
			must(err)
			k = strings.TrimSpace(string(b))
		}
		key, err := transport.ParseRelayKey(k)
		must(err)
		tokens = transport.TokenSource(key)
	}
	if relayURL != "" {
		rc := &transport.RelayConfig{BaseURL: relayURL, Token: tokens}
		if *useRelay {
			strat.Relay = rc
		} else if strat.P2P != nil {
			strat.Signal = func(c context.Context) (transport.Signaler, error) {
				return transport.DialSignal(c, *rc, inv.Route(), "desktop", true)
			}
		}
	}
	var imu sync.Mutex
	left := *interruptAt
	var dials []transport.DialResult
	client, err := desktop.New(desktop.Config{Invite: inv, Name: hostname(), Logf: logf, ReconnectWindow: *window,
		OnSAS: func(sas string) {
			// The owner must see this same code on the phone before tapping Allow.
			fmt.Fprintf(os.Stderr, "\n==================================================\n"+
				"  CODE FOR THE PHONE OWNER:  %s\n"+
				"  Read it to the owner. Allow only if the phone\n"+
				"  shows exactly the same code.\n"+
				"==================================================\n\n", sas)
		},
		Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
			c, r, err := strat.Dial(ctx)
			dials = append(dials, r)
			if err != nil {
				return nil, desktop.PathInfo{}, err
			}
			if left > 0 {
				ic := interrupter{c, &imu, &left}
				if ch, ok := c.(secure.Channel); ok {
					c = channelInterrupter{ic, ch}
				} else {
					c = ic
				}
			}
			return c, desktop.PathInfo{Kind: r.Kind, Detail: r.Detail}, nil
		}})
	must(err)
	strat.Me = client.Identity()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if strat.Relay != nil {
		strat.Control = strat.Relay
	} else if relayURL != "" {
		strat.Control = &transport.RelayConfig{BaseURL: relayURL, Token: tokens}
	}
	go strat.Watch(ctx, client.Drop) // phone network-change notices
	t0 := time.Now()
	logf("desktop: key %s; waiting for the phone owner to approve", client.Fingerprint().Short())
	must(client.Connect(ctx))
	connectMs := time.Since(t0).Milliseconds()
	report := map[string]any{"event": "result", "connect_ms": connectMs, "path": client.Path, "sas": client.SAS, "scopes": client.Scopes}
	var rtts []float64
	for i := 0; i < 5; i++ {
		if d, err := client.Ping(ctx); err == nil {
			rtts = append(rtts, float64(d.Microseconds())/1000)
		}
	}
	report["rtt_ms"] = rtts
	if *waitBefore > 0 {
		logf("desktop: approved; staying connected for %s before transferring", *waitBefore)
		select {
		case <-time.After(*waitBefore):
		case <-ctx.Done():
		}
		report["waited_s"] = waitBefore.Seconds()
	}
	if *list != "" {
		sc, p, _ := strings.Cut(*list, ":")
		ls, err := client.List(ctx, sc, p)
		must(err)
		report["list"] = ls
	}
	var results []any
	ok := true
	var items []desktop.Item
	for _, g := range gets {
		sc, p, _ := strings.Cut(g, ":")
		items = append(items, desktop.Item{Scope: sc, Path: p})
	}
	if max := transport.MaxExtraLanes + 1; *lanes > max {
		logf("desktop: --lanes %d reduced to %d (the phone serves at most %d)", *lanes, max, max)
		*lanes = max
	}
	for _, x := range client.DownloadMany(ctx, items, *out, *lanes) {
		r := x.Result
		if x.Err != "" {
			ok = false
		}
		rate := 0.0
		if r.Elapsed > 0 {
			rate = float64(r.Size) / (1 << 20) / r.Elapsed.Seconds()
		}
		results = append(results, map[string]any{"get": x.Item.Scope + ":" + x.Item.Path, "result": r, "error": x.Err, "mib_per_s": rate, "lane": x.Lane})
	}
	report["downloads"] = results
	report["dials"] = dials
	report["paths_used"] = client.PathsUsed()
	report["peak_rss_mib"] = procstat.SelfPeakMiB()
	report["ok"] = ok
	client.Close()
	b, _ := json.Marshal(report)
	fmt.Println(string(b))
	if !ok {
		os.Exit(2)
	}
}

func hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "desktop"
	}
	return "helper@" + h
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "arr-desktop:", err)
		os.Exit(1)
	}
}
