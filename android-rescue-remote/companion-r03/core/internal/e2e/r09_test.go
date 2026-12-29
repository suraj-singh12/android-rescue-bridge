package e2e

// R0.9 saved copies: a simulated phone (the same core as the Android
// app) on loopback, the real Mac job runner, and the real restic,
// rest-server and rclone programs (ARR_RESTIC, ARR_REST_SERVER,
// ARR_RCLONE). Without restic the tests are skipped, never faked. The
// "dead phone" is a simulated phone that is stopped and whose files are
// deleted; this is not evidence about any physical device.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/vault"
)

func needBin(t *testing.T, env string) string {
	t.Helper()
	p := os.Getenv(env)
	if p == "" {
		t.Skipf("%s not set: real program not available", env)
	}
	return p
}

var loop9 = transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}

// fixture9 is a synthetic phone: photos, many small documents and one
// large video. It returns scope -> dir and "scope/path" -> SHA-256.
func fixture9(t *testing.T, root string, large int64) (map[string]string, map[string]string) {
	t.Helper()
	scopes := map[string]string{"DCIM": filepath.Join(root, "DCIM"), "Documents": filepath.Join(root, "Documents")}
	sums := map[string]string{}
	add := func(scope, rel string, size int64, seed uint64) {
		h, err := synth.WriteFile(filepath.Join(scopes[scope], rel), size, seed)
		if err != nil {
			t.Fatal(err)
		}
		sums[scope+"/"+rel] = h
	}
	for i := 1; i <= 40; i++ {
		add("DCIM", fmt.Sprintf("Camera/IMG_%04d.jpg", i), int64(60+i*23)<<10, uint64(i))
	}
	for i := 1; i <= 300; i++ {
		add("Documents", fmt.Sprintf("notes/note-%03d.txt", i), int64(900+i*13), uint64(1000+i))
	}
	add("Documents", "Report [final].pdf", 333333, 5000)
	if large > 0 {
		add("DCIM", "Camera/VID_0001.mp4", large, 9000)
	}
	return scopes, sums
}

type world9 struct {
	*r07World
	mgr  *saved.Manager
	root string // Mac data folder
	dev  string
}

func newWorld9(t *testing.T, scopes map[string]string) *world9 {
	t.Helper()
	w := &world9{r07World: newR07World(t, scopes), root: t.TempDir()}
	w.enrol.Backup = &rendezvous.Backup{Enabled: true, WifiOnly: true}
	w.dev = w.r07World.dev.ID
	w.mgr = &saved.Manager{Restic: needBin(t, "ARR_RESTIC"), Secrets: &vault.FileSecrets{Dir: filepath.Join(w.root, ".state")},
		StateDir: filepath.Join(w.root, ".state"), Logf: t.Logf}
	if err := w.mgr.Load(); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world9) deviceDir() string { return filepath.Join(w.root, "Sim phone "+w.dev[:4]) }

// backup runs one preventive copy job end to end and, like the desktop
// app, records a saved copy afterwards. stopAfter > 0 makes the phone
// end its window after that many bytes (an interrupted copy).
func (w *world9) backup(t *testing.T, budget time.Duration, stopAfter int64) (*remote.Journal, personal.State) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), budget)
	defer cancel()
	tr := remote.NewTracker(w.r07World.dev, w.mb, "")
	go tr.Run(ctx)
	dest := filepath.Join(w.deviceDir(), "Backup")
	j, err := remote.NewJournal(remote.Spec{Device: w.dev, Kind: rendezvous.KindBackup, Filter: "all", Dest: dest})
	if err != nil {
		t.Fatal(err)
	}
	run := &remote.Runner{Tracker: tr, Direct: loop9, RetryFirst: time.Second, Batch: 8,
		DoneBody: func(j *remote.Journal) any {
			c := w.mgr.Config()
			if sc := remote.SavedCopyOf(j, c.Enabled, c.OffMac != ""); sc != nil {
				return sc
			}
			return nil
		}}
	done := make(chan error, 1)
	go func() { done <- run.Run(ctx, j) }()
	var st personal.State
	in := func() personal.Input {
		return personal.Input{Enrolment: w.enrol, State: st, Presence: rendezvous.Presence{Battery: 80, Charging: true, Unmetered: true, Network: "wifi", CheckinS: 900}}
	}
	var r personal.Result
	for r.Action != personal.ActServe {
		time.Sleep(100 * time.Millisecond)
		r = personal.CheckIn(ctx, w.mb, in(), time.Now())
		st = r.State
		if ctx.Err() != nil {
			t.Fatal("no backup request reached the phone")
		}
	}
	a, _ := w.servePhone(t, ctx, r.Job, loop9)
	if stopAfter > 0 {
		go func() {
			for ctx.Err() == nil && a.Stats.BytesServed.Load() < stopAfter {
				time.Sleep(5 * time.Millisecond)
			}
			a.Revoke() // the phone's window ends mid-copy
			time.Sleep(500 * time.Millisecond)
			cancel() // the Mac pauses the job
		}()
	}
	select {
	case <-done:
	case <-ctx.Done():
		<-done
	}
	// The phone's next check-in collects the "done" notice.
	r = personal.CheckIn(t.Context(), w.mb, in(), time.Now())
	st = r.State
	if err := w.mgr.AfterBackup(t.Context(), j, "Sim phone", w.deviceDir(), 0); err != nil {
		t.Fatalf("saved copy: %v", err)
	}
	return j, st
}

