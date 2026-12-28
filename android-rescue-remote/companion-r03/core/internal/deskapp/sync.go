package deskapp

// R0.9 optional continuous copies with Syncthing. The owner installs
// Syncthing-Fork on the phone and shares folders with this Mac; the Mac
// keeps them as receive-only folders with versioning and saved copies
// snapshot them. Nothing here starts unless the owner sets it up.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/stsync"
)

type syncLink struct {
	Phone   string            `json:"phone"`             // Syncthing device ID of the phone
	Folders map[string]string `json:"folders,omitempty"` // folder id -> label
}

type syncFolderView struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	State     string `json:"state"` // up to date | copying | waiting | problem
	NeedFiles int    `json:"need_files"`
	NeedBytes int64  `json:"need_bytes"`
	Files     int    `json:"files"`
	Changed   int64  `json:"changed,omitempty"`
}

type syncView struct {
	Linked    bool             `json:"linked"`
	Phone     string           `json:"phone,omitempty"` // first group only
	Connected bool             `json:"connected"`
	Slow      bool             `json:"slow,omitempty"` // through a relay
	Folders   []syncFolderView `json:"folders,omitempty"`
	Offered   []stsync.Pending `json:"offered,omitempty"`
	Checked   int64            `json:"checked,omitempty"`
}

type syncState struct {
	Binary string
	Home   string // ~/Android Rescue R07/.state/syncthing
	// Offline and Listen keep Syncthing on loopback (simulations only).
	Offline bool
	Listen  []string

	mu    sync.Mutex
	proc  *stsync.Proc
	myID  string
	err   string
	links map[string]*syncLink
	views map[string]*syncView
	fps   map[string]string
}

// NewSync prepares the optional Syncthing integration. It starts nothing.
func NewSync(binary, stateDir string) *syncState {
	return &syncState{Binary: binary, Home: filepath.Join(stateDir, "syncthing")}
}

// NewSyncLoopback is NewSync for simulations: no discovery or relays, and
// the sync protocol on the given loopback address only.
func NewSyncLoopback(binary, stateDir, listen string) *syncState {
	s := NewSync(binary, stateDir)
	s.Offline, s.Listen = true, []string{listen}
	return s
}

func (s *syncState) linksPath() string { return filepath.Join(filepath.Dir(s.Home), "sync.json") }

func (s *syncState) load() {
	s.links, s.views, s.fps = map[string]*syncLink{}, map[string]*syncView{}, map[string]string{}
	if b, err := os.ReadFile(s.linksPath()); err == nil {
		_ = json.Unmarshal(b, &s.links)
	}
}

func (s *syncState) saveLocked() {
	b, _ := json.MarshalIndent(s.links, "", " ")
	_ = os.WriteFile(s.linksPath(), b, 0o600)
}

func (a *App) syncFolder(devID, label string) string {
	a.mu.Lock()
	d := a.devs[devID]
	a.mu.Unlock()
	if d == nil {
		return ""
	}
	n := strings.TrimSpace(unsafeName.ReplaceAllString(label, ""))
	if n == "" || n == "." || n == ".." || strings.HasPrefix(n, ".") {
		n = "Folder"
	}
	return filepath.Join(a.deviceDir(d.dev), "Synced", n)
}

// syncStart starts Syncthing if it is set up and not running.
func (a *App) syncStart() error {
	s := a.Sync
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc != nil {
		select {
		case <-s.proc.Done():
			s.proc = nil
		default:
			return nil
		}
	}
	p, err := stsync.Start(a.ctx, stsync.Options{Binary: s.Binary, Home: s.Home, Logf: a.Logf, Offline: s.Offline, Listen: s.Listen})
	if err != nil {
		s.err = err.Error()
		return err
	}
	id, err := p.MyID(a.ctx)
	if err != nil {
		p.Stop()
		s.err = err.Error()
		return err
	}
	s.proc, s.myID, s.err = p, id, ""
	return nil
}

