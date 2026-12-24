// Command orch runs the R0.3 transport matrix: for every (scenario, trial,
// candidate) it starts udpem, the desktop (receiver) and the phone (sender)
// as separate OS processes on fixed 127.0.0.1 ports, waits, collects the
// per-process JSON, rusage (CPU, peak RSS) and udpem stats, and appends one
// JSON line per run.
//
// Ports: desktop 41001, phone 41002, udpem F1 41011 (desktop-facing),
// F2 41012 (phone-facing), F1 after REBIND 41013.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	desktopAddr = "127.0.0.1:41001"
	phoneAddr   = "127.0.0.1:41002"
	f1Addr      = "127.0.0.1:41011"
	f2Addr      = "127.0.0.1:41012"
	f1Rebind    = "127.0.0.1:41013"
	mib         = 1 << 20
)

type scenario struct {
	Name  string
	Args  []string // udpem flags
	Size  uint64
	Cap   time.Duration
	Event string // "", "blackout", "rebind"
}

var rtt50 = []string{"--delay", "25ms"}

func cat(a ...[]string) []string {
	var o []string
	for _, x := range a {
		o = append(o, x...)
	}
	return o
}

var scenarios = []scenario{
	{Name: "baseline", Size: 256 * mib, Cap: 60 * time.Second},
	{Name: "rtt100", Args: []string{"--delay", "50ms"}, Size: 256 * mib, Cap: 12 * time.Second},
	{Name: "rtt300", Args: []string{"--delay", "150ms"}, Size: 256 * mib, Cap: 12 * time.Second},
	{Name: "loss1", Args: cat(rtt50, []string{"--loss", "0.01"}), Size: 256 * mib, Cap: 12 * time.Second},
	{Name: "loss5", Args: cat(rtt50, []string{"--loss", "0.05"}), Size: 256 * mib, Cap: 12 * time.Second},
	{Name: "loss10", Args: cat(rtt50, []string{"--loss", "0.10"}), Size: 256 * mib, Cap: 12 * time.Second},
	// Gilbert-Elliott: p=0.0045, r=0.222 -> mean loss p/(p+r)=1.99%, mean burst 1/r=4.5 packets
	{Name: "burst", Args: cat(rtt50, []string{"--ge-p", "0.0045", "--ge-r", "0.222"}), Size: 256 * mib, Cap: 12 * time.Second},
	{Name: "rate20", Args: cat(rtt50, []string{"--rate", "20M", "--queue-ms", "100"}), Size: 256 * mib, Cap: 12 * time.Second},
	{Name: "blackout5", Args: cat(rtt50, []string{"--rate", "20M", "--queue-ms", "100", "--blackout-at", "2s", "--blackout-for", "5s", "--sched-after-bytes", "524288"}),
		Size: 256 * mib, Cap: 17 * time.Second, Event: "blackout"},
	{Name: "blackout20", Args: cat(rtt50, []string{"--rate", "20M", "--queue-ms", "100", "--blackout-at", "2s", "--blackout-for", "20s", "--sched-after-bytes", "524288"}),
		Size: 256 * mib, Cap: 32 * time.Second, Event: "blackout"},
	{Name: "rebind", Args: cat(rtt50, []string{"--rate", "20M", "--queue-ms", "100", "--rebind-at", "2s", "--sched-after-bytes", "524288"}),
		Size: 256 * mib, Cap: 12 * time.Second, Event: "rebind"},
}

var (
	root    = flag.String("root", ".", "bench root (bin/ lives here)")
	cands   = flag.String("cands", "pion-dc,pion-dc-tuned,ice-quic,iroh", "candidates")
	scens   = flag.String("scenarios", "", "comma list (default all)")
	trials  = flag.String("trials", "1,2,3", "trial numbers")
	outPath = flag.String("out", "results/raw/runs.jsonl", "JSONL output (appended)")
	logDir  = flag.String("logs", "results/logs", "per-run log dir")
	tuneV   = flag.String("variants", "", "pion-dc-tuned variants 'name=k=v,k=v;name2=...' (search mode)")
	sizeOv  = flag.Uint64("size", 0, "override transfer size")
	capOv   = flag.Duration("cap", 0, "override cap")
	irohWin = flag.Uint64("iroh-window", 64*mib, "iroh QUIC windows for candidate 'iroh' (iroh-stock uses defaults)")
)

type candSpec struct {
	Label string
	Kind  string // go:<cand> or iroh
	Tune  string
	Win   uint64
}

var recompute = flag.String("recompute", "", "re-derive resilience fields of an existing JSONL in place")

