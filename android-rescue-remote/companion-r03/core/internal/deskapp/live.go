package deskapp

// R0.10 live sessions: while the phone serves a window, the page browses
// its folders, previews, downloads with receipts and, in a session the
// phone's owner approved for changes, uploads and manages files. The
// phone enforces every rule; this side only serialises requests on the
// session connection and keeps a transfer queue.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// Limits for the page.
const (
	PreviewMax   = 20 << 20 // bytes fetched for a preview
	UploadMax    = 16 << 30 // one upload through the page
	searchMax    = 200      // results
	searchVisits = 4000     // folders listed per search
)

type liveSession struct {
	job, device, dest string
	manage            bool
	ctx               context.Context
	cancel            context.CancelFunc
	closed            chan struct{}
	closeOnce         sync.Once
	wg                sync.WaitGroup

	mu   sync.Mutex // the session connection: one request at a time
	c    *desktop.Client
	lane *desktop.Client // transfers, when a second lane opens

	tmu       sync.Mutex
	transfers []*transfer
	queue     chan *transfer
	groups    []*group
	held      map[string][]*transfer // items of paused or planning groups
	space     proto.Space
	spaceErr  string
	changes   int
	stage     string // staged uploads on this Mac
	receipts  string // receipt log for this session
}

type transfer struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // download | upload
	Scope    string `json:"scope"`
	Path     string `json:"path"` // download: file; upload: destination folder
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Bytes    int64  `json:"bytes"`
	State    string `json:"state"` // queued | running | done | failed | cancelled
	Error    string `json:"error,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	SavedAs  string `json:"saved_as,omitempty"`
	Final    string `json:"final,omitempty"`   // upload: name on the phone
	Trashed  string `json:"trashed,omitempty"` // upload with replace: old file in the trash
	Verified bool   `json:"verified"`
	Replace  bool   `json:"replace,omitempty"`
	Started  int64  `json:"started,omitempty"`
	Finished int64  `json:"finished,omitempty"`

	// R0.11 folder operations: the group this item belongs to, the
	// destination folder of a phone-side copy or move, and what to do
	// when the name is taken ("keep" both, "skip", "replace").
	Group    string `json:"group,omitempty"`
	DstScope string `json:"dst_scope,omitempty"`
	DstPath  string `json:"dst_path,omitempty"`
	Conflict string `json:"conflict,omitempty"`

	staged   string
	uploadID string
	cancel   context.CancelFunc
	stopping bool // cancel requested while running; the worker settles it
	pausing  bool // pause requested while running; back to the queue
}

func (a *App) liveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/devices/{id}/live", a.liveStart)
	mux.HandleFunc("GET /api/live/{job}", a.liveState)
	mux.HandleFunc("GET /api/live/{job}/list", a.liveList)
	mux.HandleFunc("GET /api/live/{job}/search", a.liveSearch)
	mux.HandleFunc("GET /api/live/{job}/preview", a.livePreview)
	mux.HandleFunc("POST /api/live/{job}/download", a.liveDownload)
	mux.HandleFunc("POST /api/live/{job}/upload", a.liveUpload)
	mux.HandleFunc("POST /api/live/{job}/op", a.liveOp)
	mux.HandleFunc("POST /api/live/{job}/transfers/{tid}/{action}", a.liveTransfer)
	mux.HandleFunc("POST /api/live/{job}/close", a.liveClose)
	a.treeRoutes(mux)
}

// liveFor is the Runner hook: it registers the connected session and
// blocks until the page closes it or the window ends.
func (a *App) liveFor(ctx context.Context, j *remote.Journal, c *desktop.Client, device string) error {
	sctx, cancel := context.WithCancel(ctx)
	s := &liveSession{job: j.Spec.ID, device: device, dest: j.Spec.Dest, manage: j.Spec.Kind == rendezvous.KindManage,
		ctx: sctx, cancel: cancel, closed: make(chan struct{}), c: c, queue: make(chan *transfer, MaxGroupFiles+4096),
		held: map[string][]*transfer{},
		stage: filepath.Join(a.stateDir(), "uploads", j.Spec.ID)}
	if d := a.deviceByID(device); d != nil {
		s.receipts = filepath.Join(a.deviceDir(d.dev), "Receipts", time.Now().Format("2006-01-02 15.04.05")+" "+j.Spec.ID[:8]+".jsonl")
	}
	c.SetOnProgress(func(scope, rel string, have int64) {
		s.tmu.Lock()
		for _, t := range s.transfers {
			if t.State == "running" && t.Kind == "download" && t.Scope == scope && t.Path == rel {
				t.Bytes = have
			}
		}
		s.tmu.Unlock()
	})
	// Carry over transfers from an earlier window of the same job.
	a.mu.Lock()
	if old := a.lives[j.Spec.ID]; old != nil {
		old.tmu.Lock()
		for _, t := range old.transfers {
			if t.State == "queued" || t.State == "running" {
				t.State = "queued"
				s.enqueue(t)
			}
			s.transfers = append(s.transfers, t)
		}
		s.changes = old.changes
		s.groups = old.groups
		old.tmu.Unlock()
	}
	a.lives[j.Spec.ID] = s
	a.mu.Unlock()
	s.refreshSpace()
	s.wg.Add(1)
	go s.worker()
	var err error
	select {
	case <-s.closed:
	case <-ctx.Done():
		err = ctx.Err()
	}
	cancel()
	s.wg.Wait()
	s.mu.Lock()
	if s.lane != nil {
		s.lane.Close()
		s.lane = nil
	}
	s.c = nil // the Runner closes the client
	s.mu.Unlock()
	select {
	case <-s.closed:
		_ = os.RemoveAll(s.stage)
		return nil
	default:
	}
	return err
}

func (a *App) deviceByID(id string) *device {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.devs[id]
}

func (s *liveSession) close() { s.closeOnce.Do(func() { close(s.closed) }) }

func (s *liveSession) isClosed() bool {
	select {
	case <-s.closed:
		return true
	default:
		return false
	}
}

// call runs f on the session connection, reconnecting once after a
// transport error (never after a refusal from the phone).
func (s *liveSession) call(f func(c *desktop.Client) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c == nil {
		return errors.New("the session has ended")
	}
	err := f(s.c)
	var pe *proto.Error
	if err == nil || errors.As(err, &pe) || s.ctx.Err() != nil {
		return err
	}
	s.c.Close()
	ctx, cancel := context.WithTimeout(s.ctx, 45*time.Second)
	defer cancel()
	if cerr := s.c.Connect(ctx); cerr != nil {
		return fmt.Errorf("connection lost: %w", cerr)
	}
	return f(s.c)
}

func (s *liveSession) refreshSpace() {
	var sp proto.Space
	err := s.call(func(c *desktop.Client) error {
		var e error
		sp, e = c.Space(s.ctx)
		return e
	})
	s.tmu.Lock()
	if err == nil {
		s.space, s.spaceErr = sp, ""
	} else {
		s.spaceErr = "storage size unavailable"
	}
	s.tmu.Unlock()
}

// ---- transfers --------------------------------------------------------------

func (s *liveSession) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case t := <-s.queue:
			s.tmu.Lock()
			if t.State != "queued" {
				s.tmu.Unlock()
				continue
			}
			if g := s.groupLocked(t.Group); g != nil && (g.paused || g.planning) {
				s.held[g.ID] = append(s.held[g.ID], t)
				s.tmu.Unlock()
				continue
			}
			ctx, cancel := context.WithCancel(s.ctx)
			s.setStateLocked(t, "running")
			t.Started, t.Error, t.cancel = time.Now().UnixMilli(), "", cancel
			s.tmu.Unlock()
			err := s.run(ctx, t)
			cancel()
			s.tmu.Lock()
			t.cancel = nil
			switch {
			case t.stopping:
				s.setStateLocked(t, "cancelled")
				t.Error, t.stopping = "", false
			case t.pausing:
				s.setStateLocked(t, "queued")
				t.pausing = false
				s.held[t.Group] = append(s.held[t.Group], t)
			case errors.Is(err, errSkipped):
				s.setStateLocked(t, "skipped")
				t.Error = "the name was taken; skipped as you chose"
			case err != nil && s.ctx.Err() != nil:
				s.setStateLocked(t, "queued") // the window ended; continues in the next one
			case err != nil:
				s.setStateLocked(t, "failed")
				t.Error = transferError(err)
			default:
				s.setStateLocked(t, "done")
			}
			t.Finished = time.Now().UnixMilli()
			s.tmu.Unlock()
			if t.State == "done" || t.State == "failed" || t.State == "skipped" {
				s.receipt(t)
			}
			if t.Kind == "upload" && t.State == "done" {
				_ = os.Remove(t.staged)
				if t.Group == "" {
					s.refreshSpace()
				}
			}
			s.settle(t.Group)
		}
	}
}

// transferClient returns a client for one transfer. A second lane keeps
// browsing responsive; without one (relayed path) transfers hold the
// session connection until release.
func (s *liveSession) transferClient(ctx context.Context) (c *desktop.Client, lane bool, release func()) {
	s.mu.Lock()
	if s.lane == nil && s.c != nil {
		lctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		if l, err := s.c.NewLane(lctx); err == nil {
			s.lane = l
		}
		cancel()
	}
	if s.lane != nil {
		l := s.lane
		s.mu.Unlock()
		return l, true, func() {}
	}
	return s.c, false, s.mu.Unlock
}

func (s *liveSession) dropLane(l *desktop.Client) {
	s.mu.Lock()
	if s.lane == l && l != nil {
		l.Close()
		s.lane = nil
	}
	s.mu.Unlock()
}

func (s *liveSession) run(ctx context.Context, t *transfer) error {
	var last error
	for attempt := 0; attempt < 4 && ctx.Err() == nil; attempt++ {
		c, lane, release := s.transferClient(ctx)
		if c == nil {
			release()
			return errors.New("the session has ended")
		}
		err := s.once(ctx, c, t)
		var pe *proto.Error
		refused := errors.As(err, &pe)
		if err != nil && ctx.Err() != nil {
			c.Drop() // cancelled mid-transfer: the stream's state is unknown
		} else if err != nil && !refused && !lane {
			// Reconnect the session connection, then resume.
			c.Close()
			cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
			_ = c.Connect(cctx)
			cancel()
		}
		release()
		if err == nil {
			return nil
		}
		if refused && pe.Fatal() {
			return err
		}
		if lane {
			s.dropLane(c)
		}
		last = err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return last
}

func (s *liveSession) once(ctx context.Context, c *desktop.Client, t *transfer) error {
	if t.Kind == "copy" || t.Kind == "move" {
		return s.phoneOp(ctx, c, t)
	}
	if t.Kind == "download" {
		if t.Conflict == "skip" && s.onMac(t.Scope, t.Path) {
			return errSkipped
		}
		r, err := c.Download(ctx, t.Scope, t.Path, s.dest)
		if err != nil {
			return err
		}
		s.tmu.Lock()
		t.Bytes, t.Size, t.SHA256, t.SavedAs, t.Verified = r.Size, r.Size, r.SHA256, r.SavedAs, r.Verified
		s.tmu.Unlock()
		return nil
	}
	if t.Conflict == "skip" {
		taken, err := s.taken(ctx, c, t.Group, t.Scope, t.Path, t.Name)
		if err != nil {
			return err
		}
		if taken {
			return errSkipped
		}
	}
	res, err := c.Upload(ctx, t.staged, t.Scope, t.Path, t.Name, t.uploadID, t.Replace || t.Conflict == "replace", func(n int64) {
		s.tmu.Lock()
		t.Bytes = n
		s.tmu.Unlock()
	})
	if err != nil {
		return err
	}
	s.tmu.Lock()
	t.Final, t.SHA256, t.Trashed, t.Verified, t.Bytes = res.Name, res.SHA256, res.Trashed, res.SHA256 != "", t.Size
	s.changes++
	s.tmu.Unlock()
	return nil
}

func transferError(err error) string {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return opError(pe)
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	s := err.Error()
	if strings.Contains(s, "integrity") || strings.Contains(s, "verification") {
		return "the copy did not match the original; try again"
	}
	return "connection lost; retry when the phone is reachable"
}

func opError(pe *proto.Error) string {
	switch pe.Code {
	case proto.ErrReadOnly:
		if pe.Message != "" {
			return "Not allowed: " + pe.Message + "."
		}
		return "Not allowed: this session can only read files."
	case proto.ErrExists:
		return "An item with that name already exists there."
	case proto.ErrBadName:
		return "That name cannot be used on the phone."
	case proto.ErrNoSpace:
		return "Not enough free storage on the phone."
	case proto.ErrIntegrity:
		return "The file arrived damaged and was not saved. Try again."
	case proto.ErrProtected:
		return "This folder is protected."
	case proto.ErrNotFound:
		return "It is no longer there. Refresh the folder."
	case proto.ErrScope:
		return "That place is outside the folders the phone shares."
	case proto.ErrUnsupported:
		if pe.Message != "" {
			return "Not possible: " + pe.Message + "."
		}
		return "Not possible on this phone."
	}
	return "The phone could not do that (" + pe.Code + ")."
}

// receipt appends one line per finished transfer to the session's log.
func (s *liveSession) receipt(t *transfer) {
	if s.receipts == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.receipts), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(s.receipts, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	s.tmu.Lock()
	b, _ := json.Marshal(map[string]any{"time": time.Now().UTC().Format(time.RFC3339), "job": s.job, "kind": t.Kind,
		"scope": t.Scope, "path": t.Path, "name": t.Name, "final": t.Final, "size": t.Size, "sha256": t.SHA256,
		"verified": t.Verified, "saved_as": t.SavedAs, "trashed": t.Trashed, "state": t.State, "error": t.Error})
	s.tmu.Unlock()
	_, _ = f.Write(append(b, '\n'))
}

// ---- HTTP -------------------------------------------------------------------

func (a *App) liveFind(w http.ResponseWriter, r *http.Request) *liveSession {
	a.mu.Lock()
	s := a.lives[r.PathValue("job")]
	a.mu.Unlock()
	if s == nil {
		fail(w, 404, "This session is not connected.")
		return nil
	}
	select {
	case <-s.closed:
		fail(w, 409, "This session has ended.")
		return nil
	default:
	}
	if s.ctx.Err() != nil {
		fail(w, 409, "The phone's window ended. This Mac waits for it to reconnect.")
		return nil
	}
	return s
}

func (s *liveSession) enqueue(t *transfer) {
	select {
	case s.queue <- t:
	default:
		t.State, t.Error = "failed", "too many transfers queued"
	}
}

func (a *App) liveStart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Manage bool }
	_ = json.NewDecoder(r.Body).Decode(&in)
	id := r.PathValue("id")
	kind := rendezvous.KindRecover
	if in.Manage {
		kind = rendezvous.KindManage
	}
	a.mu.Lock()
	for jid, rr := range a.jobs {
		if s := a.lives[jid]; s != nil && s.isClosed() {
			continue // closed on this page, still finishing
		}
		if rr.device == id && rr.j.Spec.Filter == "live" && rr.j.Spec.Kind == kind && !rr.j.Terminal() {
			a.mu.Unlock()
			if !rr.running {
				a.startJob(rr)
			}
			writeJSON(w, map[string]string{"id": rr.j.Spec.ID})
			return
		}
	}
	a.mu.Unlock()
	j, err := a.NewJobOpt(id, kind, "live", nil, false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]string{"id": j.Spec.ID})
}

type liveView struct {
	Job        string                      `json:"job"`
	Device     string                      `json:"device"`
	Manage     bool                        `json:"manage"`
	Phase      string                      `json:"phase"`
	Reason     string                      `json:"reason,omitempty"`
	Connected  bool                        `json:"connected"`
	Path       string                      `json:"path,omitempty"`
	Scopes     []string                    `json:"scopes"`
	Write      []string                    `json:"write"`
	WriteUntil int64                       `json:"write_until,omitempty"`
	Space      map[string]proto.ScopeSpace `json:"space"`
	SpaceErr   string                      `json:"space_error,omitempty"`
	Transfers  []transfer                  `json:"transfers"`
	Groups     []groupInfo                 `json:"groups"`
	Storage    string                      `json:"storage,omitempty"` // "shared": whole shared storage
	Caps       []string                    `json:"caps"`
	Changes    int                         `json:"changes"`
	Receipts   string                      `json:"receipts,omitempty"`
}

func (a *App) liveState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("job")
	rr := a.find(id)
	if rr == nil {
		fail(w, 404, "no such session")
		return
	}
	p, reason := rr.j.PhaseReason()
	v := liveView{Job: id, Device: rr.device, Manage: rr.j.Spec.Kind == rendezvous.KindManage, Phase: p, Reason: reason,
		Scopes: []string{}, Write: []string{}, Transfers: []transfer{}, Groups: []groupInfo{}, Caps: []string{}}
	a.mu.Lock()
	s := a.lives[id]
	a.mu.Unlock()
	if s != nil {
		connected := p == remote.PhaseLive
		s.mu.Lock()
		if s.c != nil && connected {
			v.Connected = true
			v.Path = s.c.Path.Kind
			v.Scopes = append(v.Scopes, s.c.Scopes...)
			v.Storage, v.Caps = s.c.Storage, append(v.Caps, s.c.Caps...)
			if s.c.WriteUntil > time.Now().Unix() {
				v.Write, v.WriteUntil = append(v.Write, s.c.Write...), s.c.WriteUntil*1000
			}
		}
		s.mu.Unlock()
		s.tmu.Lock()
		v.Space, v.SpaceErr, v.Changes, v.Receipts = s.space.Scopes, s.spaceErr, s.changes, s.receipts
		// Single transfers in full; for folder operations the page gets the
		// overall counts plus running and failed files (bounded).
		perGroup := map[string]int{}
		for i := len(s.transfers) - 1; i >= 0; i-- {
			t := s.transfers[i]
			if t.Group != "" {
				if t.State != "running" && t.State != "failed" || perGroup[t.Group] >= 50 {
					continue
				}
				perGroup[t.Group]++
			}
			if len(v.Transfers) < 400 {
				v.Transfers = append(v.Transfers, *t)
			}
		}
		for i, j := 0, len(v.Transfers)-1; i < j; i, j = i+1, j-1 {
			v.Transfers[i], v.Transfers[j] = v.Transfers[j], v.Transfers[i]
		}
		for _, g := range s.groups {
			if g.Finished == 0 {
				s.countLocked(g)
			}
			v.Groups = append(v.Groups, g.groupInfo)
		}
		s.tmu.Unlock()
	}
	writeJSON(w, v)
}

func (a *App) liveList(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	q := r.URL.Query()
	var ls proto.ListResp
	err := s.call(func(c *desktop.Client) error {
		var e error
		ls, e = c.List(s.ctx, q.Get("scope"), q.Get("path"))
		return e
	})
	if err != nil {
		liveFail(w, err)
		return
	}
	if ls.Entries == nil {
		ls.Entries = []proto.Entry{}
	}
	writeJSON(w, ls)
}

func liveFail(w http.ResponseWriter, err error) {
	var pe *proto.Error
	if errors.As(err, &pe) {
		fail(w, 409, opError(pe))
		return
	}
	fail(w, 503, "The phone did not answer. It may be reconnecting; try again.")
}

type hit struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
	proto.Entry
}

// liveSearch walks folders breadth-first from scope/path and returns
// names containing q (case-insensitive), bounded for big phones.
func (a *App) liveSearch(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	q := r.URL.Query()
	needle := strings.ToLower(strings.TrimSpace(q.Get("q")))
	if needle == "" {
		fail(w, 400, "Type part of a name.")
		return
	}
	type dir struct{ scope, path string }
	var todo []dir
	if sc := q.Get("scope"); sc != "" {
		todo = append(todo, dir{sc, q.Get("path")})
	} else {
		s.mu.Lock()
		if s.c != nil {
			for _, sc := range s.c.Scopes {
				todo = append(todo, dir{sc, ""})
			}
		}
		s.mu.Unlock()
	}
	hits, visits := []hit{}, 0
	for len(todo) > 0 && len(hits) < searchMax && visits < searchVisits && r.Context().Err() == nil {
		d := todo[0]
		todo = todo[1:]
		visits++
		var ls proto.ListResp
		if err := s.call(func(c *desktop.Client) error {
			var e error
			ls, e = c.List(s.ctx, d.scope, d.path)
			return e
		}); err != nil {
			continue
		}
		for _, e := range ls.Entries {
			p := path.Join(d.path, e.Name)
			if strings.Contains(strings.ToLower(e.Name), needle) && len(hits) < searchMax {
				hits = append(hits, hit{Scope: d.scope, Path: p, Entry: e})
			}
			if e.Dir && !strings.HasPrefix(e.Name, ".Android Rescue trash") {
				todo = append(todo, dir{d.scope, p})
			}
		}
	}
	writeJSON(w, map[string]any{"hits": hits, "complete": len(todo) == 0 && len(hits) < searchMax})
}

func (a *App) livePreview(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	q := r.URL.Query()
	scope, p := q.Get("scope"), q.Get("path")
	dir, err := os.MkdirTemp(filepath.Join(a.stateDir()), "preview-")
	if err != nil {
		fail(w, 500, "no room for a preview")
		return
	}
	defer os.RemoveAll(dir)
	var ls proto.ListResp
	parent, name := path.Dir(p), path.Base(p)
	if parent == "." {
		parent = ""
	}
	if err := s.call(func(c *desktop.Client) error {
		var e error
		ls, e = c.List(s.ctx, scope, parent)
		return e
	}); err != nil {
		liveFail(w, err)
		return
	}
	found := false
	for _, e := range ls.Entries {
		if e.Name == name && !e.Dir {
			found = true
			if e.Size > PreviewMax {
				fail(w, 413, "Too large to preview. Download it instead.")
				return
			}
		}
	}
	if !found {
		fail(w, 404, "It is no longer there.")
		return
	}
	var res desktop.Result
	if err := s.call(func(c *desktop.Client) error {
		var e error
		res, e = c.Download(s.ctx, scope, p, dir)
		return e
	}); err != nil {
		liveFail(w, err)
		return
	}
	f, err := os.Open(res.SavedAs)
	if err != nil {
		fail(w, 500, "preview unavailable")
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	ct := http.DetectContentType(head[:n])
	switch {
	case strings.HasPrefix(ct, "image/") && ct != "image/svg+xml":
	case strings.HasPrefix(ct, "text/plain"):
		ct = "text/plain; charset=utf-8"
	default:
		fail(w, 415, "No preview for this kind of file. Download it instead.")
		return
	}
	_, _ = f.Seek(0, io.SeekStart)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "inline")
	_, _ = io.Copy(w, f)
}

func (a *App) liveDownload(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	var in struct {
		Items []struct {
			Scope, Path string
			Size        int64
		}
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Items) == 0 {
		fail(w, 400, "Choose at least one file.")
		return
	}
	if len(in.Items) > 4000 {
		fail(w, 400, "Choose up to 4000 files at a time.")
		return
	}
	s.tmu.Lock()
	for _, it := range in.Items {
		t := &transfer{ID: rendezvous.NewID()[:12], Kind: "download", Scope: it.Scope, Path: it.Path, Name: path.Base(it.Path),
			Size: it.Size, State: "queued"}
		s.transfers = append(s.transfers, t)
		s.enqueue(t)
	}
	s.tmu.Unlock()
	writeJSON(w, map[string]int{"queued": len(in.Items)})
}

// liveUpload stages the page's file on this Mac, then queues it. The
// body is the raw file; the name and destination are query parameters.
func (a *App) liveUpload(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	q := r.URL.Query()
	scope, dir, name := q.Get("scope"), q.Get("path"), q.Get("name")
	// R0.11: a file of a planned folder upload names its item instead.
	var planned *transfer
	if tid := q.Get("tid"); tid != "" {
		s.tmu.Lock()
		for _, x := range s.transfers {
			if x.ID == tid && x.Kind == "upload" && x.Group != "" {
				planned = x
			}
		}
		if planned != nil && planned.State != "waiting" && !(planned.State == "failed" || planned.State == "cancelled") {
			planned = nil
		}
		if planned != nil {
			scope, dir, name = planned.Scope, planned.Path, planned.Name
		}
		s.tmu.Unlock()
		if planned == nil {
			fail(w, 409, "This file is not waiting to be uploaded.")
			return
		}
	}
	if !s.manage {
		fail(w, 409, "Ask the phone's owner to allow changes first.")
		return
	}
	s.mu.Lock()
	ok := s.c != nil && s.c.CanWrite(scope)
	s.mu.Unlock()
	if !ok {
		fail(w, 409, "This folder is not open for changes.")
		return
	}
	if name == "" || strings.ContainsAny(name, "/\\\x00") || name == "." || name == ".." || len(name) > 255 {
		fail(w, 400, "That name cannot be used on the phone.")
		return
	}
	if err := os.MkdirAll(s.stage, 0o700); err != nil {
		fail(w, 500, "Could not stage the file on this Mac.")
		return
	}
	t := &transfer{ID: rendezvous.NewID()[:12], Kind: "upload", Scope: scope, Path: dir, Name: name, State: "queued",
		Replace: q.Get("replace") == "1", uploadID: desktop.NewUploadID()}
	if planned != nil {
		t = planned
	}
	t.staged = filepath.Join(s.stage, t.ID)
	_ = os.Remove(t.staged) // a planned file sent again replaces its staged copy
	f, err := os.OpenFile(t.staged, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		fail(w, 500, "Could not stage the file on this Mac.")
		return
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, UploadMax))
	cerr := f.Close()
	if err != nil || cerr != nil {
		_ = os.Remove(t.staged)
		fail(w, 400, "The file did not arrive completely.")
		return
	}
	if want := q.Get("size"); want != "" && want != strconv.FormatInt(n, 10) {
		_ = os.Remove(t.staged)
		fail(w, 400, "The file did not arrive completely.")
		return
	}
	s.tmu.Lock()
	if planned != nil {
		s.groupLocked(t.Group).Bytes += n - t.Size
		t.Size = n
		s.setStateLocked(t, "queued")
		t.Error, t.Bytes = "", 0
	} else {
		t.Size = n
		s.transfers = append(s.transfers, t)
	}
	s.enqueue(t)
	s.tmu.Unlock()
	writeJSON(w, map[string]string{"id": t.ID})
}

func (a *App) liveOp(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	var in proto.Request
	if json.NewDecoder(r.Body).Decode(&in) != nil || !proto.WriteOps[in.Op] || in.Op == "put" {
		fail(w, 400, "bad request")
		return
	}
	if !s.manage {
		fail(w, 409, "Ask the phone's owner to allow changes first.")
		return
	}
	in = proto.Request{Op: in.Op, Scope: in.Scope, Path: in.Path, Name: in.Name, DstScope: in.DstScope, DstPath: in.DstPath}
	var res proto.OpResult
	err := s.call(func(c *desktop.Client) error {
		var e error
		res, e = c.Op(s.ctx, in)
		return e
	})
	if err != nil {
		liveFail(w, err)
		return
	}
	s.tmu.Lock()
	s.changes++
	s.tmu.Unlock()
	s.receiptOp(in, res)
	if in.Op == "copy" || in.Op == "move" || in.Op == "trash" {
		go s.refreshSpace()
	}
	writeJSON(w, res)
}

func (s *liveSession) receiptOp(in proto.Request, res proto.OpResult) {
	t := &transfer{Kind: in.Op, Scope: in.Scope, Path: in.Path, Name: in.Name, Final: res.Name, Trashed: res.Trashed,
		Size: res.Size, State: "done"}
	if in.DstScope != "" {
		t.Final = in.DstScope + "/" + path.Join(in.DstPath, res.Name)
	}
	s.receipt(t)
}

func (a *App) liveTransfer(w http.ResponseWriter, r *http.Request) {
	s := a.liveFind(w, r)
	if s == nil {
		return
	}
	id := r.PathValue("tid")
	s.tmu.Lock()
	var t *transfer
	for _, x := range s.transfers {
		if x.ID == id {
			t = x
		}
	}
	if t == nil {
		s.tmu.Unlock()
		fail(w, 404, "no such transfer")
		return
	}
	switch r.PathValue("action") {
	case "cancel":
		switch t.State {
		case "queued", "waiting":
			s.setStateLocked(t, "cancelled")
			t.Error = ""
		case "running":
			t.stopping = true // shown as cancelled once the transfer has stopped
			if t.cancel != nil {
				t.cancel()
			}
		}
	case "retry":
		if t.State != "failed" && t.State != "cancelled" {
			s.tmu.Unlock()
			fail(w, 409, "Only failed or cancelled transfers can be retried.")
			return
		}
		if t.Kind == "upload" {
			if _, err := os.Stat(t.staged); err != nil {
				s.tmu.Unlock()
				fail(w, 409, "The staged file is gone. Upload it again.")
				return
			}
		}
		s.setStateLocked(t, "queued")
		t.Error, t.Bytes = "", 0
		s.enqueue(t)
	default:
		s.tmu.Unlock()
		fail(w, 404, "unknown action")
		return
	}
	s.tmu.Unlock()
	s.settle(t.Group)
	writeJSON(w, map[string]string{"ok": "done"})
}

func (a *App) liveClose(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("job")
	a.mu.Lock()
	s := a.lives[id]
	rr := a.jobs[id]
	a.mu.Unlock()
	if s != nil {
		s.close()
	} else if rr != nil && !rr.j.Terminal() {
		// Not connected yet: withdraw the request.
		a.mu.Lock()
		c := rr.cancel
		d := a.devs[rr.device]
		a.mu.Unlock()
		if c != nil {
			c()
		}
		rr.j.Cancel()
		_ = rr.j.Save()
		if d != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			_ = d.tracker.Channel().Send(ctx, rendezvous.TDone, id, nil, 7*24*time.Hour)
			cancel()
		}
	}
	writeJSON(w, map[string]string{"ok": "closed"})
}