func (a *App) syncInit() {
	if a.Sync == nil {
		return
	}
	a.Sync.load()
	if len(a.Sync.links) > 0 {
		if err := a.syncStart(); err != nil {
			a.logf("syncthing: %v", err)
		}
	}
	go a.syncPoll(a.ctx)
	go func() {
		<-a.ctx.Done()
		a.Sync.mu.Lock()
		p := a.Sync.proc
		a.Sync.mu.Unlock()
		if p != nil {
			p.Stop()
		}
	}()
}

func (a *App) syncClient() *stsync.Client {
	a.Sync.mu.Lock()
	defer a.Sync.mu.Unlock()
	if a.Sync.proc == nil {
		return nil
	}
	return a.Sync.proc.Client
}

// syncPoll refreshes the status shown on the page and saves a copy of
// synced folders once they are complete and have changed.
func (a *App) syncPoll(ctx context.Context) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		c := a.syncClient()
		if c == nil {
			continue
		}
		a.Sync.mu.Lock()
		links := map[string]syncLink{}
		for k, v := range a.Sync.links {
			links[k] = *v
		}
		a.Sync.mu.Unlock()
		for dev, l := range links {
			v := &syncView{Linked: true, Phone: strings.SplitN(l.Phone, "-", 2)[0], Checked: time.Now().UnixMilli()}
			v.Connected, v.Slow, _ = c.Connected(ctx, l.Phone)
			v.Offered, _ = c.PendingFolders(ctx, l.Phone)
			ready := map[string]string{}
			complete := len(l.Folders) > 0
			for id, label := range l.Folders {
				st, err := c.FolderStatus(ctx, id)
				fv := syncFolderView{ID: id, Label: label, NeedFiles: st.NeedFiles, NeedBytes: st.NeedBytes, Files: st.GlobalFiles, Changed: st.StateChanged.UnixMilli()}
				switch {
				case err != nil || st.State == "error" || st.Error != "":
					fv.State, complete = "problem", false
				case st.State == "idle" && st.NeedFiles == 0 && v.Connected:
					fv.State = "up to date"
					ready[label] = a.syncFolder(dev, label)
				case st.State == "idle" && st.NeedFiles == 0:
					fv.State = "waiting" // phone not connected: as of the last sync
					ready[label] = a.syncFolder(dev, label)
				default:
					fv.State, complete = "copying", false
				}
				v.Folders = append(v.Folders, fv)
			}
			a.Sync.mu.Lock()
			a.Sync.views[dev] = v
			a.Sync.mu.Unlock()
			if a.Saved == nil || !complete || len(ready) == 0 {
				continue
			}
			fp := saved.Fingerprint(ready)
			a.Sync.mu.Lock()
			same := a.Sync.fps[dev] == fp
			a.Sync.mu.Unlock()
			if same {
				continue
			}
			a.mu.Lock()
			d := a.devs[dev]
			a.mu.Unlock()
			if d == nil {
				continue
			}
			if err := a.Saved.AfterSync(ctx, dev, d.dev.Name, a.deviceDir(d.dev), ready); err != nil {
				a.logf("saved copy of synced folders: %v", err)
				continue
			}
			a.Sync.mu.Lock()
			a.Sync.fps[dev] = fp
			a.Sync.mu.Unlock()
		}
	}
}

func (a *App) syncViewFor(dev string) *syncView {
	if a.Sync == nil {
		return nil
	}
	a.Sync.mu.Lock()
	defer a.Sync.mu.Unlock()
	if v := a.Sync.views[dev]; v != nil {
		c := *v
		return &c
	}
	if l := a.Sync.links[dev]; l != nil {
		return &syncView{Linked: true, Phone: strings.SplitN(l.Phone, "-", 2)[0]}
	}
	return nil
}

func (a *App) syncGlobal() map[string]any {
	if a.Sync == nil {
		return map[string]any{"available": false}
	}
	a.Sync.mu.Lock()
	defer a.Sync.mu.Unlock()
	return map[string]any{"available": true, "running": a.Sync.proc != nil, "mac_id": a.Sync.myID, "error": a.Sync.err}
}

func (a *App) syncRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sync/start", a.syncStartH)
	mux.HandleFunc("GET /api/sync/qr", a.syncQR)
	mux.HandleFunc("POST /api/devices/{id}/sync/link", a.syncLink)
	mux.HandleFunc("POST /api/devices/{id}/sync/accept", a.syncAccept)
	mux.HandleFunc("POST /api/devices/{id}/sync/unlink", a.syncUnlink)
}

