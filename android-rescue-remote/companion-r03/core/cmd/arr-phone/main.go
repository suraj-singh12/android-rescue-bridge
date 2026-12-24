// arr-phone is the simulated Android endpoint. It serves owner-selected
// folders read-only for one time-limited session and prints the invite the
// owner shares with the helper. It runs the same Go core as the Android
// Companion on host directories (synthetic data), for tests and demos.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/procstat"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func main() {
	var scopes, stuns multi
	relay := flag.String("relay", "", "rendezvous relay base URL (ws://... or wss://...); empty disables relay")
	flag.Var(&scopes, "scope", "owner-selected folder as Name=/path (repeatable)")
	syn := flag.String("synthetic", "", "create synthetic phone storage under this directory and serve it")
	big := flag.Int64("big-file-mib", 0, "with --synthetic: add Bench/big.bin of this many MiB")
	ttl := flag.Duration("ttl", 30*time.Minute, "session lifetime")
	approve := flag.String("approve", "prompt", "prompt (owner answers on stdin) or auto (synthetic tests only)")
	p2p := flag.Bool("p2p", true, "enable direct WebRTC path")
	loop := flag.Bool("loopback", false, "use loopback ICE candidates only (single-host demo)")
	flag.Var(&stuns, "stun", "STUN server URL (repeatable), e.g. stun:stun.cloudflare.com:3478")
	inviteFile := flag.String("invite-file", "", "also write the invite to this file (0600)")
	revokeAfter := flag.Duration("revoke-after", 0, "demo: revoke the session after this duration")
	linger := flag.Duration("linger", 10*time.Second, "after revocation/expiry keep answering reconnects with an authenticated 'revoked'/'expired' notice")
	flag.Parse()

	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05.000 ")+f+"\n", a...) }
	sc := map[string]string{}
	if *syn != "" {
		s, err := synth.Phone(*syn)
		must(err)
		sc = s
		if *big > 0 {
			p := filepath.Join(*syn, "Bench", "big.bin")
			if st, err := os.Stat(p); err != nil || st.Size() != *big<<20 {
				_ = os.Remove(p)
				_, err := synth.WriteFile(p, *big<<20, 4242)
				must(err)
			}
			sc["Bench"] = filepath.Join(*syn, "Bench")
		}
	}
	for _, s := range scopes {
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			must(fmt.Errorf("bad --scope %q", s))
		}
		sc[k] = v
	}
	if *approve == "auto" && *syn == "" {
		must(fmt.Errorf("--approve=auto is only allowed with --synthetic data"))
	}
	stdin := bufio.NewReader(os.Stdin)
	approver := func(ctx context.Context, r phone.ApprovalRequest) bool {
		if *approve == "auto" {
			logf("phone: auto-approved %q key %s SAS %s (synthetic test mode)", r.DesktopName, r.DesktopKey, r.SAS)
			return true
		}
		fmt.Fprintf(os.Stderr, "\n=== Allow %q to read %v until %s? ===\n    desktop key %s   code %s\n    Confirm the code with the helper, then type y and Enter: ",
			r.DesktopName, r.Scopes, r.ExpiresAt.Format(time.Kitchen), r.DesktopKey, r.SAS)
		ans := make(chan string, 1)
		go func() { s, _ := stdin.ReadString('\n'); ans <- strings.TrimSpace(s) }()
		select {
		case a := <-ans:
			return strings.EqualFold(a, "y") || strings.EqualFold(a, "yes")
		case <-ctx.Done():
			return false
		}
	}
	agent, err := phone.New(phone.Config{Scopes: sc, TTL: *ttl, Relay: *relay, Approver: approver, Logf: logf})
	must(err)
	inv := agent.Invite()
	code := inv.Encode()
	if *inviteFile != "" {
		must(os.WriteFile(*inviteFile, []byte(code+"\n"), 0o600))
	}
	out, _ := json.Marshal(map[string]any{"event": "invite", "invite": code, "expires": inv.Expires, "scopes": keys(sc), "phone_key": inv.PhoneFP.Short()})
	fmt.Println(string(out))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	var p2pCfg *transport.DirectConfig
	if *p2p {
		p2pCfg = &transport.DirectConfig{STUN: stuns}
		if *loop {
			p2pCfg.IncludeLoopback, p2pCfg.Interfaces = true, []string{"lo"}
		}
	}
	var relayCfg *transport.RelayConfig
	if *relay != "" {
		relayCfg = &transport.RelayConfig{BaseURL: *relay}
	}
	lst := &transport.PhoneListener{Route: inv.Route(), P2P: p2pCfg, Relay: relayCfg, Logf: logf, Me: agent.Identity(),
		Serve: func(ctx context.Context, c net.Conn, kind, detail string) {
			logf("phone: connection via %s (%s)", kind, detail)
			if err := agent.ServeConn(ctx, c); err != nil {
				logf("phone: connection ended: %v", err)
			}
		}}
	go lst.Run(ctx)
	if sig := stopSignals(); len(sig) > 0 {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, sig...)
		go func() {
			<-stop
			logf("phone: owner tapped Stop sharing (signal)")
			agent.Revoke()
		}()
	}
	if *revokeAfter > 0 {
		time.AfterFunc(*revokeAfter, func() { logf("phone: owner tapped Stop sharing"); agent.Revoke() })
	}
	select {
	case <-ctx.Done():
		agent.Revoke()
	case <-agent.Done():
		// The in-band close notice can be stuck behind flow control on a
		// slow path. Stay reachable briefly so a reconnecting desktop gets
		// an authenticated refusal instead of retrying until it gives up.
		logf("phone: session %s; answering reconnects for %s", agent.State(), *linger)
		select {
		case <-time.After(*linger):
		case <-ctx.Done():
		}
	}
	out, _ = json.Marshal(map[string]any{"event": "stopped", "state": agent.State(), "bytes_served": agent.Stats.BytesServed.Load(),
		"connections": agent.Stats.Connections.Load(), "prompts": agent.Stats.Prompts.Load(), "peak_rss_mib": procstat.SelfPeakMiB()})
	fmt.Println(string(out))
}

func keys(m map[string]string) []string {
	var k []string
	for n := range m {
		k = append(k, n)
	}
	return k
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "arr-phone:", err)
		os.Exit(1)
	}
}
