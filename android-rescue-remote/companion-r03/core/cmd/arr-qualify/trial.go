package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/harness"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

type trialOpts struct {
	Case          string
	Phone, Desk   netsim.NAT
	Imp           netsim.Impair
	Mode          harness.Mode
	Scope, Path   string
	RelayURL      string
	PhoneRelayURL string
	RelayKey      string
	Timeout       time.Duration
	Idle          time.Duration
	Grace         time.Duration
	P2PTimeout    time.Duration
	Window        time.Duration
	// During runs concurrently with the download (fault injection).
	During func(ctx context.Context, p *harness.Pair, sim *netsim.Sim, ev Rec)
	Extra  Rec
	NoSim  bool
}

func (q *Q) trial(ctx context.Context, o trialOpts) Rec {
	r := Rec{"case": o.Case, "phone": string(o.Phone), "desktop": string(o.Desk), "mode": string(o.Mode)}
	for k, v := range o.Extra {
		r[k] = v
	}
	if o.Imp != (netsim.Impair{}) {
		r["one_way_delay_ms"] = o.Imp.OneWayDelay.Milliseconds()
		r["loss_pct"] = o.Imp.LossPct
		r["rate_bps"] = o.Imp.RateBps
	}
	if o.Scope == "" {
		o.Scope = "DCIM"
	}
	if o.Path == "" {
		o.Path = "Camera/IMG_0001.jpg"
	}
	if o.Timeout == 0 {
		o.Timeout = 60 * time.Second
	}
	if o.RelayURL == "" {
		o.RelayURL = q.relay.URL
	}
	var sim *netsim.Sim
	if !o.NoSim {
		var err error
		sim, err = netsim.New(o.Phone, o.Desk, o.Imp)
		if err != nil {
			r["ok"], r["err"] = false, "sim: "+err.Error()
			return r
		}
		defer sim.Close()
	}
	dir, _ := os.MkdirTemp(q.work, "t-")
	defer os.RemoveAll(dir)
	// Share one synthetic phone tree per process to avoid regenerating data.
	phoneDir := filepath.Join(q.work, "phone-shared")
	p, err := harness.NewPair(ctx, harness.Options{Mode: o.Mode, Sim: sim, RelayURL: o.RelayURL, PhoneRelayURL: o.PhoneRelayURL, RelayKey: o.RelayKey,
		PhoneDir: phoneDir, DestDir: filepath.Join(dir, "dest"), Idle: o.Idle, Grace: o.Grace, P2PTimeout: o.P2PTimeout,
		ReconnectWindow: o.Window})
	if err != nil {
		r["ok"], r["err"] = false, "pair: "+err.Error()
		return r
	}
	defer p.Close()
	tctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	t0 := time.Now()
	err = p.Client.Connect(tctx)
	r["connect_ms"] = time.Since(t0).Milliseconds()
	r["dials"] = p.DialLog()
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	r["path"], r["detail"] = p.Client.Path.Kind, p.Client.Path.Detail
	var rtts []float64
	for i := 0; i < 5; i++ {
		if d, err := p.Client.Ping(tctx); err == nil {
			rtts = append(rtts, float64(d.Microseconds())/1000)
		}
	}
	r["rtt_ms"] = round(median(rtts), 2)
	faults := Rec{}
	duringDone := make(chan struct{})
	if o.During != nil {
		go func() { defer close(duringDone); o.During(tctx, p, sim, faults) }()
	} else {
		close(duringDone)
	}
	t1 := time.Now()
	res, err := p.Client.Download(tctx, o.Scope, o.Path, p.Dest)
	el := time.Since(t1)
	select {
	case <-duringDone:
	case <-time.After(30 * time.Second):
		r["fault_injector_timeout"] = true
	}
	for k, v := range faults {
		r[k] = v
	}
	r["transfer_ms"] = el.Milliseconds()
	r["dials"] = p.DialLog()
	r["paths_used"] = res.Paths
	r["reconnects"] = res.Reconnects
	if len(res.ReconnectTimes) > 0 {
		var ms []float64
		for _, d := range res.ReconnectTimes {
			ms = append(ms, float64(d.Milliseconds()))
		}
		r["reconnect_ms"] = ms
	}
	r["resumed_from"] = res.ResumedFrom
	if fe, ok := r["fault_end_unix_ms"].(int64); ok && len(res.ReconnectedAt) > 0 {
		r["resumed_after_fault_end_ms"] = res.ReconnectedAt[len(res.ReconnectedAt)-1] - fe
	}
	if fs, ok := r["fault_start_unix_ms"].(int64); ok && len(res.ReconnectedAt) > 0 {
		r["resumed_after_fault_start_ms"] = res.ReconnectedAt[len(res.ReconnectedAt)-1] - fs
	}
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	want, _ := synth.SHA256File(p.SourcePath(o.Scope, o.Path))
	got, _ := synth.SHA256File(res.SavedAs)
	r["sha_ok"] = want == res.SHA256 && got == want
	r["bytes"] = res.Size
	r["mib_s"] = round(float64(res.Size)/(1<<20)/el.Seconds(), 2)
	r["ok"] = r["sha_ok"] == true
	if r["ok"] != true {
		r["err"] = fmt.Sprintf("integrity: want %s got %s", want, got)
	}
	r["phone_prompts"] = p.Agent.Stats.Prompts.Load()
	return r
}

// waitServed blocks until the phone has served at least n bytes.
func waitServed(ctx context.Context, p *harness.Pair, n int64) bool {
	for p.Agent.Stats.BytesServed.Load() < n {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Millisecond):
		}
	}
	return true
}

func errClass(s string) string {
	switch {
	case s == "":
		return ""
	case strings.Contains(s, "disabled by its operator"):
		return "relay-disabled"
	case strings.Contains(s, "admission token"):
		return "relay-bad-token"
	case strings.Contains(s, "rate limit"):
		return "relay-rate-limited"
	case strings.Contains(s, "quota"):
		return "relay-quota"
	case strings.Contains(s, "byte budget"):
		return "relay-byte-budget"
	case strings.Contains(s, "relay unavailable"):
		return "relay-unavailable"
	case strings.Contains(s, "ICE failed"):
		return "ice-failed"
	case strings.Contains(s, "pinned"):
		return "pin-mismatch"
	}
	return "other"
}