func (a *App) needSync(w http.ResponseWriter) bool {
	if a.Sync == nil {
		fail(w, 409, "Continuous copies need Syncthing. Run the kit's 'providers' step to install it for Android Rescue.")
		return false
	}
	return true
}

func (a *App) syncStartH(w http.ResponseWriter, r *http.Request) {
	if !a.needSync(w) {
		return
	}
	if err := a.syncStart(); err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, a.syncGlobal())
}

func (a *App) syncQR(w http.ResponseWriter, r *http.Request) {
	if a.Sync == nil {
		http.NotFound(w, r)
		return
	}
	c := a.syncClient()
	a.Sync.mu.Lock()
	id := a.Sync.myID
	a.Sync.mu.Unlock()
	if c == nil || id == "" {
		http.NotFound(w, r)
		return
	}
	png, err := c.QR(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(png)
}

func (a *App) syncLink(w http.ResponseWriter, r *http.Request) {
	if !a.needSync(w) {
		return
	}
	var in struct{ Phone string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "bad request")
		return
	}
	id, err := stsync.NormaliseID(in.Phone)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	dev := r.PathValue("id")
	a.mu.Lock()
	d := a.devs[dev]
	a.mu.Unlock()
	if d == nil {
		fail(w, 404, "unknown phone")
		return
	}
	if err := a.syncStart(); err != nil {
		fail(w, 500, err.Error())
		return
	}
	if err := a.syncClient().AddDevice(r.Context(), id, d.dev.Name, nil); err != nil {
		fail(w, 500, err.Error())
		return
	}
	a.Sync.mu.Lock()
	a.Sync.links[dev] = &syncLink{Phone: id, Folders: map[string]string{}}
	a.Sync.saveLocked()
	a.Sync.mu.Unlock()
	writeJSON(w, map[string]string{"ok": "linked"})
}

func (a *App) syncAccept(w http.ResponseWriter, r *http.Request) {
	if !a.needSync(w) {
		return
	}
	var in struct{ Folder string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "bad request")
		return
	}
	dev := r.PathValue("id")
	a.Sync.mu.Lock()
	l := a.Sync.links[dev]
	a.Sync.mu.Unlock()
	c := a.syncClient()
	if l == nil || c == nil {
		fail(w, 409, "Link the phone's Syncthing first.")
		return
	}
	// Only a folder this phone actually offered can be accepted.
	ps, err := c.PendingFolders(r.Context(), l.Phone)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	var p *stsync.Pending
	for i := range ps {
		if ps[i].ID == in.Folder {
			p = &ps[i]
		}
	}
	if p == nil {
		fail(w, 404, "The phone is not offering that folder.")
		return
	}
	path := a.syncFolder(dev, p.Label)
	if err := c.AcceptFolder(r.Context(), p.ID, p.Label, path, l.Phone); err != nil {
		fail(w, 500, err.Error())
		return
	}
	a.Sync.mu.Lock()
	l.Folders[p.ID] = filepath.Base(path)
	a.Sync.saveLocked()
	a.Sync.mu.Unlock()
	writeJSON(w, map[string]string{"ok": "accepted", "folder": path})
}

func (a *App) syncUnlink(w http.ResponseWriter, r *http.Request) {
	if !a.needSync(w) {
		return
	}
	dev := r.PathValue("id")
	a.Sync.mu.Lock()
	l := a.Sync.links[dev]
	delete(a.Sync.links, dev)
	delete(a.Sync.views, dev)
	a.Sync.saveLocked()
	a.Sync.mu.Unlock()
	if c := a.syncClient(); c != nil && l != nil {
		for id := range l.Folders {
			_ = c.RemoveFolder(r.Context(), id)
		}
		_ = c.RemoveDevice(r.Context(), l.Phone)
	}
	writeJSON(w, map[string]string{"ok": "unlinked", "note": "This Mac no longer accepts copies from the phone's Syncthing. Files already copied and saved copies stay."})
}
