package e2e

// R0.8 qualification on virtual networks. The cells and parameters are
// identical to TestR07MailboxNATMatrix (4 MiB, 50 ms one-way delay, 250 ms
// mailbox latency, 75 s budget) so results compare directly; profiles add
// IPv6 access and a Mac router port mapping. Simulation only.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/portmap"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/wakepush"
)

// r07Cells is the exact R0.7 matrix.
var r07Cells = [][2]netsim.NAT{
	{netsim.PortRestricted, netsim.PortRestricted},
	{netsim.CGNATEIM, netsim.PortRestricted},
	{netsim.FullCone, netsim.Symmetric},
	{netsim.Symmetric, netsim.PortRestricted},
	{netsim.CGNATSym, netsim.PortRestricted},
	{netsim.DoubleNATSym, netsim.DoubleNAT},
	{netsim.UDPBlocked, netsim.PortRestricted},
	{netsim.Open, netsim.Symmetric},
}

type r08Cell struct {
	profile string
	topo    netsim.Topology
	expect  bool
}

func r08Cells() []r08Cell {
	var out []r08Cell
	v4ok := map[string]bool{"port-restricted/port-restricted": true, "cgnat-eim/port-restricted": true,
		"full-cone/symmetric": true, "open/symmetric": true}
	for _, c := range r07Cells {
		key := string(c[0]) + "/" + string(c[1])
		out = append(out, r08Cell{"r07-same", netsim.Topology{Phone: c[0], Desktop: c[1]}, v4ok[key]})
	}
	// Both ends also have IPv6 behind ordinary stateful firewalls, as on
	// IPv6-enabled carriers and home routers. UDP blocking applies to both
	// families on a UDP-blocking network.
	for _, c := range r07Cells {
		v6 := netsim.V6Firewall
		if c[0] == netsim.UDPBlocked {
			v6 = netsim.V6Blocked
		}
		out = append(out, r08Cell{"dual-stack", netsim.Topology{Phone: c[0], Desktop: c[1], PhoneV6: v6, DesktopV6: netsim.V6Firewall},
			c[0] != netsim.UDPBlocked})
	}
	// IPv4 only, but the Mac's home router granted a port mapping (UPnP,
	// NAT-PMP or PCP). It cannot help behind an outer carrier NAT or when
	// the phone's network drops UDP.
	for _, c := range r07Cells {
		d := c[1]
		if d == netsim.Symmetric {
			continue // a symmetric Mac router with UPnP is modelled by the port-restricted rows
		}
		exp := c[0] != netsim.UDPBlocked && d != netsim.DoubleNAT && d != netsim.DoubleNATSym
		out = append(out, r08Cell{"mac-portmap", netsim.Topology{Phone: c[0], Desktop: d, DesktopPortMap: true}, exp})
	}
	// Coverage R0.7 did not have: IPv6-only phone (NAT64 carrier) and
	// mixed-family pairs.
	out = append(out,
		r08Cell{"extra", netsim.Topology{PhoneV6: netsim.V6Firewall, Desktop: netsim.PortRestricted, DesktopV6: netsim.V6Firewall}, true},
		r08Cell{"extra", netsim.Topology{PhoneV6: netsim.V6Firewall, Desktop: netsim.PortRestricted}, false},
		r08Cell{"extra", netsim.Topology{Phone: netsim.CGNATSym, PhoneV6: netsim.V6Firewall, Desktop: netsim.DoubleNAT}, false},
		r08Cell{"extra", netsim.Topology{Phone: netsim.CGNATSym, PhoneV6: netsim.V6Open, Desktop: netsim.DoubleNAT, DesktopV6: netsim.V6Open}, true},
	)
	return out
}

func TestR08Matrix(t *testing.T) {
	if testing.Short() {
		t.Skip("matrix")
	}
	out := r07Out(t)
	only := os.Getenv("ARR_R08_PROFILE")
	for _, c := range r08Cells() {
		c := c
		if only != "" && !strings.Contains(only, c.profile) {
			continue
		}
		c.topo.Impair = netsim.Impair{OneWayDelay: 50 * time.Millisecond}
		name := c.profile + "/" + c.topo.Label()
		if m := os.Getenv("ARR_R08_MATCH"); m != "" && !strings.Contains(name, m) {
			continue
		}
		t.Run(name, func(t *testing.T) {
			sim, err := netsim.NewTopology(c.topo)
			if err != nil {
				t.Fatal(err)
			}
			defer sim.Close()
			root := t.TempDir()
			if _, err := synth.WriteFile(filepath.Join(root, "a.bin"), 4<<20, 7); err != nil {
				t.Fatal(err)
			}
			w := newR07World(t, map[string]string{"Docs": root})
			w.box.Delay = 250 * time.Millisecond
			stun := []string{sim.STUNURL}
			res := recoverOnce(t, w, transport.DirectConfig{Net: sim.PhoneNet, STUN: stun}, transport.DirectConfig{Net: sim.DesktopNet, STUN: stun},
				remote.Spec{}, nil, 75*time.Second)
			record(t, out, "r08-"+c.profile, c.topo.Label(), fmt.Sprintf("cpu_ms=%d heap_mib=%.1f", res.cpuMs, res.heapMiB), strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
				strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), res.path, res.reason, strconv.Itoa(res.connects))
			t.Logf("%s ok=%v connect=%dms total=%dms path=%s reason=%s", name, res.ok, res.connectMs, res.totalMs, res.path, res.reason)
			if res.ok != c.expect {
				t.Errorf("%s: ok=%v, expected %v", name, res.ok, c.expect)
			}
		})
	}
}