func restoreAll(t *testing.T, w *world9, source, snap string, keys []string, dest string) (*remote.Journal, time.Duration, time.Duration) {
	t.Helper()
	src, err := w.mgr.Source(source, "")
	if err != nil {
		t.Fatal(err)
	}
	m, err := src.Manifest(t.Context(), snap)
	if err != nil {
		t.Fatal(err)
	}
	j, err := saved.NewRestore(w.dev, snap, source, m, keys, "all", dest)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var first time.Duration
	err = src.Restore(t.Context(), j, func() {
		if first == 0 && j.Totals().Done > 0 {
			first = time.Since(start)
		}
	})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	return j, first, time.Since(start)
}

func checkRestored(t *testing.T, j *remote.Journal, want map[string]string) int {
	t.Helper()
	ok := 0
	for _, it := range j.Snapshot() {
		if it.State != remote.ItemDone {
			t.Errorf("%s/%s: %s %s", it.Scope, it.Path, it.State, it.Err)
			continue
		}
		got, _ := synth.SHA256File(it.SavedAs)
		if w, known := want[it.Scope+"/"+it.Path]; known && got != w {
			t.Errorf("%s/%s restored with different content", it.Scope, it.Path)
			continue
		}
		ok++
	}
	return ok
}

func out9(t *testing.T, cols ...string) {
	p := os.Getenv("ARR_R09_OUT")
	if p == "" {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, strings.Join(cols, ","))
}

// TestR09DeadPhoneRestore: a verified preventive copy is saved, the phone
// is then gone completely, and every file is restored from the saved copy
// and checked against the phone's own SHA-256.
func TestR09DeadPhoneRestore(t *testing.T) {
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 64<<20)
	w := newWorld9(t, scopes)
	code, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "1y")
	if err != nil || code == "" {
		t.Fatalf("enable: %v", err)
	}
	t0 := time.Now()
	j, st := w.backup(t, 3*time.Minute, 0)
	backupTime := time.Since(t0)
	if p, reason := j.PhaseReason(); p != remote.PhaseComplete {
		t.Fatalf("backup: %s %s", p, reason)
	}
	s := w.mgr.Status(w.dev)
	if s.LastID == "" || s.Files != len(sums) || s.Partial || s.LastVerified == 0 {
		t.Fatalf("saved status: %+v", s)
	}
	if st.Saved == nil || st.Saved.Files != len(sums) || !st.Saved.Versions || !st.Saved.Complete {
		t.Fatalf("phone did not learn about the saved copy: %+v", st.Saved)
	}
	// The phone is now completely unavailable: its files are gone.
	if err := os.RemoveAll(phoneRoot); err != nil {
		t.Fatal(err)
	}
	vs, err := w.mgr.Versions(t.Context(), w.dev)
	if err != nil || len(vs) != 1 || vs[0].Files != len(sums) {
		t.Fatalf("versions: %+v %v", vs, err)
	}
	dest := filepath.Join(t.TempDir(), "restored")
	rj, first, total := restoreAll(t, w, "mac", vs[0].ID, nil, dest)
	if n := checkRestored(t, rj, sums); n != len(sums) {
		t.Fatalf("restored %d of %d", n, len(sums))
	}
	tot := rj.Totals()
	t.Logf("backup %s (%d files, %.1f MiB); dead-phone restore: first file %s, all %d files %s (%.1f MiB/s)",
		backupTime.Round(time.Millisecond), tot.Files, float64(tot.Bytes)/(1<<20), first.Round(time.Millisecond), tot.Done, total.Round(time.Millisecond),
		float64(tot.BytesDone)/(1<<20)/total.Seconds())
	out9(t, "r09", "dead-phone-restore", fmt.Sprint(tot.Done), fmt.Sprintf("%.1f", float64(tot.BytesDone)/(1<<20)),
		fmt.Sprint(backupTime.Milliseconds()), fmt.Sprint(first.Milliseconds()), fmt.Sprint(total.Milliseconds()))
	// A second restore of the same files never replaces the first.
	rj2, _, _ := restoreAll(t, w, "mac", vs[0].ID, []string{"Documents/Report [final].pdf"}, dest)
	if it := rj2.Snapshot()[0]; it.State != remote.ItemDone || !strings.HasSuffix(it.SavedAs, "Report [final] (1).pdf") {
		t.Fatalf("no-clobber: %+v", it)
	}
	// The recovery code alone opens the saved copies on another computer.
	other := &saved.Repo{V: &vault.Vault{Restic: w.mgr.Restic, Repo: filepath.Join(w.root, "Saved copies"),
		Password: func() ([]byte, error) { return []byte(code), nil }}, Label: "mac"}
	if vs2, err := other.Versions(t.Context(), w.dev); err != nil || len(vs2) != 1 {
		t.Fatalf("recovery code: %v", err)
	}
}

