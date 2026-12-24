package main

import (
	"context"
	"fmt"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/harness"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/netem"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/netsim"
)

// expectP2P is the theoretical expectation for standard ICE with STUN only
// (no port prediction): P2P works unless both sides use endpoint-dependent
// mapping, or one side has APDM while the other filters by port, or UDP is
// blocked anywhere.
func expectP2P(ph, dk netsim.NAT) bool {
	if ph == netsim.UDPBlocked || dk == netsim.UDPBlocked {
		return false
	}
	sym := func(n netsim.NAT) bool {
		return n == netsim.Symmetric || n == netsim.CGNATSym || n == netsim.DoubleNATSym
	}
	// Address-and-port-dependent filtering (APDF) defeats a symmetric peer.
	portFilter := func(n netsim.NAT) bool {
		return n != netsim.Open && n != netsim.FullCone && n != netsim.RestrictedCone
	}
	if sym(ph) && sym(dk) {
		return false
	}
	if sym(ph) && portFilter(dk) || sym(dk) && portFilter(ph) {
		return false
	}
	return true
}

func suiteNAT(ctx context.Context, q *Q) {
	modes := []harness.Mode{harness.ModeSTUNOnly, harness.ModeSTUNTURN, harness.ModeProduct}
	phones, desks := netsim.AllPhone, netsim.AllDesktop
	trials := q.trials
	if q.quick {
		phones, desks, trials = []netsim.NAT{netsim.PortRestricted, netsim.CGNATSym, netsim.UDPBlocked}, []netsim.NAT{netsim.PortRestricted, netsim.Symmetric}, 1
	}
	var jobs []func()
	for _, mode := range modes {
		for _, ph := range phones {
			for _, dk := range desks {
				for t := 0; t < trials; t++ {
					mode, ph, dk, t := mode, ph, dk, t
					jobs = append(jobs, func() {
						exp := true
						switch mode {
						case harness.ModeSTUNOnly:
							exp = expectP2P(ph, dk)
						case harness.ModeSTUNTURN:
							// TURN/UDP is itself blocked when UDP is blocked.
							exp = ph != netsim.UDPBlocked && dk != netsim.UDPBlocked
						}
						r := q.trial(ctx, trialOpts{Case: fmt.Sprintf("%s|%s|%s", mode, ph, dk), Phone: ph, Desk: dk, Mode: mode,
							P2PTimeout: 10 * time.Second, Timeout: 40 * time.Second, Extra: Rec{"trial": t, "expected_ok": exp}})
						r["err_class"] = errClass(fmt.Sprint(r["err"]))
						q.ev.Write("nat", r)
					})
				}
			}
		}
	}
	pool(q.parallel, jobs)
}

func suiteImpair(ctx context.Context, q *Q) {
	type c struct {
		name string
		imp  netsim.Impair
	}
	ms := time.Millisecond
	p2pCases := []c{
		{"baseline", netsim.Impair{}},
		{"rtt100", netsim.Impair{OneWayDelay: 50 * ms}},
		{"rtt300", netsim.Impair{OneWayDelay: 150 * ms}},
		{"rtt600", netsim.Impair{OneWayDelay: 300 * ms}},
		{"rtt50-loss1", netsim.Impair{OneWayDelay: 25 * ms, LossPct: 1}},
		{"rtt50-loss5", netsim.Impair{OneWayDelay: 25 * ms, LossPct: 5}},
		{"rtt50-loss10", netsim.Impair{OneWayDelay: 25 * ms, LossPct: 10}},
		{"rtt50-2mbps", netsim.Impair{OneWayDelay: 25 * ms, RateBps: 2_000_000}},
		{"rtt50-10mbps", netsim.Impair{OneWayDelay: 25 * ms, RateBps: 10_000_000}},
		{"rtt50-50mbps", netsim.Impair{OneWayDelay: 25 * ms, RateBps: 50_000_000}},
	}
	trials := 2
	path := "Camera/VID_0001.mp4" // 8 MiB
	if q.quick {
		p2pCases, trials, path = p2pCases[:3], 1, "Camera/IMG_0001.jpg"
	}
	for _, cs := range p2pCases {
		for t := 0; t < trials; t++ {
			pth := path
			if cs.imp.LossPct > 0 {
				pth = "Camera/IMG_0002.jpg" // ~2 MiB: loss-based congestion control is slow
			}
			r := q.trial(ctx, trialOpts{Case: "p2p|" + cs.name, Phone: netsim.PortRestricted, Desk: netsim.PortRestricted,
				Imp: cs.imp, Mode: harness.ModeSTUNOnly, Scope: "DCIM", Path: pth, Timeout: 120 * time.Second, Idle: 15 * time.Second,
				Extra: Rec{"trial": t}})
			q.ev.Write("impair", r)
		}
	}
	// Relay path: impairment applied by userspace proxies on both legs.
	relayCases := []struct {
		name  string
		delay time.Duration // one-way per leg; RTT = 4x
		bps   int
	}{
		{"baseline", 0, 0}, {"rtt100", 25 * ms, 0}, {"rtt300", 75 * ms, 0},
		{"rtt50-2mbps", 12 * ms, 2_000_000}, {"rtt50-10mbps", 12 * ms, 10_000_000}, {"rtt50-50mbps", 12 * ms, 50_000_000},
	}
	if q.quick {
		relayCases = relayCases[:2]
	}
	for _, cs := range relayCases {
		for t := 0; t < trials; t++ {
			pp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", q.relay.Port))
			dp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", q.relay.Port))
			for _, x := range []*netem.Proxy{pp, dp} {
				x.SetDelay(cs.delay)
				x.SetRate(cs.bps)
			}
			r := q.trial(ctx, trialOpts{Case: "relay|" + cs.name, Phone: netsim.Symmetric, Desk: netsim.Symmetric,
				Mode: harness.ModeRelayOnly, Scope: "DCIM", Path: path, RelayURL: "ws://" + dp.Addr, PhoneRelayURL: "ws://" + pp.Addr,
				Timeout: 120 * time.Second, Idle: 15 * time.Second, Extra: Rec{"trial": t, "one_way_delay_ms_per_leg": cs.delay.Milliseconds(), "rate_bps": cs.bps}})
			q.ev.Write("impair", r)
			pp.Close()
			dp.Close()
		}
	}
}

