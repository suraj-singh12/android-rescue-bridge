package phone

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
)

// SR-09: a large folder (here 10,000 entries with long names, over 1 MiB of
// JSON) is listed as a truncated prefix instead of failing completely.
func TestLargeListingIsTruncatedToFitOneFrame(t *testing.T) {
	ents := make([]Entry, 10000)
	for i := range ents {
		ents[i] = Entry{Name: fmt.Sprintf("PXL_%s_%05d.jpg", strings.Repeat("x", 100), i), Size: 4 << 20, Mtime: time.Unix(1_800_000_000, 0)}
	}
	b, err := encodeList(ents, 10000, proto.MaxFrame)
	if err != nil {
		t.Fatalf("listing failed: %v", err)
	}
	var r proto.ListResp
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if len(b) > proto.MaxFrame || !r.Truncated || len(r.Entries) == 0 || len(r.Entries) >= len(ents) {
		t.Fatalf("bytes=%d truncated=%v entries=%d", len(b), r.Truncated, len(r.Entries))
	}
	if r.Entries[len(r.Entries)-1].Name != ents[len(r.Entries)-1].Name {
		t.Fatal("not a prefix of the listing")
	}
	// The next entry would not have fitted: the prefix is maximal.
	if more, _ := json.Marshal(proto.ListResp{Entries: append(r.Entries, proto.Entry{Name: ents[len(r.Entries)].Name,
		Size: 4 << 20, Mtime: ents[0].Mtime.UnixNano()}), Truncated: true}); len(more) <= proto.MaxFrame {
		t.Fatal("prefix is not maximal")
	}
	// Small folders are unchanged and not marked truncated.
	if b, _ := encodeList(ents[:3], 10000, proto.MaxFrame); json.Unmarshal(b, &r) != nil || r.Truncated || len(r.Entries) != 3 {
		t.Fatalf("small listing changed: %s", b)
	}
}