func main() {
	flag.Parse()
	if *recompute != "" {
		doRecompute(*recompute)
		return
	}
	var specs []candSpec
	for _, c := range strings.Split(*cands, ",") {
		switch c {
		case "iroh":
			specs = append(specs, candSpec{Label: "iroh", Kind: "iroh", Win: *irohWin})
		case "iroh-stock":
			specs = append(specs, candSpec{Label: "iroh-stock", Kind: "iroh"})
		case "":
		default:
			specs = append(specs, candSpec{Label: c, Kind: c})
		}
	}
	if *tuneV != "" {
		for _, v := range strings.Split(*tuneV, ";") {
			name, t, _ := strings.Cut(v, "=")
			specs = append(specs, candSpec{Label: "pion-dc-tuned[" + name + "]", Kind: "pion-dc-tuned", Tune: t})
		}
	}
	want := map[string]bool{}
	for _, s := range strings.Split(*scens, ",") {
		if s != "" {
			want[s] = true
		}
	}
	_ = os.MkdirAll(filepath.Dir(*outPath), 0o755)
	out, err := os.OpenFile(*outPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer out.Close()
	start := time.Now()
	for _, tr := range strings.Split(*trials, ",") {
		var trial int
		fmt.Sscan(tr, &trial)
		for si, sc := range scenarios {
			if len(want) > 0 && !want[sc.Name] {
				continue
			}
			if *sizeOv > 0 {
				sc.Size = *sizeOv
			}
			if *capOv > 0 {
				sc.Cap = *capOv
			}
			seed := uint64(1000*trial + si) // identical for every candidate
			for _, cs := range specs {
				rec := runOne(sc, trial, seed, cs)
				b, _ := json.Marshal(rec)
				out.Write(append(b, '\n'))
				fmt.Printf("[%5.0fs] %-10s t%d %-26s %8.2f MiB/s bytes=%-10d connect=%6.1fms sha=%v err=%q surv=%v rec=%v\n",
					time.Since(start).Seconds(), sc.Name, trial, cs.Label, rec["mib_s"], rec["bytes"], rec["connect_ms"],
					rec["integrity_ok"], rec["error"], rec["survived"], rec["recovery_ms"])
			}
		}
	}
}

type proc struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func spawn(dir, name string, env []string, args ...string) *proc {
	cmd := exec.Command(args[0], args[1:]...)
	lf, _ := os.Create(filepath.Join(dir, name+".log"))
	cmd.Stdout = lf
	cmd.Stderr = lf
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	p := &proc{cmd: cmd, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); lf.Close(); close(p.done) }()
	return p
}

func (p *proc) wait(d time.Duration) bool {
	select {
	case <-p.done:
		return true
	case <-time.After(d):
		return false
	}
}

func (p *proc) stop() {
	if p.wait(0) {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	if !p.wait(3 * time.Second) {
		_ = p.cmd.Process.Kill()
		p.wait(2 * time.Second)
	}
}

func (p *proc) usage() (cpuMs, rssMiB float64) {
	if p.cmd.ProcessState == nil {
		return 0, 0
	}
	ru, ok := p.cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		return 0, 0
	}
	return float64(ru.Utime.Nano()+ru.Stime.Nano()) / 1e6, float64(ru.Maxrss) / 1024
}

