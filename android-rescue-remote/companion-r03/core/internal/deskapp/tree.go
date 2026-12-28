package deskapp

// R0.11 whole-folder operations in a live session: download folders to
// this Mac, upload folders from it, and copy or move folders on the phone.
// Each request becomes a group of per-file items in the transfer queue,
// so progress, pause, cancel, retry and resume work per file and overall.
// Folders are walked here, one listing at a time; the phone only ever
// does single-file work it already checks. A group is "done" only when
// every file arrived and every folder could be listed completely;
// anything less is "incomplete", never success.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// Bounds for one folder operation (memory on an 8 GB Mac, time on a phone).
const (
	MaxGroupFiles = 200000
	MaxGroupDirs  = 50000
	MaxTreeDepth  = 64
	macMargin     = 256 << 20 // kept free on this Mac beyond a download
)

var errSkipped = errors.New("skipped")

// macFree reports free bytes on this Mac (overridable in tests).
var macFree = remote.FreeBytes

// groupInfo is what the page sees of a folder operation.
type groupInfo struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // download | upload | copy | move
	Label    string `json:"label"`
	Conflict string `json:"conflict"`
	State    string `json:"state"` // planning | queued | running | paused | done | incomplete | cancelled
	Error    string `json:"error,omitempty"`
	Files    int    `json:"files"`
	Dirs     int    `json:"dirs"`
	Done     int    `json:"done"`
	Failed   int    `json:"failed"`
	Skipped  int    `json:"skipped"`
	Stopped  int    `json:"cancelled"`
	Bytes    int64  `json:"bytes"`
	BytesNow int64  `json:"bytes_done"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished,omitempty"`
	Complete bool   `json:"listing_complete"`
}

type group struct {
	groupInfo
	items     []*transfer
	left      int // items queued, waiting or running
	planning  bool
	paused    bool
	cancelled bool
	after     func() error // runs once when every item is done (cross-volume move: trash the source)
	afterRan  bool
	nmu       sync.Mutex
	names     map[string]map[string]bool // phone folder -> names (skip checks)
}

