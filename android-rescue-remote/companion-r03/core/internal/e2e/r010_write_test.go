package e2e

// R0.10 file management: the real phone agent (host folders, os.Root) and
// the real desktop client over loopback TCP with pinned TLS 1.3. Synthetic
// files only. These are host tests, not evidence about Android storage.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

type wenv struct {
	*env
	src  *phone.DirSource
	seed []byte
	w    *phone.PersonalWindow
}

// newWriteEnv starts a paired session; change scopes (nil = read-only)
// and an approval that lasts until.
func newWriteEnv(t *testing.T, change []string, until time.Duration) *wenv {
	t.Helper()
	root := t.TempDir()
	scopes, err := synth.Phone(filepath.Join(root, "phone"))
	if err != nil {
		t.Fatal(err)
	}
	src, err := phone.NewDirSource(scopes)
	if err != nil {
		t.Fatal(err)
	}
	seed := randomBytes(32)
	macFP := secure.Fingerprint{}
	id, _ := secure.FromSeed("arr-desktop", time.Hour, seed)
	macFP = id.Fingerprint
	w := &phone.PersonalWindow{Seed: randomBytes(32), Secret: randomBytes(16), Pin: macFP[:]}
	cfg := phone.Config{Window: w, Source: src, TTL: 10 * time.Minute, IdleTimeout: 5 * time.Second,
		Approver: func(context.Context, phone.ApprovalRequest) bool { return false }}
	if change != nil {
		cfg.Change = &phone.Change{Writer: src, Scopes: change, Until: time.Now().Add(until)}
	}
	a, err := phone.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Revoke)
	return &wenv{env: &env{agent: a, scopes: scopes, dest: filepath.Join(root, "desktop"), root: root}, src: src, seed: seed, w: w}
}

func (e *wenv) connect(t *testing.T, wrap func(net.Conn) net.Conn) *desktop.Client {
	t.Helper()
	c, err := desktop.New(desktop.Config{Invite: e.agent.Invite(), PersonalSeed: e.seed, Name: "Rescue on Mac", Dial: e.dialer(wrap),
		IdleTimeout: 5 * time.Second, ReconnectWindow: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if err := c.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

func localFile(t *testing.T, size int64, seed uint64) (string, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), fmt.Sprintf("upload-%d.bin", seed))
	h, err := synth.WriteFile(p, size, seed)
	if err != nil {
		t.Fatal(err)
	}
	return p, h
}

// TestR010ReadOnlySessionRefusesEveryChange: unattended recovery sessions
// (no owner approval for changes) refuse every write operation and change
// nothing on the phone.
func TestR010ReadOnlySessionRefusesEveryChange(t *testing.T) {
	e := newWriteEnv(t, nil, 0)
	c := e.connect(t, nil)
	if len(c.Write) != 0 {
		t.Fatalf("read-only session advertised write scopes %v", c.Write)
	}
	before := listAll(t, e.scopes)
	src, _ := localFile(t, 1000, 1)
	ctx := t.Context()
	if _, err := c.Upload(ctx, src, "Documents", "", "x.txt", desktop.NewUploadID(), false, nil); protoCode(err) != proto.ErrReadOnly {
		t.Fatalf("upload: %v", err)
	}
	for _, r := range []proto.Request{
		{Op: "mkdir", Scope: "Documents", Name: "new"},
		{Op: "rename", Scope: "Documents", Path: "notes.txt", Name: "n.txt"},
		{Op: "trash", Scope: "Documents", Path: "notes.txt"},
		{Op: "move", Scope: "DCIM", Path: "Camera/IMG_0001.jpg", DstScope: "Documents"},
		{Op: "copy", Scope: "DCIM", Path: "Camera/IMG_0001.jpg", DstScope: "Documents"},
	} {
		if _, err := c.Op(ctx, r); protoCode(err) != proto.ErrReadOnly {
			t.Fatalf("%s: %v", r.Op, err)
		}
	}
	for _, op := range []string{"delete", "shell", "exec", "chmod", "install"} {
		if err := c.Raw(ctx, proto.Request{Op: op, Scope: "Documents", Path: "notes.txt"}); protoCode(err) != proto.ErrUnsupported {
			t.Fatalf("%s: %v", op, err)
		}
	}
	if after := listAll(t, e.scopes); after != before {
		t.Fatalf("a read-only session changed the phone:\n%s\n---\n%s", before, after)
	}
	if e.agent.Stats.RefusedWrites.Load() < 6 {
		t.Fatalf("refusals counted: %d", e.agent.Stats.RefusedWrites.Load())
	}
}

func listAll(t *testing.T, scopes map[string]string) string {
	var b strings.Builder
	var dirs []string
	for _, d := range scopes {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
			if err == nil {
				fmt.Fprintf(&b, "%s %d %v\n", p, fi.Size(), fi.ModTime().UnixNano())
			}
			return nil
		})
	}
	return b.String()
}

