package e2e

// R0.7 host simulations: ongoing recovery with ICE signalled through the
// sealed mailbox, over virtual NATs, with mailbox latency, outages, phone
// network changes, lossy links, large files and many small files. These
// are simulations, not evidence about any physical or real network.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/csv"
	"io"
	"net/http"
	"sync/atomic"
	"syscall"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// r07World is one enrolled phone and computer sharing a mailbox.
type r07World struct {
	fallback bool // the phone's owner allowed the mailbox fallback
	box    *rendezvous.Memory
	mb     rendezvous.Mailbox
	dev    remote.Device
	enrol  personal.Enrolment
	window *phone.PersonalWindow
	scopes map[string]string
}

func newR07World(t *testing.T, scopes map[string]string) *r07World {
	t.Helper()
	if !strings.Contains(t.Name(), "RealNtfy") {
		personal.FbGap = 0 // in-memory mailbox has no request limit
	} else {
		personal.FbGap = 5 * time.Second
	}
	w := &r07World{box: &rendezvous.Memory{}, scopes: scopes}
	phoneSeed, macSeed, secret := make([]byte, 32), make([]byte, 32), make([]byte, 16)
	rand.Read(phoneSeed)
	rand.Read(macSeed)
	rand.Read(secret)
	phoneFP, _ := rendezvous.KeyFingerprint(ed25519.NewKeyFromSeed(phoneSeed).Public().(ed25519.PublicKey))
	name := rendezvous.RegisterMemory(fmt.Sprintf("e2e-%p", w), w.box)
	w.mb = w.box
	if base := os.Getenv("ARR_R07_MAILBOX"); base != "" && strings.Contains(t.Name(), "RealNtfy") {
		n, err := rendezvous.NewNtfy(base)
		if err != nil {
			t.Fatal(err)
		}
		name, w.mb = base, n
	}
	w.dev = remote.Device{Seed: macSeed, Pin: phoneFP, ID: remote.DeviceID(phoneFP), Name: "Sim phone", Servers: []string{name}}
	copy(w.dev.Secret[:], secret)
	macFP := w.dev.MacPin()
	w.enrol = personal.Enrolment{Seed: phoneSeed, Secret: secret, MacPin: macFP[:], Servers: []string{name}, Since: time.Now().Unix() - 1}
	w.window = &phone.PersonalWindow{Seed: phoneSeed, Secret: secret, Pin: macFP[:]}
	return w
}

