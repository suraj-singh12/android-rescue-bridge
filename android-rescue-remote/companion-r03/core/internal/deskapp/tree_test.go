package deskapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// R0.11 host simulation of whole-folder operations against the simulated
// phone (real Go agent, synthetic files).

func allowDCIM(string) ([]string, time.Duration, bool) {
	return []string{"DCIM"}, 10 * time.Minute, true
}

// makeTree writes a synthetic tree: nested 12 levels, empty folders,
// Unicode and unusual names, many small files and one larger file.
func makeTree(t *testing.T, root string, small int, big int64) map[string]string {
	t.Helper()
	sums := map[string]string{}
	write := func(rel string, b []byte) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		sums[rel] = hex.EncodeToString(h[:])
	}
	deep := "deep"
	for i := 0; i < 12; i++ {
		deep += fmt.Sprintf("/level %02d", i)
	}
	write(deep+"/bottom.txt", []byte("the bottom"))
	write("Ünïcødé 名前/トラック #1 (final) [v2].txt", []byte("unicode"))
	write("spaces and 'quotes'/a & b.txt", []byte("odd"))
	for i := 0; i < small; i++ {
		write(fmt.Sprintf("many/%02d/note-%04d.txt", i%20, i), []byte(fmt.Sprintf("note %d", i)))
	}
	if big > 0 {
		write("video/big.mp4", bytes.Repeat([]byte{7, 1, 3}, int(big/3)))
	}
	for _, d := range []string{"empty", "many/empty inside", deep + "/empty at the bottom"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o700); err != nil {
			t.Fatal(err)
		}
		sums[d+"/"] = "dir"
	}
	return sums
}

// tree returns rel -> sha256 (and "dir" for empty folders) under root.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator)))
		if strings.HasPrefix(filepath.Base(p), ".arr-") || strings.HasPrefix(rel, ".Android Rescue trash") {
			return nil
		}
		if d.IsDir() {
			if ents, _ := os.ReadDir(p); len(ents) == 0 {
				out[rel+"/"] = "dir"
			}
			return nil
		}
		b, _ := os.ReadFile(p)
		h := sha256.Sum256(b)
		out[rel] = hex.EncodeToString(h[:])
		return nil
	})
	return out
}

func sameTree(t *testing.T, what string, want, got map[string]string) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("%s: %d entries, want %d", what, len(got), len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s: %q differs (%q vs %q)", what, k, got[k], v)
		}
	}
}

