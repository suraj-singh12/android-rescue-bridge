package personal

import (
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// TestFallbackBudget checks the phone-enforced limits that keep the
// fallback inside ntfy.sh's published attachment limits.
func TestFallbackBudget(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	var b FbBudget
	if ok, _ := b.Allow(rendezvous.FbChunkSize, now); !ok {
		t.Fatal("fresh budget refused one chunk")
	}
	b.WindowUsed = rendezvous.FbPerWindow - 10
	b.DayUsed = b.WindowUsed
	ok, after := b.Allow(rendezvous.FbChunkSize, now)
	if ok || after != b.WindowStart+rendezvous.FbPaceMs {
		t.Fatalf("window limit: ok=%v after=%d", ok, after)
	}
	later := now.Add(3*time.Hour + time.Second)
	if ok, _ := b.Allow(rendezvous.FbChunkSize, later); !ok {
		t.Fatal("window did not roll after 3 h")
	}
	b.DayUsed = rendezvous.FbPerDay - 10
	if ok, after := b.Allow(rendezvous.FbChunkSize, later); ok || after != b.DayStart+24*3600*1000 {
		t.Fatalf("daily byte limit: ok=%v", ok)
	}
	b.DayUsed, b.DayMsgs = 0, rendezvous.FbMsgsPerDay
	if ok, _ := b.Allow(1, later); ok {
		t.Fatal("daily message limit not enforced")
	}
	if ok, _ := b.Allow(1, later.Add(25*time.Hour)); !ok {
		t.Fatal("day did not roll")
	}
}