// simMapper answers like a router that forwards the Mac's ports 1:1 to
// the simulated public address (the vnet model used by mac-portmap).
type simMapper struct{ public netip.Addr }

func (m simMapper) Map(_ context.Context, p portmap.Proto, in netip.AddrPort) (*portmap.Mapping, error) {
	return &portmap.Mapping{Proto: p, Internal: in, External: netip.AddrPortFrom(m.public, in.Port()), Method: "sim"}, nil
}
func (simMapper) Close() error { return nil }

// TestR08MapperCandidates proves the Mac's mapped candidate is what makes
// a symmetric phone reachable: the Mac runs without STUN, so the only
// public candidate it can advertise is the one from the port mapping.
func TestR08MapperCandidates(t *testing.T) {
	for _, withMapper := range []bool{false, true} {
		sim, err := netsim.NewTopology(netsim.Topology{Phone: netsim.Symmetric, Desktop: netsim.PortRestricted, DesktopPortMap: true,
			Impair: netsim.Impair{OneWayDelay: 50 * time.Millisecond}})
		if err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		synth.WriteFile(filepath.Join(root, "a.bin"), 2<<20, 3)
		w := newR07World(t, map[string]string{"Docs": root})
		res := recoverWith(t, w, transport.DirectConfig{Net: sim.PhoneNet, STUN: []string{sim.STUNURL}}, transport.DirectConfig{Net: sim.DesktopNet},
			remote.Spec{}, nil, 45*time.Second, func(r *remote.Runner) {
				if withMapper {
					r.Mapper = &remote.Mapper{Client: simMapper{netip.MustParseAddr("192.0.2.20")}}
				}
			})
		sim.Close()
		t.Logf("mapper=%v ok=%v path=%s reason=%s", withMapper, res.ok, res.path, res.reason)
		if res.ok != withMapper {
			t.Fatalf("mapper=%v: ok=%v", withMapper, res.ok)
		}
	}
}

// TestR08UDPBlockedOverTCP: a phone network that drops UDP (modelled by
// gathering TCP only) reaches a Mac that offers passive ICE-TCP, as when
// the Mac's router forwards the TCP port. Host loopback sockets; vnet has
// no TCP. QUIC runs inside ICE-TCP framing.
func TestR08UDPBlockedOverTCP(t *testing.T) {
	root := t.TempDir()
	synth.WriteFile(filepath.Join(root, "a.bin"), 8<<20, 5)
	w := newR07World(t, map[string]string{"Docs": root})
	lo := func(c transport.DirectConfig) transport.DirectConfig {
		c.IncludeLoopback, c.Interfaces = true, []string{"lo", "lo0"}
		return c
	}
	phoneCfg := lo(transport.DirectConfig{ActiveTCP: true, Networks: []ice.NetworkType{ice.NetworkTypeTCP4}})
	res := recoverWith(t, w, phoneCfg, lo(transport.DirectConfig{}), remote.Spec{}, nil, 45*time.Second, func(r *remote.Runner) { r.TCP = true })
	record(t, r07Out(t), "r08-tcp", "udp-blocked-phone", "mac-passive-tcp", strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
		strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), res.path, res.reason, strconv.Itoa(res.connects))
	t.Logf("ok=%v path=%s total=%dms %.1f MiB/s reason=%s", res.ok, res.path, res.totalMs, res.mib, res.reason)
	if !res.ok || !strings.Contains(res.path, "prflx") && !strings.Contains(res.path, "host") {
		t.Fatal(res.reason)
	}
}

