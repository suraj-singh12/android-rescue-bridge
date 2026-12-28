package deskapp

// R0.9 saved copies in the desktop app: turn on, retention, off-Mac
// location, recovery code, versions, browsing and restores that never
// need the phone.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
)

const savedSub = "Recovered from saved copies"

// doneBody tells the phone what this Mac now keeps after a preventive
// copy (counts and times only).
func (a *App) doneBody(j *remote.Journal) any {
	versions, off := false, false
	if a.Saved != nil {
		c := a.Saved.Config()
		versions, off = c.Enabled, c.OffMac != ""
	}
	if sc := remote.SavedCopyOf(j, versions, off); sc != nil {
		return sc
	}
	return nil
}

func (a *App) afterBackup(r *run) {
	if a.Saved == nil {
		return
	}
	a.mu.Lock()
	d := a.devs[r.device]
	limit := int64(a.set.Backup[r.device].LimitGB) << 30
	a.mu.Unlock()
	if d == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 6*time.Hour)
		defer cancel()
		if err := a.Saved.AfterBackup(ctx, r.j, d.dev.Name, a.deviceDir(d.dev), limit); err != nil {
			a.logf("saved copy: %v", err)
		}
	}()
}

func (a *App) startRestore(r *run) {
	if a.Saved == nil {
		return
	}
	a.mu.Lock()
	if r.running {
		a.mu.Unlock()
		return
	}
	src, err := a.Saved.Source(r.j.Spec.Source, "")
	if err != nil {
		a.mu.Unlock()
		r.j.SetPhase(remote.PhaseFailed, err.Error())
		_ = r.j.Save()
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	r.cancel, r.running = cancel, true
	a.mu.Unlock()
	go func() {
		err := src.Restore(ctx, r.j, nil)
		if err != nil && !errors.Is(err, context.Canceled) {
			a.logf("restore %s: %v", r.j.Spec.ID, err)
		}
		a.mu.Lock()
		r.running = false
		a.mu.Unlock()
	}()
}

type savedConfigView struct {
	Available bool   `json:"available"` // restic found
	Enabled   bool   `json:"enabled"`
	Folder    string `json:"folder,omitempty"`
	Policy    string `json:"policy,omitempty"`
	CodeSet   int64  `json:"code_set,omitempty"`
	OffMac    string `json:"offmac,omitempty"` // description without credentials
	LastCheck int64  `json:"last_check,omitempty"`
	CheckErr  string `json:"check_error,omitempty"`
	Secrets   string `json:"secrets,omitempty"`
	Default   string `json:"default_folder"`
	UsedBytes int64  `json:"used_bytes"`
}

func (a *App) defaultSavedFolder() string { return filepath.Join(a.Root, "Saved copies") }

func (a *App) savedView() savedConfigView {
	v := savedConfigView{Available: a.Saved != nil, Default: a.defaultSavedFolder()}
	if a.Saved == nil {
		return v
	}
	c := a.Saved.Config()
	v.Enabled, v.Policy, v.CodeSet, v.LastCheck, v.CheckErr = c.Enabled, c.Policy, c.CodeSet, c.LastCheck, c.CheckErr
	if c.Enabled {
		v.Folder, v.UsedBytes = c.Repo, a.Saved.LocalBytes()
	}
	v.OffMac = saved.Describe(c.OffMac)
	if a.Saved.Secrets != nil {
		v.Secrets = a.Saved.Secrets.Kind()
	}
	return v
}

func (a *App) savedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/saved/enable", a.savedEnable)
	mux.HandleFunc("POST /api/saved/policy", a.savedPolicy)
	mux.HandleFunc("POST /api/saved/code", a.savedCode)
	mux.HandleFunc("POST /api/saved/offmac", a.savedOffMac)
	mux.HandleFunc("POST /api/saved/offmac/remove", a.savedOffMacRemove)
	mux.HandleFunc("POST /api/saved/verify", a.savedVerify)
	mux.HandleFunc("GET /api/devices/{id}/saved", a.savedVersions)
	mux.HandleFunc("GET /api/devices/{id}/saved/{source}/{snap}", a.savedFiles)
	mux.HandleFunc("POST /api/devices/{id}/restore", a.savedRestore)
}

func (a *App) needSaved(w http.ResponseWriter) bool {
	if a.Saved == nil {
		fail(w, 409, "Saved copies need the restic program from the kit. Start Android Rescue from the kit.")
		return false
	}
	return true
}

