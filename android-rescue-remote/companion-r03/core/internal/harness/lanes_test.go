package harness

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// SR-03: the phone serves at most transport.MaxExtraLanes extra lanes per
// direct session; further lanes are closed (manual signaling, loopback).
func TestPhoneCapsExtraLanes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()
	p, err := NewPair(ctx, Options{Mode: ModeManual, PhoneDir: filepath.Join(dir, "phone"), DestDir: filepath.Join(dir, "desk"),
		Idle: 4 * time.Second, ReconnectWindow: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if p.Client.Path.Kind != transport.PathP2P {
		t.Fatalf("path %s, want p2p", p.Client.Path.Kind)
	}
	var lanes []*desktop.Client
	for i := 0; i < transport.MaxExtraLanes; i++ {
		l, err := p.Client.NewLane(ctx)
		if err != nil {
			t.Fatalf("lane %d within the cap refused: %v", i+1, err)
		}
		lanes = append(lanes, l)
	}
	lctx, lcancel := context.WithTimeout(ctx, 10*time.Second)
	defer lcancel()
	if l, err := p.Client.NewLane(lctx); err == nil {
		l.Close()
		t.Fatal("lane beyond the cap was served")
	}
	// A freed slot can be used again.
	lanes[0].Close()
	time.Sleep(300 * time.Millisecond)
	l, err := p.Client.NewLane(ctx)
	if err != nil {
		t.Fatalf("lane after freeing a slot: %v", err)
	}
	l.Close()
	for _, l := range lanes[1:] {
		l.Close()
	}
	if got := p.Agent.Stats.Prompts.Load(); got != 1 {
		t.Fatalf("prompts = %d, want 1", got)
	}
}
