package deskapp

// Integrated synchronisation (R0.12; R0.9 needed a separate Syncthing-Fork
// app and manual linking). Companion embeds the Syncthing engine and,
// after its owner turns synchronisation on and chooses folders, sends this
// Mac a sealed, signed offer over the paired channel. This Mac then adds
// exactly those folders as receive-only, with versioning, shared with
// that phone's engine only, and answers with its own engine's identity.
// Nobody types a device ID or opens a Syncthing page. Saved copies
// snapshot the folders once complete. Syncthing's discovery and relays
// carry only Syncthing's own traffic.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/stsync"
)

// SyncEvery is how often this Mac asks a phone for a synchronisation
// window when nothing else asked (the phone still applies its owner's
// Wi-Fi, charging and battery choices).
var SyncEvery = 6 * time.Hour

type syncLink struct {
	Phone   string            `json:"phone"`             // the phone engine's device ID
	Folders map[string]string `json:"folders,omitempty"` // folder id -> folder name on this Mac
	Labels  map[string]string `json:"labels,omitempty"`  // folder id -> the phone's label
	OfferAt int64             `json:"offer_at,omitempty"`
	Auto    bool              `json:"auto,omitempty"` // set up from the paired phone's offer (R0.12)
	Req     *syncReq          `json:"req,omitempty"`
	// LastSync is when every folder was last complete with the phone
	// connected (unix ms).
	LastSync int64 `json:"last_sync,omitempty"`
}

// syncReq is this Mac's latest request for a synchronisation window.
type syncReq struct {
	Job    string `json:"job"`
	At     int64  `json:"at"`
	State  string `json:"state"` // requested | syncing | finished | ended | stopped
	Reason string `json:"reason,omitempty"`
	Ended  int64  `json:"ended,omitempty"`
	Why    string `json:"why,omitempty"` // setup | schedule | owner | recovery
}

func (r *syncReq) open() bool {
	return r != nil && (r.State == "requested" || r.State == "syncing") && time.Since(time.UnixMilli(r.At)) < 24*time.Hour
}

type syncFolderView struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Folder    string `json:"folder"`
	State     string `json:"state"` // up to date | copying | waiting | problem
	NeedFiles int    `json:"need_files"`
	NeedBytes int64  `json:"need_bytes"`
	Bytes     int64  `json:"bytes"`
	Files     int    `json:"files"`
	Changed   int64  `json:"changed,omitempty"`
	Problem   string `json:"problem,omitempty"`
}

type syncView struct {
	Linked    bool             `json:"linked"`
	Auto      bool             `json:"auto"`
	Phone     string           `json:"phone,omitempty"` // first group only (advanced details)
	Connected bool             `json:"connected"`
	Slow      bool             `json:"slow,omitempty"` // through a relay
	Folders   []syncFolderView `json:"folders,omitempty"`
	Checked   int64            `json:"checked,omitempty"`
	Request   string           `json:"request,omitempty"` // requested | syncing | finished | ended | stopped
	ReqReason string           `json:"request_reason,omitempty"`
	ReqAt     int64            `json:"request_at,omitempty"`
	LastSync  int64            `json:"last_sync,omitempty"`
	NeedBytes int64            `json:"need_bytes"`
	Total     int64            `json:"total_bytes"`
	Rate      int64            `json:"rate"`  // bytes/s received now
	ETA       int64            `json:"eta_s"` // -1 unknown
	Explain   string           `json:"explain"`
}

type syncState struct {
	Binary string
	Home   string // ~/Android Rescue R07/.state/syncthing
	// Offline and Listen keep Syncthing on loopback (simulations only);
	// Relays keeps a private loopback relay usable with Offline.
	Offline bool
	Listen  []string
	Relays  bool

	offerMu sync.Mutex // one offer at a time
	mu      sync.Mutex
	proc    *stsync.Proc
	myID    string
	err     string
	links   map[string]*syncLink
	views   map[string]*syncView
	fps     map[string]string
	rates   map[string]rateMeter
}