// TestR09DeletionRewriteAndUnusualChange: files deleted or rewritten on
// the phone vanish only from the newer saved copy; the earlier one still
// restores them. A mass change is flagged and the copy before it is kept.
func TestR09DeletionRewriteAndUnusualChange(t *testing.T) {
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 0)
	w := newWorld9(t, scopes)
	if _, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "3m"); err != nil {
		t.Fatal(err)
	}
	w.backup(t, 2*time.Minute, 0)
	first := w.mgr.Status(w.dev).LastID
	// Accidental deletion and a rewrite on the phone.
	gone := []string{"DCIM/Camera/IMG_0003.jpg", "Documents/notes/note-007.txt", "Documents/notes/note-008.txt"}
	for _, k := range gone {
		sc, rel, _ := strings.Cut(k, "/")
		os.Remove(filepath.Join(scopes[sc], rel))
	}
	os.Remove(filepath.Join(scopes["DCIM"], "Camera/IMG_0004.jpg"))
	if _, err := synth.WriteFile(filepath.Join(scopes["DCIM"], "Camera/IMG_0004.jpg"), 4444, 77); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // a later snapshot time
	w.backup(t, 2*time.Minute, 0)
	second := w.mgr.Status(w.dev).LastID
	mac, _ := w.mgr.Source("mac", "")
	m2, _ := mac.Manifest(t.Context(), second)
	if m2.Deleted != 3 || m2.Changed != 1 || m2.Unusual {
		t.Fatalf("second copy: deleted %d changed %d unusual %v", m2.Deleted, m2.Changed, m2.Unusual)
	}
	// The local copies made by the jobs are never deleted.
	for _, k := range gone {
		sc, rel, _ := strings.Cut(k, "/")
		if _, err := os.Stat(filepath.Join(w.deviceDir(), "Backup", sc, rel)); err != nil {
			t.Fatalf("local copy of %s removed", k)
		}
	}
	dest := t.TempDir()
	rj, _, _ := restoreAll(t, w, "mac", first, append(gone, "DCIM/Camera/IMG_0004.jpg"), dest)
	if n := checkRestored(t, rj, sums); n != 4 {
		t.Fatalf("restored %d of 4 earlier versions", n)
	}
	// Ransomware-like mass rewrite of most files.
	for k := range sums {
		sc, rel, _ := strings.Cut(k, "/")
		if strings.HasPrefix(rel, "notes/") {
			os.WriteFile(filepath.Join(scopes[sc], rel), []byte("encrypted by malware"), 0o600)
		}
	}
	time.Sleep(1100 * time.Millisecond)
	w.backup(t, 2*time.Minute, 0)
	st := w.mgr.Status(w.dev)
	if !st.Unusual || st.HoldUntil == 0 {
		t.Fatalf("mass change not flagged: %+v", st)
	}
	// restic's tag command rewrites the snapshot under a new id, so the
	// protected copy is found by its tag and checked by its contents.
	protected := func() string {
		ss, _ := w.mgr.Mac().Snapshots(t.Context(), w.dev)
		for _, s := range ss {
			if s.HasTag(saved.KeepTag) {
				return s.ID
			}
		}
		return ""
	}
	id := protected()
	if id == "" {
		t.Fatal("the copy before the mass change is not protected")
	}
	if pm, err := mac.Manifest(t.Context(), id); err != nil || pm.Deleted != 3 || pm.Unusual {
		t.Fatalf("protected copy is not the one before the change: %+v %v", pm.Deleted, err)
	}
	// Retention with an aggressive rule still keeps the protected copy.
	if _, err := w.mgr.Mac().Forget(t.Context(), w.dev, vault.Policy{Within: "1h", Daily: 1}, []string{saved.KeepTag}); err != nil {
		t.Fatal(err)
	}
	if protected() != id {
		t.Fatal("retention removed the protected copy")
	}
	_ = second
}

