package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/harness"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

// suiteLoss measures the R0.2 packet-loss weakness on the full product
// stack (direct ICE+QUIC path, recovery protocol, verification) and the
// R0.3 remedy: parallel QUIC lanes on one ICE session, each with its own
// congestion controller. Workload: 8 synthetic 1 MiB photos.
func suiteLoss(ctx context.Context, q *Q) {
	ms := time.Millisecond
	cases := []struct {
		name string
		imp  netsim.Impair
	}{
		{"rtt50", netsim.Impair{OneWayDelay: 25 * ms}},
		{"rtt50-loss1", netsim.Impair{OneWayDelay: 25 * ms, LossPct: 1}},
		{"rtt50-loss5", netsim.Impair{OneWayDelay: 25 * ms, LossPct: 5}},
		{"rtt50-loss10", netsim.Impair{OneWayDelay: 25 * ms, LossPct: 10}},
		{"rtt50-20mbps", netsim.Impair{OneWayDelay: 25 * ms, RateBps: 20_000_000}},
	}
	trials := q.trials
	if q.quick {
		cases, trials = cases[:2], 1
	}
	var items []desktop.Item
	for i := 1; i <= 8; i++ {
		items = append(items, desktop.Item{Scope: "DCIM", Path: fmt.Sprintf("Burst/BURST_%04d.jpg", i)})
	}
	for _, cs := range cases {
		for _, lanes := range []int{1, 4} {
			for t := 0; t < trials; t++ {
				r := Rec{"case": fmt.Sprintf("%s|lanes=%d", cs.name, lanes), "lanes": lanes, "trial": t,
					"one_way_delay_ms": cs.imp.OneWayDelay.Milliseconds(), "loss_pct": cs.imp.LossPct, "rate_bps": cs.imp.RateBps}
				func() {
					sim, err := netsim.New(netsim.PortRestricted, netsim.PortRestricted, cs.imp)
					if err != nil {
						r["ok"], r["err"] = false, err.Error()
						return
					}
					defer sim.Close()
					dir, _ := os.MkdirTemp(q.work, "loss-")
					defer os.RemoveAll(dir)
					p, err := harness.NewPair(ctx, harness.Options{Mode: harness.ModeDirectOnly, Sim: sim, RelayURL: q.relay.URL,
						PhoneDir: filepath.Join(q.work, "phone-shared"), DestDir: filepath.Join(dir, "dest"), Idle: 20 * time.Second})
					if err != nil {
						r["ok"], r["err"] = false, err.Error()
						return
					}
					defer p.Close()
					tctx, cancel := context.WithTimeout(ctx, 150*time.Second)
					defer cancel()
					if err := p.Client.Connect(tctx); err != nil {
						r["ok"], r["err"] = false, err.Error()
						return
					}
					r["path"], r["detail"] = p.Client.Path.Kind, p.Client.Path.Detail
					t0 := time.Now()
					res := p.Client.DownloadMany(tctx, items, p.Dest, lanes)
					el := time.Since(t0)
					okN, used := 0, map[int]bool{}
					var bytes int64
					for _, x := range res {
						want, _ := synth.SHA256File(p.SourcePath(x.Item.Scope, x.Item.Path))
						if x.Err == "" && x.Result.SHA256 == want {
							okN++
							bytes += x.Result.Size
						}
						used[x.Lane] = true
					}
					r["files_ok"], r["lanes_used"], r["transfer_ms"] = okN, len(used), el.Milliseconds()
					r["mib_s"] = round(float64(bytes)/(1<<20)/el.Seconds(), 3)
					r["phone_prompts"] = p.Agent.Stats.Prompts.Load()
					r["ok"] = okN == len(items) && p.Agent.Stats.Prompts.Load() == 1
				}()
				q.ev.Write("loss", r)
			}
		}
	}
}