// TestR010ManageSessionOperations: inside an approved change session the
// owner's folder can be changed; other shared folders stay read-only;
// uploads are verified and collision-safe; delete goes to the trash;
// replace keeps the old file in the trash.
func TestR010ManageSessionOperations(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	ctx := t.Context()
	if !c.CanWrite("Documents") || c.CanWrite("DCIM") {
		t.Fatalf("write scopes %v", c.Write)
	}
	docs := e.scopes["Documents"]
	src, want := localFile(t, 3<<20+77, 2)
	r, err := c.Upload(ctx, src, "Documents", "", "report.pdf", desktop.NewUploadID(), false, nil)
	if err != nil || r.Name != "report.pdf" || r.SHA256 != want {
		t.Fatalf("upload: %+v %v", r, err)
	}
	if got, _ := synth.SHA256File(filepath.Join(docs, "report.pdf")); got != want {
		t.Fatal("uploaded content differs")
	}
	// Same name again: collision-safe, nothing replaced.
	src2, want2 := localFile(t, 5000, 3)
	r, err = c.Upload(ctx, src2, "Documents", "", "report.pdf", desktop.NewUploadID(), false, nil)
	if err != nil || r.Name != "report (1).pdf" {
		t.Fatalf("collision: %+v %v", r, err)
	}
	if got, _ := synth.SHA256File(filepath.Join(docs, "report.pdf")); got != want {
		t.Fatal("collision replaced the original")
	}
	// Explicit replace: the old file goes to the trash first.
	r, err = c.Upload(ctx, src2, "Documents", "", "report.pdf", desktop.NewUploadID(), true, nil)
	if err != nil || r.Name != "report.pdf" {
		t.Fatalf("replace: %+v %v", r, err)
	}
	if got, _ := synth.SHA256File(filepath.Join(docs, "report.pdf")); got != want2 {
		t.Fatal("replace did not take effect")
	}
	trashed, _ := filepath.Glob(filepath.Join(docs, phone.TrashName, "*", "report.pdf"))
	if len(trashed) != 1 {
		t.Fatalf("the replaced file is not in the trash: %v", trashed)
	}
	if got, _ := synth.SHA256File(trashed[0]); got != want {
		t.Fatal("the trash holds different content")
	}
	// Folders, rename, copy, move, trash.
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Name: "Taxes 2026"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Name: "Taxes 2026"}); protoCode(err) != proto.ErrExists {
		t.Fatalf("mkdir twice: %v", err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "rename", Scope: "Documents", Path: "report (1).pdf", Name: "report-v2.pdf"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "rename", Scope: "Documents", Path: "report-v2.pdf", Name: "report.pdf"}); protoCode(err) != proto.ErrExists {
		t.Fatalf("rename onto an existing name: %v", err)
	}
	if res, err := c.Op(ctx, proto.Request{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: "Taxes 2026"}); err != nil || res.Name != "notes.txt" {
		t.Fatalf("copy: %+v %v", res, err)
	}
	if res, err := c.Op(ctx, proto.Request{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: "Taxes 2026"}); err != nil || res.Name != "notes (1).txt" {
		t.Fatalf("copy collision: %+v %v", res, err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Documents", Path: "report-v2.pdf", DstScope: "Documents", DstPath: "Taxes 2026"}); err != nil {
		t.Fatal(err)
	}
	// Copy from a read-only folder into the open one works; the reverse does not.
	if _, err := c.Op(ctx, proto.Request{Op: "copy", Scope: "DCIM", Path: "Camera/IMG_0002.jpg", DstScope: "Documents", DstPath: "Taxes 2026"}); err != nil {
		t.Fatalf("copy in: %v", err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "DCIM"}); protoCode(err) != proto.ErrReadOnly {
		t.Fatalf("copy into read-only folder: %v", err)
	}
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "DCIM", Path: "Camera/IMG_0002.jpg", DstScope: "Documents"}); protoCode(err) != proto.ErrReadOnly {
		t.Fatalf("move out of a read-only folder: %v", err)
	}
	res, err := c.Op(ctx, proto.Request{Op: "trash", Scope: "Documents", Path: "Taxes 2026/notes (1).txt"})
	if err != nil || !strings.HasPrefix(res.Trashed, phone.TrashName+"/") || !strings.HasSuffix(res.Trashed, "/notes (1).txt") {
		t.Fatalf("trash: %+v %v", res, err)
	}
	// Restore from the trash by moving it back.
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Documents", Path: res.Trashed, DstScope: "Documents", DstPath: "Taxes 2026"}); err != nil {
		t.Fatalf("restore from trash: %v", err)
	}
	for _, bad := range []proto.Request{
		{Op: "trash", Scope: "Documents", Path: ""},
		{Op: "rename", Scope: "Documents", Path: phone.TrashName, Name: "x"},
		{Op: "trash", Scope: "Documents", Path: phone.TrashName},
		{Op: "move", Scope: "Documents", Path: "Taxes 2026", DstScope: "Documents", DstPath: "Taxes 2026"},
		{Op: "copy", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: phone.TrashName},
	} {
		if _, err := c.Op(ctx, bad); err == nil {
			t.Fatalf("protected operation allowed: %+v", bad)
		}
	}
	ls, _ := c.List(ctx, "Documents", "Taxes 2026")
	names := map[string]bool{}
	for _, e := range ls.Entries {
		names[e.Name] = true
	}
	for _, n := range []string{"notes.txt", "notes (1).txt", "report-v2.pdf", "IMG_0002.jpg"} {
		if !names[n] {
			t.Fatalf("missing %s in %v", n, names)
		}
	}
	if e.agent.Stats.Changes.Load() < 10 {
		t.Fatalf("changes counted: %d", e.agent.Stats.Changes.Load())
	}
}