func (s *liveSession) groupLocked(id string) *group {
	if id == "" {
		return nil
	}
	for _, g := range s.groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (s *liveSession) newGroup(kind, label, conflict string) *group {
	g := &group{groupInfo: groupInfo{ID: rendezvous.NewID()[:12], Kind: kind, Label: label, Conflict: conflict, State: "planning",
		Started: time.Now().UnixMilli(), Complete: true}, planning: true}
	s.tmu.Lock()
	s.groups = append(s.groups, g)
	s.tmu.Unlock()
	return g
}

// add creates a queued item of g (not yet enqueued).
func (s *liveSession) add(g *group, t *transfer) error {
	s.tmu.Lock()
	defer s.tmu.Unlock()
	if g.Files >= MaxGroupFiles {
		return fmt.Errorf("more than %d files; choose a smaller folder", MaxGroupFiles)
	}
	t.ID, t.Group, t.State, t.Conflict = rendezvous.NewID()[:12], g.ID, "queued", g.Conflict
	if t.Name == "" {
		t.Name = path.Base(t.Path)
	}
	g.Files++
	g.Bytes += t.Size
	g.left++
	g.items = append(g.items, t)
	s.transfers = append(s.transfers, t)
	return nil
}

func active(st string) bool { return st == "queued" || st == "running" || st == "waiting" }

// setStateLocked changes an item's state and keeps its group's count of
// unfinished items. Callers hold s.tmu.
func (s *liveSession) setStateLocked(t *transfer, st string) {
	if g := s.groupLocked(t.Group); g != nil {
		if active(t.State) && !active(st) {
			g.left--
		} else if !active(t.State) && active(st) {
			g.left++
			g.Finished = 0
		}
	}
	t.State = st
}

// ready ends planning: queued items of g start (unless paused).
func (s *liveSession) ready(g *group, planErr error) {
	s.tmu.Lock()
	g.planning = false
	if planErr != nil {
		g.Complete = false
		if g.Error == "" {
			g.Error = planErr.Error()
		}
	}
	held := s.held[g.ID]
	delete(s.held, g.ID)
	any := len(g.items) > 0
	for _, t := range g.items {
		if t.State == "queued" {
			held = append(held, t)
		}
	}
	seen := map[*transfer]bool{}
	for _, t := range held {
		if !seen[t] {
			seen[t] = true
			s.enqueue(t)
		}
	}
	s.tmu.Unlock()
	_ = any
	s.settle(g.ID) // nothing to do, or everything was cancelled while planning
}

// settle updates g's state once nothing of it is waiting or running.
func (s *liveSession) settle(id string) {
	s.tmu.Lock()
	g := s.groupLocked(id)
	if g == nil || g.planning {
		s.tmu.Unlock()
		return
	}
	if g.left > 0 || g.Finished != 0 {
		s.tmu.Unlock()
		return
	}
	s.countLocked(g)
	after := g.after
	// The final step (trashing a merged move's emptied source) runs only
	// when every file really moved: a skipped file is still in the source.
	runAfter := after != nil && !g.afterRan && g.Failed == 0 && g.Stopped == 0 && g.Skipped == 0 && g.Complete && g.Error == ""
	if after != nil && g.Skipped > 0 && g.Error == "" {
		g.Error = fmt.Sprintf("%d files stayed in the source folder because the destination already had them", g.Skipped)
	}
	if runAfter {
		g.afterRan = true
	}
	s.tmu.Unlock()
	var aerr error
	if runAfter {
		aerr = after()
	}
	s.tmu.Lock()
	switch {
	case aerr != nil:
		g.State, g.Error = "incomplete", aerr.Error()
	case g.cancelled:
		g.State = "cancelled"
	case g.Failed == 0 && g.Stopped == 0 && g.Complete && g.Error == "" && (after == nil || g.afterRan):
		g.State = "done"
	default:
		g.State = "incomplete"
	}
	g.Finished = time.Now().UnixMilli()
	s.tmu.Unlock()
	s.receiptGroup(g)
	go s.refreshSpace()
}

func (s *liveSession) countLocked(g *group) {
	g.Done, g.Failed, g.Skipped, g.Stopped, g.BytesNow = 0, 0, 0, 0, 0
	running := false
	for _, t := range g.items {
		switch t.State {
		case "done":
			g.Done++
			g.BytesNow += t.Size
		case "failed":
			g.Failed++
		case "skipped":
			g.Skipped++
			g.BytesNow += t.Size
		case "cancelled":
			g.Stopped++
		case "running":
			running = true
			g.BytesNow += t.Bytes
		}
	}
	switch {
	case g.planning:
		g.State = "planning"
	case g.paused:
		g.State = "paused"
	case running:
		g.State = "running"
	case g.Finished == 0:
		g.State = "queued"
	}
}

func (s *liveSession) receiptGroup(g *group) {
	t := &transfer{Kind: "folder-" + g.Kind, Name: g.Label, State: g.State, Size: g.Bytes, Error: g.Error,
		Final: fmt.Sprintf("%d of %d files done, %d skipped, %d failed, %d cancelled, %d folders", g.Done, g.Files, g.Skipped, g.Failed, g.Stopped, g.Dirs)}
	s.receipt(t)
}

// ---- conflict checks ---------------------------------------------------------

// onMac reports whether a download's target already exists on this Mac.
func (s *liveSession) onMac(scope, rel string) bool {
	root, err := os.OpenRoot(s.dest)
	if err != nil {
		return false
	}
	defer root.Close()
	_, err = root.Lstat(filepath.Join(scope, filepath.FromSlash(rel)))
	return err == nil
}

// taken reports whether name exists in a phone folder, listing each
// folder once per group (case-insensitive: shared storage usually is).
func (s *liveSession) taken(ctx context.Context, c *desktop.Client, gid, scope, dir, name string) (bool, error) {
	s.tmu.Lock()
	g := s.groupLocked(gid)
	s.tmu.Unlock()
	key := scope + "\x00" + dir
	if g != nil {
		g.nmu.Lock()
		defer g.nmu.Unlock()
		if set, ok := g.names[key]; ok {
			if set[strings.ToLower(name)] {
				return true, nil
			}
			set[strings.ToLower(name)] = true // the item about to be written
			return false, nil
		}
	}
	ents, _, err := c.ListAll(ctx, scope, dir)
	var pe *proto.Error
	if errors.As(err, &pe) && pe.Code == proto.ErrNotFound {
		ents, err = nil, nil
	}
	if err != nil {
		return false, err
	}
	set := map[string]bool{}
	for _, e := range ents {
		set[strings.ToLower(e.Name)] = true
	}
	hit := set[strings.ToLower(name)]
	set[strings.ToLower(name)] = true
	if g != nil {
		if g.names == nil {
			g.names = map[string]map[string]bool{}
		}
		g.names[key] = set
	}
	return hit, nil
}

// phoneOp runs one phone-side copy or move of a file.
func (s *liveSession) phoneOp(ctx context.Context, c *desktop.Client, t *transfer) error {
	if t.Conflict == "skip" {
		taken, err := s.taken(ctx, c, t.Group, t.DstScope, t.DstPath, t.Name)
		if err != nil {
			return err
		}
		if taken {
			return errSkipped
		}
	}
	replace := t.Conflict == "replace"
	if replace && !c.Has(proto.CapReplaceCopy) {
		return &proto.Error{Code: proto.ErrUnsupported, Message: "this phone's Companion cannot replace files; update it"}
	}
	res, err := c.Op(ctx, proto.Request{Op: t.Kind, Scope: t.Scope, Path: t.Path, DstScope: t.DstScope, DstPath: t.DstPath, Name: t.Name, Replace: replace})
	if err != nil {
		return err
	}
	s.tmu.Lock()
	t.Final, t.Trashed, t.Bytes, t.Verified = res.Name, res.Trashed, t.Size, true
	s.changes++
	s.tmu.Unlock()
	return nil
}

// ---- walking the phone ----------------------------------------------------------

type node struct {
	scope, rel string
	depth      int
}

// walk lists a phone folder tree breadth-first, calling dir for every
// folder (including empty ones and the root) and file for every file.
func (s *liveSession) walk(g *group, scope, rel string, dir func(rel string) error, file func(e proto.Entry, rel string) error) error {
	todo := []node{{scope, rel, 0}}
	for len(todo) > 0 {
		if s.ctx.Err() != nil {
			return errors.New("the phone's window ended while reading folders")
		}
		s.tmu.Lock()
		stop := g.cancelled
		dirs := g.Dirs
		s.tmu.Unlock()
		if stop {
			return nil
		}
		if dirs >= MaxGroupDirs {
			return fmt.Errorf("more than %d folders; choose a smaller folder", MaxGroupDirs)
		}
		n := todo[0]
		todo = todo[1:]
		if err := dir(n.rel); err != nil {
			return err
		}
		s.tmu.Lock()
		g.Dirs++
		s.tmu.Unlock()
		var ents []proto.Entry
		complete := false
		err := s.call(func(c *desktop.Client) error {
			var e error
			ents, complete, e = c.ListAll(s.ctx, n.scope, n.rel)
			return e
		})
		if err != nil {
			s.markIncomplete(g, fmt.Sprintf("could not read %s/%s", n.scope, n.rel))
			continue
		}
		if !complete {
			s.markIncomplete(g, fmt.Sprintf("the phone listed only part of %s/%s", n.scope, n.rel))
		}
		for _, e := range ents {
			p := path.Join(n.rel, e.Name)
			if e.Dir {
				if n.depth+1 > MaxTreeDepth {
					s.markIncomplete(g, "folders nested deeper than 64 levels were left out")
					continue
				}
				if !strings.EqualFold(e.Name, ".Android Rescue trash") {
					todo = append(todo, node{n.scope, p, n.depth + 1})
				}
				continue
			}
			if err := file(e, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *liveSession) markIncomplete(g *group, why string) {
	s.tmu.Lock()
	g.Complete = false
	if g.Error == "" {
		g.Error = why
	}
	s.tmu.Unlock()
}

// ---- download -------------------------------------------------------------------

type treeItem struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
}

func (s *liveSession) planDownload(g *group, items []treeItem) {
	err := func() error {
		if err := os.MkdirAll(s.dest, 0o700); err != nil {
			return err
		}
		root, err := os.OpenRoot(s.dest)
		if err != nil {
			return err
		}
		defer root.Close()
		for _, it := range items {
			if !it.Dir {
				if err := s.add(g, &transfer{Kind: "download", Scope: it.Scope, Path: it.Path, Size: it.Size}); err != nil {
					return err
				}
				continue
			}
			err := s.walk(g, it.Scope, it.Path, func(rel string) error {
				// Empty folders are kept; os.Root keeps them inside the destination.
				return root.MkdirAll(filepath.Join(it.Scope, filepath.FromSlash(rel)), 0o700)
			}, func(e proto.Entry, rel string) error {
				return s.add(g, &transfer{Kind: "download", Scope: it.Scope, Path: rel, Size: e.Size})
			})
			if err != nil {
				return err
			}
		}
		s.tmu.Lock()
		need := g.Bytes
		s.tmu.Unlock()
		if free, err := macFree(s.dest); err == nil && need+macMargin > free {
			s.cancelGroup(g, "")
			return fmt.Errorf("not enough free space on this Mac: needs %s, %s free", human(need), human(free))
		}
		return nil
	}()
	s.ready(g, err)
}

// ---- upload ---------------------------------------------------------------------

type uploadPlan struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
	Root  string `json:"root"`
	Dirs  []string
	Files []struct {
		Rel  string `json:"rel"`
		Size int64  `json:"size"`
	} `json:"files"`
	Conflict string `json:"conflict"` // keep | skip | replace
	Folder   string `json:"folder"`   // merge | rename (when the folder exists)
}

// safeRelPath accepts a/b/c of plain names only.
func safeRelPath(rel string) bool {
	if rel == "" || len(rel) > 4096 {
		return false
	}
	parts := strings.Split(rel, "/")
	if len(parts) > MaxTreeDepth {
		return false
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, "\\\x00") || len(p) > 255 {
			return false
		}
	}
	return true
}

// folderTarget picks the destination folder name for a new tree: the same
// name when it is free or when merging, otherwise "name (n)".
func (s *liveSession) folderTarget(scope, dir, name, policy string) (string, bool, error) {
	var ents []proto.Entry
	if err := s.call(func(c *desktop.Client) error {
		var e error
		ents, _, e = c.ListAll(s.ctx, scope, dir)
		return e
	}); err != nil {
		return "", false, err
	}
	taken := map[string]bool{}
	for _, e := range ents {
		taken[strings.ToLower(e.Name)] = true
		if strings.EqualFold(e.Name, name) && policy == "merge" {
			if !e.Dir {
				return "", false, errors.New("a file has that name there")
			}
			return e.Name, true, nil
		}
	}
	cand := name
	for i := 1; taken[strings.ToLower(cand)]; i++ {
		cand = fmt.Sprintf("%s (%d)", name, i)
	}
	return cand, false, nil
}

func (s *liveSession) mkdir(scope, dir, name string) error {
	err := s.call(func(c *desktop.Client) error {
		_, e := c.Op(s.ctx, proto.Request{Op: "mkdir", Scope: scope, Path: dir, Name: name})
		return e
	})
	var pe *proto.Error
	if errors.As(err, &pe) && pe.Code == proto.ErrExists {
		return nil // merging into an existing folder
	}
	return err
}

// mkdirAll creates rel (a/b/c) under base, one level at a time.
func (s *liveSession) mkdirAll(scope, base, rel string) error {
	cur := base
	for _, seg := range strings.Split(rel, "/") {
		if err := s.mkdir(scope, cur, seg); err != nil {
			return err
		}
		cur = path.Join(cur, seg)
	}
	return nil
}

// planUpload creates the folder tree on the phone; the page then sends
// each file's bytes, which queues it.
func (s *liveSession) planUpload(g *group, p uploadPlan, rootName string) {
	err := func() error {
		base := path.Join(p.Path, rootName)
		dirs := append([]string(nil), p.Dirs...)
		for _, f := range p.Files {
			if d := path.Dir(f.Rel); d != "." {
				dirs = append(dirs, d)
			}
		}
		made := map[string]bool{}
		for _, d := range dirs {
			for cur := d; cur != "." && cur != ""; cur = path.Dir(cur) {
				if made[cur] {
					break
				}
				made[cur] = true
			}
		}
		// Parents first, so every folder exists before its files arrive.
		ordered := make([]string, 0, len(made))
		for d := range made {
			ordered = append(ordered, d)
		}
		sortByDepth(ordered)
		for _, d := range ordered {
			if err := s.mkdir(p.Scope, path.Join(base, path.Dir(d)), path.Base(d)); err != nil {
				return fmt.Errorf("could not create the folder %s on the phone", d)
			}
			s.tmu.Lock()
			g.Dirs++
			s.tmu.Unlock()
		}
		return nil
	}()
	s.ready(g, err)
}

func sortByDepth(ds []string) {
	depth := func(d string) int { return strings.Count(d, "/") }
	for i := 1; i < len(ds); i++ {
		for j := i; j > 0 && (depth(ds[j]) < depth(ds[j-1]) || (depth(ds[j]) == depth(ds[j-1]) && ds[j] < ds[j-1])); j-- {
			ds[j], ds[j-1] = ds[j-1], ds[j]
		}
	}
}

// ---- copy and move on the phone -------------------------------------------------

type treeOp struct {
	Op       string     `json:"op"` // copy | move
	Items    []treeItem `json:"items"`
	DstScope string     `json:"dst_scope"`
	DstPath  string     `json:"dst_path"`
	Conflict string     `json:"conflict"`
	Folder   string     `json:"folder"`
}

func inside(scope, rel, dstScope, dst string) bool {
	return scope == dstScope && (dst == rel || strings.HasPrefix(dst, rel+"/") || rel == "")
}

func (s *liveSession) planTree(g *group, op treeOp) {
	err := func() error {
		for _, it := range op.Items {
			if !it.Dir {
				if it.Scope == op.DstScope && path.Dir(it.Path) == path.Clean(op.DstPath) && op.Op == "move" {
					s.markIncomplete(g, fmt.Sprintf("%s is already there", path.Base(it.Path)))
					continue
				}
				if err := s.add(g, &transfer{Kind: op.Op, Scope: it.Scope, Path: it.Path, Size: it.Size,
					DstScope: op.DstScope, DstPath: op.DstPath}); err != nil {
					return err
				}
				continue
			}
			if inside(it.Scope, it.Path, op.DstScope, op.DstPath) {
				s.markIncomplete(g, "a folder cannot go inside itself")
				continue
			}
			name := path.Base(it.Path)
			target, exists, err := s.folderTarget(op.DstScope, op.DstPath, name, op.Folder)
			if err != nil {
				s.markIncomplete(g, fmt.Sprintf("%s: %v", name, err))
				continue
			}
			if exists && it.Scope == op.DstScope && path.Join(op.DstPath, target) == it.Path {
				s.markIncomplete(g, fmt.Sprintf("%s is already there", name))
				continue
			}
			// A folder moved within one storage area, under a free name,
			// moves in one step on the phone.
			if op.Op == "move" && !exists && it.Scope == op.DstScope {
				if err := s.add(g, &transfer{Kind: "move", Scope: it.Scope, Path: it.Path, DstScope: op.DstScope,
					DstPath: op.DstPath, Name: target, Conflict: "keep"}); err != nil {
					return err
				}
				continue
			}
			base := path.Join(op.DstPath, target)
			if !exists {
				if err := s.mkdir(op.DstScope, op.DstPath, target); err != nil {
					return fmt.Errorf("could not create %s on the phone", target)
				}
			}
			srcScope, srcRoot := it.Scope, it.Path
			err = s.walk(g, srcScope, srcRoot, func(rel string) error {
				if rel == srcRoot {
					return nil
				}
				return s.mkdirAll(op.DstScope, base, strings.TrimPrefix(rel, srcRoot+"/"))
			}, func(e proto.Entry, rel string) error {
				sub := strings.TrimPrefix(path.Dir(rel), srcRoot)
				return s.add(g, &transfer{Kind: op.Op, Scope: srcScope, Path: rel, Size: e.Size, DstScope: op.DstScope,
					DstPath: path.Join(base, strings.TrimPrefix(sub, "/"))})
			})
			if err != nil {
				return err
			}
			if op.Op == "move" {
				// The files moved one by one; the emptied source folders go to
				// the trash, only once everything arrived.
				g.after = func() error {
					return s.call(func(c *desktop.Client) error {
						_, e := c.Op(s.ctx, proto.Request{Op: "trash", Scope: srcScope, Path: srcRoot})
						return e
					})
				}
			}
		}
		return nil
	}()
	s.ready(g, err)
}

// ---- group controls -------------------------------------------------------------

func (s *liveSession) cancelGroup(g *group, _ string) {
	s.tmu.Lock()
	defer s.tmu.Unlock()
	g.cancelled = true
	for _, t := range g.items {
		switch t.State {
		case "queued", "waiting":
			s.setStateLocked(t, "cancelled")
			_ = os.Remove(t.staged)
		case "running":
			t.stopping = true
			if t.cancel != nil {
				t.cancel()
			}
		}
	}
	delete(s.held, g.ID)
}

func human(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%d KB", b>>10)
}

// ---- HTTP -----------------------------------------------------------------------

func (a *App) treeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/live/{job}/download-tree", a.liveDownloadTree)
	mux.HandleFunc("POST /api/live/{job}/upload-plan", a.liveUploadPlan)
	mux.HandleFunc("POST /api/live/{job}/tree", a.liveTree)
	mux.HandleFunc("POST /api/live/{job}/groups/{gid}/{action}", a.liveGroup)
}

