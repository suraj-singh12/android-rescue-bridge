package harness

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

func runManual(t *testing.T, ph, dk netsim.NAT, mode Mode) (string, error) {
	sim, err := netsim.New(ph, dk, netsim.Impair{})
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	dir := t.TempDir()
	p, err := NewPair(context.Background(), Options{Mode: mode, Sim: sim, PhoneDir: filepath.Join(dir, "p"), DestDir: filepath.Join(dir, "d"), P2PTimeout: 8 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := p.Client.Connect(ctx); err != nil {
		return "", err
	}
	r, err := p.Client.Download(ctx, "DCIM", "Camera/IMG_0001.jpg", p.Dest)
	if err != nil {
		return "", err
	}
	want, _ := synth.SHA256File(p.SourcePath("DCIM", "Camera/IMG_0001.jpg"))
	if r.SHA256 != want {
		t.Fatal("hash mismatch")
	}
	return p.Client.Path.Detail, nil
}

func TestVnetManualSignalingP2P(t *testing.T) {
	detail, err := runManual(t, netsim.PortRestricted, netsim.PortRestricted, ModeManual)
	if err != nil {
		t.Fatalf("port-restricted pair should connect: %v", err)
	}
	t.Logf("selected pair %s", detail)
	if _, err := runManual(t, netsim.Symmetric, netsim.Symmetric, ModeManual); err == nil {
		t.Fatal("symmetric/symmetric should not connect without a relay")
	}
}

func TestRelayAndProductPaths(t *testing.T) {
	if testing.Short() {
		t.Skip("needs workerd")
	}
	r, err := relayproc.Start(context.Background(), nil)
	if err != nil {
		t.Skipf("relay unavailable: %v", err)
	}
	defer r.Stop()
	for _, tc := range []struct {
		ph, dk netsim.NAT
		mode   Mode
		want   string
	}{
		{netsim.Symmetric, netsim.Symmetric, ModeProduct, "relay"},
		{netsim.PortRestricted, netsim.PortRestricted, ModeProduct, "p2p"},
		{netsim.UDPBlocked, netsim.Open, ModeProduct, "relay"},
		{netsim.PortRestricted, netsim.PortRestricted, ModeRelayOnly, "relay"},
	} {
		sim, err := netsim.New(tc.ph, tc.dk, netsim.Impair{})
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		p, err := NewPair(context.Background(), Options{Mode: tc.mode, Sim: sim, RelayURL: r.URL, PhoneDir: filepath.Join(dir, "p"), DestDir: filepath.Join(dir, "d")})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		start := time.Now()
		if err := p.Client.Connect(ctx); err != nil {
			t.Fatalf("%v: %v (log tail %v)", tc, err, tail(r.Log()))
		}
		res, err := p.Client.Download(ctx, "DCIM", "Camera/VID_0001.mp4", p.Dest)
		want, _ := synth.SHA256File(p.SourcePath("DCIM", "Camera/VID_0001.mp4"))
		if err != nil || res.SHA256 != want {
			t.Fatalf("%v: %v", tc, err)
		}
		t.Logf("%s/%s %s -> %s (%s) %s, dials %+v", tc.ph, tc.dk, tc.mode, p.Client.Path.Kind, p.Client.Path.Detail, time.Since(start), p.Dials)
		if p.Client.Path.Kind != tc.want {
			t.Errorf("%v: path %s", tc, p.Client.Path.Kind)
		}
		cancel()
		p.Close()
		sim.Close()
	}
}

func tail(s []string) []string {
	if len(s) > 15 {
		return s[len(s)-15:]
	}
	return s
}
