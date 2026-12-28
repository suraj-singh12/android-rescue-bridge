package main

// R0.10 acceptance modes for the Mac kit:
//   --mode live-test    read-only live session: browse, search, storage,
//                       multi-file download with verification, and proof
//                       that the phone refuses every change.
//   --mode manage-test  asks the phone's owner to allow changes, then
//                       uploads (with collision and replace), creates,
//                       renames, copies, moves and trashes inside one new
//                       test folder, verifying every result.
// Both print one JSON line with per-check results. Synthetic data only.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/portmap"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

var (
	liveCount = flag.Int("count", 24, "R0.10 live-test: files to download")
	bigMiB    = flag.Int("big-mib", 64, "R0.10 manage-test: size of the large upload")
	manyFiles = flag.Int("many", 100, "R0.10 manage-test: number of small uploads")
	stopTest  = flag.Bool("stop-test", false, "R0.10 manage-test: finish with an upload the owner stops on the phone")
)

var r010Modes = map[string]bool{"live-test": true, "manage-test": true}

type check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type report struct {
	Checks []check        `json:"checks"`
	Facts  map[string]any `json:"facts"`
	start  time.Time
	logf   func(string, ...any)
}

func (r *report) add(name string, ok bool, f string, a ...any) {
	d := fmt.Sprintf(f, a...)
	r.Checks = append(r.Checks, check{Name: name, OK: ok, Detail: d})
	res := "PASS"
	if !ok {
		res = "FAIL"
	}
	r.logf("%s: %s %s", res, name, d)
}

func code(err error) string {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	if err == nil {
		return ""
	}
	return "transport"
}

func runR010(ctx context.Context, mode, helper, out string, logf func(string, ...any)) {
	st, err := openStore(helper)
	must(err)
	d, err := remote.Find(st, *deviceID)
	must(err)
	box, err := rendezvous.OpenServers(d.Servers)
	must(err)
	t := remote.NewTracker(d, box, filepath.Join(dataRoot(), ".state"))
	go t.Run(ctx)
	if out == "" || out == "recovered" {
		out = filepath.Join(dataRoot(), d.Name+" "+d.ID[:4], "Recovered")
	}
	out, _ = filepath.Abs(out)
	kind := rendezvous.KindRecover
	if mode == "manage-test" {
		kind = rendezvous.KindManage
	}
	j, err := remote.NewJournal(remote.Spec{Device: d.ID, Kind: kind, Filter: "live", Dest: out})
	must(err)
	rep := &report{Facts: map[string]any{}, start: time.Now(), logf: logf}
	var mapper *remote.Mapper
	rehearsal := os.Getenv("ARR_REHEARSAL_LOOPBACK") == "1"
	if !*noPortMap && !rehearsal {
		mapper = &remote.Mapper{Client: &portmap.Client{Logf: logf}, Logf: logf}
	}
	asked := time.Now()
	r := &remote.Runner{Tracker: t, Direct: direct(), Logf: logf, Mapper: mapper, TCP: !*noPortMap && !rehearsal,
		Live: func(ctx context.Context, j *remote.Journal, c *desktop.Client) error {
			rep.Facts["seconds_to_connect"] = int(time.Since(asked).Seconds())
			rep.Facts["path"] = c.Path.Kind + ":" + c.Path.Detail
			if mode == "manage-test" {
				return manageChecks(ctx, c, out, rep)
			}
			return liveChecks(ctx, c, out, rep)
		}}
	if mode == "manage-test" {
		logf("Asked the phone. On the phone: tap the notification “Your Mac asks to change files”, check the folder and tap Allow changes.")
	}
	stage = "live"
	wctx, wcancel := context.WithTimeout(ctx, *waitFor)
	defer wcancel()
	err = r.Run(wctx, j)
	p, reason := j.PhaseReason()
	ok := err == nil && p == remote.PhaseComplete
	for _, c := range rep.Checks {
		ok = ok && c.OK
	}
	rep.Facts["seconds_total"] = int(time.Since(rep.start).Seconds())
	emit(map[string]any{"event": "result", "ok": ok, "stage": p, "reason": reason, "checks": rep.Checks, "facts": rep.Facts,
		"job": j.Spec.ID, "windows": j.Windows, "connects": j.Connects, "last_error": j.LastError, "declined": errors.Is(err, remote.ErrDeclined)})
	if !ok {
		os.Exit(2)
	}
}