func readJSON(path string) map[string]any {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

func f(m map[string]any, k string) float64 {
	if m == nil {
		return 0
	}
	v, _ := m[k].(float64)
	return v
}

func s(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	v, _ := m[k].(string)
	return v
}

func runOne(sc scenario, trial int, seed uint64, cs candSpec) map[string]any {
	dir, _ := filepath.Abs(filepath.Join(*logDir, sc.Name, fmt.Sprintf("%s-t%d", sanitize(cs.Label), trial)))
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)
	bin := func(n string) string { p, _ := filepath.Abs(filepath.Join(*root, "bin", n)); return p }

	uargs := append([]string{bin("udpem"), "--f1", f1Addr, "--f2", f2Addr, "--desktop", desktopAddr, "--phone", phoneAddr,
		"--rebind-listen", f1Rebind, "--seed", fmt.Sprint(seed), "--stats", filepath.Join(dir, "udpem.json"),
		"--ready-file", filepath.Join(dir, "udpem.ready")}, sc.Args...)
	u := spawn(dir, "udpem", nil, uargs...)
	for i := 0; i < 500; i++ {
		if _, err := os.Stat(filepath.Join(dir, "udpem.ready")); err == nil {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	capS := fmt.Sprintf("%.3f", sc.Cap.Seconds())
	deskOut, phoneOut := filepath.Join(dir, "desktop.json"), filepath.Join(dir, "phone.json")
	var dArgs, pArgs []string
	var dEnv, pEnv []string
	if cs.Kind == "iroh" {
		addr := filepath.Join(dir, "phone-addr.json")
		dArgs = []string{bin("iroh-bench-r03"), "desktop", "--addr-file", addr, "--bind", desktopAddr, "--via", f1Addr,
			"--size", fmt.Sprint(sc.Size), "--cap", capS, "--out", deskOut}
		pArgs = []string{bin("iroh-bench-r03"), "phone", "--addr-file", addr, "--bind", phoneAddr, "--out", phoneOut}
		if cs.Win > 0 {
			dArgs = append(dArgs, "--window", fmt.Sprint(cs.Win))
			pArgs = append(pArgs, "--window", fmt.Sprint(cs.Win))
		}
		// Drop iroh's QNT holepunch packets to the peer's real port (see shim/nodirect.c).
		dEnv = []string{"LD_PRELOAD=" + bin("nodirect.so"), "ARR_DENY_DST=" + phoneAddr, "ARR_SHIM_STATS=" + filepath.Join(dir, "shim-desktop.json")}
		pEnv = []string{"LD_PRELOAD=" + bin("nodirect.so"), "ARR_DENY_DST=" + desktopAddr, "ARR_SHIM_STATS=" + filepath.Join(dir, "shim-phone.json")}
	} else {
		common := []string{"-cand", cs.Kind, "-sig-dir", dir}
		if cs.Tune != "" {
			common = append(common, "-tune", cs.Tune)
		}
		dArgs = append([]string{bin("tbench")}, append(common, "-role", "desktop", "-listen", desktopAddr, "-advertise", f2Addr,
			"-size", fmt.Sprint(sc.Size), "-cap", sc.Cap.String(), "-out", deskOut)...)
		pArgs = append([]string{bin("tbench")}, append(common, "-role", "phone", "-listen", phoneAddr, "-advertise", f1Addr,
			"-out", phoneOut)...)
	}
	t0 := time.Now()
	d := spawn(dir, "desktop", dEnv, dArgs...)
	p := spawn(dir, "phone", pEnv, pArgs...)
	if !d.wait(sc.Cap + 30*time.Second) {
		d.stop()
	}
	if !p.wait(3 * time.Second) {
		p.stop()
	}
	u.stop()
	time.Sleep(20 * time.Millisecond)

	dr, pr, us := readJSON(deskOut), readJSON(phoneOut), readJSON(filepath.Join(dir, "udpem.json"))
	dCPU, dRSS := d.usage()
	pCPU, pRSS := p.usage()
	t0ms := float64(t0.UnixNano()) / 1e6
	rec := map[string]any{
		"candidate": cs.Label, "kind": cs.Kind, "tune": cs.Tune, "scenario": sc.Name, "trial": trial, "udpem_seed": seed,
		"udpem_args": strings.Join(sc.Args, " "), "requested_bytes": sc.Size, "cap_s": sc.Cap.Seconds(),
		"t0_unix_ms": t0ms, "log_dir": dir,
		"receiver_cpu_ms": dCPU, "receiver_rss_mib": dRSS, "sender_cpu_ms": pCPU, "sender_rss_mib": pRSS,
		"receiver_cpu_ms_at_end": f(dr, "cpu_ms_at_end"), "sender_cpu_ms_at_end": f(pr, "cpu_ms_at_end"),
		"desktop": dr, "phone": pr, "udpem": us,
		"shim_desktop": readJSON(filepath.Join(dir, "shim-desktop.json")), "shim_phone": readJSON(filepath.Join(dir, "shim-phone.json")),
	}
	bytes := f(dr, "bytes")
	rec["bytes"] = uint64(bytes)
	ready := f(dr, "ready_unix_ms")
	if pr2 := f(pr, "ready_unix_ms"); pr2 > ready {
		ready = pr2
	}
	if ready > 0 {
		rec["connect_ms"] = ready - t0ms
	} else {
		rec["connect_ms"] = nil
	}
	st, en := f(dr, "transfer_start_unix_ms"), f(dr, "transfer_end_unix_ms")
	if lr := f(dr, "last_read_unix_ms"); lr > 0 && dr["complete"] == true {
		en = lr
	}
	tms := en - st
	rec["transfer_ms"] = tms
	if tms > 0 {
		rec["mib_s"] = bytes / mib / (tms / 1000)
	} else {
		rec["mib_s"] = 0.0
	}
	rec["complete"] = dr["complete"] == true
	ok := false
	if dr["complete"] == true {
		ok = dr["sha_ok"] == true
	} else {
		ok = dr["prefix_ok"] == true
	}
	rec["integrity_ok"] = ok
	rec["sha_ok"] = dr["sha_ok"]
	errS := s(dr, "error")
	if errS == "" && dr == nil {
		errS = "no receiver result"
	}
	rec["error"] = errS
	rec["sender_error"] = s(pr, "error")
	if us != nil {
		p2d := us["p2d"].(map[string]any)
		d2p := us["d2p"].(map[string]any)
		rec["udpem_p2d_fwd_bytes"] = p2d["fwd_bytes"]
		rec["udpem_d2p_fwd_bytes"] = d2p["fwd_bytes"]
		if bytes > 0 {
			rec["udpem_p2d_over_payload"] = p2d["fwd_bytes"].(float64) / bytes
		}
	}
	if sc.Event != "" {
		resilience(rec, sc, dr, us)
	}
	return rec
}

func resilience(rec map[string]any, sc scenario, dr, us map[string]any) {
	var evStart, evEnd float64
	if us != nil {
		evs, _ := us["events"].([]any)
		for _, e := range evs {
			m := e.(map[string]any)
			switch m["kind"] {
			case "blackout_start":
				evStart = m["unix_ms"].(float64)
				if d, err := time.ParseDuration(fmt.Sprint(m["detail"])); err == nil && evEnd == 0 {
					evEnd = evStart + float64(d.Milliseconds()) // overwritten by blackout_end if it fired
				}
			case "blackout_end":
				evEnd = m["unix_ms"].(float64)
			case "rebind":
				evStart = m["unix_ms"].(float64)
				evEnd = evStart
			}
		}
	}
	rec["event_start_unix_ms"] = evStart
	rec["event_end_unix_ms"] = evEnd
	if evStart == 0 {
		rec["survived"] = nil
		rec["note"] = "event did not fire"
		return
	}
	errAt := f(dr, "error_unix_ms")
	errS := s(dr, "error")
	st := f(dr, "transfer_start_unix_ms")
	var bins []float64
	if bb, ok := dr["bins_100ms"].([]any); ok {
		for _, b := range bb {
			bins = append(bins, b.(float64))
		}
	}
	// pre-event goodput: bins from 0.5 s after start up to the event
	evBin := int((evStart - st) / 100)
	var pre float64
	n := 0
	for i := 5; i < evBin && i < len(bins); i++ {
		pre += bins[i]
		n++
	}
	if n > 0 {
		pre /= float64(n)
	}
	rec["pre_event_mib_s"] = pre * 10 / mib
	// recovery: first 100 ms bin at/after the event end that starts a 1 s
	// window carrying >= 50% of the pre-event goodput.
	endBin := int((evEnd - st) / 100)
	if endBin < 0 {
		endBin = 0
	}
	recBin := -1
	for i := endBin; i+10 <= len(bins); i++ {
		var w float64
		for k := i; k < i+10; k++ {
			w += bins[k]
		}
		if pre > 0 && w >= 0.5*pre*10 && bins[i] > 0 {
			recBin = i
			break
		}
	}
	survived := recBin >= 0 && errS == ""
	rec["survived"] = survived
	if recBin >= 0 {
		recAt := st + float64(recBin)*100
		r := recAt - evEnd
		if r < 0 {
			r = 0
		}
		rec["recovery_ms"] = r
		var after float64
		for i := recBin; i < len(bins); i++ {
			after += bins[i]
		}
		rec["post_recovery_mib_s"] = after / mib / (float64(len(bins)-recBin) / 10)
	} else {
		rec["recovery_ms"] = nil
	}
	if errS != "" {
		rec["time_to_death_ms"] = errAt - evStart
	}
}

const GapMs = 200.0

func sanitize(s string) string {
	r := strings.NewReplacer("[", "_", "]", "", "/", "_", " ", "_", "=", "-", ",", "_")
	return r.Replace(s)
}

func doRecompute(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	var outLines []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var rec map[string]any
		if json.Unmarshal([]byte(l), &rec) != nil {
			continue
		}
		var sc scenario
		for _, x := range scenarios {
			if x.Name == rec["scenario"] {
				sc = x
			}
		}
		if sc.Event != "" {
			dr, _ := rec["desktop"].(map[string]any)
			us, _ := rec["udpem"].(map[string]any)
			for _, k := range []string{"recovery_ms", "time_to_death_ms", "post_recovery_mib_s", "survived", "stall_ms", "seconds_flowing_after_recovery"} {
				delete(rec, k)
			}
			resilience(rec, sc, dr, us)
		}
		nb, _ := json.Marshal(rec)
		outLines = append(outLines, string(nb))
	}
	_ = os.WriteFile(path, []byte(strings.Join(outLines, "\n")+"\n"), 0o644)
}
