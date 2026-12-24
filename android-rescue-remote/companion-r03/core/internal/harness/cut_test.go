package harness

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netem"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
)

func TestRelayCutReconnectsQuickly(t *testing.T) {
	r, err := relayproc.Start(context.Background(), nil)
	if err != nil {
		t.Skip(err)
	}
	defer r.Stop()
	pp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", r.Port))
	dp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", r.Port))
	pp.SetRate(16_000_000)
	dp.SetRate(16_000_000)
	sim, _ := netsim.New(netsim.Symmetric, netsim.Symmetric, netsim.Impair{})
	defer sim.Close()
	dir := t.TempDir()
	p, err := NewPair(context.Background(), Options{Mode: ModeProduct, Sim: sim, RelayURL: "ws://" + dp.Addr, PhoneRelayURL: "ws://" + pp.Addr, PhoneDir: filepath.Join(dir, "p"), DestDir: filepath.Join(dir, "d"), Idle: 6 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := p.Client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	go func() {
		for p.Agent.Stats.BytesServed.Load() < 2<<20 {
			time.Sleep(5 * time.Millisecond)
		}
		dp.Cut(false)
	}()
	res, err := p.Client.Download(ctx, "DCIM", "Camera/VID_0001.mp4", p.Dest)
	if err != nil || !res.Verified || res.Reconnects != 1 {
		t.Fatalf("relay cut: %+v %v", res, err)
	}
	// Regression: a reconnecting desktop must not pair with the phone's
	// stale relay socket (previously cost ~14 s). Grace period is 1.5 s.
	if res.ReconnectTimes[0] > 3*time.Second {
		t.Fatalf("reconnect took %s", res.ReconnectTimes[0])
	}
}