// TestR08Fallback: cells with no direct path recover small files through
// the sealed mailbox when both sides allow it, and fail clearly when the
// phone's owner has not allowed it.
func TestR08Fallback(t *testing.T) {
	if testing.Short() {
		t.Skip("fallback")
	}
	out := r07Out(t)
	type fc struct {
		topo  netsim.Topology
		allow bool
	}
	cases := []fc{
		{netsim.Topology{Phone: netsim.UDPBlocked, Desktop: netsim.PortRestricted}, true},
		{netsim.Topology{Phone: netsim.DoubleNATSym, Desktop: netsim.DoubleNAT}, true},
		{netsim.Topology{Phone: netsim.Symmetric, Desktop: netsim.PortRestricted}, true},
		{netsim.Topology{Phone: netsim.CGNATSym, Desktop: netsim.PortRestricted}, true},
		{netsim.Topology{Phone: netsim.UDPBlocked, Desktop: netsim.PortRestricted}, false},
	}
	for _, c := range cases {
		c.topo.Impair = netsim.Impair{OneWayDelay: 50 * time.Millisecond}
		name := fmt.Sprintf("%s/allowed=%v", c.topo.Label(), c.allow)
		t.Run(strings.ReplaceAll(name, "/", "_"), func(t *testing.T) {
			sim, err := netsim.NewTopology(c.topo)
			if err != nil {
				t.Fatal(err)
			}
			defer sim.Close()
			root := t.TempDir()
			synth.WriteFile(filepath.Join(root, "a.bin"), 4<<20, 7)
			for i := 0; i < 10; i++ {
				synth.WriteFile(filepath.Join(root, "docs", fmt.Sprintf("n%02d.txt", i)), 20<<10, uint64(30+i))
			}
			w := newR07World(t, map[string]string{"Docs": root})
			w.box.Delay = 250 * time.Millisecond
			w.fallback = c.allow
			stun := []string{sim.STUNURL}
			res := recoverOnce(t, w, transport.DirectConfig{Net: sim.PhoneNet, STUN: stun}, transport.DirectConfig{Net: sim.DesktopNet, STUN: stun},
				remote.Spec{Fallback: true}, nil, 4*time.Minute)
			record(t, out, "r08-fallback", c.topo.Label(), fmt.Sprintf("allowed=%v cpu_ms=%d heap_mib=%.1f", c.allow, res.cpuMs, res.heapMiB), strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
				strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), "mailbox", res.reason, strconv.Itoa(res.connects))
			t.Logf("%s ok=%v total=%dms reason=%s", name, res.ok, res.totalMs, res.reason)
			if res.ok != c.allow {
				t.Fatalf("%s: ok=%v", name, res.ok)
			}
			if !c.allow && !strings.Contains(res.reason, "not allowed") {
				t.Fatalf("unclear reason: %q", res.reason)
			}
		})
	}
}