type rateMeter struct {
	in   int64
	at   time.Time
	rate float64
}

// NewSync prepares the integrated synchronisation. The engine starts only
// once a paired phone offers folders (or was set up before).
func NewSync(binary, stateDir string) *syncState {
	return &syncState{Binary: binary, Home: filepath.Join(stateDir, "syncthing")}
}

// NewSyncLoopback is NewSync for simulations: no discovery or relays, and
// the sync protocol on the given loopback address (or private relay) only.
func NewSyncLoopback(binary, stateDir, listen string) *syncState {
	s := NewSync(binary, stateDir)
	s.Offline, s.Listen, s.Relays = true, []string{listen}, strings.HasPrefix(listen, "relay://")
	return s
}

func (s *syncState) linksPath() string { return filepath.Join(filepath.Dir(s.Home), "sync.json") }

func (s *syncState) load() {
	s.links, s.views, s.fps, s.rates = map[string]*syncLink{}, map[string]*syncView{}, map[string]string{}, map[string]rateMeter{}
	if b, err := os.ReadFile(s.linksPath()); err == nil {
		_ = json.Unmarshal(b, &s.links)
	}
}

func (s *syncState) saveLocked() {
	b, _ := json.MarshalIndent(s.links, "", " ")
	tmp := s.linksPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, s.linksPath())
	}
}

func (a *App) syncFolder(devID, name string) string {
	a.mu.Lock()
	d := a.devs[devID]
	a.mu.Unlock()
	if d == nil {
		return ""
	}
	return filepath.Join(a.deviceDir(d.dev), "Synced", name)
}

func safeFolderName(label string) string {
	n := strings.TrimSpace(unsafeName.ReplaceAllString(label, ""))
	if n == "" || n == "." || n == ".." || strings.HasPrefix(n, ".") {
		n = "Folder"
	}
	if len(n) > 64 {
		n = n[:64]
	}
	return n
}

