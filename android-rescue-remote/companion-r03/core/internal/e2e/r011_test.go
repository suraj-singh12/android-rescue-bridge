package e2e

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// sharedEnv starts an approved broad window over a synthetic "internal
// storage" with Android's protected folders present on disk.
func sharedEnv(t *testing.T, changes bool) (*wenv, string) {
	t.Helper()
	root := t.TempDir()
	vol := filepath.Join(root, "emulated0")
	for _, d := range []string{"DCIM/Camera", "Download", "Documents", "Recordings", "Android/data/com.bank.app", "Android/obb/game",
		"Android/media/com.app", "Music/Ünïcødé 名前"} {
		if err := os.MkdirAll(filepath.Join(vol, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for f, body := range map[string]string{"DCIM/Camera/IMG_1.jpg": "photo", "Download/report.pdf": "pdf",
		"Android/data/com.bank.app/token.db": "secret", "Android/obb/game/main.obb": "obb", "Android/media/com.app/song.mp3": "media",
		"Music/Ünïcødé 名前/トラック 01.flac": "audio"} {
		if err := os.WriteFile(filepath.Join(vol, f), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sd := filepath.Join(root, "sdcard")
	_ = os.MkdirAll(filepath.Join(sd, "DCIM"), 0o700)
	src, err := phone.NewSharedSource([]phone.SharedRoot{{Name: "Internal storage", Path: vol}, {Name: "SD card", Path: sd}})
	if err != nil {
		t.Fatal(err)
	}
	seed := randomBytes(32)
	id, _ := secure.FromSeed("arr-desktop", time.Hour, seed)
	w := &phone.PersonalWindow{Seed: randomBytes(32), Secret: randomBytes(16), Pin: id.Fingerprint[:]}
	cfg := phone.Config{Window: w, Source: src, TTL: 10 * time.Minute, IdleTimeout: 5 * time.Second,
		Approver: func(context.Context, phone.ApprovalRequest) bool { return false }}
	if changes {
		cfg.Change = &phone.Change{Writer: src, Scopes: []string{"Internal storage", "SD card"}, Until: time.Now().Add(5 * time.Minute)}
	}
	a, err := phone.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Revoke)
	return &wenv{env: &env{agent: a, dest: filepath.Join(root, "mac"), root: root}, seed: seed, w: w}, vol
}

// TestR011SharedStorageKeepsAndroidBoundaries: an approved broad window
// shows the volumes and ordinary shared folders, never Android/data or
// Android/obb, and refuses to read, list or change them.
func TestR011SharedStorageKeepsAndroidBoundaries(t *testing.T) {
	e, vol := sharedEnv(t, true)
	c := e.connect(t, nil)
	ctx := t.Context()
	if c.Storage != "shared" || len(c.Scopes) != 2 || !c.Has(proto.CapListOffset) || !c.Has(proto.CapReplaceCopy) {
		t.Fatalf("hello: storage=%q scopes=%v caps=%v", c.Storage, c.Scopes, c.Caps)
	}
	ls, err := c.List(ctx, "Internal storage", "Android")
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range ls.Entries {
		if en.Name == "data" || en.Name == "obb" {
			t.Fatalf("protected folder listed: %s", en.Name)
		}
	}
	if len(ls.Entries) != 1 || ls.Entries[0].Name != "media" {
		t.Fatalf("Android/ listing: %+v", ls.Entries)
	}
	for _, p := range []string{"Android/data", "Android/data/com.bank.app", "android/DATA/com.bank.app", "Android/obb/game", "Android/./data"} {
		if _, err := c.List(ctx, "Internal storage", p); err == nil {
			t.Fatalf("list %s allowed", p)
		}
	}
	if _, err := c.Download(ctx, "Internal storage", "Android/data/com.bank.app/token.db", e.dest); err == nil {
		t.Fatal("protected file downloaded")
	}
	for _, r := range []proto.Request{
		{Op: "mkdir", Scope: "Internal storage", Path: "Android/data", Name: "x"},
		{Op: "trash", Scope: "Internal storage", Path: "Android/obb/game/main.obb"},
		{Op: "move", Scope: "Internal storage", Path: "Download/report.pdf", DstScope: "Internal storage", DstPath: "Android/data/com.bank.app"},
		{Op: "copy", Scope: "Internal storage", Path: "Android/data/com.bank.app/token.db", DstScope: "Internal storage", DstPath: "Download"},
		{Op: "rename", Scope: "Internal storage", Path: "Android", Name: "x"},
	} {
		if _, err := c.Op(ctx, r); err == nil {
			t.Fatalf("%+v allowed", r)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(vol, "Android/data/com.bank.app/token.db")); string(b) != "secret" {
		t.Fatal("protected file changed")
	}
	// Ordinary shared folders, other volumes and Unicode names work.
	res, err := c.Download(ctx, "Internal storage", "Music/Ünïcødé 名前/トラック 01.flac", e.dest)
	if err != nil || !res.Verified {
		t.Fatalf("unicode download: %v", err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "SD card", Path: "DCIM", Name: "Trip"}); err != nil {
		t.Fatal(err)
	}
	sp, err := c.Space(ctx)
	if err != nil || sp.Scopes["Internal storage"].Total <= 0 || !sp.Scopes["SD card"].Writable {
		t.Fatalf("space: %+v %v", sp, err)
	}
}

// TestR011BroadViewOnly: a broad window without changes refuses them.
func TestR011BroadViewOnly(t *testing.T) {
	e, _ := sharedEnv(t, false)
	c := e.connect(t, nil)
	if len(c.Write) != 0 {
		t.Fatal("view-only window offers changes")
	}
	if _, err := c.Op(t.Context(), proto.Request{Op: "mkdir", Scope: "Internal storage", Path: "", Name: "x"}); protoCode(err) != proto.ErrReadOnly {
		t.Fatalf("want read_only, got %v", err)
	}
}

// TestR011ListPagingCoversHugeFolders: a folder with more entries than one
// page is listed completely, in name order, without duplicates.
func TestR011ListPagingCoversHugeFolders(t *testing.T) {
	e := newWriteEnv(t, nil, 0)
	dir := filepath.Join(e.scopes["Documents"], "huge")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const n = 23456
	for i := 0; i < n; i++ {
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("f%05d.txt", (i*7919)%n)))
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	c := e.connect(t, nil)
	first, err := c.List(t.Context(), "Documents", "huge")
	if err != nil || !first.Truncated {
		t.Fatalf("first page should be cut: %v %d", err, len(first.Entries))
	}
	ents, complete, err := c.ListAll(t.Context(), "Documents", "huge")
	if err != nil || !complete || len(ents) != n {
		t.Fatalf("ListAll: complete=%v n=%d err=%v", complete, len(ents), err)
	}
	if !sort.SliceIsSorted(ents, func(i, j int) bool { return ents[i].Name < ents[j].Name }) {
		t.Fatal("not sorted")
	}
	seen := map[string]bool{}
	for _, en := range ents {
		if seen[en.Name] {
			t.Fatalf("duplicate %s", en.Name)
		}
		seen[en.Name] = true
	}
	// An older phone (no list_offset) gives a cut listing: never "complete".
	c.Caps = nil
	if _, complete, _ := c.ListAll(t.Context(), "Documents", "huge"); complete {
		t.Fatal("partial listing reported complete")
	}
	out9(t, "r011", "list-paging", fmt.Sprint(n))
}

// TestR011CopyMoveReplaceIsExplicitAndRecoverable: replace moves the old
// file to the trash; folders are never replaced; a file cannot replace
// itself; without replace a free name is chosen.
func TestR011CopyMoveReplaceIsExplicitAndRecoverable(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	ctx := t.Context()
	docs := e.scopes["Documents"]
	_ = os.MkdirAll(filepath.Join(docs, "dst"), 0o700)
	_ = os.WriteFile(filepath.Join(docs, "dst", "notes.txt"), []byte("old"), 0o600)
	r, err := c.Op(ctx, proto.Request{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: "dst", Name: "notes.txt"})
	if err != nil || r.Name != "notes (1).txt" {
		t.Fatalf("keep both: %+v %v", r, err)
	}
	r, err = c.Op(ctx, proto.Request{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: "dst", Name: "notes.txt", Replace: true})
	if err != nil || r.Name != "notes.txt" || r.Trashed == "" {
		t.Fatalf("replace: %+v %v", r, err)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, filepath.FromSlash(r.Trashed))); string(b) != "old" {
		t.Fatal("old file not kept in the trash")
	}
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Documents", Path: "dst/notes.txt", DstScope: "Documents", DstPath: "dst", Name: "notes.txt", Replace: true}); protoCode(err) != proto.ErrExists {
		t.Fatalf("self replace: %v", err)
	}
	_ = os.MkdirAll(filepath.Join(docs, "dst", "Folder"), 0o700)
	_ = os.WriteFile(filepath.Join(docs, "Folder"), []byte("file named like a folder"), 0o600)
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Documents", Path: "Folder", DstScope: "Documents", DstPath: "dst", Name: "Folder", Replace: true}); protoCode(err) != proto.ErrExists {
		t.Fatalf("folder replaced: %v", err)
	}
	if st, err := os.Stat(filepath.Join(docs, "dst", "Folder")); err != nil || !st.IsDir() {
		t.Fatal("folder lost")
	}
}

var _ = desktop.NewUploadID

// TestR011NoSilentLossOnMoves: a folder holding Android's protected
// folders cannot be moved, renamed or trashed; folders are not moved
// between volumes in one step (links would be lost); single files are.
func TestR011NoSilentLossOnMoves(t *testing.T) {
	e, vol := sharedEnv(t, true)
	c := e.connect(t, nil)
	ctx := t.Context()
	for _, r := range []proto.Request{
		{Op: "rename", Scope: "Internal storage", Path: "Android", Name: "Old"},
		{Op: "trash", Scope: "Internal storage", Path: "Android"},
		{Op: "move", Scope: "Internal storage", Path: "Android", DstScope: "Internal storage", DstPath: "Download"},
		{Op: "move", Scope: "Internal storage", Path: "Android", DstScope: "SD card", DstPath: ""},
	} {
		if _, err := c.Op(ctx, r); protoCode(err) != proto.ErrProtected {
			t.Fatalf("%+v: want protected, got %v", r, err)
		}
	}
	if err := os.Symlink(filepath.Join(vol, "Download", "report.pdf"), filepath.Join(vol, "DCIM", "Camera", "link.pdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Internal storage", Path: "DCIM/Camera", DstScope: "SD card", DstPath: "DCIM"}); protoCode(err) != proto.ErrUnsupported {
		t.Fatalf("cross-volume folder move: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(vol, "DCIM", "Camera", "link.pdf")); err != nil {
		t.Fatal("source changed by a refused move")
	}
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Internal storage", Path: "DCIM/Camera/IMG_1.jpg", DstScope: "SD card", DstPath: "DCIM"}); err != nil {
		t.Fatalf("cross-volume file move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vol, "DCIM", "Camera", "IMG_1.jpg")); err == nil {
		t.Fatal("file not moved")
	}
}

// TestR011RestoreFromTrash: a deleted item goes back where it was, even
// when its folder was deleted too; a taken name gets a free one; the
// trash record stays hidden and cannot be created by a computer.
func TestR011RestoreFromTrash(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	ctx := t.Context()
	docs := e.scopes["Documents"]
	_ = os.MkdirAll(filepath.Join(docs, "Trips", "2026"), 0o700)
	_ = os.WriteFile(filepath.Join(docs, "Trips", "2026", "plan.txt"), []byte("plan"), 0o600)
	tr, err := c.Op(ctx, proto.Request{Op: "trash", Scope: "Documents", Path: "Trips/2026/plan.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "trash", Scope: "Documents", Path: "Trips"}); err != nil {
		t.Fatal(err)
	}
	ls, _ := c.List(ctx, "Documents", filepath.Dir(tr.Trashed))
	for _, en := range ls.Entries {
		if en.Name == phone.OriginName {
			t.Fatal("trash record listed")
		}
	}
	r, err := c.Op(ctx, proto.Request{Op: "restore", Scope: "Documents", Path: tr.Trashed})
	if err != nil || r.Trashed != "Trips/2026/plan.txt" {
		t.Fatalf("restore: %+v %v", r, err)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, "Trips", "2026", "plan.txt")); string(b) != "plan" {
		t.Fatal("not restored")
	}
	tr2, _ := c.Op(ctx, proto.Request{Op: "trash", Scope: "Documents", Path: "notes.txt"})
	_ = os.WriteFile(filepath.Join(docs, "notes.txt"), []byte("new"), 0o600)
	if r, err := c.Op(ctx, proto.Request{Op: "restore", Scope: "Documents", Path: tr2.Trashed}); err != nil || r.Name != "notes (1).txt" {
		t.Fatalf("restore over a taken name: %+v %v", r, err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Path: "", Name: phone.OriginName}); protoCode(err) != proto.ErrBadName {
		t.Fatalf("reserved name created: %v", err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "restore", Scope: "Documents", Path: "notes.txt"}); err == nil {
		t.Fatal("restore outside the trash accepted")
	}
}

// TestR011ReplaceNeverLosesTheOldFileOnAFullPhone: a replacing copy that
// cannot fit is refused before the old file is moved to the trash.
func TestR011ReplaceNeverLosesTheOldFileOnAFullPhone(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	docs := e.scopes["Documents"]
	_ = os.MkdirAll(filepath.Join(docs, "dst"), 0o700)
	_ = os.WriteFile(filepath.Join(docs, "dst", "notes.txt"), []byte("old"), 0o600)
	phone.FreeOverride = func(string) (int64, int64) { return 1 << 20, 64 << 30 }
	defer func() { phone.FreeOverride = nil }()
	_, err := c.Op(t.Context(), proto.Request{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: "dst", Name: "notes.txt", Replace: true})
	if protoCode(err) != proto.ErrNoSpace {
		t.Fatalf("want no_space, got %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, "dst", "notes.txt")); string(b) != "old" {
		t.Fatal("old file moved away although the copy could not happen")
	}
}