// TestR09PartialBackup: an interrupted preventive copy still becomes a
// partial saved copy of what was verified, labelled as partial.
func TestR09PartialBackup(t *testing.T) {
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 48<<20)
	w := newWorld9(t, scopes)
	if _, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "1y"); err != nil {
		t.Fatal(err)
	}
	j, _ := w.backup(t, 2*time.Minute, 12<<20)
	if p, _ := j.PhaseReason(); p == remote.PhaseComplete {
		t.Fatal("copy was not interrupted")
	}
	st := w.mgr.Status(w.dev)
	if !st.Partial || st.Pending == 0 || st.Files == 0 || st.Files >= len(sums) {
		t.Fatalf("partial status: %+v", st)
	}
	vs, _ := w.mgr.Versions(t.Context(), w.dev)
	if len(vs) != 1 || !vs[0].Partial {
		t.Fatalf("versions: %+v", vs)
	}
	rj, _, _ := restoreAll(t, w, "mac", vs[0].ID, nil, t.TempDir())
	if n := checkRestored(t, rj, sums); n != st.Files {
		t.Fatalf("partial restore %d of %d", n, st.Files)
	}
	t.Logf("interrupted after 12 MiB: partial saved copy of %d of %d files, %d pending", st.Files, len(sums), st.Pending)
	out9(t, "r09", "partial-backup", fmt.Sprint(st.Files), fmt.Sprint(len(sums)), fmt.Sprint(st.Pending))
}