type found struct {
	scope, path string
	size        int64
}

// walk lists a scope breadth-first (bounded) and returns files.
func walk(ctx context.Context, c *desktop.Client, scope string, limit int) ([]found, int, error) {
	var files []found
	dirs, lists := []string{""}, 0
	for len(dirs) > 0 && lists < limit {
		d := dirs[0]
		dirs = dirs[1:]
		ls, err := c.List(ctx, scope, d)
		if err != nil {
			return files, lists, err
		}
		lists++
		for _, e := range ls.Entries {
			p := path.Join(d, e.Name)
			if e.Dir {
				if !strings.HasPrefix(e.Name, ".Android Rescue trash") {
					dirs = append(dirs, p)
				}
				continue
			}
			files = append(files, found{scope, p, e.Size})
		}
	}
	return files, lists, nil
}

func liveChecks(ctx context.Context, c *desktop.Client, out string, rep *report) error {
	rep.add("read-only session", len(c.Write) == 0, "folders shared: %d; open for changes: %d", len(c.Scopes), len(c.Write))
	if sp, err := c.Space(ctx); err == nil {
		known := 0
		for _, s := range sp.Scopes {
			if s.Total > 0 {
				known++
			}
		}
		rep.add("storage usage", true, "%d of %d folders report free and total space", known, len(sp.Scopes))
	} else {
		rep.add("storage usage", false, "%v", err)
	}
	var all []found
	t0 := time.Now()
	lists := 0
	for _, s := range c.Scopes {
		f, n, err := walk(ctx, c, s, 400)
		lists += n
		if err != nil {
			rep.add("browse", false, "%s: %v", s, err)
			return nil
		}
		all = append(all, f...)
	}
	ms := time.Since(t0).Milliseconds()
	rep.add("browse all shared folders", len(all) > 0, "%d files in %d folders, %d ms (%.0f ms per folder)", len(all), lists, ms, float64(ms)/float64(max(lists, 1)))
	rep.Facts["files_seen"] = len(all)
	// Pick small files plus the largest one.
	sort.Slice(all, func(i, j int) bool { return all[i].size > all[j].size })
	var pick []desktop.Item
	var want int64
	if len(all) > 0 {
		pick = append(pick, desktop.Item{Scope: all[0].scope, Path: all[0].path})
		want += all[0].size
	}
	for i := len(all) - 1; i > 0 && len(pick) < *liveCount; i-- {
		pick = append(pick, desktop.Item{Scope: all[i].scope, Path: all[i].path})
		want += all[i].size
	}
	t0 = time.Now()
	res := c.DownloadMany(ctx, pick, out, 4)
	secs := time.Since(t0).Seconds()
	okN, escapes, bad := 0, 0, []string{}
	var got int64
	for _, r := range res {
		switch {
		case r.Err == "" && r.Result.Verified:
			okN++
			got += r.Result.Size
		case strings.HasPrefix(r.Err, proto.ErrScope+":"):
			escapes++ // a link pointing outside the folder (simulation fixture)
		default:
			bad = append(bad, r.Err)
		}
	}
	rep.add("multi-file download, SHA-256 verified", okN+escapes == len(pick) && okN > 0, "%d of %d files, %.1f MB in %.1f s (%.1f MB/s) %s",
		okN, len(pick)-escapes, float64(got)/1e6, secs, float64(got)/1e6/max(secs, 0.001), strings.Join(bad, ","))
	if escapes > 0 {
		rep.add("links leading outside a folder refused", true, "%d", escapes)
	}
	rep.Facts["download_mb_s"] = float64(got) / 1e6 / max(secs, 0.001)
	refused := 0
	for op := range proto.WriteOps {
		if code(c.Raw(ctx, proto.Request{Op: op, Scope: c.Scopes[0], Path: "", Name: "arr-should-not-exist"})) == proto.ErrReadOnly {
			refused++
		}
	}
	rep.add("phone refuses every change", refused == len(proto.WriteOps), "%d of %d change operations refused (read_only)", refused, len(proto.WriteOps))
	if ls, err := c.List(ctx, c.Scopes[0], ""); err == nil {
		for _, e := range ls.Entries {
			if e.Name == "arr-should-not-exist" {
				rep.add("nothing created", false, "an item appeared")
				return nil
			}
		}
		rep.add("nothing created", true, "")
	}
	return nil
}