// TestR010MaliciousNamesAndPaths: traversal, separators, control and
// bidirectional characters, reserved names and absolute paths are refused.
func TestR010MaliciousNamesAndPaths(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	ctx := t.Context()
	src, _ := localFile(t, 100, 9)
	for _, n := range []string{"../escape.txt", "a/b.txt", `a\b.txt`, "..", ".", "", " lead", "trail ", "nul\x00.txt", "bell\a.txt",
		"invoice\u202Etxt.exe", ".arr-upload-abc.part", phone.TrashName, "con:tent", strings.Repeat("x", 256)} {
		if _, err := c.Upload(ctx, src, "Documents", "", n, desktop.NewUploadID(), false, nil); protoCode(err) != proto.ErrBadName {
			t.Fatalf("upload name %q: %v", n, err)
		}
		if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Name: n}); protoCode(err) != proto.ErrBadName {
			t.Fatalf("mkdir %q: %v", n, err)
		}
	}
	for _, p := range []string{"../../etc", "/etc", "..", "../Documents"} {
		if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Path: p, Name: "x"}); protoCode(err) != proto.ErrScope {
			t.Fatalf("path %q: %v", p, err)
		}
		if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Documents", Path: "notes.txt", DstScope: "Documents", DstPath: p}); protoCode(err) != proto.ErrScope {
			t.Fatalf("move to %q: %v", p, err)
		}
	}
	// The symlink planted in the scope that points outside it cannot be written through.
	if _, err := c.Upload(ctx, src, "Documents", "escape-link.db", "x", desktop.NewUploadID(), false, nil); err == nil {
		t.Fatal("upload through a link leaving the scope")
	}
	if _, err := c.Op(ctx, proto.Request{Op: "copy", Scope: "Documents", Path: "escape-link.db", DstScope: "Documents", Name: "copied.db"}); err == nil {
		if _, serr := os.Stat(filepath.Join(e.scopes["Documents"], "copied.db")); serr == nil {
			t.Fatal("copied a file through a link leaving the scope")
		}
	}
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Android-data-private", Name: "x"}); protoCode(err) != proto.ErrScope {
		t.Fatalf("unshared scope: %v", err)
	}
}