// TestR09InterruptedRestoreResumes: a restore cancelled after the first
// batch continues where it stopped, without duplicates.
func TestR09InterruptedRestoreResumes(t *testing.T) {
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 32<<20)
	w := newWorld9(t, scopes)
	if _, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "1y"); err != nil {
		t.Fatal(err)
	}
	w.backup(t, 2*time.Minute, 0)
	snap := w.mgr.Status(w.dev).LastID
	saved.RestoreBatch = 50
	defer func() { saved.RestoreBatch = 400 }()
	mac, _ := w.mgr.Source("mac", "")
	m, _ := mac.Manifest(t.Context(), snap)
	dest := t.TempDir()
	j, _ := saved.NewRestore(w.dev, snap, "mac", m, nil, "all", dest)
	ctx, cancel := context.WithCancel(t.Context())
	err := mac.Restore(ctx, j, func() {
		if j.Totals().Done >= 50 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected an interruption, got %v", err)
	}
	if p, _ := j.PhaseReason(); p != remote.PhasePaused {
		t.Fatalf("phase after interruption: %s", p)
	}
	doneBefore := j.Totals().Done
	// The Mac restarts: the journal is read back from disk.
	j2, err := remote.LoadJournal(dest, j.Spec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := mac.Restore(t.Context(), j2, nil); err != nil {
		t.Fatal(err)
	}
	if n := checkRestored(t, j2, sums); n != len(sums) {
		t.Fatalf("after resume %d of %d", n, len(sums))
	}
	dups := 0
	filepath.Walk(dest, func(p string, fi os.FileInfo, err error) error {
		if err == nil && strings.Contains(fi.Name(), " (1)") {
			dups++
		}
		return nil
	})
	if dups != 0 {
		t.Fatalf("%d duplicate files after resume", dups)
	}
	if _, err := os.Stat(filepath.Join(dest, ".arr-restore")); !os.IsNotExist(err) {
		t.Fatal("staging folder left behind")
	}
	t.Logf("restore interrupted after %d files, resumed to %d", doneBefore, len(sums))
}

// TestR09CorruptedSavedCopy: damaged data in the Mac's repository is
// detected, never published, and the independent off-Mac copy restores
// the same files intact.
func TestR09CorruptedSavedCopy(t *testing.T) {
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 0)
	w := newWorld9(t, scopes)
	if _, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "1y"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.mgr.SetOffMac(t.Context(), filepath.Join(t.TempDir(), "usb-drive", "Android Rescue"), nil); err != nil {
		t.Fatal(err)
	}
	w.backup(t, 2*time.Minute, 0)
	st := w.mgr.Status(w.dev)
	if st.OffMacLast == 0 || st.OffMacErr != "" {
		t.Fatalf("off-Mac copy: %+v", st)
	}
	// Flip bytes in every data pack of the Mac's repository.
	n := 0
	filepath.Walk(filepath.Join(w.root, "Saved copies", "data"), func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() && fi.Size() > 4096 {
			f, _ := os.OpenFile(p, os.O_RDWR, 0)
			f.WriteAt([]byte("CORRUPTED-BY-TEST"), fi.Size()/2)
			f.Close()
			n++
		}
		return nil
	})
	if n == 0 {
		t.Fatal("no data packs to corrupt")
	}
	if err := w.mgr.Verify(t.Context(), "100%"); err == nil {
		t.Fatal("verification did not detect damage")
	}
	dest := t.TempDir()
	mac, _ := w.mgr.Source("mac", "")
	m, _ := mac.Manifest(t.Context(), st.LastID)
	j, _ := saved.NewRestore(w.dev, st.LastID, "mac", m, nil, "all", dest)
	_ = mac.Restore(t.Context(), j, nil)
	tot := j.Totals()
	if tot.Failed == 0 {
		t.Fatal("damaged files were not reported")
	}
	for _, it := range j.Snapshot() {
		if it.State == remote.ItemDone {
			if got, _ := synth.SHA256File(it.SavedAs); got != sums[it.Scope+"/"+it.Path] {
				t.Fatalf("damaged content published: %s", it.Path)
			}
		}
	}
	vs, _ := w.mgr.Versions(t.Context(), w.dev)
	var offID string
	for _, v := range vs {
		if v.Source == "offmac" {
			offID = v.ID
		}
	}
	rj, _, _ := restoreAll(t, w, "offmac", offID, nil, t.TempDir())
	if k := checkRestored(t, rj, sums); k != len(sums) {
		t.Fatalf("off-Mac restore %d of %d", k, len(sums))
	}
	t.Logf("corrupted %d packs: Mac copy restored %d, refused %d damaged; off-Mac copy restored all %d", n, tot.Done, tot.Failed, len(sums))
	out9(t, "r09", "corruption", fmt.Sprint(n), fmt.Sprint(tot.Done), fmt.Sprint(tot.Failed), fmt.Sprint(len(sums)))
}

func freeTCP(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func startProc(t *testing.T, ready string, bin string, args ...string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	pr, _ := cmd.StderrPipe()
	cmd.Stdout = cmd.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	ok := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		found := false
		for sc.Scan() {
			if !found && strings.Contains(sc.Text(), ready) {
				found = true
				close(ok)
			}
		}
	}()
	select {
	case <-ok:
		return
	case <-time.After(20 * time.Second):
	}
	t.Fatalf("%s did not start", filepath.Base(bin))
}

