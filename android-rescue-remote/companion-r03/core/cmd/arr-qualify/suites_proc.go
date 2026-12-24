package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/procstat"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

type procRun struct {
	phoneOut, deskOut map[string]any
	deskErr           string
	phoneCPU, deskCPU time.Duration
	wall              time.Duration
	err               error
}

func lastJSON(b []byte, event string) map[string]any {
	var last map[string]any
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) == nil && (event == "" || m["event"] == event) {
			last = m
		}
	}
	return last
}

// runProcs runs one arr-phone + arr-desktop pair as separate OS processes.
func (q *Q) runProcs(ctx context.Context, phoneDir string, bigMiB int, deskArgs []string) (pr procRun) {
	dir, _ := os.MkdirTemp(q.work, "proc-")
	defer os.RemoveAll(dir)
	inv := filepath.Join(dir, "invite")
	phone := exec.CommandContext(ctx, filepath.Join(q.bin, "arr-phone"), "--synthetic", phoneDir, "--big-file-mib", fmt.Sprint(bigMiB),
		"--approve", "auto", "--relay", q.relay.URL, "--loopback", "--invite-file", inv, "--ttl", "1h")
	var pout, perr bytes.Buffer
	phone.Stdout, phone.Stderr = &pout, &perr
	if err := phone.Start(); err != nil {
		pr.err = err
		return pr
	}
	defer func() {
		_ = phone.Process.Signal(syscall.SIGTERM)
		_ = phone.Wait()
		pr.phoneOut = lastJSON(pout.Bytes(), "stopped")
		if phone.ProcessState != nil {
			pr.phoneCPU = phone.ProcessState.UserTime() + phone.ProcessState.SystemTime()
		}
	}()
	for i := 0; i < 400; i++ {
		if st, err := os.Stat(inv); err == nil && st.Size() > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	args := append([]string{"--invite-file", inv, "--loopback", "--out", filepath.Join(dir, "out")}, deskArgs...)
	desk := exec.CommandContext(ctx, filepath.Join(q.bin, "arr-desktop"), args...)
	desk.Env = append(os.Environ(), "ARR_RELAY_KEY="+relayproc.TestRelayKey)
	var dout, derr bytes.Buffer
	desk.Stdout, desk.Stderr = &dout, &derr
	t0 := time.Now()
	err := desk.Run()
	pr.wall = time.Since(t0)
	pr.deskOut = lastJSON(dout.Bytes(), "result")
	if desk.ProcessState != nil {
		pr.deskCPU = desk.ProcessState.UserTime() + desk.ProcessState.SystemTime()
	}
	if err != nil {
		pr.err = err
		e := derr.String()
		if len(e) > 2000 {
			e = e[len(e)-2000:]
		}
		pr.deskErr = e
	}
	return pr
}

// relayRSS samples the resident memory of the workerd runtime process
// (excluding the wrangler/node supervisor) while a test runs.
func (q *Q) relayRSS(stop <-chan struct{}) *atomic.Int64 {
	var peak atomic.Int64
	go func() {
		for {
			var sum int64
			for _, pid := range q.relay.Pids() {
				comm, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
				if strings.TrimSpace(string(comm)) != "workerd" {
					continue
				}
				if v := procstat.KB(pid, "VmRSS"); v > 0 {
					sum += v
				}
			}
			if sum > peak.Load() {
				peak.Store(sum)
			}
			select {
			case <-stop:
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}()
	return &peak
}

func download0(out map[string]any) map[string]any {
	if out == nil {
		return nil
	}
	ds, _ := out["downloads"].([]any)
	if len(ds) == 0 {
		return nil
	}
	d, _ := ds[0].(map[string]any)
	return d
}

func procRec(pr procRun, srcSHA string) Rec {
	r := Rec{"wall_ms": pr.wall.Milliseconds(), "phone_cpu_ms": pr.phoneCPU.Milliseconds(), "desktop_cpu_ms": pr.deskCPU.Milliseconds()}
	if pr.err != nil {
		r["ok"], r["err"] = false, pr.err.Error()+" "+lastLine(pr.deskErr)
	}
	if pr.phoneOut != nil {
		r["phone_peak_rss_mib"] = pr.phoneOut["peak_rss_mib"]
		r["phone_prompts"] = pr.phoneOut["prompts"]
	}
	if o := pr.deskOut; o != nil {
		r["desktop_peak_rss_mib"] = o["peak_rss_mib"]
		r["connect_ms"] = o["connect_ms"]
		if p, ok := o["path"].(map[string]any); ok {
			r["path"], r["detail"] = p["kind"], p["detail"]
		}
		if rt, ok := o["rtt_ms"].([]any); ok {
			var xs []float64
			for _, v := range rt {
				if f, ok := v.(float64); ok {
					xs = append(xs, f)
				}
			}
			r["rtt_ms"] = round(median(xs), 3)
		}
		if d := download0(o); d != nil {
			res, _ := d["result"].(map[string]any)
			r["mib_s"] = round(toF(d["mib_per_s"]), 1)
			if res != nil {
				r["bytes"] = res["size"]
				r["reconnects"] = res["reconnects"]
				r["resumed_from"] = res["resumed_from"]
				r["paths_used"] = res["paths"]
				if rts, ok := res["reconnect_ns"].([]any); ok {
					var ms []float64
					for _, v := range rts {
						ms = append(ms, round(toF(v)/1e6, 1))
					}
					r["reconnect_ms"] = ms
				}
				r["sha_ok"] = res["sha256"] == srcSHA && res["verified"] == true
			}
			if e, _ := d["error"].(string); e != "" {
				r["err"] = e
			}
		}
	}
	if _, has := r["ok"]; !has {
		r["ok"] = r["sha_ok"] == true
	}
	return r
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}

func toF(v any) float64 { f, _ := v.(float64); return f }

func prepBig(dir string, mib int) (string, error) {
	if _, err := synth.Phone(dir); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "Bench", "big.bin")
	if st, err := os.Stat(p); err != nil || st.Size() != int64(mib)<<20 {
		_ = os.Remove(p)
		return synth.WriteFile(p, int64(mib)<<20, 4242)
	}
	return synth.SHA256File(p)
}

func suiteLarge(ctx context.Context, q *Q) {
	q.measureIdleWorkerd()
	mib := 1024
	if q.quick {
		mib = 128
	}
	dir := filepath.Join(q.work, "large-phone")
	sha, err := prepBig(dir, mib)
	if err != nil {
		q.ev.Write("large", Rec{"case": "prepare", "ok": false, "err": err.Error()})
		return
	}
	interrupt := int64(mib) << 20 * 4 / 10
	cases := []struct {
		name string
		args []string
	}{
		{"p2p-loopback-clean", []string{"--get", "Bench:big.bin"}},
		{"p2p-loopback-interrupt40", []string{"--get", "Bench:big.bin", "--interrupt-at", fmt.Sprint(interrupt)}},
		{"relay-clean", []string{"--get", "Bench:big.bin", "--p2p=false"}},
		{"relay-interrupt40", []string{"--get", "Bench:big.bin", "--p2p=false", "--interrupt-at", fmt.Sprint(interrupt)}},
	}
	for _, c := range cases {
		stop := make(chan struct{})
		peak := q.relayRSS(stop)
		pr := q.runProcs(ctx, dir, mib, c.args)
		close(stop)
		r := procRec(pr, sha)
		r["case"], r["size_mib"], r["workerd_peak_rss_mib"], r["workerd_idle_rss_mib"] = c.name, mib, round(float64(peak.Load())/1024, 1), q.idleWorkerd
		q.ev.Write("large", r)
	}
}

func suiteConcurrency(ctx context.Context, q *Q) {
	ns := []int{10, 25}
	mib := 32
	if q.quick {
		ns, mib = []int{4}, 8
	}
	dir := filepath.Join(q.work, "conc-phone")
	sha, err := prepBig(dir, mib)
	if err != nil {
		q.ev.Write("concurrency", Rec{"case": "prepare", "ok": false, "err": err.Error()})
		return
	}
	for _, mode := range []string{"relay", "p2p-loopback"} {
		for _, n := range ns {
			args := []string{"--get", "Bench:big.bin"}
			if mode == "relay" {
				args = append(args, "--p2p=false")
			}
			stop := make(chan struct{})
			peak := q.relayRSS(stop)
			var mu sync.Mutex
			var recs []Rec
			var wg sync.WaitGroup
			t0 := time.Now()
			for i := 0; i < n; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					r := procRec(q.runProcs(ctx, dir, mib, args), sha)
					mu.Lock()
					recs = append(recs, r)
					mu.Unlock()
				}()
			}
			wg.Wait()
			wall := time.Since(t0)
			close(stop)
			okN := 0
			var drss, prss, rates []float64
			for i, r := range recs {
				if r["ok"] == true {
					okN++
				}
				drss = append(drss, toF(r["desktop_peak_rss_mib"]))
				prss = append(prss, toF(r["phone_peak_rss_mib"]))
				rates = append(rates, toF(r["mib_s"]))
				r["case"], r["pair"], r["sessions"] = fmt.Sprintf("%s|n=%d|pair", mode, n), i, n
				q.ev.Write("concurrency_pairs", r)
			}
			q.ev.Write("concurrency", Rec{"case": fmt.Sprintf("%s|n=%d", mode, n), "sessions": n, "ok": okN == n, "succeeded": okN,
				"wall_ms": wall.Milliseconds(), "aggregate_mib_s": round(float64(n*mib)/wall.Seconds(), 1),
				"per_session_mib_s_median": round(median(rates), 1), "desktop_rss_mib_median": round(median(drss), 1),
				"phone_rss_mib_median": round(median(prss), 1), "workerd_peak_rss_mib": round(float64(peak.Load())/1024, 1), "workerd_idle_rss_mib": q.idleWorkerd, "size_mib": mib})
		}
	}
}

func (q *Q) measureIdleWorkerd() {
	stop := make(chan struct{})
	p := q.relayRSS(stop)
	time.Sleep(600 * time.Millisecond)
	close(stop)
	q.idleWorkerd = round(float64(p.Load())/1024, 1)
}