func (a *App) savedEnable(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	var in struct{ Policy, Folder string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	folder := strings.TrimSpace(in.Folder)
	if folder == "" {
		folder = a.defaultSavedFolder()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	code, err := a.Saved.Enable(ctx, folder, in.Policy)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]string{"code": code})
}

func (a *App) savedPolicy(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	var in struct{ Policy string }
	if json.NewDecoder(r.Body).Decode(&in) != nil || a.Saved.SetPolicy(in.Policy) != nil {
		fail(w, 400, "Choose how long to keep earlier copies.")
		return
	}
	writeJSON(w, map[string]string{"ok": "saved"})
}

func (a *App) savedCode(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	code, err := a.Saved.NewCode(ctx)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]string{"code": code})
}

func (a *App) savedOffMac(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	var in struct{ Repo string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, "bad request")
		return
	}
	var env []string
	if c := os.Getenv("RCLONE_CONFIG"); c != "" && strings.HasPrefix(strings.TrimSpace(in.Repo), "rclone:") {
		env = []string{"RCLONE_CONFIG=" + c}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	code, err := a.Saved.SetOffMac(ctx, in.Repo, env)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]string{"code": code})
}

func (a *App) savedOffMacRemove(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	a.Saved.RemoveOffMac()
	writeJSON(w, map[string]string{"ok": "removed", "note": "This Mac stops copying there. Copies already there stay until you delete them."})
}

func (a *App) savedVerify(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 2*time.Hour)
		defer cancel()
		if err := a.Saved.Verify(ctx, "10%"); err != nil {
			a.logf("verify saved copies: %v", err)
		}
	}()
	writeJSON(w, map[string]string{"ok": "started"})
}

func (a *App) savedVersions(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	vs, err := a.Saved.Versions(ctx, r.PathValue("id"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if vs == nil {
		vs = []saved.Version{}
	}
	writeJSON(w, map[string]any{"versions": vs})
}

type savedFile struct {
	saved.File
	Gone bool `json:"gone,omitempty"` // not on the phone at the newest saved copy
}

func (a *App) savedFiles(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	src, err := a.Saved.Source(r.PathValue("source"), "")
	if err != nil {
		fail(w, 404, err.Error())
		return
	}
	m, err := src.Manifest(ctx, r.PathValue("snap"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if m.Device != r.PathValue("id") {
		fail(w, 404, "This saved copy belongs to another phone.")
		return
	}
	newest := map[string]bool{}
	st := a.Saved.Status(m.Device)
	if st.LastID != "" && st.LastID != r.PathValue("snap") && !st.Partial {
		if mac, err := a.Saved.Source("mac", ""); err == nil {
			if nm, err := mac.Manifest(ctx, st.LastID); err == nil {
				for _, f := range nm.Files {
					newest[f.Key()] = true
				}
			}
		}
	}
	out := make([]savedFile, 0, len(m.Files))
	for _, f := range m.Files {
		out = append(out, savedFile{File: f, Gone: len(newest) > 0 && !newest[f.Key()]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Gone && !out[j].Gone })
	writeJSON(w, map[string]any{"taken": m.Taken, "complete": m.Complete, "pending": m.Pending, "files": out,
		"added": m.Added, "changed": m.Changed, "deleted": m.Deleted, "unusual": m.Unusual})
}

func (a *App) savedRestore(w http.ResponseWriter, r *http.Request) {
	if !a.needSaved(w) {
		return
	}
	var in struct {
		Source, Snapshot, Filter string
		Keys                     []string
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Snapshot == "" {
		fail(w, 400, "Choose a saved copy.")
		return
	}
	id := r.PathValue("id")
	a.mu.Lock()
	d := a.devs[id]
	a.mu.Unlock()
	if d == nil {
		fail(w, 404, "unknown phone")
		return
	}
	if in.Filter == "" {
		in.Filter = "all"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	src, err := a.Saved.Source(in.Source, "")
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	m, err := src.Manifest(ctx, in.Snapshot)
	if err != nil || m.Device != id {
		fail(w, 400, "This saved copy cannot be read.")
		return
	}
	dest := filepath.Join(a.deviceDir(d.dev), savedSub, time.UnixMilli(m.Taken).Format("2006-01-02 1504"))
	j, err := saved.NewRestore(id, in.Snapshot, src.Name(), m, in.Keys, in.Filter, dest)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rr := &run{j: j, device: id}
	a.mu.Lock()
	a.jobs[j.Spec.ID] = rr
	a.mu.Unlock()
	a.startJob(rr)
	writeJSON(w, map[string]string{"id": j.Spec.ID})
}
