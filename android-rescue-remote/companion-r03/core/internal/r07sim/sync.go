package r07sim

// R0.12: the simulated phone runs Companion's embedded synchronisation
// engine code (mobile.SyncEngine) with a real Syncthing program, exactly
// as the app does, but on this computer. Simulation only.

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/mobile"
)

// Sync is the simulated owner's synchronisation choice.
type Sync struct {
	Binary  string
	Home    string
	Folders []mobile.SyncFolderConfig
	// Listen is the engine's simulation address (loopback TCP or a
	// private relay://); Relays keeps relaying on.
	Listen []string
	Relays bool
	// Enabled, WifiOnly and ChargingOnly are the owner's switches.
	Enabled, WifiOnly, ChargingOnly bool
	Window                          time.Duration // default 30 min
	IdleS                           int
	// Events receives the engine's events (JSON).
	Events func(string)

	mu      sync.Mutex
	device  string
	current *mobile.SyncEngine
	Windows []string // end causes, newest last
}

type syncUI struct {
	done chan string
	ev   func(string)
}

func (u *syncUI) OnApprovalRequest(int, string, string, string) {}
func (u *syncUI) OnEvent(j string) {
	if u.ev != nil {
		u.ev(j)
	}
	var e struct{ Type, State, Reason string }
	if json.Unmarshal([]byte(j), &e) == nil && e.Type == "state" && e.State == "ended" {
		select {
		case u.done <- e.Reason:
		default:
		}
	}
}

// Set changes the simulated owner's choice; the next check-in sends it.
func (s *Sync) Set(enabled bool, folders []mobile.SyncFolderConfig) {
	s.mu.Lock()
	was := s.Enabled
	s.Enabled = enabled
	if folders != nil {
		s.Folders = folders
	}
	fs := s.Folders
	s.mu.Unlock()
	if was && !enabled {
		go func() { // as the app does: after the window has ended
			for s.Running() {
				time.Sleep(100 * time.Millisecond)
			}
			b, _ := json.Marshal(fs)
			mobile.SyncCleanFolders(string(b))
		}()
	}
}

// Stop is the owner's Stop on the notification.
func (s *Sync) Stop() {
	s.mu.Lock()
	e := s.current
	s.mu.Unlock()
	if e != nil {
		e.StopWithReason("stopped")
	}
}

// EnginePid is the running window's engine process, or 0 (measurements).
func (s *Sync) EnginePid() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return 0
	}
	return s.current.Pid()
}

// Causes returns how each window ended, oldest first.
func (s *Sync) Causes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.Windows...)
}

// Running reports whether a window is open.
func (s *Sync) Running() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.current != nil }

func (s *Sync) input(p *Phone) *personal.SyncInput {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.device == "" {
		id, err := mobile.SyncIdentity(s.Binary, s.Home, "")
		if err != nil {
			p.logf("sim phone: sync identity: %v", err)
			return nil
		}
		s.device = id
	}
	o := &rendezvous.SyncOffer{Device: s.device, Folders: []rendezvous.SyncFolder{}, Addresses: s.Listen}
	if s.Enabled {
		for _, f := range s.Folders {
			o.Folders = append(o.Folders, rendezvous.SyncFolder{ID: f.ID, Label: f.Label})
		}
	}
	return &personal.SyncInput{Enabled: s.Enabled, WifiOnly: s.WifiOnly, ChargingOnly: s.ChargingOnly, Offer: o}
}

// serveSync runs one synchronisation window (job "" = owner-started).
func (p *Phone) serveSync(ctx context.Context, job string) string {
	s := p.Sync
	p.mu.Lock()
	mac := p.state.SyncMac
	p.mu.Unlock()
	if s == nil || mac == nil {
		return "error"
	}
	w := s.Window
	if w <= 0 {
		w = 30 * time.Minute
	}
	s.mu.Lock()
	cfg := map[string]any{"binary": s.Binary, "home": s.Home, "folders": s.Folders, "mac": mac,
		"until_ms": time.Now().Add(w).UnixMilli(), "idle_seconds": s.IdleS, "offline": true, "listen": s.Listen, "relays": s.Relays,
		"host": "simulated"}
	s.mu.Unlock()
	if job != "" {
		cfg["job"], cfg["personal_window"], cfg["mailbox"] = job, p.window, p.Servers
	}
	b, _ := json.Marshal(cfg)
	u := &syncUI{done: make(chan string, 1), ev: s.Events}
	e, err := mobile.NewSyncEngine(string(b), u)
	if err != nil {
		p.logf("sim phone: sync: %v", err)
		return "error"
	}
	s.mu.Lock()
	s.current = e
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.current = nil; s.mu.Unlock() }()
	if err := e.Start(); err != nil {
		p.logf("sim phone: sync start: %v", err)
		return "error"
	}
	p.logf("sim phone: synchronising (%s)", job)
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			e.StopWithReason("system")
			e.WaitEnded(15000)
			return "system"
		case cause := <-u.done:
			s.mu.Lock()
			s.Windows = append(s.Windows, cause)
			s.mu.Unlock()
			return cause
		case <-t.C:
			p.mu.Lock()
			off := p.offline
			p.mu.Unlock()
			s.mu.Lock()
			enabled := s.Enabled
			s.mu.Unlock()
			if off {
				e.StopWithReason("system")
			} else if !enabled {
				e.StopWithReason("stopped") // turning synchronisation off ends the window at once
			}
		}
	}
}

// SyncNow is the owner's "Synchronise now" on the phone.
func (p *Phone) SyncNow(ctx context.Context) {
	go p.serveSync(ctx, "")
}