// servePhone starts the phone's serving window for job over cfg's network.
func (w *r07World) servePhone(t *testing.T, ctx context.Context, job string, cfg transport.DirectConfig) (*phone.Agent, *transport.PhoneListener) {
	t.Helper()
	a, err := phone.New(phone.Config{Window: w.window, Scopes: w.scopes, TTL: 10 * time.Minute, IdleTimeout: 15 * time.Second,
		Approver: func(context.Context, phone.ApprovalRequest) bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Revoke)
	ch, err := w.enrol.Channel(w.mb)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxCandidates = 12
	cfg.ConnectTimeout = 25 * time.Second
	l := &transport.PhoneListener{Me: a.Identity(), P2P: &cfg,
		SignalDial: func(ctx context.Context) (transport.Signaler, error) { return transport.DialMailboxSignal(ctx, ch, job) },
		Serve:      func(ctx context.Context, c net.Conn, kind, detail string) { _ = a.ServeConn(ctx, c) }}
	lctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	go l.Run(lctx)
	_ = ch.Send(ctx, rendezvous.TServing, job, rendezvous.Serving{Until: a.Invite().Expires.UnixMilli()}, time.Hour)
	if w.fallback {
		fb := &personal.Fallback{Agent: a, Ch: ch, Job: job}
		fb.Start(lctx)
		go ch.Subscribe(lctx, time.Now().Add(-5*time.Second).Unix(), func(m rendezvous.Message) {
			if m.Job == job && (m.Type == rendezvous.TFbList || m.Type == rendezvous.TFbGet) {
				fb.Offer(m)
			}
		})
	} else {
		go ch.Subscribe(lctx, time.Now().Add(-5*time.Second).Unix(), func(m rendezvous.Message) {
			if m.Job == job && (m.Type == rendezvous.TFbList || m.Type == rendezvous.TFbGet) {
				_ = ch.Send(ctx, rendezvous.TFbError, job, rendezvous.FbError{Code: "fallback_off"}, time.Hour)
			}
		})
	}
	return a, l
}

func (w *r07World) checkIn(t *testing.T, ctx context.Context, st *personal.State) personal.Result {
	t.Helper()
	r := personal.CheckIn(ctx, w.mb, personal.Input{Enrolment: w.enrol, State: *st,
		Presence: rendezvous.Presence{Battery: 60, CheckinS: 900}}, time.Now())
	*st = r.State
	return r
}

type r07Result struct {
	ok        bool
	connectMs int64
	totalMs   int64
	mib       float64
	path      string
	reason    string
	windows   int
	connects  int
	cpuMs     int64   // process CPU (phone and Mac endpoints together)
	heapMiB   float64 // peak Go heap in use during the run
}

func cpuNow() time.Duration {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// recoverOnce runs request -> check-in -> serving -> verified copy.
func recoverOnce(t *testing.T, w *r07World, phoneCfg, deskCfg transport.DirectConfig, spec remote.Spec, during func(*phone.Agent, *transport.PhoneListener), budget time.Duration) r07Result {
	return recoverWith(t, w, phoneCfg, deskCfg, spec, during, budget, nil)
}

func recoverWith(t *testing.T, w *r07World, phoneCfg, deskCfg transport.DirectConfig, spec remote.Spec, during func(*phone.Agent, *transport.PhoneListener), budget time.Duration, tune func(*remote.Runner)) r07Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), budget)
	defer cancel()
	tr := remote.NewTracker(w.dev, w.mb, "")
	go tr.Run(ctx)
	spec.Device, spec.Kind = w.dev.ID, rendezvous.KindRecover
	if spec.Dest == "" {
		spec.Dest = t.TempDir()
	}
	if spec.Filter == "" {
		spec.Filter = "all"
	}
	j, err := remote.NewJournal(spec)
	if err != nil {
		t.Fatal(err)
	}
	run := &remote.Runner{Tracker: tr, Direct: deskCfg, RetryFirst: 2 * time.Second}
	if tune != nil {
		tune(run)
	}
	cpu0 := cpuNow()
	var peak uint64
	stopSample := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		var ms runtime.MemStats
		for {
			runtime.ReadMemStats(&ms)
			if ms.HeapInuse > peak {
				peak = ms.HeapInuse
			}
			select {
			case <-stopSample:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- run.Run(ctx, j) }()
	var st personal.State
	var r personal.Result
	for r.Action != personal.ActServe {
		time.Sleep(100 * time.Millisecond)
		r = w.checkIn(t, ctx, &st)
		if ctx.Err() != nil {
			return r07Result{reason: "no request"}
		}
	}
	a, l := w.servePhone(t, ctx, r.Job, phoneCfg)
	if during != nil {
		go during(a, l)
	}
	var res r07Result
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
		<-done // the runner saves a paused journal before returning
	}
	res.totalMs = time.Since(start).Milliseconds()
	close(stopSample)
	<-sampled
	res.cpuMs = (cpuNow() - cpu0).Milliseconds()
	res.heapMiB = float64(peak) / (1 << 20)
	phase, reason := j.PhaseReason()
	res.ok = err == nil && phase == remote.PhaseComplete
	res.reason = reason
	if j.LastError != "" && !res.ok {
		res.reason = j.LastError
	}
	if !res.ok && res.reason == "" {
		res.reason = phase
	}
	if j.FirstByte > 0 {
		res.connectMs = j.FirstByte - start.UnixMilli()
	}
	res.windows, res.connects = j.Windows, j.Connects
	if len(j.Paths) > 0 {
		res.path = j.Paths[len(j.Paths)-1]
	}
	tot := j.Totals()
	if res.ok && res.totalMs > 0 {
		res.mib = float64(tot.BytesDone) / (1 << 20) / (float64(res.totalMs-res.connectMs) / 1000)
	}
	for _, it := range j.Items {
		if it.State == remote.ItemDone {
			want, _ := synth.SHA256File(filepath.Join(w.scopes[it.Scope], it.Path))
			if want != it.SHA256 {
				t.Errorf("hash mismatch for %s", it.Path)
				res.ok = false
			}
		}
	}
	return res
}