func suiteResilience(ctx context.Context, q *Q) {
	ms := time.Millisecond
	slow := netsim.Impair{OneWayDelay: 20 * ms, RateBps: 16_000_000} // 8 MiB in ~4 s
	trials := q.trials
	if q.quick {
		trials = 1
	}
	newProxies := func() (*netem.Proxy, *netem.Proxy) {
		pp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", q.relay.Port))
		dp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", q.relay.Port))
		pp.SetRate(16_000_000)
		dp.SetRate(16_000_000)
		return pp, dp
	}
	type rc struct {
		name   string
		ph, dk netsim.NAT
		mode   harness.Mode
		fault  func(pp, dp *netem.Proxy) func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec)
	}
	cases := []rc{
		{"p2p-blackout-2s", netsim.PortRestricted, netsim.PortRestricted, harness.ModeProduct, func(pp, dp *netem.Proxy) func(context.Context, *harness.Pair, *netsim.Sim, Rec) {
			return func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 2<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					sim.SetPhoneLink(false)
					pp.Cut(true)
					time.Sleep(2 * time.Second)
					sim.SetPhoneLink(true)
					pp.Restore()
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
				}
			}
		}},
		{"p2p-blackout-15s", netsim.PortRestricted, netsim.PortRestricted, harness.ModeProduct, func(pp, dp *netem.Proxy) func(context.Context, *harness.Pair, *netsim.Sim, Rec) {
			return func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 2<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					sim.SetPhoneLink(false)
					pp.Cut(true)
					time.Sleep(15 * time.Second)
					sim.SetPhoneLink(true)
					pp.Restore()
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
				}
			}
		}},
		{"netchange-wifi-to-cgnat-sym", netsim.PortRestricted, netsim.PortRestricted, harness.ModeProduct, func(pp, dp *netem.Proxy) func(context.Context, *harness.Pair, *netsim.Sim, Rec) {
			return func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 2<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					n, err := sim.MovePhone(netsim.CGNATSym)
					if err == nil {
						p.PhoneP2P.Net = n
					}
					pp.Cut(false) // the phone's TCP connections reset on interface change
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
				}
			}
		}},
		{"netchange-wifi-to-fullcone", netsim.PortRestricted, netsim.PortRestricted, harness.ModeProduct, func(pp, dp *netem.Proxy) func(context.Context, *harness.Pair, *netsim.Sim, Rec) {
			return func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 2<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					n, err := sim.MovePhone(netsim.FullCone)
					if err == nil {
						p.PhoneP2P.Net = n
					}
					pp.Cut(false)
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
				}
			}
		}},
		{"relay-cut", netsim.Symmetric, netsim.Symmetric, harness.ModeProduct, func(pp, dp *netem.Proxy) func(context.Context, *harness.Pair, *netsim.Sim, Rec) {
			return func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 2<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					dp.Cut(false)
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
				}
			}
		}},
		{"relay-blackhole-12s", netsim.Symmetric, netsim.Symmetric, harness.ModeProduct, func(pp, dp *netem.Proxy) func(context.Context, *harness.Pair, *netsim.Sim, Rec) {
			return func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 2<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					dp.Blackhole(true)
					pp.Blackhole(true)
					time.Sleep(12 * time.Second)
					dp.Blackhole(false)
					pp.Blackhole(false)
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
					dp.Cut(false) // stale sockets are dropped once traffic resumes
				}
			}
		}},
	}
	for _, cs := range cases {
		for t := 0; t < trials; t++ {
			pp, dp := newProxies()
			imp := slow
			if cs.mode == harness.ModeProduct && (cs.ph == netsim.Symmetric) {
				imp = netsim.Impair{}
			}
			r := q.trial(ctx, trialOpts{Case: cs.name, Phone: cs.ph, Desk: cs.dk, Imp: imp, Mode: cs.mode,
				Scope: "DCIM", Path: "Camera/VID_0001.mp4", RelayURL: "ws://" + dp.Addr, PhoneRelayURL: "ws://" + pp.Addr,
				Timeout: 120 * time.Second, Idle: 6 * time.Second, Window: 90 * time.Second, During: cs.fault(pp, dp), Extra: Rec{"trial": t}})
			q.ev.Write("resilience", r)
			pp.Close()
			dp.Close()
		}
	}
}
