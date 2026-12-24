package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
)

func TestRelayRoomByteBudgetIsEnforced(t *testing.T) {
	r, err := relayproc.Start(context.Background(), map[string]string{"MAX_ROOM_BYTES": fmt.Sprint(4 << 20)})
	if err != nil {
		t.Skip(err)
	}
	defer r.Stop()
	sim, _ := netsim.New(netsim.Symmetric, netsim.Symmetric, netsim.Impair{})
	defer sim.Close()
	dir := t.TempDir()
	p, err := NewPair(context.Background(), Options{Mode: ModeProduct, Sim: sim, RelayURL: r.URL, PhoneDir: filepath.Join(dir, "p"), DestDir: filepath.Join(dir, "d"), ReconnectWindow: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := p.Client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := p.Client.Download(ctx, "DCIM", "Camera/VID_0001.mp4", p.Dest)
	if !errors.Is(err, desktop.ErrGaveUp) || res.Verified {
		t.Fatalf("budget not enforced: %+v %v", res, err)
	}
	// Bytes that reached the desktop are bounded by the room budget plus at
	// most one relay message. (The phone-side counter also includes bytes
	// still queued in its send window when the room closed.)
	parts, _ := filepath.Glob(filepath.Join(p.Dest, ".arr-partial", "*.part"))
	var got int64
	for _, f := range parts {
		if st, err := os.Stat(f); err == nil {
			got += st.Size()
		}
	}
	if got == 0 || got > 4<<20+256<<10 {
		t.Fatalf("desktop received %d bytes through a 4 MiB room budget", got)
	}
	if !strings.Contains(err.Error(), "byte budget") {
		t.Fatalf("cause not reported: %v", err)
	}
}
