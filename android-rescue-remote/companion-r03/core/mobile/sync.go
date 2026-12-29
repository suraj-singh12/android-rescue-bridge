package mobile

// R0.12 integrated synchronisation. Companion carries the Syncthing
// engine (lib/<abi>/libsyncthingnative.so, an unmodified executable built
// from the pinned upstream source) and runs it only inside a visible
// window: started by the owner or by a request from the paired computer
// the owner allowed, ended by Stop, by the window's end, by idleness or
// once the computer has everything. The phone's folders are send-only:
// nothing the computer sends is ever applied on the phone. The engine's
// control interface is a Unix socket inside the app's private storage,
// so no other app can reach it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/stsync"
)

// SyncFolderConfig is one folder the owner chose to keep synchronised.
type SyncFolderConfig struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Path  string `json:"path"`
}

type syncConfig struct {
	Binary  string              `json:"binary"`
	Home    string              `json:"home"`
	Tmp     string              `json:"tmp"`
	Folders []SyncFolderConfig  `json:"folders"`
	Mac     rendezvous.SyncLink `json:"mac"`
	UntilMs int64               `json:"until_ms"`
	IdleS   int                 `json:"idle_seconds"`
	// A window for a request from the computer is announced on the paired
	// channel; an owner-started window (no job) is not.
	Window  *phone.PersonalWindow `json:"personal_window"`
	Mailbox []string              `json:"mailbox"`
	Job     string                `json:"job"`
	Host    string                `json:"host"`
	// Simulations only: no discovery or public relays, fixed listen
	// addresses (a loopback relay with Relays).
	Offline bool     `json:"offline"`
	Listen  []string `json:"listen"`
	Relays  bool     `json:"relays"`
}

// MaxSyncMinutes bounds one synchronisation window.
const MaxSyncMinutes = 120

func (c syncConfig) options() stsync.Options {
	o := stsync.Options{Binary: c.Binary, Home: c.Home, Socket: true, Offline: c.Offline, Listen: c.Listen, Relays: c.Relays}
	if c.Tmp != "" {
		o.Env = []string{"HOME=" + c.Home, "TMPDIR=" + c.Tmp, "SQLITE_TMPDIR=" + c.Tmp}
	}
	return o
}

// SyncIdentity returns the phone engine's device ID, creating its keys on
// first use (the engine is not started). Background thread only.
func SyncIdentity(binary, home, tmp string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return stsync.Identity(ctx, syncConfig{Binary: binary, Home: home, Tmp: tmp}.options())
}

// SyncOfferJSON builds the offer the next check-in sends to the computer:
// the engine's device ID and the chosen folders (ids and labels only,
// never paths). foldersJSON is [SyncFolderConfig]; [] turns sync off.
func SyncOfferJSON(device, foldersJSON string) (string, error) {
	var fs []SyncFolderConfig
	if err := json.Unmarshal([]byte(foldersJSON), &fs); err != nil {
		return "", err
	}
	o := rendezvous.SyncOffer{Device: device, Folders: []rendezvous.SyncFolder{}}
	for _, f := range fs {
		o.Folders = append(o.Folders, rendezvous.SyncFolder{ID: f.ID, Label: f.Label})
	}
	if err := o.Validate(); err != nil {
		return "", err
	}
	return mustJSON(o), nil
}

// SyncEngine is one synchronisation window.
type SyncEngine struct {
	cfg  syncConfig
	ui   Listener
	mbox *rendezvous.Channel

	mu       sync.Mutex
	proc     *stsync.Proc
	ctx      context.Context
	cancel   context.CancelFunc
	pcancel  context.CancelFunc // the engine process (stopped gracefully first)
	started  atomic.Bool
	ended    atomic.Bool
	gone     atomic.Bool
	endCause atomic.Value // string
	sent     atomic.Int64
	id       string
	readyMs  int64
	startAt  time.Time    // engine start of this window (set before the engine runs)
	stopAt   atomic.Int64 // unix ms when the end was asked
}