// TestR010UploadResumeAndIntegrity: an upload cut half way resumes from
// the phone's part file; a corrupted upload is refused and leaves no file.
func TestR010UploadResumeAndIntegrity(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	ctx := t.Context()
	src, want := localFile(t, 24<<20, 4)
	var cut atomic.Int64
	cut.Store(9 << 20)
	wrap := func(c net.Conn) net.Conn { return &cutWriter{Conn: c, left: &cut} }
	c := e.connect(t, wrap)
	id := desktop.NewUploadID()
	if _, err := c.Upload(ctx, src, "Documents", "", "video.mp4", id, false, nil); err == nil {
		t.Fatal("the cut upload claimed success")
	}
	if _, err := os.Stat(filepath.Join(e.scopes["Documents"], "video.mp4")); err == nil {
		t.Fatal("an incomplete upload became visible")
	}
	// The part is hidden from listings.
	c2 := e.connect(t, nil)
	ls, _ := c2.List(ctx, "Documents", "")
	for _, en := range ls.Entries {
		if strings.HasPrefix(en.Name, ".arr-upload-") {
			t.Fatal("upload part visible in listing")
		}
	}
	var first int64 = -1
	r, err := c2.Upload(ctx, src, "Documents", "", "video.mp4", id, false, func(n int64) {
		if first < 0 {
			first = n
		}
	})
	if err != nil || r.SHA256 != want {
		t.Fatalf("resume: %+v %v", r, err)
	}
	if first < 4<<20 {
		t.Fatalf("resume started at %d bytes; expected the phone's part to be reused", first)
	}
	if got, _ := synth.SHA256File(filepath.Join(e.scopes["Documents"], "video.mp4")); got != want {
		t.Fatal("resumed upload differs")
	}
	t.Logf("upload cut after 9 MiB resumed from %d MiB", first>>20)
	out9(t, "r010", "upload-resume", fmt.Sprint(first), fmt.Sprint(24<<20))
	// Integrity: the file changes after hashing, so bytes and hash differ.
	src3, _ := localFile(t, 2<<20, 5)
	err = uploadTampered(ctx, c2, src3)
	if protoCode(err) != proto.ErrIntegrity {
		t.Fatalf("tampered upload: %v", err)
	}
	ents, _ := os.ReadDir(e.scopes["Documents"])
	for _, en := range ents {
		if strings.HasPrefix(en.Name(), "tampered") || strings.HasPrefix(en.Name(), ".arr-upload-") {
			t.Fatalf("tampered upload left %s", en.Name())
		}
	}
}

// uploadTampered changes the local file between hashing and sending.
func uploadTampered(ctx context.Context, c *desktop.Client, src string) error {
	done := make(chan error, 1)
	go func() {
		_, err := c.Upload(ctx, src, "Documents", "", "tampered.bin", desktop.NewUploadID(), false, func(n int64) {
			if n == 0 {
				f, _ := os.OpenFile(src, os.O_WRONLY, 0)
				f.WriteAt([]byte("TAMPERED"), 1<<20)
				f.Close()
			}
		})
		done <- err
	}()
	return <-done
}

type cutWriter struct {
	net.Conn
	mu   sync.Mutex
	left *atomic.Int64
}

func (c *cutWriter) Write(b []byte) (int, error) {
	if c.left.Load() <= 0 {
		return 0, errors.New("simulated network drop")
	}
	n, err := c.Conn.Write(b)
	if c.left.Add(-int64(n)) <= 0 {
		c.Conn.Close()
	}
	return n, err
}

// TestR010ApprovalEndsAndRevocation: changes stop when the owner's
// approval ends even if the session stays up for reading, and a revoked
// session ends an upload in progress without leaving a visible file.
func TestR010ApprovalEndsAndRevocation(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 1500*time.Millisecond)
	c := e.connect(t, nil)
	ctx := t.Context()
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Name: "ok"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1600 * time.Millisecond)
	if _, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Name: "late"}); protoCode(err) != proto.ErrReadOnly {
		t.Fatalf("after the approval ended: %v", err)
	}
	if _, err := c.List(ctx, "Documents", ""); err != nil {
		t.Fatalf("reading after the approval ended: %v", err)
	}
	// Revocation during an upload.
	e2 := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c2 := e2.connect(t, nil)
	src, _ := localFile(t, 64<<20, 6)
	var once sync.Once
	if _, err := c2.Upload(ctx, src, "Documents", "", "big.bin", desktop.NewUploadID(), false, func(n int64) {
		if n > 8<<20 {
			once.Do(e2.agent.Revoke) // the owner taps Stop mid-upload
		}
	}); err == nil {
		t.Fatal("upload survived revocation")
	}
	if _, err := os.Stat(filepath.Join(e2.scopes["Documents"], "big.bin")); err == nil {
		t.Fatal("revoked upload became visible")
	}
}

