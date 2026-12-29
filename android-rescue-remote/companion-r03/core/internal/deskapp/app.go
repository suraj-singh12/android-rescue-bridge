// Package deskapp is the R0.7 desktop evaluation app: My Devices, pairing,
// Quick Rescue, browsing, progress, pause, retry and scheduled copies.
//
// It serves a single page on 127.0.0.1 only. Every request must carry the
// per-launch token (cookie after the first visit) and a loopback Host
// header, which blocks other local web pages and DNS rebinding. It is a
// separate preview and is not part of Android Rescue Local.
package deskapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/paircode"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/portmap"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

//go:embed web
var web embed.FS

// App is one running desktop app.
type App struct {
	Store  remote.Store
	Root   string // ~/Android Rescue R07
	Direct transport.DirectConfig
	Logf   func(string, ...any)
	// Pair overrides pairing (tests).
	Pair func(ctx context.Context, invite, name string, onSAS func(string)) (remote.Device, error)
	// NoPortMap disables router port mapping (R0.8 default on).
	NoPortMap bool
	// Mapper overrides the router client (simulations).
	Mapper remote.PortMapper
	// Saved keeps encrypted, dated saved copies (R0.9); nil when restic
	// is not available, which leaves R0.8 behaviour unchanged.
	Saved *saved.Manager
	// Sync is the optional Syncthing integration (R0.9); nil when off.
	Sync *syncState

	token string
	ctx   context.Context
	mu    sync.Mutex
	devs  map[string]*device
	jobs  map[string]*run
	lives map[string]*liveSession // R0.10 live sessions by job
	pair  pairState
	set   settings
	tombs *remote.Tombstones
}

type device struct {
	dev     remote.Device
	tracker *remote.Tracker
	cancel  context.CancelFunc
}

type run struct {
	j       *remote.Journal
	cancel  context.CancelFunc
	running bool
	choose  chan []desktop.Item
	device  string
}

type pairState struct {
	Stage string `json:"stage"` // "" | waiting | code | done | failed
	Code  string `json:"code,omitempty"`
	Error string `json:"error,omitempty"`
	Name  string `json:"name,omitempty"`
}

type settings struct {
	Backup map[string]backupSetting `json:"backup"`
}

type backupSetting struct {
	Enabled    bool  `json:"enabled"`
	EveryHours int   `json:"every_hours"`
	LimitGB    int   `json:"limit_gb"`
	Last       int64 `json:"last"`
}

func (a *App) logf(f string, v ...any) {
	if a.Logf != nil {
		a.Logf(f, v...)
	}
}

// Start listens on 127.0.0.1 and returns the URL with the launch token.
func (a *App) Start(ctx context.Context, port int) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	a.token = hex.EncodeToString(b)
	a.ctx = ctx
	a.devs, a.jobs, a.lives = map[string]*device{}, map[string]*run{}, map[string]*liveSession{}
	if err := os.MkdirAll(a.stateDir(), 0o700); err != nil {
		return "", err
	}
	a.loadSettings()
	ds, err := a.Store.List()
	if err != nil {
		return "", err
	}
	if a.Sync != nil {
		a.Sync.load() // before trackers replay the phones' messages
	}
	for _, d := range ds {
		a.track(d)
	}
	if a.Saved != nil {
		if err := a.Saved.Load(); err != nil {
			a.logf("saved copies: %v", err)
		}
	}
	a.loadJobs()
	a.syncInit()
	a.tombs = &remote.Tombstones{Path: filepath.Join(a.stateDir(), "tombstones.json")}
	go a.tombs.Repost(ctx, 6*time.Hour, a.Logf)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", err
	}
	srv := &http.Server{Handler: a.handler(ln.Addr().String()), ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	go func() { _ = srv.Serve(ln) }()
	go a.scheduler(ctx)
	return "http://" + ln.Addr().String() + "/?t=" + a.token, nil
}

