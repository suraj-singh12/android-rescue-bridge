// arr-qualify runs the R0.2 connectivity qualification suites and writes
// raw JSONL evidence. All networks are simulated (Pion vnet, userspace TCP
// proxy) and the relay runs locally under workerd. Results are simulation
// evidence only, never physical-device evidence.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/synth"
)

// Rec is one evidence record.
type Rec map[string]any

// Evidence writes JSONL files per suite.
type Evidence struct {
	dir   string
	mu    sync.Mutex
	files map[string]*os.File
}

func (e *Evidence) Write(suite string, r Rec) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f, ok := e.files[suite]
	if !ok {
		var err error
		f, err = os.OpenFile(filepath.Join(e.dir, suite+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			panic(err)
		}
		e.files[suite] = f
	}
	r["suite"] = suite
	r["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
	b, _ := json.Marshal(r)
	f.Write(append(b, '\n'))
	status := "PASS"
	if ok, _ := r["ok"].(bool); !ok {
		status = "FAIL"
	}
	if exp, has := r["expected_ok"].(bool); has {
		if ok, _ := r["ok"].(bool); ok == exp {
			status = "AS-EXPECTED(" + status + ")"
		} else {
			status = "UNEXPECTED(" + status + ")"
		}
	}
	fmt.Fprintf(os.Stderr, "[%s] %-10s %-40v %s %v\n", time.Now().Format("15:04:05"), suite, r["case"], status, short(r))
}

func short(r Rec) string {
	var parts []string
	for _, k := range []string{"path", "detail", "connect_ms", "mib_s", "rtt_ms", "reconnect_ms", "err"} {
		if v, ok := r[k]; ok && v != "" && v != nil {
			parts = append(parts, fmt.Sprintf("%s=%v", k, v))
		}
	}
	s := strings.Join(parts, " ")
	if len(s) > 220 {
		s = s[:220]
	}
	return s
}

func (e *Evidence) Close() {
	for _, f := range e.files {
		f.Close()
	}
}

type suite struct {
	name string
	run  func(ctx context.Context, q *Q)
	desc string
}

// Q is shared state for suites.
type Q struct {
	ev          *Evidence
	relay       *relayproc.Relay
	trials      int
	parallel    int
	work        string
	bin         string
	quick       bool
	idleWorkerd float64
}

var suites = []suite{
	{"doctor", suiteDoctor, "R0.1 failure hypotheses reproduced and runtime STUN reachability"},
	{"nat", suiteNAT, "NAT/CGNAT/UDP-blocked matrix across connectivity modes"},
	{"impair", suiteImpair, "latency, loss and bandwidth on direct and relayed paths"},
	{"resilience", suiteResilience, "interruptions, blackouts and network changes with resume"},
	{"relayfail", suiteRelayFail, "relay outage, quota exhaustion, byte budget, ciphertext-only, impostor"},
	{"large", suiteLarge, "1 GiB transfers with interruption and resume (separate processes)"},
	{"concurrency", suiteConcurrency, "concurrent sessions and resource use (separate processes)"},
	{"bench", suiteBench, "raw path throughput on loopback (comparable with iroh/libdatachannel benches)"},
}

func main() {
	out := flag.String("out", "evidence/run", "evidence directory")
	only := flag.String("suites", "all", "comma-separated suites or 'all'")
	trials := flag.Int("trials", 3, "trials per case")
	par := flag.Int("parallel", 6, "parallel trials for matrix suites")
	quick := flag.Bool("quick", false, "reduced sizes for a fast smoke run")
	flag.Parse()

	must(os.MkdirAll(*out, 0o755))
	work, err := os.MkdirTemp("", "arr-qualify-")
	must(err)
	defer os.RemoveAll(work)
	exe, _ := os.Executable()
	q := &Q{ev: &Evidence{dir: *out, files: map[string]*os.File{}}, trials: *trials, parallel: *par, work: work,
		bin: filepath.Dir(exe), quick: *quick}
	defer q.ev.Close()
	writeEnv(*out)
	if _, err := synth.Phone(filepath.Join(work, "phone-shared")); err != nil {
		must(err)
	}

	ctx := context.Background()
	q.relay, err = relayproc.Start(ctx, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "relay start failed:", err)
		os.Exit(1)
	}
	defer q.relay.Stop()
	fmt.Fprintf(os.Stderr, "local workerd relay at %s\n", q.relay.URL)

	sel := map[string]bool{}
	for _, s := range strings.Split(*only, ",") {
		sel[strings.TrimSpace(s)] = true
	}
	for _, s := range suites {
		if !sel["all"] && !sel[s.name] {
			continue
		}
		fmt.Fprintf(os.Stderr, "=== suite %s: %s\n", s.name, s.desc)
		t0 := time.Now()
		s.run(ctx, q)
		q.ev.Write("suites", Rec{"case": s.name, "ok": true, "elapsed_s": time.Since(t0).Seconds()})
	}
	_ = os.WriteFile(filepath.Join(*out, "relay-"+strings.ReplaceAll(*only, ",", "+")+".log"), []byte(strings.Join(q.relay.Log(), "\n")), 0o644)
}

func writeEnv(dir string) {
	env := map[string]any{
		"generated": time.Now().UTC().Format(time.RFC3339),
		"go":        runtime.Version(), "goos": runtime.GOOS, "goarch": runtime.GOARCH, "cpus": runtime.NumCPU(),
		"evidence_class": "SIMULATION — Pion vnet virtual networks, userspace TCP proxy, local workerd. Not physical-device evidence.",
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		deps := map[string]string{}
		for _, d := range bi.Deps {
			if strings.Contains(d.Path, "pion") || strings.Contains(d.Path, "websocket") {
				deps[d.Path] = d.Version
			}
		}
		env["deps"] = deps
	}
	if b, err := os.ReadFile("/proc/version"); err == nil {
		env["kernel"] = strings.TrimSpace(string(b))
	}
	if b, err := exec.Command("node", "--version").Output(); err == nil {
		env["node"] = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("relay-worker/node_modules/wrangler/package.json"); err == nil {
		var p struct{ Version string }
		_ = json.Unmarshal(b, &p)
		env["wrangler"] = p.Version
	}
	if b, err := os.ReadFile("relay-worker/node_modules/workerd/package.json"); err == nil {
		var p struct{ Version string }
		_ = json.Unmarshal(b, &p)
		env["workerd"] = p.Version
	}
	b, _ := json.MarshalIndent(env, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "env.json"), b, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "env-"+time.Now().UTC().Format("150405")+".json"), b, 0o644)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "arr-qualify:", err)
		os.Exit(1)
	}
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func round(x float64, d int) float64 {
	p := 1.0
	for i := 0; i < d; i++ {
		p *= 10
	}
	return float64(int64(x*p+0.5)) / p
}

// pool runs jobs with bounded parallelism.
func pool(n int, jobs []func()) {
	sem := make(chan struct{}, n)
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j func()) { defer wg.Done(); defer func() { <-sem }(); j() }(j)
	}
	wg.Wait()
}