// NewSyncEngine validates a window's configuration. Nothing runs yet.
func NewSyncEngine(configJSON string, l Listener) (*SyncEngine, error) {
	var c syncConfig
	if err := json.Unmarshal([]byte(configJSON), &c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if l == nil || c.Binary == "" || c.Home == "" {
		return nil, errors.New("synchronisation engine and listener are required")
	}
	if len(c.Folders) == 0 || len(c.Folders) > 32 {
		return nil, errors.New("choose at least one folder to keep synchronised")
	}
	if _, err := stsync.NormaliseID(c.Mac.Device); err != nil {
		return nil, errors.New("the computer has not answered the synchronisation setup yet")
	}
	now := time.Now()
	if c.UntilMs <= now.UnixMilli()+30_000 || c.UntilMs > now.Add((MaxSyncMinutes+1)*time.Minute).UnixMilli() {
		return nil, errors.New("invalid synchronisation window")
	}
	for _, f := range c.Folders {
		if f.ID == "" || len(f.ID) > 64 || strings.ContainsAny(f.ID, "/\\\x00") || !filepath.IsAbs(f.Path) ||
			filepath.Clean(f.Path) != f.Path || f.Path == "/" {
			return nil, errors.New("invalid synchronised folder")
		}
		if st, err := os.Stat(f.Path); err != nil || !st.IsDir() {
			return nil, errors.New("a synchronised folder is not readable: " + f.Label)
		}
	}
	if !c.Offline && (len(c.Listen) > 0 || c.Relays) {
		return nil, errors.New("listen addresses are for simulations only")
	}
	if c.IdleS <= 0 {
		c.IdleS = 300
	}
	s := &SyncEngine{cfg: c, ui: l}
	s.endCause.Store("")
	if c.Job != "" {
		if c.Window == nil || c.Window.Pin == nil || len(c.Mailbox) == 0 || len(c.Job) > 32 {
			return nil, errors.New("invalid mailbox mode")
		}
		box, err := rendezvous.OpenServers(c.Mailbox)
		if err != nil {
			return nil, err
		}
		e := personal.Enrolment{Seed: c.Window.Seed, Secret: c.Window.Secret, MacPin: c.Window.Pin, Servers: c.Mailbox}
		if s.mbox, err = e.Channel(box); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// pidFile records the engine's process so a window cut short by Android
// killing Companion never leaves an engine behind at the next start.
func (s *SyncEngine) pidFile() string { return filepath.Join(s.cfg.Home, "engine.pid") }

func (s *SyncEngine) killStale() {
	b, err := os.ReadFile(s.pidFile())
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 {
		return
	}
	cmd, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err == nil && strings.Contains(string(cmd), filepath.Base(s.cfg.Binary)) {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		for i := 0; i < 50; i++ {
			if syscall.Kill(pid, 0) != nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	_ = os.Remove(s.pidFile())
}

// Start runs the engine, configures it for this window and follows it.
// Non-blocking after the engine answers (about a second).
func (s *SyncEngine) Start() error {
	if !s.started.CompareAndSwap(false, true) {
		return nil
	}
	t0 := time.Now()
	s.startAt = t0
	s.ctx, s.cancel = context.WithDeadline(context.Background(), time.UnixMilli(s.cfg.UntilMs))
	s.state("starting", "")
	s.killStale()
	if s.cfg.Tmp != "" {
		_ = os.MkdirAll(s.cfg.Tmp, 0o700)
	}
	pctx, pcancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.pcancel = pcancel
	s.mu.Unlock()
	p, err := stsync.Start(pctx, s.cfg.options())
	if err != nil {
		s.finish("error")
		return err
	}
	_ = os.WriteFile(s.pidFile(), []byte(strconv.Itoa(p.Pid())), 0o600)
	s.mu.Lock()
	s.proc = p
	s.mu.Unlock()
	if s.ended.Load() { // stopped while the engine was starting
		p.Stop()
		_ = os.Remove(s.pidFile())
		return errors.New("stopped")
	}
	if err := s.configure(p); err != nil {
		s.finish("error")
		return err
	}
	if s.mbox != nil {
		go s.announce()
	}
	go s.follow(p)
	s.readyMs = time.Since(t0).Milliseconds()
	s.event(map[string]any{"type": "state", "state": "waiting", "ready_ms": s.readyMs})
	return nil
}

// configure makes the engine's settings exactly this window's: the paired
// computer as the only device, the chosen folders as the only folders,
// each send-only and shared with the computer only.
func (s *SyncEngine) configure(p *stsync.Proc) error {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	var err error
	if s.id, err = p.MyID(ctx); err != nil {
		return err
	}
	mac, _ := stsync.NormaliseID(s.cfg.Mac.Device)
	if !s.cfg.Offline {
		// Owner-facing defaults: the engine finds the computer through
		// Syncthing's own discovery and, when no direct path exists, its
		// own public relays. Nothing else is sent through them.
		if err := p.SetOptions(ctx, map[string]any{"globalAnnounceEnabled": true, "localAnnounceEnabled": true,
			"relaysEnabled": true, "natEnabled": true}); err != nil {
			return err
		}
	}
	folders, err := p.Folders(ctx)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, f := range s.cfg.Folders {
		want[f.ID] = true
	}
	for _, f := range folders {
		if !want[f.ID] {
			if err := p.RemoveFolder(ctx, f.ID); err != nil {
				return err
			}
		}
	}
	devs, err := p.Devices(ctx)
	if err != nil {
		return err
	}
	for _, d := range devs {
		if d != mac && d != s.id {
			if err := p.RemoveDevice(ctx, d); err != nil {
				return err
			}
		}
	}
	if err := p.AddDevice(ctx, mac, "Computer", s.cfg.Mac.Addresses); err != nil {
		return err
	}
	for _, f := range s.cfg.Folders {
		if err := p.ShareSendOnly(ctx, f.ID, f.Label, f.Path, []string{mac}, 3600); err != nil {
			return err
		}
		// Never replace an ignore file the owner keeps there (for example
		// from an earlier Syncthing-Fork setup); its rules then apply.
		if b, err := os.ReadFile(filepath.Join(f.Path, ".stignore")); err == nil && !strings.HasPrefix(string(b), stsync.IgnoresMark) {
			continue
		}
		if err := p.SetIgnores(ctx, f.ID, stsync.DefaultIgnores); err != nil {
			return err
		}
	}
	return nil
}

// SyncFolderView is one folder's state for the notification and app.
type SyncFolderView struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	State string  `json:"state"` // checking | sending | up to date | waiting | problem
	Pct   float64 `json:"pct"`
}

func (s *SyncEngine) follow(p *stsync.Proc) {
	mac, _ := stsync.NormaliseID(s.cfg.Mac.Device)
	idle := time.Duration(s.cfg.IdleS) * time.Second
	t := time.NewTicker(time.Second)
	defer t.Stop()
	lastSeen, lastOut, lastAt := time.Now(), int64(-1), time.Now()
	var rate float64
	var base int64 // each window starts a fresh engine: its counters start at 0
	wasConnected, wasRelayed, doneStreak := false, false, 0
	for {
		select {
		case <-s.ctx.Done():
			if errors.Is(s.ctx.Err(), context.DeadlineExceeded) {
				s.StopWithReason("window")
			}
			return
		case <-p.Done():
			s.StopWithReason("error")
			return
		case <-t.C:
		}
		ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
		l, err := p.Link(ctx, mac)
		if err != nil {
			cancel()
			continue
		}
		if l.Connected {
			lastSeen = time.Now()
			if !wasConnected || l.Relayed != wasRelayed {
				path := "direct"
				if l.Relayed {
					path = "relay"
				}
				s.event(map[string]any{"type": "state", "state": "connected", "path": path})
			}
			if lastOut >= 0 {
				dt := time.Since(lastAt).Seconds()
				if dt > 0 {
					inst := float64(max(l.Out-lastOut, 0)) / dt
					rate = 0.7*rate + 0.3*inst
				}
			}
			lastOut, lastAt = l.Out, time.Now()
		} else if wasConnected {
			s.state("waiting", "")
		}
		wasConnected, wasRelayed = l.Connected, l.Relayed
		var views []SyncFolderView
		var need, total int64
		var needItems int
		complete := l.Connected
		// A window is complete only after every folder was scanned by
		// this engine run: before that, the Mac's completion reflects the
		// previous window and changes made since would be missed (#93).
		scans, scanErr := p.LastScans(ctx)
		for _, f := range s.cfg.Folders {
			v := SyncFolderView{ID: f.ID, Label: f.Label}
			st, err1 := p.FolderStatus(ctx, f.ID)
			c, err2 := p.Completion(ctx, f.ID, mac)
			switch {
			case err1 != nil || st.State == "error" || st.Error != "":
				v.State, complete = "problem", false
			case st.State == "scanning" || st.State == "scan-waiting":
				v.State, complete = "checking", false
			case scanErr != nil || scans[f.ID].Before(s.startAt.Truncate(time.Second)):
				v.State, complete = "checking", false
			case err2 != nil || c.RemoteState != "valid":
				v.State, complete = "waiting", false
			case c.NeedItems == 0 && c.NeedDeletes == 0 && c.NeedBytes == 0:
				v.State, v.Pct = "up to date", 100
			default:
				v.State, v.Pct, complete = "sending", c.Pct, false
			}
			if err2 == nil {
				need += c.NeedBytes
				total += c.GlobalBytes
				needItems += c.NeedItems
			}
			views = append(views, v)
		}
		cancel()
		s.sent.Store(max(l.Out-base, 0))
		eta := int64(-1)
		if rate > 1024 && need > 0 {
			eta = int64(float64(need) / rate)
		}
		s.event(map[string]any{"type": "sync", "connected": l.Connected, "relayed": l.Relayed, "need_bytes": need, "total_bytes": total,
			"need_files": needItems, "sent_bytes": s.sent.Load(), "rate": int64(rate), "eta_s": eta, "folders": views})
		s.event(map[string]any{"type": "progress", "bytes_served": s.sent.Load()})
		if complete {
			doneStreak++
		} else {
			doneStreak = 0
		}
		if doneStreak >= 3 {
			s.StopWithReason("done")
			return
		}
		if time.Since(lastSeen) > idle {
			s.StopWithReason("idle")
			return
		}
	}
}

func (s *SyncEngine) announce() {
	ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
	defer cancel()
	var scopes []string
	for _, f := range s.cfg.Folders {
		scopes = append(scopes, f.Label)
	}
	if err := s.mbox.Send(ctx, rendezvous.TServing, s.cfg.Job, rendezvous.Serving{Until: s.cfg.UntilMs, Scopes: scopes, Host: s.cfg.Host},
		time.Until(time.UnixMilli(s.cfg.UntilMs))+time.Minute); err != nil {
		s.event(map[string]any{"type": "log", "msg": "mailbox: could not announce synchronisation"})
	}
	// The computer may end the window early (it has everything, or its
	// owner cancelled).
	go s.mbox.Subscribe(s.ctx, time.Now().Add(-5*time.Second).Unix(), func(m rendezvous.Message) {
		if m.Job == s.cfg.Job && m.Type == rendezvous.TDone {
			s.StopWithReason("done")
		}
	})
}

// DeviceID is the engine's device ID once started.
func (s *SyncEngine) DeviceID() string { return s.id }

// SentBytes is what this window sent to the computer.
func (s *SyncEngine) SentBytes() int64 { return s.sent.Load() }

// StopWithReason ends the window: stopped, system, conditions, revoked,
// permission, idle, done or window. The engine process exits.
// It returns at once (safe on Android's main thread); the "ended" event
// follows when the engine has exited.
func (s *SyncEngine) StopWithReason(reason string) {
	s.endCause.CompareAndSwap("", reason)
	s.stopAt.CompareAndSwap(0, time.Now().UnixMilli())
	go s.finish(reason)
}

// Pid is the engine process (0 before it started); for measurements.
func (s *SyncEngine) Pid() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc == nil {
		return 0
	}
	return s.proc.Pid()
}

// WaitEnded blocks until the window has ended and the engine has exited, or
// for at most timeoutMs. It reports whether it ended.
func (s *SyncEngine) WaitEnded(timeoutMs int64) bool {
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for time.Now().Before(deadline) {
		if s.gone.Load() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return s.gone.Load()
}

// Stop ends the window (owner Stop).
func (s *SyncEngine) Stop() { s.StopWithReason("stopped") }

// EndCause is why the window ended, or "".
func (s *SyncEngine) EndCause() string { c, _ := s.endCause.Load().(string); return c }

// ExpiresAtUnixMs is the window's end.
func (s *SyncEngine) ExpiresAtUnixMs() int64 { return s.cfg.UntilMs }

// NetworkChanged is a hint; the engine reconnects by itself.
func (s *SyncEngine) NetworkChanged() {}

func (s *SyncEngine) finish(reason string) {
	if !s.ended.CompareAndSwap(false, true) {
		return
	}
	s.endCause.CompareAndSwap("", reason)
	cause := s.EndCause()
	s.mu.Lock()
	p, pcancel := s.proc, s.pcancel
	s.mu.Unlock()
	if p != nil {
		p.Stop()
		_ = os.Remove(s.pidFile())
	}
	if pcancel != nil {
		pcancel()
	}
	if s.mbox != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = s.mbox.Send(ctx, rendezvous.TEnded, s.cfg.Job, rendezvous.Ended{Reason: cause}, 24*time.Hour)
		if cause == "stopped" {
			_ = s.mbox.Send(ctx, rendezvous.TStopped, s.cfg.Job, nil, 7*24*time.Hour)
		}
		cancel()
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.gone.Store(true)
	stopMs := int64(-1)
	if at := s.stopAt.Load(); at > 0 {
		stopMs = time.Now().UnixMilli() - at
	}
	s.event(map[string]any{"type": "state", "state": "ended", "reason": cause, "stop_ms": stopMs, "sent_bytes": s.sent.Load()})
}

func (s *SyncEngine) state(st, reason string) {
	s.event(map[string]any{"type": "state", "state": st, "reason": reason})
}

func (s *SyncEngine) event(m map[string]any) {
	b, _ := json.Marshal(m)
	s.ui.OnEvent(string(b))
}

// SyncCleanFolders removes the .stignore file the engine keeps in each of
// these folders (personal SyncFolderConfig JSON), but only one Companion
// wrote (it starts with stsync.IgnoresMark). Called when synchronisation
// is turned off, a folder is no longer chosen, or the computer is removed,
// so nothing of the engine stays in the owner's folders. Returns how many
// files it removed.
func SyncCleanFolders(foldersJSON string) int {
	var fs []SyncFolderConfig
	if json.Unmarshal([]byte(foldersJSON), &fs) != nil {
		return 0
	}
	n := 0
	for _, f := range fs {
		if !filepath.IsAbs(f.Path) {
			continue
		}
		p := filepath.Join(filepath.Clean(f.Path), ".stignore")
		b, err := os.ReadFile(p)
		if err == nil && strings.HasPrefix(string(b), stsync.IgnoresMark) && os.Remove(p) == nil {
			n++
		}
	}
	return n
}