// TestR010InsufficientStorage: an upload larger than the phone's free
// space (minus a safety margin) is refused before any data is sent.
func TestR010InsufficientStorage(t *testing.T) {
	phone.FreeOverride = func(string) (int64, int64) { return 40 << 20, 64 << 30 }
	defer func() { phone.FreeOverride = nil }()
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	src, _ := localFile(t, 16<<20, 7)
	if _, err := c.Upload(t.Context(), src, "Documents", "", "fits.bin", desktop.NewUploadID(), false, nil); protoCode(err) != proto.ErrNoSpace {
		t.Fatalf("40 MB free, 16 MB + 32 MB margin: %v", err)
	}
	sp, err := c.Space(t.Context())
	if err != nil || sp.Scopes["Documents"].Free != 40<<20 || !sp.Scopes["Documents"].Writable || sp.Scopes["DCIM"].Writable {
		t.Fatalf("space: %+v %v", sp, err)
	}
	phone.FreeOverride = func(string) (int64, int64) { return 1 << 30, 64 << 30 }
	if _, err := c.Upload(t.Context(), src, "Documents", "", "fits.bin", desktop.NewUploadID(), false, nil); err != nil {
		t.Fatalf("with space: %v", err)
	}
}

// TestR010ManyFilesAndConcurrentClients: 300 small uploads, and two
// connections changing the same folder at once, never overwrite each other.
func TestR010ManyFilesAndConcurrentClients(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	ctx := t.Context()
	c1, c2 := e.connect(t, nil), e.connect(t, nil)
	start := time.Now()
	var wg sync.WaitGroup
	var fails atomic.Int32
	for k, c := range []*desktop.Client{c1, c2} {
		wg.Add(1)
		go func(k int, c *desktop.Client) {
			defer wg.Done()
			for i := 0; i < 150; i++ {
				src, _ := localFile(t, int64(500+i*7), uint64(1000*k+i+100))
				if _, err := c.Upload(ctx, src, "Documents", "", "same.txt", desktop.NewUploadID(), false, nil); err != nil {
					fails.Add(1)
				}
			}
		}(k, c)
	}
	wg.Wait()
	el := time.Since(start)
	if fails.Load() != 0 {
		t.Fatalf("%d uploads failed", fails.Load())
	}
	ents, _ := os.ReadDir(e.scopes["Documents"])
	n := 0
	for _, en := range ents {
		if strings.HasPrefix(en.Name(), "same") {
			n++
		}
	}
	if n != 300 {
		t.Fatalf("expected 300 distinct files, found %d", n)
	}
	t.Logf("300 small uploads over two connections in %s", el.Round(time.Millisecond))
	out9(t, "r010", "300-small-uploads", fmt.Sprint(el.Milliseconds()))
}

// TestR010TrashIsProtectedAndRestorable: items can be moved back out of the
// trash, but the trash itself cannot be moved, renamed, trashed, copied
// from or written into.
func TestR010TrashIsProtectedAndRestorable(t *testing.T) {
	e := newWriteEnv(t, []string{"Documents"}, 5*time.Minute)
	c := e.connect(t, nil)
	ctx := t.Context()
	tr, err := c.Op(ctx, proto.Request{Op: "trash", Scope: "Documents", Path: "notes.txt"})
	if err != nil {
		t.Fatal(err)
	}
	stamp := path.Dir(tr.Trashed)
	refuse := []proto.Request{
		{Op: "move", Scope: "Documents", Path: ".Android Rescue trash", DstScope: "Documents", DstPath: "", Name: "hidden"},
		{Op: "move", Scope: "Documents", Path: ".android rescue trash", DstScope: "Documents", DstPath: ""},
		{Op: "rename", Scope: "Documents", Path: ".Android Rescue trash", Name: "x"},
		{Op: "trash", Scope: "Documents", Path: ".Android Rescue trash"},
		{Op: "trash", Scope: "Documents", Path: tr.Trashed},
		{Op: "rename", Scope: "Documents", Path: tr.Trashed, Name: "y.txt"},
		{Op: "copy", Scope: "Documents", Path: tr.Trashed, DstScope: "Documents", DstPath: "", Name: "copy.txt"},
		{Op: "mkdir", Scope: "Documents", Path: stamp, Name: "z"},
		{Op: "move", Scope: "Documents", Path: "empty.bin", DstScope: "Documents", DstPath: stamp},
	}
	for _, r := range refuse {
		if _, err := c.Op(ctx, r); protoCode(err) != proto.ErrProtected && protoCode(err) != proto.ErrBadName {
			t.Fatalf("%+v: want protected, got %v", r, err)
		}
	}
	// Restore: move the item back to where it was.
	if _, err := c.Op(ctx, proto.Request{Op: "move", Scope: "Documents", Path: tr.Trashed, DstScope: "Documents", DstPath: "", Name: "notes.txt"}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.scopes["Documents"], "notes.txt")); err != nil {
		t.Fatal("not restored")
	}
	if _, err := os.Stat(filepath.Join(e.scopes["Documents"], ".Android Rescue trash")); err != nil {
		t.Fatal("trash folder moved")
	}
}