func r07Out(t *testing.T) *csv.Writer {
	p := os.Getenv("ARR_R07_OUT")
	if p == "" {
		return nil
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return csv.NewWriter(f)
}

func record(t *testing.T, w *csv.Writer, cols ...string) {
	if w == nil {
		return
	}
	_ = w.Write(cols)
	w.Flush()
}

// TestR07MailboxNATMatrix: ICE over the mailbox across virtual NATs. 4 MiB
// per cell, 50 ms one-way link delay and 250 ms mailbox latency.
func TestR07MailboxNATMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("matrix")
	}
	out := r07Out(t)
	cells := [][2]netsim.NAT{
		{netsim.PortRestricted, netsim.PortRestricted},
		{netsim.CGNATEIM, netsim.PortRestricted},
		{netsim.FullCone, netsim.Symmetric},
		{netsim.Symmetric, netsim.PortRestricted},
		{netsim.CGNATSym, netsim.PortRestricted},
		{netsim.DoubleNATSym, netsim.DoubleNAT},
		{netsim.UDPBlocked, netsim.PortRestricted},
		{netsim.Open, netsim.Symmetric},
	}
	if os.Getenv("ARR_R07_QUICK") != "" {
		cells = cells[:2]
	}
	for _, c := range cells {
		c := c
		t.Run(string(c[0])+"_"+string(c[1]), func(t *testing.T) {
			sim, err := netsim.New(c[0], c[1], netsim.Impair{OneWayDelay: 50 * time.Millisecond})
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
			res := recoverOnce(t, w, transport.DirectConfig{Net: sim.Phone, STUN: stun}, transport.DirectConfig{Net: sim.Desktop, STUN: stun},
				remote.Spec{}, nil, 75*time.Second)
			record(t, out, "nat", string(c[0]), string(c[1]), strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
				strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), res.path, res.reason, strconv.Itoa(res.connects))
			expect := c[0] != netsim.UDPBlocked && !((c[0] == netsim.Symmetric || c[0] == netsim.CGNATSym || c[0] == netsim.DoubleNATSym) &&
				(c[1] != netsim.Open && c[1] != netsim.FullCone))
			if c[1] == netsim.Symmetric && (c[0] == netsim.Open || c[0] == netsim.FullCone) {
				expect = true
			}
			t.Logf("%s/%s ok=%v connect=%dms total=%dms %.2f MiB/s path=%s reason=%s", c[0], c[1], res.ok, res.connectMs, res.totalMs, res.mib, res.path, res.reason)
			if expect && !res.ok {
				t.Errorf("expected direct success for %s/%s", c[0], c[1])
			}
		})
	}
}

// TestR07Resilience covers the R0.7 recovery robustness cases.
func TestR07Resilience(t *testing.T) {
	if testing.Short() {
		t.Skip("resilience")
	}
	out := r07Out(t)
	type scenario struct {
		name   string
		imp    netsim.Impair
		files  func(root string)
		during func(sim *netsim.Sim) func(*phone.Agent, *transport.PhoneListener)
		box    func(*rendezvous.Memory)
		budget time.Duration
	}
	big := func(n int64) func(string) {
		return func(root string) { synth.WriteFile(filepath.Join(root, "large.bin"), n, 11) }
	}
	many := func(root string) {
		for i := 0; i < 400; i++ {
			synth.WriteFile(filepath.Join(root, "small", fmt.Sprintf("f%04d.txt", i)), 4096+int64(i), uint64(i+100))
		}
	}
	scenarios := []scenario{
		{name: "large-64MiB-clean", files: big(64 << 20), budget: 120 * time.Second},
		{name: "many-400-small", files: many, budget: 120 * time.Second},
		{name: "loss-2pct-16MiB", imp: netsim.Impair{OneWayDelay: 40 * time.Millisecond, LossPct: 2}, files: big(16 << 20), budget: 150 * time.Second},
		{name: "slow-4Mbit-8MiB", imp: netsim.Impair{OneWayDelay: 80 * time.Millisecond, RateBps: 4_000_000}, files: big(8 << 20), budget: 150 * time.Second},
		{name: "phone-blackout-20s", imp: netsim.Impair{OneWayDelay: 20 * time.Millisecond, RateBps: 20_000_000}, files: big(48 << 20), budget: 180 * time.Second,
			during: func(sim *netsim.Sim) func(*phone.Agent, *transport.PhoneListener) {
				return func(a *phone.Agent, l *transport.PhoneListener) {
					for a.Stats.BytesServed.Load() < 4<<20 {
						time.Sleep(50 * time.Millisecond)
					}
					sim.SetPhoneLink(false)
					time.Sleep(20 * time.Second)
					sim.SetPhoneLink(true)
				}
			}},
		{name: "phone-network-change", imp: netsim.Impair{OneWayDelay: 20 * time.Millisecond, RateBps: 20_000_000}, files: big(48 << 20), budget: 180 * time.Second,
			during: func(sim *netsim.Sim) func(*phone.Agent, *transport.PhoneListener) {
				return func(a *phone.Agent, l *transport.PhoneListener) {
					for a.Stats.BytesServed.Load() < 4<<20 {
						time.Sleep(50 * time.Millisecond)
					}
					// Wi-Fi to mobile data: the phone gets a new address; the
					// app reports the change, which redials signaling.
					n, err := sim.MovePhone(netsim.CGNATEIM)
					if err != nil {
						return
					}
					l.P2P.Net = n
					l.Kick()
					a.DropConnections()
				}
			}},
		{name: "mailbox-outage-while-waiting", files: big(2 << 20), budget: 90 * time.Second,
			box: func(m *rendezvous.Memory) {
				m.SetDown(true)
				go func() { time.Sleep(4 * time.Second); m.SetDown(false) }()
			}},
	}
	for _, sc := range scenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			sim, err := netsim.New(netsim.PortRestricted, netsim.PortRestricted, sc.imp)
			if err != nil {
				t.Fatal(err)
			}
			defer sim.Close()
			root := t.TempDir()
			sc.files(root)
			w := newR07World(t, map[string]string{"Docs": root})
			w.box.Delay = 150 * time.Millisecond
			if sc.box != nil {
				sc.box(w.box)
			}
			var during func(*phone.Agent, *transport.PhoneListener)
			if sc.during != nil {
				during = sc.during(sim)
			}
			stun := []string{sim.STUNURL}
			phoneCfg := transport.DirectConfig{Net: sim.Phone, STUN: stun}
			res := recoverOnce(t, w, phoneCfg, transport.DirectConfig{Net: sim.Desktop, STUN: stun}, remote.Spec{}, during, sc.budget)
			t.Logf("%s ok=%v connect=%dms total=%dms %.2f MiB/s connects=%d windows=%d reason=%s", sc.name, res.ok, res.connectMs, res.totalMs, res.mib, res.connects, res.windows, res.reason)
			record(t, out, "resilience", sc.name, fmt.Sprintf("cpu_ms=%d heap_mib=%.1f", res.cpuMs, res.heapMiB), strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
				strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), res.path, res.reason, strconv.Itoa(res.connects))
			if !res.ok {
				t.Errorf("%s failed: %s", sc.name, res.reason)
			}
		})
	}
}