// syncStart starts the engine if it is not running.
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
	p, err := stsync.Start(a.ctx, stsync.Options{Binary: s.Binary, Home: s.Home, Logf: a.Logf, Offline: s.Offline, Listen: s.Listen,
		Relays: s.Relays, Socket: true})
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
	active := false
	a.Sync.mu.Lock()
	for _, l := range a.Sync.links {
		active = active || len(l.Folders) > 0
	}
	a.Sync.mu.Unlock()
	if active {
		if err := a.syncStart(); err != nil {
			a.logf("synchronisation engine: %v", err)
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

// syncObserve handles the paired phone's synchronisation messages; the
// tracker already verified that they are sealed and signed by that phone.
func (a *App) syncObserve(dev string, m rendezvous.Message) {
	if a.Sync == nil {
		return
	}
	switch m.Type {
	case rendezvous.TSyncOffer:
		var o rendezvous.SyncOffer
		if m.Decode(&o) != nil || o.Validate() != nil {
			a.logf("sync offer from %s: invalid", dev)
			return
		}
		go func() {
			if err := a.syncOffer(dev, o); err != nil {
				a.logf("sync offer from %s: %v", dev, err)
			}
		}()
	case rendezvous.TRevoked:
		go a.syncDrop(dev, false)
	case rendezvous.TServing, rendezvous.TEnded, rendezvous.TStopped:
		a.Sync.mu.Lock()
		l := a.Sync.links[dev]
		if l != nil && l.Req != nil && l.Req.Job == m.Job && m.Job != "" {
			switch m.Type {
			case rendezvous.TServing:
				if l.Req.State == "requested" {
					l.Req.State = "syncing"
				}
			case rendezvous.TEnded:
				var e rendezvous.Ended
				_ = m.Decode(&e)
				l.Req.Reason, l.Req.Ended = e.Reason, m.TS
				l.Req.State = "ended"
				if e.Reason == "done" {
					l.Req.State = "finished"
				}
			case rendezvous.TStopped:
				l.Req.State, l.Req.Ended = "stopped", m.TS
			}
			a.Sync.saveLocked()
		}
		a.Sync.mu.Unlock()
	}
}

// syncOffer applies the phone's offer: exactly the offered folders, as
// receive-only folders shared with the offering engine only.
func (a *App) syncOffer(dev string, o rendezvous.SyncOffer) error {
	phoneID, err := stsync.NormaliseID(o.Device)
	if err != nil {
		return err
	}
	a.mu.Lock()
	d := a.devs[dev]
	a.mu.Unlock()
	if d == nil {
		return fmt.Errorf("unknown phone")
	}
	s := a.Sync
	s.offerMu.Lock()
	defer s.offerMu.Unlock()
	s.mu.Lock()
	l := s.links[dev]
	if l != nil && o.At <= l.OfferAt {
		s.mu.Unlock()
		return nil // replayed or older offer
	}
	// Folder ids belong to one phone: another phone's offer never reaches them.
	owned := map[string]bool{}
	for other, ol := range s.links {
		if other != dev {
			for id := range ol.Folders {
				owned[id] = true
			}
		}
	}
	s.mu.Unlock()
	if len(o.Folders) == 0 {
		a.syncDrop(dev, false)
		s.mu.Lock()
		if cur := s.links[dev]; cur != nil {
			cur.OfferAt = o.At
			s.saveLocked()
		}
		s.mu.Unlock()
		return nil
	}
	if err := a.syncStart(); err != nil {
		return err
	}
	c := a.syncClient()
	if c == nil {
		return fmt.Errorf("engine not running")
	}
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	if l != nil && l.Phone != "" && l.Phone != phoneID {
		// Companion was reinstalled: its engine has a new identity.
		_ = c.RemoveDevice(ctx, l.Phone)
	}
	if err := c.AddDevice(ctx, phoneID, d.dev.Name, o.Addresses); err != nil {
		return err
	}
	nl := &syncLink{Phone: phoneID, Folders: map[string]string{}, Labels: map[string]string{}, OfferAt: o.At, Auto: true}
	if l != nil && l.Phone != "" {
		nl.Req, nl.LastSync = l.Req, l.LastSync
	}
	used := map[string]bool{}
	for _, f := range o.Folders {
		if owned[f.ID] {
			a.logf("sync offer from %s: folder id already belongs to another phone", dev)
			continue
		}
		name := ""
		if l != nil {
			name = l.Folders[f.ID]
		}
		if name == "" {
			base := safeFolderName(f.Label)
			name = base
			for i := 2; used[name] || (l != nil && takenBy(l, name, f.ID)); i++ {
				name = fmt.Sprintf("%s %d", base, i)
			}
		}
		used[name] = true
		if err := c.AcceptFolder(ctx, f.ID, f.Label, a.syncFolder(dev, name), phoneID); err != nil {
			return err
		}
		nl.Folders[f.ID], nl.Labels[f.ID] = name, f.Label
	}
	if l != nil {
		for id := range l.Folders {
			if _, keep := nl.Folders[id]; !keep {
				_ = c.RemoveFolder(ctx, id) // files already here stay
			}
		}
	}
	s.mu.Lock()
	s.links[dev] = nl
	delete(s.fps, dev)
	s.saveLocked()
	myID := s.myID
	s.mu.Unlock()
	link := rendezvous.SyncLink{Device: myID, At: time.Now().UnixMilli()}
	if s.Offline {
		link.Addresses = s.Listen
	}
	if err := d.tracker.Channel().Send(ctx, rendezvous.TSyncLink, "", link, 30*24*time.Hour); err != nil {
		return err
	}
	return a.syncRequest(dev, "setup")
}

func takenBy(l *syncLink, name, id string) bool {
	for fid, n := range l.Folders {
		if n == name && fid != id {
			return true
		}
	}
	return false
}

// syncDrop stops receiving from a phone (synchronisation turned off on
// the phone, removed here, or the phone removed this Mac). Files already
// copied and saved copies stay. A record of the newest offer stays too,
// so an older offer replayed from the mailbox never sets it up again.
// notify tells the phone this Mac stopped receiving.
func (a *App) syncDrop(dev string, notify bool) {
	s := a.Sync
	s.mu.Lock()
	l := s.links[dev]
	if l != nil {
		s.links[dev] = &syncLink{OfferAt: max(l.OfferAt, time.Now().UnixMilli())}
	}
	delete(s.views, dev)
	delete(s.fps, dev)
	s.saveLocked()
	s.mu.Unlock()
	if l == nil || l.Phone == "" {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	if c := a.syncClient(); c != nil {
		for id := range l.Folders {
			_ = c.RemoveFolder(ctx, id)
		}
		_ = c.RemoveDevice(ctx, l.Phone)
	}
	if notify {
		a.mu.Lock()
		d := a.devs[dev]
		a.mu.Unlock()
		if d != nil {
			_ = d.tracker.Channel().Send(ctx, rendezvous.TSyncLink, "", rendezvous.SyncLink{At: time.Now().UnixMilli()}, 30*24*time.Hour)
		}
	}
}

// syncForget removes everything about a phone removed from this Mac.
func (a *App) syncForget(ctx context.Context, dev string) {
	if a.Sync == nil {
		return
	}
	a.Sync.mu.Lock()
	l := a.Sync.links[dev]
	delete(a.Sync.links, dev)
	delete(a.Sync.views, dev)
	a.Sync.saveLocked()
	a.Sync.mu.Unlock()
	if c := a.syncClient(); c != nil && l != nil && l.Phone != "" {
		for fid := range l.Folders {
			_ = c.RemoveFolder(ctx, fid)
		}
		_ = c.RemoveDevice(ctx, l.Phone)
	}
}

// syncRequest asks the phone for a synchronisation window. The phone
// serves it only while its owner keeps synchronisation on and within the
// owner's Wi-Fi, charging and battery choices.
func (a *App) syncRequest(dev, why string) error {
	a.mu.Lock()
	d := a.devs[dev]
	a.mu.Unlock()
	if d == nil {
		return fmt.Errorf("unknown phone")
	}
	s := a.Sync
	s.mu.Lock()
	l := s.links[dev]
	if l == nil || len(l.Folders) == 0 {
		s.mu.Unlock()
		return fmt.Errorf("synchronisation is not set up on this phone")
	}
	if l.Req.open() {
		s.mu.Unlock()
		return nil
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	job := "s" + hex.EncodeToString(b)
	l.Req = &syncReq{Job: job, At: time.Now().UnixMilli(), State: "requested", Why: why}
	s.saveLocked()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return d.tracker.Channel().Send(ctx, rendezvous.TRequest, job,
		rendezvous.Request{Kind: rendezvous.KindSync, Created: time.Now().Unix()}, 24*time.Hour)
}

// syncPoll refreshes the status shown on the page, asks for windows on
// schedule and saves a copy of synced folders once complete and changed.
func (a *App) syncPoll(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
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
			if len(v.Folders) > 0 {
				links[k] = *v
			}
		}
		a.Sync.mu.Unlock()
		for dev, l := range links {
			a.syncPollOne(ctx, c, dev, l)
		}
	}
}

func (a *App) syncPollOne(ctx context.Context, c *stsync.Client, dev string, l syncLink) {
	v := &syncView{Linked: true, Auto: l.Auto, Phone: strings.SplitN(l.Phone, "-", 2)[0], Checked: time.Now().UnixMilli(),
		LastSync: l.LastSync, ETA: -1}
	if l.Req != nil {
		v.Request, v.ReqReason, v.ReqAt = l.Req.State, l.Req.Reason, l.Req.At
	}
	link, err := c.Link(ctx, l.Phone)
	if err != nil {
		return
	}
	v.Connected, v.Slow = link.Connected, link.Relayed
	a.Sync.mu.Lock()
	rm := a.Sync.rates[dev]
	if !rm.at.IsZero() && link.In >= rm.in {
		if dt := time.Since(rm.at).Seconds(); dt > 0 {
			rm.rate = 0.6*rm.rate + 0.4*float64(link.In-rm.in)/dt
		}
	}
	if !link.Connected {
		rm.rate = 0
	}
	rm.in, rm.at = link.In, time.Now()
	a.Sync.rates[dev] = rm
	a.Sync.mu.Unlock()
	v.Rate = int64(rm.rate)
	ready := map[string]string{}
	complete := len(l.Folders) > 0
	for id, name := range l.Folders {
		st, err := c.FolderStatus(ctx, id)
		label := l.Labels[id]
		if label == "" {
			label = name
		}
		fv := syncFolderView{ID: id, Label: label, Folder: a.syncFolder(dev, name), NeedFiles: st.NeedFiles, NeedBytes: st.NeedBytes,
			Files: st.GlobalFiles, Bytes: st.GlobalBytes, Changed: st.StateChanged.UnixMilli()}
		switch {
		case err != nil || st.State == "error" || st.Error != "":
			fv.State, complete = "problem", false
			fv.Problem = plainSyncProblem(st.Error)
		case st.State == "idle" && st.NeedFiles == 0 && st.GlobalFiles+int(st.GlobalBytes) > 0:
			fv.State = "up to date"
			if !v.Connected {
				fv.State = "waiting" // as of the last synchronisation
			}
			ready[name] = fv.Folder
		case st.State == "idle" && st.NeedFiles == 0:
			fv.State, complete = "waiting", false // nothing received yet
		default:
			fv.State, complete = "copying", false
		}
		v.NeedBytes += st.NeedBytes
		v.Total += st.GlobalBytes
		v.Folders = append(v.Folders, fv)
	}
	if v.Rate > 1024 && v.NeedBytes > 0 {
		v.ETA = v.NeedBytes / v.Rate
	}
	if complete && v.Connected {
		v.LastSync = time.Now().UnixMilli()
	}
	v.Explain = syncExplain(v)
	a.Sync.mu.Lock()
	a.Sync.views[dev] = v
	cur := a.Sync.links[dev]
	due := false
	if cur != nil {
		if complete && v.Connected {
			cur.LastSync = v.LastSync
		}
		due = !cur.Req.open() && (cur.Req == nil || time.Since(time.UnixMilli(cur.Req.At)) > SyncEvery)
	}
	a.Sync.mu.Unlock()
	if due {
		if err := a.syncRequest(dev, "schedule"); err != nil {
			a.logf("scheduled synchronisation: %v", err)
		}
	}
	if complete && v.Connected && l.Req != nil && l.Req.State == "syncing" {
		// Tell the phone it can end the window now.
		ctx2, cancel := context.WithTimeout(ctx, 15*time.Second)
		a.mu.Lock()
		d := a.devs[dev]
		a.mu.Unlock()
		if d != nil {
			_ = d.tracker.Channel().Send(ctx2, rendezvous.TDone, l.Req.Job, nil, 7*24*time.Hour)
		}
		cancel()
	}
	if a.Saved == nil || !complete || len(ready) == 0 {
		return
	}
	fp := saved.Fingerprint(ready)
	a.Sync.mu.Lock()
	same := a.Sync.fps[dev] == fp
	a.Sync.mu.Unlock()
	if same {
		return
	}
	a.mu.Lock()
	d := a.devs[dev]
	a.mu.Unlock()
	if d == nil {
		return
	}
	if err := a.Saved.AfterSync(ctx, dev, d.dev.Name, a.deviceDir(d.dev), ready); err != nil {
		a.logf("saved copy of synced folders: %v", err)
		return
	}
	a.Sync.mu.Lock()
	a.Sync.fps[dev] = fp
	a.Sync.mu.Unlock()
}

func plainSyncProblem(e string) string {
	switch {
	case e == "":
		return "This folder could not be checked."
	case strings.Contains(e, "insufficient space") || strings.Contains(e, "free space"):
		return "This Mac is running out of space. Free some space; synchronisation continues by itself."
	case strings.Contains(e, "permission denied"):
		return "This Mac cannot write to the folder. Check its permissions."
	case strings.Contains(e, "folder path missing") || strings.Contains(e, "marker"):
		return "The folder on this Mac was moved or deleted. Remove synchronisation for this phone and turn it on again on the phone."
	}
	return "Synchronisation reported a problem with this folder."
}

func syncExplain(v *syncView) string {
	switch {
	case v.Connected && v.NeedBytes > 0 && v.Slow:
		return "Receiving through a relay (slower). It continues by itself."
	case v.Connected && v.NeedBytes > 0:
		return "Receiving directly from the phone."
	case v.Connected:
		return "Up to date with the phone."
	case v.Request == "requested":
		return "Asked the phone to synchronise. It starts at its next check-in when its owner's Wi-Fi and charging choices allow."
	case v.NeedBytes > 0:
		return "Paused until the phone synchronises again. Files received so far are kept and it resumes where it stopped."
	}
	return "Copies here are as of the last synchronisation."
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
	if l := a.Sync.links[dev]; l != nil && len(l.Folders) > 0 {
		v := &syncView{Linked: true, Auto: l.Auto, Phone: strings.SplitN(l.Phone, "-", 2)[0], LastSync: l.LastSync, ETA: -1}
		for id, name := range l.Folders {
			v.Folders = append(v.Folders, syncFolderView{ID: id, Label: l.Labels[id], Folder: name, State: "waiting"})
		}
		if l.Req != nil {
			v.Request, v.ReqReason, v.ReqAt = l.Req.State, l.Req.Reason, l.Req.At
		}
		v.Explain = syncExplain(v)
		return v
	}
	return nil
}

// syncJob is the phone's current synchronisation request, or "".
func (a *App) syncJob(dev string) string {
	if a.Sync == nil {
		return ""
	}
	a.Sync.mu.Lock()
	defer a.Sync.mu.Unlock()
	if l := a.Sync.links[dev]; l != nil && l.Req != nil {
		return l.Req.Job
	}
	return ""
}

func (a *App) syncGlobal() map[string]any {
	if a.Sync == nil {
		return map[string]any{"available": false}
	}
	a.Sync.mu.Lock()
	defer a.Sync.mu.Unlock()
	short := strings.SplitN(a.Sync.myID, "-", 2)[0]
	return map[string]any{"available": true, "running": a.Sync.proc != nil, "mac_id": short, "error": a.Sync.err}
}

func (a *App) syncRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/devices/{id}/sync/now", a.syncNow)
	mux.HandleFunc("POST /api/devices/{id}/sync/unlink", a.syncUnlink)
}

func (a *App) needSync(w http.ResponseWriter) bool {
	if a.Sync == nil {
		fail(w, 409, "This copy of Android Rescue was started without its synchronisation engine. Start it with the kit's launcher.")
		return false
	}
	return true
}

func (a *App) syncNow(w http.ResponseWriter, r *http.Request) {
	if !a.needSync(w) {
		return
	}
	var in struct{ Why string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	why := "owner"
	if in.Why == "recovery" {
		why = "recovery"
	}
	if err := a.syncRequest(r.PathValue("id"), why); err != nil {
		fail(w, 409, "Turn on “Keep selected files synchronised” on the phone first.")
		return
	}
	writeJSON(w, map[string]string{"ok": "requested", "note": "The phone synchronises at its next check-in when its owner's choices allow."})
}

func (a *App) syncUnlink(w http.ResponseWriter, r *http.Request) {
	if !a.needSync(w) {
		return
	}
	a.syncDrop(r.PathValue("id"), true)
	writeJSON(w, map[string]string{"ok": "unlinked", "note": "This Mac no longer receives from this phone. Files already here and saved copies stay. The phone can turn synchronisation on again."})
}