func (e *liveEnv) group(job, id string, ok func(groupInfo) bool) groupInfo {
	e.t.Helper()
	deadline := time.Now().Add(120 * time.Second)
	var last groupInfo
	for time.Now().Before(deadline) {
		var v liveView
		e.do("GET", "/api/live/"+job, nil, &v)
		for _, g := range v.Groups {
			if g.ID == id {
				last = g
				if ok(g) {
					return g
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.t.Fatalf("group %s: %+v", id, last)
	return last
}

func finished(g groupInfo) bool { return g.Finished != 0 }

func TestR011FolderOperations(t *testing.T) {
	e := newLiveEnv(t, allowDCIM)
	dcim := e.scopes["DCIM"]
	want := makeTree(t, filepath.Join(dcim, "Tree"), 2000, 24<<20)
	job := e.start(true)
	e.wait(job, "approved", func(v liveView) bool { return v.Connected })
	start := time.Now()

	// Download the whole folder: structure, empty folders, every byte.
	var r map[string]string
	e.do("POST", "/api/live/"+job+"/download-tree", map[string]any{"items": []map[string]any{{"scope": "DCIM", "path": "Tree", "dir": true}}}, &r)
	g := e.group(job, r["group"], finished)
	if g.State != "done" || g.Files != 2004 || g.Failed != 0 || !g.Complete {
		t.Fatalf("download: %+v", g)
	}
	sameTree(t, "download", want, tree(t, findDir(t, e.root, "Recovered", "DCIM", "Tree")))
	t.Logf("download of 2,004 files and 24 MiB in %s", time.Since(start).Round(time.Millisecond))

	// Upload a local folder tree, empty folders included.
	local := filepath.Join(t.TempDir(), "From Mac")
	upWant := makeTree(t, local, 300, 0)
	plan := map[string]any{"scope": "DCIM", "path": "", "root": "From Mac", "conflict": "keep", "folder": "rename"}
	var dirs []string
	var files []map[string]any
	for rel, sum := range upWant {
		if sum == "dir" {
			dirs = append(dirs, strings.TrimSuffix(rel, "/"))
			continue
		}
		st, _ := os.Stat(filepath.Join(local, filepath.FromSlash(rel)))
		files = append(files, map[string]any{"rel": rel, "size": st.Size()})
	}
	plan["Dirs"], plan["files"] = dirs, files
	var up struct {
		Group string            `json:"group"`
		Root  string            `json:"root"`
		IDs   map[string]string `json:"ids"`
	}
	if c := e.do("POST", "/api/live/"+job+"/upload-plan", plan, &up); c != 200 || up.Root != "From Mac" {
		t.Fatalf("upload plan: %d %+v", c, up)
	}
	for rel, id := range up.IDs {
		b, _ := os.ReadFile(filepath.Join(local, filepath.FromSlash(rel)))
		if c := e.do("POST", fmt.Sprintf("/api/live/%s/upload?tid=%s&size=%d", job, id, len(b)), b, nil); c != 200 {
			t.Fatalf("upload %s: %d", rel, c)
		}
	}
	g = e.group(job, up.Group, finished)
	if g.State != "done" || g.Files != len(files) {
		t.Fatalf("upload: %+v", g)
	}
	sameTree(t, "upload", upWant, tree(t, filepath.Join(dcim, "From Mac")))
	// The same folder again: kept as "From Mac (1)", never merged silently.
	e.do("POST", "/api/live/"+job+"/upload-plan", plan, &up)
	if up.Root != "From Mac (1)" {
		t.Fatalf("second upload root %q", up.Root)
	}
	e.do("POST", "/api/live/"+job+"/groups/"+up.Group+"/cancel", map[string]any{}, nil)

	// Copy the tree on the phone, then copy again merging and skipping.
	tr := func(body map[string]any) groupInfo {
		var r map[string]string
		if c := e.do("POST", "/api/live/"+job+"/tree", body, &r); c != 200 {
			t.Fatalf("tree %v: %d %v", body, c, r)
		}
		return e.group(job, r["group"], finished)
	}
	item := []map[string]any{{"scope": "DCIM", "path": "Tree", "dir": true}}
	_ = os.MkdirAll(filepath.Join(dcim, "Copies"), 0o700)
	g = tr(map[string]any{"op": "copy", "items": item, "dst_scope": "DCIM", "dst_path": "Copies", "conflict": "keep", "folder": "rename"})
	if g.State != "done" || g.Files != 2004 {
		t.Fatalf("copy: %+v", g)
	}
	sameTree(t, "copy", want, tree(t, filepath.Join(dcim, "Copies", "Tree")))
	g = tr(map[string]any{"op": "copy", "items": item, "dst_scope": "DCIM", "dst_path": "Copies", "conflict": "skip", "folder": "merge"})
	if g.State != "done" || g.Skipped != 2004 || g.Done != 0 {
		t.Fatalf("merge and skip: %+v", g)
	}
	sameTree(t, "after skip", want, tree(t, filepath.Join(dcim, "Copies", "Tree")))
	_ = os.WriteFile(filepath.Join(dcim, "Copies", "Tree", "empty", "changed.txt"), []byte("x"), 0o600)
	g = tr(map[string]any{"op": "copy", "items": []map[string]any{{"scope": "DCIM", "path": "Tree/deep", "dir": true}},
		"dst_scope": "DCIM", "dst_path": "Copies/Tree", "conflict": "replace", "folder": "merge"})
	if g.State != "done" || g.Done != 1 {
		t.Fatalf("merge and replace: %+v", g)
	}
	if ents, _ := os.ReadDir(filepath.Join(dcim, ".Android Rescue trash")); len(ents) != 1 {
		t.Fatalf("replaced file not in the trash: %d", len(ents))
	}

	// A folder into itself is refused and reported, never "done".
	g = tr(map[string]any{"op": "move", "items": item, "dst_scope": "DCIM", "dst_path": "Tree/many", "conflict": "keep", "folder": "rename"})
	if g.State != "incomplete" || !strings.Contains(g.Error, "inside itself") {
		t.Fatalf("into itself: %+v", g)
	}
	// Move within the folder: one step on the phone.
	g = tr(map[string]any{"op": "move", "items": item, "dst_scope": "DCIM", "dst_path": "Copies", "conflict": "keep", "folder": "rename"})
	if g.State != "done" || g.Files != 1 {
		t.Fatalf("move: %+v", g)
	}
	if _, err := os.Stat(filepath.Join(dcim, "Tree")); err == nil {
		t.Fatal("source still there")
	}
	sameTree(t, "moved", want, tree(t, filepath.Join(dcim, "Copies", "Tree (1)")))
	// Merging a folder onto itself is refused; nothing goes to the trash.
	g = tr(map[string]any{"op": "move", "items": []map[string]any{{"scope": "DCIM", "path": "Copies/Tree (1)", "dir": true}},
		"dst_scope": "DCIM", "dst_path": "Copies", "conflict": "skip", "folder": "merge"})
	if g.State != "incomplete" || !strings.Contains(g.Error, "already there") || g.Files != 0 {
		t.Fatalf("merge onto itself: %+v", g)
	}
	sameTree(t, "after refused self-merge", want, tree(t, filepath.Join(dcim, "Copies", "Tree (1)")))
	// Merge-move into a folder that already has some files: those stay in
	// the source, so the source is not trashed and the move is incomplete.
	g = tr(map[string]any{"op": "move", "items": []map[string]any{{"scope": "DCIM", "path": "Copies/Tree (1)", "dir": true}},
		"dst_scope": "DCIM", "dst_path": "", "conflict": "skip", "folder": "rename"})
	if g.State != "done" {
		t.Fatalf("move back: %+v", g)
	}
	_ = os.MkdirAll(filepath.Join(dcim, "Partial", "Tree (1)", "many", "00"), 0o700)
	_ = os.WriteFile(filepath.Join(dcim, "Partial", "Tree (1)", "many", "00", "note-0000.txt"), []byte("already"), 0o600)
	g = tr(map[string]any{"op": "move", "items": []map[string]any{{"scope": "DCIM", "path": "Tree (1)", "dir": true}},
		"dst_scope": "DCIM", "dst_path": "Partial", "conflict": "skip", "folder": "merge"})
	if g.State != "incomplete" || g.Skipped != 1 || g.Done != 2003 || !strings.Contains(g.Error, "stayed in the source") {
		t.Fatalf("partial merge-move: %+v", g)
	}
	if b, _ := os.ReadFile(filepath.Join(dcim, "Tree (1)", "many", "00", "note-0000.txt")); string(b) != "note 0" {
		t.Fatal("the skipped file must stay in the source")
	}
}

func TestR011FolderPartialAndControls(t *testing.T) {
	e := newLiveEnv(t, allowDCIM)
	dcim := e.scopes["DCIM"]
	makeTree(t, filepath.Join(dcim, "Tree"), 400, 0)
	job := e.start(true)
	e.wait(job, "approved", func(v liveView) bool { return v.Connected })
	var r map[string]string
	e.do("POST", "/api/live/"+job+"/download-tree", map[string]any{"items": []map[string]any{{"scope": "DCIM", "path": "Tree", "dir": true}}}, &r)
	gid := r["group"]
	e.do("POST", "/api/live/"+job+"/groups/"+gid+"/pause", map[string]any{}, nil)
	g := e.group(job, gid, func(g groupInfo) bool { return g.State == "paused" || finished(g) })
	if finished(g) {
		t.Skip("the whole folder arrived before the pause (fast host)")
	}
	// Files disappear on the phone while paused.
	_ = os.RemoveAll(filepath.Join(dcim, "Tree", "many", "07"))
	e.do("POST", "/api/live/"+job+"/groups/"+gid+"/resume", map[string]any{}, nil)
	g = e.group(job, gid, finished)
	if g.State != "incomplete" || g.Failed == 0 || g.Done+g.Failed != g.Files {
		t.Fatalf("vanished files must make the folder incomplete: %+v", g)
	}
	var v liveView
	e.do("GET", "/api/live/"+job, nil, &v)
	failed := 0
	for _, tr := range v.Transfers {
		if tr.Group == gid && tr.State == "failed" {
			failed++
			if !strings.Contains(tr.Error, "no longer there") && !strings.Contains(tr.Error, "It is no longer") {
				t.Fatalf("failure message: %q", tr.Error)
			}
		}
	}
	if failed == 0 {
		t.Fatal("failed files not listed")
	}
	// Retry after the files come back completes the folder.
	makeTree(t, filepath.Join(dcim, "Tree"), 400, 0)
	e.do("POST", "/api/live/"+job+"/groups/"+gid+"/retry", map[string]any{}, nil)
	g = e.group(job, gid, func(g groupInfo) bool { return g.State == "done" })

	// Cancel stops a folder and says so.
	e.do("POST", "/api/live/"+job+"/download-tree", map[string]any{"items": []map[string]any{{"scope": "DCIM", "path": "Tree", "dir": true}}}, &r)
	e.do("POST", "/api/live/"+job+"/groups/"+r["group"]+"/cancel", map[string]any{}, nil)
	g = e.group(job, r["group"], finished)
	if g.State != "cancelled" {
		t.Fatalf("cancel: %+v", g)
	}

	// Not enough room on the Mac: nothing starts, the reason is shown.
	macFree = func(string) (int64, error) { return 1 << 20, nil }
	defer func() { macFree = realMacFree }()
	e.do("POST", "/api/live/"+job+"/download-tree", map[string]any{"items": []map[string]any{{"scope": "DCIM", "path": "Tree", "dir": true}}}, &r)
	g = e.group(job, r["group"], finished)
	if g.State == "done" || !strings.Contains(g.Error, "not enough free space on this Mac") || g.Done != 0 {
		t.Fatalf("Mac full: %+v", g)
	}
}

func TestR011ReadOnlySessionRefusesFolderChanges(t *testing.T) {
	e := newLiveEnv(t, nil)
	job := e.start(false)
	e.wait(job, "live", func(v liveView) bool { return v.Connected })
	var r map[string]string
	if c := e.do("POST", "/api/live/"+job+"/tree", map[string]any{"op": "copy", "conflict": "keep",
		"items": []map[string]any{{"scope": "DCIM", "path": "Camera", "dir": true}}, "dst_scope": "Documents", "dst_path": ""}, &r); c != 409 {
		t.Fatalf("tree in read-only session: %d", c)
	}
	if c := e.do("POST", "/api/live/"+job+"/upload-plan", map[string]any{"scope": "DCIM", "root": "x", "conflict": "keep"}, &r); c != 409 {
		t.Fatalf("upload plan in read-only session: %d", c)
	}
	// Downloading folders is reading: allowed.
	e.do("POST", "/api/live/"+job+"/download-tree", map[string]any{"items": []map[string]any{{"scope": "DCIM", "path": "", "dir": true}}}, &r)
	g := e.group(job, r["group"], finished)
	if g.State != "done" || g.Files == 0 {
		t.Fatalf("read-only folder download: %+v", g)
	}
	_ = url.QueryEscape
}

var realMacFree = macFree

// findDir returns the Mac folder of the phone's recovered files.
func findDir(t *testing.T, root string, parts ...string) string {
	t.Helper()
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		p := filepath.Join(append([]string{root, e.Name()}, parts...)...)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	t.Fatalf("no %v under %s", parts, root)
	return ""
}