// TestR07ScopeAndRevocation: queued work never widens scope; a stale or
// replayed request cannot revive a finished job; a different computer key
// cannot use a captured request.
func TestR07ScopeAndRevocation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	root, other := t.TempDir(), t.TempDir()
	synth.WriteFile(filepath.Join(root, "ok.txt"), 1000, 1)
	synth.WriteFile(filepath.Join(other, "secret.txt"), 1000, 2)
	w := newR07World(t, map[string]string{"Docs": root})
	// A computer asking for an unauthorised folder only gets authorised ones.
	loop := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	res := recoverOnce(t, w, loop, loop, remote.Spec{Scopes: []string{"Docs", "Other"}}, nil, 30*time.Second)
	if !res.ok {
		t.Fatal(res.reason)
	}
	// A message signed by a different computer key is rejected.
	stranger := w.dev
	stranger.Seed = make([]byte, 32)
	rand.Read(stranger.Seed)
	strangerCh := stranger.Channel(w.box)
	strangerCh.Keys = w.dev.Channel(w.box).Keys // even with the real channel keys
	_ = strangerCh.Send(ctx, rendezvous.TRequest, "evil-job-000001", rendezvous.Request{Kind: rendezvous.KindRecover}, time.Hour)
	var st personal.State
	r := w.checkIn(t, ctx, &st)
	if r.Action == personal.ActServe || r.Rejected == 0 {
		t.Fatalf("stranger request accepted: %+v", r)
	}
	// Replaying the real request after completion does not serve again.
	msgs, _ := w.box.Poll(ctx, w.dev.Channel(w.box).Keys.Topics(time.Now()), 0)
	for _, m := range msgs {
		_ = w.box.Post(ctx, m.Topic, m.Text)
	}
	_ = w.dev.Channel(w.box).Send(ctx, rendezvous.TDone, "x", nil, time.Hour)
	st2 := personal.State{}
	first := w.checkIn(t, ctx, &st2)
	if first.Action == personal.ActServe {
		// The phone that never saw "done" for the first job would serve it;
		// mark it done as the real phone did, then replay must be ignored.
		st2.Served(first.Job, "window", time.Now())
		j := st2.Jobs[first.Job]
		j.Status = personal.JobDone
		st2.Jobs[first.Job] = j
	}
	for _, m := range msgs {
		_ = w.box.Post(ctx, m.Topic, m.Text)
	}
	if again := w.checkIn(t, ctx, &st2); again.Action == personal.ActServe && again.Job == first.Job {
		t.Fatal("replayed request revived a finished job")
	}
	// A wrong pairing secret cannot be opened at all.
	bad := w.enrol
	bad.Secret = make([]byte, 16)
	if r := personal.CheckIn(ctx, w.box, personal.Input{Enrolment: bad}, time.Now()); r.Received != 0 {
		t.Fatal("wrong secret read messages")
	}
	_ = secure.Fingerprint{}
}