// TestR09AppendOnlyServerAndQuota: an off-Mac copy on an append-only
// rest-server (an owner's NAS) cannot be deleted from the Mac, and a full
// destination fails cleanly without harming existing copies.
func TestR09AppendOnlyServerAndQuota(t *testing.T) {
	rs := needBin(t, "ARR_REST_SERVER")
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 0)
	w := newWorld9(t, scopes)
	if _, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "1y"); err != nil {
		t.Fatal(err)
	}
	port := freeTCP(t)
	data := t.TempDir()
	// 40 MiB of room: enough for the first copy, not for a 64 MiB video.
	startProc(t, "start server on", rs, "--path", data, "--listen", fmt.Sprintf("127.0.0.1:%d", port), "--append-only", "--no-auth", "--max-size", fmt.Sprint(int64(40<<20)))
	repo := fmt.Sprintf("rest:http://127.0.0.1:%d/phone", port)
	if _, err := w.mgr.SetOffMac(t.Context(), repo, nil); err != nil {
		t.Fatal(err)
	}
	w.backup(t, 2*time.Minute, 0)
	st := w.mgr.Status(w.dev)
	if st.OffMacLast == 0 {
		t.Fatalf("copy to append-only server: %+v", st)
	}
	off := w.mgr.OffMac()
	// A compromised Mac holding the key tries to delete the copy.
	ss, _ := off.Snapshots(t.Context(), w.dev)
	pw, _ := w.mgr.Secrets.Get("offmac")
	pwf := filepath.Join(t.TempDir(), "pw")
	os.WriteFile(pwf, pw, 0o600)
	cmd := exec.Command(w.mgr.Restic, "-r", repo, "--password-file", pwf, "--no-cache", "forget", "--prune", ss[0].ID)
	outb, err := cmd.CombinedOutput()
	if err == nil || !errors.Is(vault.Classify(string(outb)), vault.ErrAppendOnly) {
		t.Fatalf("deletion on append-only server: err=%v class=%v", err, vault.Classify(string(outb)))
	}
	if ss, _ := off.Snapshots(t.Context(), w.dev); len(ss) != 1 {
		t.Fatalf("snapshots on server: %d", len(ss))
	}
	// Storage exhaustion: a much larger new file does not fit.
	if _, err := synth.WriteFile(filepath.Join(scopes["DCIM"], "Camera/VID_big.mp4"), 64<<20, 31337); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	w.backup(t, 2*time.Minute, 0)
	st = w.mgr.Status(w.dev)
	if !strings.Contains(st.OffMacErr, "space") {
		t.Fatalf("expected a no-space error for the off-Mac copy, got %+v", st)
	}
	if ss, _ := off.Snapshots(t.Context(), w.dev); len(ss) != 1 {
		t.Fatalf("existing off-Mac copies changed: %d", len(ss))
	}
	vs, _ := w.mgr.Versions(t.Context(), w.dev)
	var offID string
	for _, v := range vs {
		if v.Source == "offmac" {
			offID = v.ID
		}
	}
	rj, _, _ := restoreAll(t, w, "offmac", offID, nil, t.TempDir())
	if k := checkRestored(t, rj, sums); k != len(sums) {
		t.Fatalf("restore after quota failure %d of %d", k, len(sums))
	}
	// The owner's own storage limit refuses new saved copies cleanly too.
	err = w.mgr.AfterBackup(t.Context(), lastBackupJournal(t, w), "Sim phone", w.deviceDir(), 1<<20)
	if err == nil || !strings.Contains(err.Error(), "storage limit") {
		t.Fatalf("storage limit: %v", err)
	}
}

func lastBackupJournal(t *testing.T, w *world9) *remote.Journal {
	dir := filepath.Join(w.deviceDir(), "Backup")
	es, _ := os.ReadDir(filepath.Join(dir, ".arr-jobs"))
	var newest *remote.Journal
	for _, e := range es {
		j, err := remote.LoadJournal(dir, strings.TrimSuffix(e.Name(), ".json"))
		if err == nil && (newest == nil || j.Started > newest.Started) {
			newest = j
		}
	}
	if newest == nil {
		t.Fatal("no backup journal")
	}
	return newest
}