func validConflict(c string) bool { return c == "keep" || c == "skip" || c == "replace" }

func (a *App) liveDownloadTree(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	var in struct {
		Items    []treeItem `json:"items"`
		Conflict string     `json:"conflict"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Items) == 0 || len(in.Items) > 4000 {
		fail(w, 400, "Choose what to download.")
		return
	}
	if in.Conflict != "skip" {
		in.Conflict = "keep" // files on this Mac are never replaced
	}
	g := s.newGroup("download", label(in.Items), in.Conflict)
	go s.planDownload(g, in.Items)
	writeJSON(w, map[string]string{"group": g.ID})
}

func label(items []treeItem) string {
	if len(items) == 1 {
		return items[0].Scope + "/" + items[0].Path
	}
	return fmt.Sprintf("%d items from %s", len(items), items[0].Scope)
}

func (a *App) liveUploadPlan(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	var p uploadPlan
	if json.NewDecoder(r.Body).Decode(&p) != nil || !safeRelPath(p.Root) || strings.Contains(p.Root, "/") || len(p.Files) > MaxGroupFiles ||
		len(p.Dirs) > MaxGroupDirs || !validConflict(p.Conflict) {
		fail(w, 400, "That folder cannot be uploaded.")
		return
	}
	s.mu.Lock()
	ok := s.c != nil && s.c.CanWrite(p.Scope)
	s.mu.Unlock()
	if !s.manage || !ok {
		fail(w, 409, "This folder is not open for changes.")
		return
	}
	for _, d := range p.Dirs {
		if !safeRelPath(d) {
			fail(w, 400, "A folder name cannot be used on the phone.")
			return
		}
	}
	for _, f := range p.Files {
		if !safeRelPath(f.Rel) || f.Size < 0 {
			fail(w, 400, "A file name cannot be used on the phone.")
			return
		}
	}
	if p.Folder != "merge" {
		p.Folder = "rename"
	}
	rootName, _, err := s.folderTarget(p.Scope, p.Path, p.Root, p.Folder)
	if err != nil {
		liveFail(w, err)
		return
	}
	if err := s.mkdir(p.Scope, p.Path, rootName); err != nil {
		liveFail(w, err)
		return
	}
	g := s.newGroup("upload", p.Root, p.Conflict)
	g.Dirs = 1
	ids := map[string]string{}
	for _, f := range p.Files {
		t := &transfer{Kind: "upload", Scope: p.Scope, Path: path.Join(p.Path, rootName, path.Dir(f.Rel)), Name: path.Base(f.Rel),
			Size: f.Size, uploadID: desktop.NewUploadID()}
		t.Path = path.Clean(t.Path)
		if err := s.add(g, t); err != nil {
			fail(w, 400, err.Error())
			return
		}
		s.tmu.Lock()
		t.State = "waiting" // until the page sends the bytes (still unfinished)
		s.tmu.Unlock()
		ids[f.Rel] = t.ID
	}
	go s.planUpload(g, p, rootName)
	writeJSON(w, map[string]any{"group": g.ID, "root": rootName, "ids": ids})
}

func (a *App) liveTree(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	var op treeOp
	if json.NewDecoder(r.Body).Decode(&op) != nil || (op.Op != "copy" && op.Op != "move") || len(op.Items) == 0 ||
		len(op.Items) > 4000 || !validConflict(op.Conflict) {
		fail(w, 400, "bad request")
		return
	}
	if !s.manage {
		fail(w, 409, "Ask the phone's owner to allow changes first.")
		return
	}
	for _, it := range op.Items {
		if it.Path == "" {
			fail(w, 400, "A whole storage area cannot be copied or moved; choose folders inside it.")
			return
		}
	}
	if op.Folder != "merge" {
		op.Folder = "rename"
	}
	verb := map[string]string{"copy": "Copy", "move": "Move"}[op.Op]
	g := s.newGroup(op.Op, verb+" "+label(op.Items)+" to "+strings.TrimSuffix(op.DstScope+"/"+op.DstPath, "/"), op.Conflict)
	go s.planTree(g, op)
	writeJSON(w, map[string]string{"group": g.ID})
}

func (a *App) liveGroup(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	s.tmu.Lock()
	g := s.groupLocked(r.PathValue("gid"))
	if g == nil {
		s.tmu.Unlock()
		fail(w, 404, "no such transfer")
		return
	}
	switch r.PathValue("action") {
	case "pause":
		g.paused = true
		for _, t := range g.items {
			if t.State == "running" && t.cancel != nil {
				t.pausing = true
				t.cancel()
			}
		}
	case "resume":
		g.paused = false
		held := s.held[g.ID]
		delete(s.held, g.ID)
		for _, t := range held {
			if t.State == "queued" {
				s.enqueue(t)
			}
		}
	case "cancel":
		s.tmu.Unlock()
		s.cancelGroup(g, "")
		s.settle(g.ID)
		writeJSON(w, map[string]string{"ok": "done"})
		return
	case "retry":
		n := 0
		g.cancelled, g.Finished, g.afterRan = false, 0, false
		if g.Error != "" && g.Complete {
			g.Error = ""
		}
		for _, t := range g.items {
			if t.State == "failed" || t.State == "cancelled" {
				if t.Kind == "upload" && t.staged != "" {
					if _, err := os.Stat(t.staged); err != nil {
						continue // the page must send this file again
					}
				}
				s.setStateLocked(t, "queued")
				t.Error, t.Bytes = "", 0
				s.enqueue(t)
				n++
			}
		}
		if n == 0 && g.after == nil {
			s.tmu.Unlock()
			fail(w, 409, "Nothing to retry.")
			return
		}
		s.tmu.Unlock()
		if n == 0 {
			s.settle(g.ID) // only the final step (trash the moved source) was left
		}
		writeJSON(w, map[string]int{"queued": n})
		return
	default:
		s.tmu.Unlock()
		fail(w, 404, "unknown action")
		return
	}
	s.tmu.Unlock()
	writeJSON(w, map[string]string{"ok": "done"})
}