func synthFile(dir, name string, size int64, seed byte) (string, string, error) {
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = byte(i*31) ^ seed
	}
	for left := size; left > 0; {
		n := min(left, int64(len(buf)))
		w := io.MultiWriter(f, h)
		if _, err := w.Write(buf[:n]); err != nil {
			return "", "", err
		}
		left -= n
		buf[0]++
	}
	return p, hex.EncodeToString(h.Sum(nil)), nil
}

func manageChecks(ctx context.Context, c *desktop.Client, out string, rep *report) error {
	if len(c.Write) == 0 {
		rep.add("owner allowed changes", false, "no folder open for changes")
		return nil
	}
	scope := c.Write[0]
	rep.add("owner allowed changes", c.CanWrite(scope), "%d folder(s) until %s", len(c.Write), time.Unix(c.WriteUntil, 0).Format("15:04"))
	sp0, _ := c.Space(ctx)
	rep.Facts["free_before"] = sp0.Scopes[scope].Free
	tmp, err := os.MkdirTemp("", "arr-r010-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir := "ARR-R010-" + time.Now().Format("20060102-150405")
	_, err = c.Op(ctx, proto.Request{Op: "mkdir", Scope: scope, Path: "", Name: dir})
	rep.add("create folder", err == nil, "%s %s", dir, code(err))
	if err != nil {
		return nil
	}
	small, smallSum, _ := synthFile(tmp, "note.txt", 4096, 1)
	big, bigSum, _ := synthFile(tmp, "large.bin", int64(*bigMiB)<<20, 2)
	t0 := time.Now()
	r1, err := c.Upload(ctx, big, scope, dir, "large.bin", desktop.NewUploadID(), false, nil)
	secs := time.Since(t0).Seconds()
	rep.add("upload large file, verified on the phone", err == nil && r1.SHA256 == bigSum, "%d MiB in %.1f s (%.1f MB/s) %s",
		*bigMiB, secs, float64(int64(*bigMiB)<<20)/1e6/max(secs, 0.001), code(err))
	rep.Facts["upload_mb_s"] = float64(int64(*bigMiB)<<20) / 1e6 / max(secs, 0.001)
	r2, err := c.Upload(ctx, small, scope, dir, "note.txt", desktop.NewUploadID(), false, nil)
	rep.add("upload small file", err == nil && r2.SHA256 == smallSum, "%s", code(err))
	r3, err := c.Upload(ctx, small, scope, dir, "note.txt", desktop.NewUploadID(), false, nil)
	rep.add("same name keeps both", err == nil && r3.Name == "note (1).txt", "saved as %q %s", r3.Name, code(err))
	r4, err := c.Upload(ctx, big, scope, dir, "large.bin", desktop.NewUploadID(), true, nil)
	rep.add("replace moves the old file to the trash", err == nil && r4.Trashed != "", "old file: %q %s", r4.Trashed, code(err))
	// Read back what the phone holds.
	back := filepath.Join(tmp, "back")
	res, err := c.Download(ctx, scope, path.Join(dir, "large.bin"), back)
	rep.add("download back matches the upload", err == nil && res.SHA256 == bigSum, "%s", code(err))
	_, err = c.Op(ctx, proto.Request{Op: "mkdir", Scope: scope, Path: dir, Name: "Sub"})
	ok := err == nil
	_, err2 := c.Op(ctx, proto.Request{Op: "mkdir", Scope: scope, Path: dir, Name: "Sub"})
	rep.add("folder names never clash", ok && code(err2) == proto.ErrExists, "second create: %s", code(err2))
	_, err = c.Op(ctx, proto.Request{Op: "rename", Scope: scope, Path: path.Join(dir, "note (1).txt"), Name: "renamed.txt"})
	rep.add("rename", err == nil, "%s", code(err))
	_, err = c.Op(ctx, proto.Request{Op: "copy", Scope: scope, Path: path.Join(dir, "renamed.txt"), DstScope: scope, DstPath: path.Join(dir, "Sub"), Name: "renamed.txt"})
	rep.add("copy", err == nil, "%s", code(err))
	_, err = c.Op(ctx, proto.Request{Op: "move", Scope: scope, Path: path.Join(dir, "note.txt"), DstScope: scope, DstPath: path.Join(dir, "Sub"), Name: "note.txt"})
	rep.add("move", err == nil, "%s", code(err))
	tr, err := c.Op(ctx, proto.Request{Op: "trash", Scope: scope, Path: path.Join(dir, "renamed.txt")})
	rep.add("delete goes to the trash", err == nil && strings.HasPrefix(tr.Trashed, ".Android Rescue trash/"), "%q %s", tr.Trashed, code(err))
	bad := 0
	for _, n := range []string{"../escape", "a/b", "..", ".Android Rescue trash", "x\u202etxt.exe", " lead"} {
		_, err := c.Op(ctx, proto.Request{Op: "mkdir", Scope: scope, Path: dir, Name: n})
		if c := code(err); c == proto.ErrBadName || c == proto.ErrScope {
			bad++
		}
	}
	rep.add("unsafe names refused", bad == 6, "%d of 6", bad)
	_, err = c.Op(ctx, proto.Request{Op: "trash", Scope: scope, Path: ""})
	rep.add("folder root protected", code(err) == proto.ErrProtected || code(err) == proto.ErrBadName || code(err) == proto.ErrScope, "%s", code(err))
	t0 = time.Now()
	okN := 0
	for i := 0; i < *manyFiles; i++ {
		p, _, _ := synthFile(tmp, fmt.Sprintf("m%03d.txt", i), int64(200+i), byte(i))
		if _, err := c.Upload(ctx, p, scope, path.Join(dir, "Sub"), fmt.Sprintf("many-%03d.txt", i), desktop.NewUploadID(), false, nil); err == nil {
			okN++
		}
	}
	rep.add("many small uploads", okN == *manyFiles, "%d of %d in %.1f s", okN, *manyFiles, time.Since(t0).Seconds())
	if ls, err := c.List(ctx, scope, path.Join(dir, "Sub")); err == nil {
		rep.add("listing shows the results", len(ls.Entries) == *manyFiles+2, "%d entries", len(ls.Entries))
	}
	sp1, _ := c.Space(ctx)
	rep.Facts["free_after"] = sp1.Scopes[scope].Free
	rep.Facts["test_folder"] = scope + "/" + dir
	if *stopTest {
		huge, _, _ := synthFile(tmp, "stop.bin", 512<<20, 3)
		rep.logf("Now tap Stop in Companion's notification on the phone while this upload runs.")
		_, err := c.Upload(ctx, huge, scope, dir, "stopped.bin", desktop.NewUploadID(), false, nil)
		rep.add("stop on the phone ends an upload", err != nil, "upload ended: %s", code(err))
		return nil
	}
	return nil
}
