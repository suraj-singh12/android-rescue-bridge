package saved

import (
	"fmt"
	"strings"
	"testing"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
)

func journal(t *testing.T, items []remote.ItemState) *remote.Journal {
	t.Helper()
	j, err := remote.NewJournal(remote.Spec{Device: "abcdef012345", Kind: "backup", Filter: "all", Dest: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	j.Mutate(func(j *remote.Journal) { j.Items = items })
	return j
}

func TestFromJournalStatesAndStaleVersions(t *testing.T) {
	j := journal(t, []remote.ItemState{
		{Scope: "DCIM", Path: "a.jpg", Size: 1, State: remote.ItemDone, SHA256: "new", SavedAs: "/x/a.jpg"},
		{Scope: "DCIM", Path: "b.jpg", Size: 2, State: remote.ItemSkipped},
		{Scope: "DCIM", Path: "c.jpg", Size: 3, State: remote.ItemPending},            // changed, not copied yet
		{Scope: "DCIM", Path: "d.jpg", Size: 4, State: remote.ItemPending},            // new, not copied yet
		{Scope: "Documents", Path: "link.db", State: remote.ItemFailed, Err: "scope"}, // refused by the phone
	})
	man := map[string]remote.ManifestEntry{
		"DCIM/b.jpg": {Size: 2, SHA256: "bb", SavedAs: "/x/b.jpg"},
		"DCIM/c.jpg": {Size: 3, SHA256: "old-c", SavedAs: "/x/c.jpg"},
	}
	m, src := FromJournal(j, man, "Phone")
	if m.Complete || m.Pending != 2 || m.Failed != 1 || len(m.Files) != 3 {
		t.Fatalf("manifest: complete=%v pending=%d failed=%d files=%d", m.Complete, m.Pending, m.Failed, len(m.Files))
	}
	for _, f := range m.Files {
		if f.Path == "c.jpg" && (!f.Stale || f.SHA256 != "old-c") {
			t.Fatalf("pending change must keep the previous verified version, marked stale: %+v", f)
		}
	}
	if src["DCIM/a.jpg"] != "/x/a.jpg" || src["DCIM/b.jpg"] != "/x/b.jpg" {
		t.Fatalf("sources: %v", src)
	}
	// A refused file alone does not make a copy partial.
	j2 := journal(t, []remote.ItemState{{Scope: "D", Path: "x", State: remote.ItemDone, SHA256: "h", SavedAs: "/x"},
		{Scope: "D", Path: "y", State: remote.ItemFailed, Err: "scope"}})
	if m2, _ := FromJournal(j2, nil, "Phone"); !m2.Complete || m2.Failed != 1 {
		t.Fatalf("refused file: %+v", m2)
	}
}

func files(n int, tag string) []File {
	var fs []File
	for i := 0; i < n; i++ {
		fs = append(fs, File{Scope: "D", Path: fmt.Sprintf("f%03d", i), SHA256: tag + fmt.Sprint(i)})
	}
	return fs
}

func TestCompareFlagsMassChanges(t *testing.T) {
	prev := &Manifest{Files: files(40, "a"), Complete: true}
	cur := Manifest{Files: append(files(38, "a"), File{Scope: "D", Path: "new", SHA256: "n"}), Complete: true}
	Compare(prev, &cur)
	if cur.Added != 1 || cur.Deleted != 2 || cur.Changed != 0 || cur.Unusual {
		t.Fatalf("small change: %+v", cur)
	}
	mass := Manifest{Files: files(40, "ransom"), Complete: true}
	Compare(prev, &mass)
	if mass.Changed != 40 || !mass.Unusual {
		t.Fatalf("mass rewrite not flagged: %+v", mass)
	}
	gone := Manifest{Files: files(5, "a"), Complete: true}
	Compare(prev, &gone)
	if gone.Deleted != 35 || !gone.Unusual {
		t.Fatalf("mass deletion not flagged: %+v", gone)
	}
	// A partial copy cannot tell deletions from files not listed yet.
	part := Manifest{Files: files(5, "a"), Complete: false, Pending: 35}
	Compare(prev, &part)
	if part.Deleted != 0 || part.Unusual {
		t.Fatalf("partial copy counted deletions: %+v", part)
	}
	small := Manifest{Files: files(1, "z"), Complete: true}
	Compare(&Manifest{Files: files(10, "a")}, &small)
	if small.Unusual {
		t.Fatal("tiny folders must not be flagged")
	}
}

func TestDescribeHidesCredentials(t *testing.T) {
	for in, want := range map[string]string{
		"rest:https://alice:s3cret@nas.local:8000/phone": "Your server nas.local:8000/phone",
		"rclone:onedrive:AndroidRescue":                  "Your storage “onedrive” (rclone)",
		"sftp:alice@nas.local:/backups/ar":               "Your computer nas.local (SFTP)",
		"/Volumes/USB/Android Rescue":                    "/Volumes/USB/Android Rescue",
	} {
		got := Describe(in)
		if got != want || strings.Contains(got, "s3cret") || strings.Contains(got, "alice") {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestSafeNames(t *testing.T) {
	for _, p := range []string{"../x", "/abs", "a/../b", "a\\b", "", "."} {
		if safePath(p) {
			t.Errorf("unsafe path accepted: %q", p)
		}
	}
	for _, s := range []string{".arr-saved-copy.json", "..", "a/b", ""} {
		if safeScope(s) {
			t.Errorf("unsafe scope accepted: %q", s)
		}
	}
	if !safePath("DCIM/Camera/IMG 1 [a].jpg") || !safeScope("DCIM") {
		t.Fatal("ordinary names rejected")
	}
}