func (a *App) stateDir() string { return filepath.Join(a.Root, ".state") }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9 ._-]+`)

func (a *App) deviceDir(d remote.Device) string { return filepath.Join(a.Root, DeviceFolderName(d)) }

// DeviceFolderName is the folder under the data root for one phone.
func DeviceFolderName(d remote.Device) string {
	n := strings.TrimSpace(unsafeName.ReplaceAllString(d.Name, ""))
	if n == "" || n == "." || n == ".." {
		n = "Phone"
	}
	return n + " " + d.ID[:4]
}

func (a *App) track(d remote.Device) {
	box, err := rendezvous.OpenServers(d.Servers)
	if err != nil {
		a.logf("device %s: %v", d.ID, err)
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	t := remote.NewTracker(d, box, a.stateDir())
	t.Subscribe(func(m rendezvous.Message) { a.syncObserve(d.ID, m) })
	a.mu.Lock()
	a.devs[d.ID] = &device{dev: d, tracker: t, cancel: cancel}
	a.mu.Unlock()
	go t.Run(ctx)
}

func (a *App) loadSettings() {
	a.set = settings{Backup: map[string]backupSetting{}}
	if b, err := os.ReadFile(filepath.Join(a.stateDir(), "settings.json")); err == nil {
		_ = json.Unmarshal(b, &a.set)
		if a.set.Backup == nil {
			a.set.Backup = map[string]backupSetting{}
		}
	}
}

func (a *App) saveSettings() {
	b, _ := json.Marshal(a.set)
	_ = os.WriteFile(filepath.Join(a.stateDir(), "settings.json"), b, 0o600)
}

// loadJobs restores journals so interrupted jobs can resume after a restart.
func (a *App) loadJobs() {
	for id, d := range a.devs {
		for _, sub := range []string{"Recovered", "Backup", savedSub} {
			dir := filepath.Join(a.deviceDir(d.dev), sub)
			ents, _ := os.ReadDir(filepath.Join(dir, ".arr-jobs"))
			for _, e := range ents {
				name := strings.TrimSuffix(e.Name(), ".json")
				if name == e.Name() || strings.HasSuffix(name, ".tmp") {
					continue
				}
				j, err := remote.LoadJournal(dir, name)
				if err != nil || j.Spec.Device != id {
					continue
				}
				if p, _ := j.PhaseReason(); p != remote.PhaseComplete && p != remote.PhaseCancelled &&
					p != remote.PhaseStopped && p != remote.PhaseRemoved && p != remote.PhaseFailed {
					j.Phase, j.Reason, j.Finished = remote.PhasePaused, "computer restarted; resume to continue", 0
				}
				a.jobs[j.Spec.ID] = &run{j: j, device: id}
			}
		}
	}
}

func (a *App) startJob(r *run) {
	if r.j.Spec.Kind == remote.KindRestore {
		a.startRestore(r)
		return
	}
	a.mu.Lock()
	d := a.devs[r.device]
	if d == nil || r.running {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	r.cancel, r.running = cancel, true
	r.choose = make(chan []desktop.Item, 1)
	a.mu.Unlock()
	var mapper *remote.Mapper
	if !a.NoPortMap {
		var c remote.PortMapper = a.Mapper
		if c == nil {
			c = &portmap.Client{Logf: a.Logf}
		}
		mapper = &remote.Mapper{Client: c, Logf: a.Logf}
	}
	runner := &remote.Runner{Tracker: d.tracker, Direct: a.Direct, Logf: a.Logf, Mapper: mapper, TCP: !a.NoPortMap,
		DoneBody: a.doneBody,
		Live: func(ctx context.Context, j *remote.Journal, c *desktop.Client) error {
			return a.liveFor(ctx, j, c, r.device)
		},
		Choose: func(ctx context.Context, j *remote.Journal) ([]desktop.Item, error) {
			select {
			case items := <-r.choose:
				if items == nil {
					return nil, errors.New("browsing cancelled")
				}
				return items, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(30 * time.Minute):
				return nil, errors.New("no files chosen")
			}
		}}
	go func() {
		err := runner.Run(ctx, r.j)
		if err != nil {
			a.logf("job %s: %v", r.j.Spec.ID, err)
		}
		a.mu.Lock()
		r.running = false
		backup := r.j.Spec.Kind == rendezvous.KindBackup
		if backup {
			if p, _ := r.j.PhaseReason(); p == remote.PhaseComplete {
				s := a.set.Backup[r.device]
				s.Last = time.Now().Unix()
				a.set.Backup[r.device] = s
				a.saveSettings()
			}
		}
		a.mu.Unlock()
		if backup {
			a.afterBackup(r)
		}
	}()
}

// NewJob creates and starts a recovery or backup job.
func (a *App) NewJob(device, kind, filter string, items []desktop.Item) (*remote.Journal, error) {
	return a.NewJobOpt(device, kind, filter, items, false)
}

// NewJobOpt also chooses whether the slow mailbox fallback may be used.
func (a *App) NewJobOpt(device, kind, filter string, items []desktop.Item, fallback bool) (*remote.Journal, error) {
	a.mu.Lock()
	d := a.devs[device]
	var limit int64
	if s := a.set.Backup[device]; s.LimitGB > 0 {
		limit = int64(s.LimitGB) << 30
	}
	a.mu.Unlock()
	if limit > 0 && a.Saved != nil {
		// The limit covers the local copies and the saved copies together.
		limit = max(limit-a.Saved.LocalBytes(), 1)
	}
	if d == nil {
		return nil, errors.New("unknown phone")
	}
	sub := "Recovered"
	if kind == rendezvous.KindBackup {
		sub, filter = "Backup", "all"
	} else {
		limit = 0
	}
	j, err := remote.NewJournal(remote.Spec{Device: device, Kind: kind, Filter: filter, Items: items,
		Dest: filepath.Join(a.deviceDir(d.dev), sub), LimitBytes: limit, Fallback: fallback})
	if err != nil {
		return nil, err
	}
	r := &run{j: j, device: device}
	a.mu.Lock()
	a.jobs[j.Spec.ID] = r
	a.mu.Unlock()
	a.startJob(r)
	return j, nil
}

// scheduler starts scheduled copies when due. The phone still decides
// whether its own Wi-Fi and charging preferences allow serving them.
func (a *App) scheduler(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.mu.Lock()
		var due []string
		for id, s := range a.set.Backup {
			every := time.Duration(max(s.EveryHours, 6)) * time.Hour
			if !s.Enabled || a.devs[id] == nil || time.Since(time.Unix(s.Last, 0)) < every {
				continue
			}
			busy := false
			for _, r := range a.jobs {
				if r.device == id && r.j.Spec.Kind == rendezvous.KindBackup && !r.j.Terminal() {
					busy = true
				}
			}
			if !busy {
				due = append(due, id)
			}
		}
		a.mu.Unlock()
		for _, id := range due {
			if _, err := a.NewJob(id, rendezvous.KindBackup, "all", nil); err != nil {
				a.logf("scheduled copy: %v", err)
			}
		}
	}
}

// ---- HTTP ------------------------------------------------------------------

func (a *App) handler(host string) http.Handler {
	mux := http.NewServeMux()
	static, _ := subFS()
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /api/state", a.state)
	mux.HandleFunc("POST /api/pair", a.startPair)
	mux.HandleFunc("POST /api/jobs", a.createJob)
	mux.HandleFunc("GET /api/jobs/{id}", a.jobDetail)
	mux.HandleFunc("POST /api/jobs/{id}/{action}", a.jobAction)
	mux.HandleFunc("POST /api/devices/{id}/forget", a.forget)
	mux.HandleFunc("POST /api/devices/{id}/backup", a.backupSettings)
	mux.HandleFunc("POST /api/stopcode", a.stopCode)
	a.liveRoutes(mux)
	a.savedRoutes(mux)
	a.syncRoutes(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data: blob:; frame-ancestors 'none'")
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" && r.URL.Path == "/" {
			if subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "arr7", Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie("arr7")
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.token)) != 1 {
			http.Error(w, "Open Android Rescue from the link printed in Terminal.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+host {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			switch {
			case strings.HasPrefix(r.URL.Path, "/api/live/") && strings.HasSuffix(r.URL.Path, "/upload"):
				// uploads set their own limit
			case strings.HasPrefix(r.URL.Path, "/api/live/") && strings.HasSuffix(r.URL.Path, "/upload-plan"):
				r.Body = http.MaxBytesReader(w, r.Body, 64<<20) // a folder plan lists up to 200,000 files
			default:
				r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// JobView is the public summary of a job for the page.
type JobView struct {
	ID       string        `json:"id"`
	Device   string        `json:"device"`
	Kind     string        `json:"kind"`
	Filter   string        `json:"filter"`
	Phase    string        `json:"phase"`
	Reason   string        `json:"reason,omitempty"`
	Running  bool          `json:"running"`
	Totals   remote.Totals `json:"totals"`
	Started  int64         `json:"started"`
	Finished int64         `json:"finished,omitempty"`
	Dest     string        `json:"dest"`
	Windows  int           `json:"windows"`
	Fallback bool          `json:"fallback"`
	Mailbox  int           `json:"mailbox_files"` // files received through the fallback
	Wakes    int           `json:"wakes"`
	SavedAt  int64         `json:"saved_at,omitempty"` // restore jobs: date of the saved copy
	Source   string        `json:"source,omitempty"`
}

type deviceView struct {
	remote.Status
	Instant bool          `json:"instant"`
	Backup  backupSetting `json:"backup"`
	Source  string        `json:"source"`
	Folder  string        `json:"folder"`
	Saved   *saved.Status `json:"saved,omitempty"`
	Synced  *syncView     `json:"synced,omitempty"`
}

func (a *App) state(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	var ds []deviceView
	for id, d := range a.devs {
		st := d.tracker.Status()
		v := deviceView{Status: st, Instant: st.Wake != nil, Backup: a.set.Backup[id], Source: d.dev.Source, Folder: a.deviceDir(d.dev)}
		v.Wake = nil // capability URL: never sent to the page
		if a.Saved != nil {
			ss := a.Saved.Status(id)
			v.Saved = &ss
		}
		v.Synced = a.syncViewFor(id)
		if v.Synced != nil && v.State == "serving" && v.Synced.Request == "syncing" && a.syncJob(id) == st.Serving {
			v.Explain = "The phone is synchronising selected folders with this Mac now."
		}
		ds = append(ds, v)
	}
	var js []JobView
	for _, rr := range a.jobs {
		p, reason := rr.j.PhaseReason()
		started, finished, windows, wakes := rr.j.Counters()
		js = append(js, JobView{ID: rr.j.Spec.ID, Device: rr.device, Kind: rr.j.Spec.Kind, Filter: rr.j.Spec.Filter, Phase: p,
			Reason: reason, Running: rr.running, Totals: rr.j.Totals(), Started: started, Finished: finished,
			Dest: rr.j.Spec.Dest, Windows: windows, Fallback: rr.j.Spec.Fallback, Mailbox: rr.j.ViaMailbox(), Wakes: wakes,
			SavedAt: rr.j.Spec.SavedAt, Source: rr.j.Spec.Source})
	}
	ps := a.pair
	kind := a.Store.Kind()
	a.mu.Unlock()
	sort.Slice(ds, func(i, j int) bool { return ds[i].Name < ds[j].Name })
	sort.Slice(js, func(i, j int) bool { return js[i].Started > js[j].Started })
	writeJSON(w, map[string]any{"devices": ds, "jobs": js, "pairing": ps, "store": kind, "filters": remote.Filters(),
		"saved": a.savedView(), "sync": a.syncGlobal()})
}

func (a *App) startPair(w http.ResponseWriter, r *http.Request) {
	var in struct{ Invite, Name string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "Enter the pairing code from your phone.")
		return
	}
	if _, ok := paircode.Normalize(in.Invite); !ok {
		if _, err := remote.ParsePairing(in.Invite); err != nil {
			fail(w, 400, "Enter eight letters and numbers from the phone, like A7K2-M9XP.")
			return
		}
	}

	name := strings.TrimSpace(in.Name)
	if len(name) > 40 {
		name = name[:40]
	}
	a.mu.Lock()
	if a.pair.Stage == "waiting" || a.pair.Stage == "code" {
		a.mu.Unlock()
		fail(w, 409, "Pairing is already in progress.")
		return
	}
	a.pair = pairState{Stage: "waiting", Name: name}
	a.mu.Unlock()
	pair := a.Pair
	if pair == nil {
		pair = func(ctx context.Context, inv, name string, onSAS func(string)) (remote.Device, error) {
			return remote.Pair(ctx, inv, name, a.Direct, onSAS)
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
		defer cancel()
		d, err := pair(ctx, in.Invite, name, func(code string) {
			a.mu.Lock()
			a.pair.Stage, a.pair.Code = "code", code
			a.mu.Unlock()
		})
		if err == nil {
			err = a.Store.Add(d)
		}
		a.mu.Lock()
		if err != nil {
			a.pair = pairState{Stage: "failed", Error: pairError(err)}
			a.mu.Unlock()
			return
		}
		a.pair = pairState{Stage: "done", Name: d.Name}
		a.mu.Unlock()
		a.track(d)
	}()
	writeJSON(w, map[string]string{"ok": "started"})
}

func pairError(err error) string {
	switch {
	case errors.Is(err, paircode.ErrCode), errors.Is(err, paircode.ErrMailbox), errors.Is(err, remote.ErrExists):
		return err.Error()
	case strings.Contains(err.Error(), "denied"):
		return "The phone declined or the codes did not match."
	case strings.Contains(err.Error(), "expired"):
		return "The invitation expired. Start pairing again on the phone."
	case errors.Is(err, transport.ErrNoPath), errors.Is(err, transport.ErrICEFailed), errors.Is(err, context.DeadlineExceeded):
		return "Could not reach the phone directly. Keep both devices online and try again, or try another network."
	}
	return "Pairing did not finish. Start again on the phone."
}

func (a *App) createJob(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Device, Kind, Filter string
		Items                []desktop.Item
		Fallback             bool
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "bad request")
		return
	}
	if in.Kind == "" {
		in.Kind = rendezvous.KindRecover
	}
	j, err := a.NewJobOpt(in.Device, in.Kind, in.Filter, in.Items, in.Fallback)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]string{"id": j.Spec.ID})
}

func (a *App) find(id string) *run {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.jobs[id]
}

func (a *App) jobDetail(w http.ResponseWriter, r *http.Request) {
	rr := a.find(r.PathValue("id"))
	if rr == nil {
		fail(w, 404, "no such job")
		return
	}
	p, reason := rr.j.PhaseReason()
	writeJSON(w, map[string]any{"phase": p, "reason": reason, "items": rr.j.Snapshot(), "dest": rr.j.Spec.Dest})
}

func (a *App) jobAction(w http.ResponseWriter, r *http.Request) {
	rr := a.find(r.PathValue("id"))
	if rr == nil {
		fail(w, 404, "no such job")
		return
	}
	switch r.PathValue("action") {
	case "pause":
		a.mu.Lock()
		c := rr.cancel
		a.mu.Unlock()
		if c != nil {
			c()
		}
	case "resume":
		if rr.j.Terminal() {
			fail(w, 409, "This job has ended. Start a new one.")
			return
		}
		a.startJob(rr)
	case "retry":
		var failed []desktop.Item
		for _, it := range rr.j.Snapshot() {
			if it.State == remote.ItemFailed || (rr.j.Terminal() && it.State == remote.ItemPending) {
				failed = append(failed, desktop.Item{Scope: it.Scope, Path: it.Path})
			}
		}
		if len(failed) == 0 {
			fail(w, 409, "Nothing to retry.")
			return
		}
		j, err := a.NewJob(rr.device, rendezvous.KindRecover, "selected", failed)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]string{"id": j.Spec.ID})
		return
	case "cancel":
		a.mu.Lock()
		c := rr.cancel
		d := a.devs[rr.device]
		a.mu.Unlock()
		if c != nil {
			c()
		}
		rr.j.Cancel()
		_ = rr.j.Save()
		if d != nil && rr.j.Spec.Kind != remote.KindRestore {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			_ = d.tracker.Channel().Send(ctx, rendezvous.TDone, rr.j.Spec.ID, nil, 7*24*time.Hour)
			cancel()
		}
	case "select":
		var in struct{ Items []desktop.Item }
		if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Items) == 0 {
			fail(w, 400, "Choose at least one file.")
			return
		}
		select {
		case rr.choose <- in.Items:
		default:
			fail(w, 409, "This job is not waiting for a selection.")
			return
		}
	default:
		fail(w, 404, "unknown action")
		return
	}
	writeJSON(w, map[string]string{"ok": "done"})
}

func (a *App) forget(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.mu.Lock()
	d := a.devs[id]
	delete(a.devs, id)
	for _, rr := range a.jobs {
		if rr.device == id && rr.cancel != nil {
			rr.cancel()
		}
	}
	a.mu.Unlock()
	if d == nil {
		fail(w, 404, "unknown phone")
		return
	}
	d.cancel()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	a.syncForget(ctx, id)
	err := remote.ForgetWith(ctx, a.Store, id, a.tombs)
	if err != nil && !strings.Contains(err.Error(), "mailbox") {
		writeJSON(w, map[string]string{"ok": "removed", "note": "Removed here. The phone could not be told; remove this computer on the phone too."})
		return
	}
	writeJSON(w, map[string]string{"ok": "removed"})
}

func (a *App) backupSettings(w http.ResponseWriter, r *http.Request) {
	var in backupSetting
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "bad request")
		return
	}
	id := r.PathValue("id")
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.devs[id] == nil {
		fail(w, 404, "unknown phone")
		return
	}
	s := a.set.Backup[id]
	s.Enabled, s.EveryHours, s.LimitGB = in.Enabled, min(max(in.EveryHours, 6), 168), min(max(in.LimitGB, 0), 4096)
	a.set.Backup[id] = s
	a.saveSettings()
	writeJSON(w, s)
}

func (a *App) stopCode(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Server string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "bad request")
		return
	}
	if in.Server == "" {
		in.Server = rendezvous.DefaultServers[0]
	}
	box, err := rendezvous.OpenServers([]string{in.Server})
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := rendezvous.PostStop(ctx, box, in.Code, time.Now()); err != nil {
		fail(w, 400, "Could not send the stop: "+err.Error())
		return
	}
	if n, err := remote.StopNotice([]string{in.Server}, in.Code, time.Now()); err == nil {
		_ = a.tombs.Add(n) // keep reposting for 7 days while this app runs
	}
	writeJSON(w, map[string]string{"ok": "sent"})
}