// TestR09RcloneWebDAVNewMac: the off-Mac copy goes through the real
// rclone to a WebDAV server on loopback (standing in for an owner's
// Nextcloud or NAS; not a test of any provider). The Mac is then lost: a
// new computer with only the recovery code restores every file.
func TestR09RcloneWebDAVNewMac(t *testing.T) {
	rc := needBin(t, "ARR_RCLONE")
	phoneRoot := t.TempDir()
	scopes, sums := fixture9(t, phoneRoot, 8<<20)
	w := newWorld9(t, scopes)
	if _, err := w.mgr.Enable(t.Context(), filepath.Join(w.root, "Saved copies"), "1y"); err != nil {
		t.Fatal(err)
	}
	port := freeTCP(t)
	davDir := t.TempDir()
	startProc(t, "WebDav Server started", rc, "serve", "webdav", davDir, "--addr", fmt.Sprintf("127.0.0.1:%d", port), "-v")
	conf := filepath.Join(t.TempDir(), "rclone.conf")
	os.WriteFile(conf, []byte(fmt.Sprintf("[home-dav]\ntype = webdav\nurl = http://127.0.0.1:%d\nvendor = other\n", port)), 0o600)
	t.Setenv("PATH", filepath.Dir(rc)+string(os.PathListSeparator)+os.Getenv("PATH"))
	code, err := w.mgr.SetOffMac(t.Context(), "rclone:home-dav:AndroidRescue", []string{"RCLONE_CONFIG=" + conf})
	if err != nil {
		t.Fatal(err)
	}
	w.backup(t, 2*time.Minute, 0)
	if st := w.mgr.Status(w.dev); st.OffMacLast == 0 {
		t.Fatalf("rclone off-Mac copy: %+v", st)
	}
	// Nothing readable is stored on the WebDAV server.
	filepath.Walk(davDir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && (strings.Contains(fi.Name(), "IMG_") || strings.Contains(fi.Name(), "note-")) {
			t.Errorf("file name visible on the server: %s", fi.Name())
		}
		return nil
	})
	// The Mac is lost. A new computer has restic, the location and the code.
	newMac := &saved.Repo{V: &vault.Vault{Restic: w.mgr.Restic, Repo: "rclone:home-dav:AndroidRescue", Env: []string{"RCLONE_CONFIG=" + conf},
		Password: func() ([]byte, error) { return []byte(code), nil }}, Label: "offmac"}
	vs, err := newMac.Versions(t.Context(), w.dev)
	if err != nil || len(vs) != 1 {
		t.Fatalf("new Mac versions: %v", err)
	}
	m, err := newMac.Manifest(t.Context(), vs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := saved.NewRestore(w.dev, vs[0].ID, "offmac", m, nil, "all", t.TempDir())
	start := time.Now()
	if err := newMac.Restore(t.Context(), j, nil); err != nil {
		t.Fatal(err)
	}
	if k := checkRestored(t, j, sums); k != len(sums) {
		t.Fatalf("new Mac restored %d of %d", k, len(sums))
	}
	t.Logf("new computer restored %d files through rclone WebDAV in %s with the recovery code only", len(sums), time.Since(start).Round(time.Millisecond))
	out9(t, "r09", "rclone-webdav-new-mac", fmt.Sprint(len(sums)), fmt.Sprint(time.Since(start).Milliseconds()))
}

// TestR09SavedCopyNoticeOldPhone: an R0.8 phone that does not know the
// saved-copy body still completes the job (the body is optional).
func TestR09SavedCopyNoticeOldPhone(t *testing.T) {
	w := newR07World(t, map[string]string{"D": t.TempDir()})
	st := personal.State{Jobs: map[string]personal.Job{"job-saved-000001": {Status: personal.JobPending, Until: time.Now().Add(time.Hour).UnixMilli()}}}
	sc := rendezvous.SavedCopy{At: time.Now().UnixMilli(), Files: 3, Bytes: 10, Complete: true, Versions: true}
	if err := w.dev.Channel(w.box).Send(t.Context(), rendezvous.TDone, "job-saved-000001", sc, time.Hour); err != nil {
		t.Fatal(err)
	}
	r := personal.CheckIn(t.Context(), w.mb, personal.Input{Enrolment: w.enrol, State: st}, time.Now())
	if r.State.Jobs["job-saved-000001"].Status != personal.JobDone || r.State.Saved == nil || r.State.Saved.Files != 3 {
		t.Fatalf("done with saved copy: %+v %+v", r.State.Jobs, r.State.Saved)
	}
	// A notice dated in the future is ignored.
	future := rendezvous.SavedCopy{At: time.Now().Add(time.Hour).UnixMilli(), Files: 9}
	w.dev.Channel(w.box).Send(t.Context(), rendezvous.TDone, "job-saved-000002", future, time.Hour)
	r = personal.CheckIn(t.Context(), w.mb, personal.Input{Enrolment: w.enrol, State: r.State}, time.Now())
	if r.State.Saved.Files != 3 {
		t.Fatal("future-dated saved-copy notice accepted")
	}
}