// TestR07RealNtfyServer runs the complete flow through a real ntfy server
// (ARR_R07_MAILBOX, e.g. the open-source server on loopback configured with
// ntfy.sh's published limits). Skipped otherwise; never contacts ntfy.sh.
func TestR07RealNtfyServer(t *testing.T) {
	if os.Getenv("ARR_R07_MAILBOX") == "" {
		t.Skip("ARR_R07_MAILBOX not set")
	}
	out := r07Out(t)
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		synth.WriteFile(filepath.Join(root, fmt.Sprintf("p%02d.jpg", i)), 256<<10, uint64(i+1))
	}
	loop := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	for trial := 1; trial <= 3; trial++ {
		w := newR07World(t, map[string]string{"DCIM": root})
		res := recoverOnce(t, w, loop, loop, remote.Spec{Filter: "photos"}, nil, 60*time.Second)
		t.Logf("real ntfy trial %d ok=%v connect=%dms total=%dms", trial, res.ok, res.connectMs, res.totalMs)
		record(t, out, "real-ntfy", strconv.Itoa(trial), "", strconv.FormatBool(res.ok), strconv.FormatInt(res.connectMs, 10),
			strconv.FormatInt(res.totalMs, 10), fmt.Sprintf("%.2f", res.mib), res.path, res.reason, strconv.Itoa(res.connects))
		if !res.ok {
			t.Fatal(res.reason)
		}
	}
}

type countingRT struct {
	rt       http.RoundTripper
	up, down atomic.Int64
	reqs     atomic.Int64
}

func (c *countingRT) RoundTrip(r *http.Request) (*http.Response, error) {
	c.reqs.Add(1)
	c.up.Add(r.ContentLength + int64(len(r.URL.String())) + 200) // body + request line/headers estimate
	resp, err := c.rt.RoundTrip(r)
	if err == nil && resp.ContentLength > 0 {
		c.down.Add(resp.ContentLength)
	} else if err == nil {
		resp.Body = &countBody{resp.Body, &c.down}
	}
	return resp, err
}

type countBody struct {
	io.ReadCloser
	n *atomic.Int64
}

func (b *countBody) Read(p []byte) (int, error) { n, err := b.ReadCloser.Read(p); b.n.Add(int64(n)); return n, err }

// TestR07CheckInCost measures idle check-ins through a real ntfy server
// (ARR_R07_MAILBOX). Application bytes only; TLS and TCP overhead to a
// public server are not included.
func TestR07CheckInCost(t *testing.T) {
	base := os.Getenv("ARR_R07_MAILBOX")
	if base == "" {
		t.Skip("ARR_R07_MAILBOX not set")
	}
	n, _ := rendezvous.NewNtfy(base)
	rt := &countingRT{rt: http.DefaultTransport}
	n.Client = &http.Client{Transport: rt}
	w := newR07World(t, map[string]string{"D": t.TempDir()})
	var st personal.State
	const rounds = 24
	var total time.Duration
	posted := 0
	for i := 0; i < rounds; i++ {
		start := time.Now()
		in := personal.Input{Enrolment: w.enrol, State: st, PresenceEveryS: 3600, Presence: rendezvous.Presence{Battery: 50, CheckinS: 900}}
		if i%4 == 0 {
			in.PresenceEveryS = 1 // model one presence report per hour of 15-minute checks
		}
		r := personal.CheckIn(context.Background(), n, in, time.Now())
		total += time.Since(start)
		st = r.State
		if r.PostedPresence {
			posted++
		}
		if r.Error != "" {
			t.Fatal(r.Error)
		}
	}
	t.Logf("idle check-ins=%d mean=%s http_requests=%d up≈%dB down=%dB presence_posts=%d per_day_messages≈%d",
		rounds, total/rounds, rt.reqs.Load(), rt.up.Load(), rt.down.Load(), posted, posted*96/rounds)
	record(t, r07Out(t), "checkin-cost", strconv.Itoa(rounds), (total / rounds).String(), "true", strconv.FormatInt(rt.reqs.Load(), 10),
		strconv.FormatInt(rt.up.Load(), 10), strconv.FormatInt(rt.down.Load(), 10), "", "", strconv.Itoa(posted))
}