// TestR08RealNtfyFallback runs the mailbox fallback through a real ntfy
// server (ARR_R07_MAILBOX) configured with ntfy.sh's published attachment
// limits. Never contacts ntfy.sh itself.
func TestR08RealNtfyFallback(t *testing.T) {
	if os.Getenv("ARR_R07_MAILBOX") == "" {
		t.Skip("ARR_R07_MAILBOX not set")
	}
	sim, err := netsim.NewTopology(netsim.Topology{Phone: netsim.UDPBlocked, Desktop: netsim.PortRestricted, Impair: netsim.Impair{OneWayDelay: 30 * time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	root := t.TempDir()
	synth.WriteFile(filepath.Join(root, "big.bin"), 5<<20, 9) // four chunks
	for i := 0; i < 20; i++ {
		synth.WriteFile(filepath.Join(root, "docs", fmt.Sprintf("n%02d.txt", i)), 8<<10, uint64(50+i))
	}
	w := newR07World(t, map[string]string{"Docs": root})
	w.fallback = true
	stun := []string{sim.STUNURL}
	res := recoverOnce(t, w, transport.DirectConfig{Net: sim.PhoneNet, STUN: stun}, transport.DirectConfig{Net: sim.DesktopNet, STUN: stun},
		remote.Spec{Fallback: true}, nil, 4*time.Minute)
	record(t, r07Out(t), "r08-real-ntfy-fallback", "udp-blocked/port-restricted", "", strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
		strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), "mailbox", res.reason, strconv.Itoa(res.connects))
	t.Logf("ok=%v total=%dms reason=%s", res.ok, res.totalMs, res.reason)
	if !res.ok {
		t.Fatal(res.reason)
	}
}

// TestR08TimeToFirstFile measures, on loopback, request -> first verified
// file when the phone (a) only checks in on its schedule and (b) is woken
// by a UnifiedPush-style delivery. The schedule is scaled: 6 s stands for
// the 15-minute job, so the measured lag is reported as a fraction of the
// interval. Host simulation; real push delivery latency is not measured.
func TestR08TimeToFirstFile(t *testing.T) {
	out := r07Out(t)
	loop := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	for _, wake := range []bool{false, true} {
		root := t.TempDir()
		synth.WriteFile(filepath.Join(root, "a.jpg"), 256<<10, 4)
		w := newR07World(t, map[string]string{"DCIM": root})
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
		kick := make(chan struct{}, 4)
		push := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			kick <- struct{}{}
			rw.WriteHeader(201)
		}))
		var st personal.State
		in := func() personal.Input {
			i := personal.Input{Enrolment: w.enrol, State: st, Presence: rendezvous.Presence{Battery: 50, CheckinS: 6}}
			if wake {
				p, a, _ := wakepush.NewKeys()
				i.Wake = &rendezvous.Wake{Endpoint: push.URL + "/upABC", P256dh: p, Auth: a}
			}
			return i
		}
		r := personal.CheckIn(ctx, w.mb, in(), time.Now()) // registers wake, if any
		st = r.State
		tr := remote.NewTracker(w.dev, w.mb, "")
		go tr.Run(ctx)
		time.Sleep(300 * time.Millisecond)
		const interval = 6 * time.Second
		phase := time.Duration(time.Now().UnixNano() % int64(interval))
		served := make(chan struct{})
		go func() { // the phone: scheduled check-ins, or at once on a wake
			t0 := time.NewTimer(interval - phase)
			for {
				select {
				case <-ctx.Done():
					return
				case <-t0.C:
					t0.Reset(interval)
				case <-kick:
				}
				r := personal.CheckIn(ctx, w.mb, in(), time.Now())
				st = r.State
				if r.Action == personal.ActServe {
					w.servePhone(t, ctx, r.Job, loop)
					close(served)
					return
				}
			}
		}()
		j, _ := remote.NewJournal(remote.Spec{Device: w.dev.ID, Kind: rendezvous.KindRecover, Filter: "all", Dest: t.TempDir()})
		start := time.Now()
		run := &remote.Runner{Tracker: tr, Direct: loop}
		err := run.Run(ctx, j)
		el := time.Since(start)
		cancel()
		push.Close()
		label := "scheduled"
		if wake {
			label = "push-wake"
		}
		t.Logf("%s: first file after %s (interval %s, wakes sent %d), err=%v", label, el.Round(time.Millisecond), interval, j.Wakes, err)
		record(t, out, "r08-latency", label, fmt.Sprintf("interval_s=%d", int(interval.Seconds())), strconv.FormatBool(err == nil),
			"", strconv.FormatInt(el.Milliseconds(), 10), "", "", "", strconv.Itoa(j.Wakes))
		if err != nil || (wake && (j.Wakes == 0 || el > 3*time.Second)) {
			t.Fatalf("%s: %v after %s", label, err, el)
		}
	}
}

// TestR08ForgetOutlivesCache: a phone offline for two days (beyond the
// 12-hour mailbox cache) still receives the computer's forget notice from
// the pre-sealed reposts, and a request made before the owner re-enabled
// consent is ignored.
func TestR08ForgetOutlivesCache(t *testing.T) {
	w := newR07World(t, map[string]string{"D": t.TempDir()})
	now := time.Now()
	clock := now
	w.box.Now = func() time.Time { return clock }
	ns, err := remote.ForgetNotices(w.dev, 30, now)
	if err != nil {
		t.Fatal(err)
	}
	ts := &remote.Tombstones{Path: filepath.Join(t.TempDir(), "t.json")}
	ts.Add(ns...)
	clock = now.Add(49 * time.Hour) // the first copies have left the cache
	for _, n := range ts.Due(clock) {
		w.box.Post(t.Context(), n.Topic, n.Text)
	}
	r := personal.CheckIn(t.Context(), w.mb, personal.Input{Enrolment: w.enrol}, clock)
	if r.Action != personal.ActForget {
		t.Fatalf("forget not received after 49 h offline: %+v", r)
	}
	// Request older than the current consent is ignored.
	w2 := newR07World(t, map[string]string{"D": t.TempDir()})
	w2.dev.Channel(w2.box).Send(t.Context(), rendezvous.TRequest, "old-job-0000001", rendezvous.Request{Kind: rendezvous.KindRecover}, time.Hour)
	w2.enrol.Since = time.Now().Unix() + 2 // owner turned ongoing recovery off and on again
	r = personal.CheckIn(t.Context(), w2.mb, personal.Input{Enrolment: w2.enrol}, time.Now().Add(3*time.Second))
	if r.Action == personal.ActServe || r.Ignored != 1 {
		t.Fatalf("stale request survived re-consent: %+v", r)
	}
}
