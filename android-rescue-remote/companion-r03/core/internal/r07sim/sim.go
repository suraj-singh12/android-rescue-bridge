// Package r07sim simulates an enrolled phone for R0.7 host rehearsals and
// screenshots: it checks in on a timer and serves synthetic folders when
// the computer asks, using the same check-in, mailbox and ICE code as the
// Android core. It is a simulation, never evidence about a real phone.
package r07sim

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// Phone is one simulated enrolled phone.
type Phone struct {
	Name     string
	Scopes   map[string]string
	Servers  []string
	Interval time.Duration // check-in spacing
	Direct   transport.DirectConfig
	Presence rendezvous.Presence
	Logf     func(string, ...any)
	// Fallback: the simulated owner allowed the mailbox fallback (R0.8).
	Fallback bool
	// Owner answers a file-management request (R0.10): the scopes opened
	// for changes and for how long, or ok=false to decline. Nil declines.
	// This stands in for the owner's tap on the phone (simulation only).
	Owner func(job string) (scopes []string, d time.Duration, ok bool)
	// Asked counts change requests shown to the simulated owner.
	Asked int
	// Shared (R0.11): approved windows serve these volumes as all shared
	// storage instead of the folders; Owner then names volumes.
	Shared []phone.SharedRoot
	// Sync (R0.12): synchronisation with the embedded engine.
	Sync *Sync

	mu      sync.Mutex
	enrol   personal.Enrolment
	window  *phone.PersonalWindow
	state   personal.State
	paused  bool
	offline bool
	Served  int
}

// Enrol creates matching phone and computer records (as pairing would).
func (p *Phone) Enrol() remote.Device {
	phoneSeed, macSeed, secret := make([]byte, 32), make([]byte, 32), make([]byte, 16)
	rand.Read(phoneSeed)
	rand.Read(macSeed)
	rand.Read(secret)
	fp, _ := rendezvous.KeyFingerprint(ed25519.NewKeyFromSeed(phoneSeed).Public().(ed25519.PublicKey))
	d := remote.Device{Seed: macSeed, Pin: fp, ID: remote.DeviceID(fp), Name: p.Name, Servers: p.Servers,
		Paired: time.Now().Unix(), Source: "simulated"}
	copy(d.Secret[:], secret)
	mac := d.MacPin()
	p.enrol = personal.Enrolment{Seed: phoneSeed, Secret: secret, MacPin: mac[:], Servers: p.Servers,
		Since: time.Now().Unix() - 1, Until: time.Now().Add(90 * 24 * time.Hour).UnixMilli(),
		Backup: &rendezvous.Backup{Enabled: true, WifiOnly: true, ChargingOnly: false}}
	p.window = &phone.PersonalWindow{Seed: phoneSeed, Secret: secret, Pin: mac[:]}
	return d
}

// SetPaused and SetOffline change the simulated phone's situation.
func (p *Phone) SetPaused(v bool)  { p.mu.Lock(); p.paused = v; p.mu.Unlock() }
func (p *Phone) SetOffline(v bool) { p.mu.Lock(); p.offline = v; p.mu.Unlock() }

func (p *Phone) logf(f string, a ...any) {
	if p.Logf != nil {
		p.Logf(f, a...)
	}
}

// Run checks in every Interval until ctx ends.
func (p *Phone) Run(ctx context.Context) {
	box, err := rendezvous.OpenServers(p.Servers)
	if err != nil {
		p.logf("sim phone: %v", err)
		return
	}
	if p.Interval <= 0 {
		p.Interval = 15 * time.Minute
	}
	t := time.NewTicker(p.Interval)
	defer t.Stop()
	for {
		p.mu.Lock()
		off, paused := p.offline, p.paused
		in := personal.Input{Enrolment: p.enrol, State: p.state, Presence: p.Presence, Paused: paused, PresenceEveryS: 60}
		p.mu.Unlock()
		if p.Sync != nil && !off {
			in.Sync = p.Sync.input(p)
		}
		if !off {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			r := personal.CheckIn(cctx, box, in, time.Now())
			cancel()
			p.mu.Lock()
			p.state = r.State
			p.mu.Unlock()
			if r.Action == personal.ActAsk {
				p.mu.Lock()
				p.Asked++
				p.mu.Unlock()
				var scopes []string
				var d time.Duration
				ok := false
				if p.Owner != nil {
					scopes, d, ok = p.Owner(r.Job)
				}
				ch, _ := p.enrol.Channel(box)
				if !ok {
					_ = ch.Send(ctx, rendezvous.TEnded, r.Job, rendezvous.Ended{Reason: "declined"}, time.Hour)
					p.mu.Lock()
					p.state.Served(r.Job, "denied", time.Now())
					p.mu.Unlock()
					continue
				}
				cause := p.serveChange(ctx, box, r.Job, &phone.Change{Scopes: scopes, Until: time.Now().Add(d)})
				p.mu.Lock()
				p.state.Served(r.Job, cause, time.Now())
				p.Served++
				p.mu.Unlock()
				continue
			}
			if r.Action == personal.ActServe {
				var cause string
				if r.Kind == rendezvous.KindSync {
					cause = p.serveSync(ctx, r.Job)
				} else {
					cause = p.serve(ctx, box, r.Job)
				}
				p.mu.Lock()
				p.state.Served(r.Job, cause, time.Now())
				p.Served++
				p.mu.Unlock()
				continue // check again at once, like the continuation job
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (p *Phone) serve(ctx context.Context, box rendezvous.Mailbox, job string) string {
	return p.serveChange(ctx, box, job, nil)
}

// serveChange serves one window; change is the owner's approval for file
// management (nil: read-only recovery).
func (p *Phone) serveChange(ctx context.Context, box rendezvous.Mailbox, job string, change *phone.Change) string {
	var src interface {
		phone.Source
		phone.Writer
	}
	var err error
	if change != nil && len(p.Shared) > 0 {
		src, err = phone.NewSharedSource(p.Shared)
	} else {
		src, err = phone.NewDirSource(p.Scopes)
	}
	if err != nil {
		return "error"
	}
	ttl := 30 * time.Minute
	if change != nil {
		change.Writer = src
		ttl = max(time.Until(change.Until), time.Minute)
	}
	a, err := phone.New(phone.Config{Window: p.window, Source: src, TTL: ttl, Change: change,
		Approver: func(context.Context, phone.ApprovalRequest) bool { return false }})
	if err != nil {
		p.logf("sim phone: %v", err)
		return "error"
	}
	defer a.Revoke()
	ch, _ := p.enrol.Channel(box)
	cfg := p.Direct
	cfg.MaxCandidates, cfg.ConnectTimeout = 12, 25*time.Second
	l := &transport.PhoneListener{Me: a.Identity(), P2P: &cfg,
		SignalDial: func(ctx context.Context) (transport.Signaler, error) {
			return transport.DialMailboxSignal(ctx, ch, job)
		},
		Serve: func(ctx context.Context, c net.Conn, kind, detail string) { _ = a.ServeConn(ctx, c) }}
	lctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go l.Run(lctx)
	announce := func() {
		_ = ch.Send(ctx, rendezvous.TServing, job, rendezvous.Serving{Until: a.Invite().Expires.UnixMilli(), Host: "simulated"}, time.Hour)
	}
	announce()
	p.logf("sim phone: serving %s", job)
	done := make(chan struct{}, 1)
	var fb *personal.Fallback
	if p.Fallback {
		fb = &personal.Fallback{Agent: a, Ch: ch, Job: job}
		fb.Start(lctx)
	}
	go ch.Subscribe(lctx, time.Now().Add(-5*time.Second).Unix(), func(m rendezvous.Message) {
		if m.Job != job {
			return
		}
		switch m.Type {
		case rendezvous.TDone:
			select {
			case done <- struct{}{}:
			default:
			}
		case rendezvous.TFbList, rendezvous.TFbGet:
			if fb != nil {
				fb.Offer(m)
			}
		}
	})
	idle := time.Now()
	last := int64(-1)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return "system"
		case <-done:
			_ = ch.Send(ctx, rendezvous.TEnded, job, rendezvous.Ended{Reason: "done"}, time.Hour)
			return "done"
		case <-a.Done():
			_ = ch.Send(context.Background(), rendezvous.TEnded, job, rendezvous.Ended{Reason: "window"}, time.Hour)
			return "window"
		case <-tick.C:
			if b := a.Stats.BytesServed.Load(); b != last || a.Stats.ActiveConns.Load() > 0 {
				last, idle = b, time.Now()
			}
			if i := time.Since(idle); i > 20*time.Second && i < 21*time.Second {
				announce()
			}
			if time.Since(idle) > 45*time.Second {
				_ = ch.Send(ctx, rendezvous.TEnded, job, rendezvous.Ended{Reason: "idle"}, time.Hour)
				return "idle"
			}
		}
	}
}

// RemoveComputer is the owner removing the computer on the phone: the
// computer is told over the paired channel (R0.12 tests).
func (p *Phone) RemoveComputer(ctx context.Context) error {
	box, err := rendezvous.OpenServers(p.Servers)
	if err != nil {
		return err
	}
	ch, err := p.enrol.Channel(box)
	if err != nil {
		return err
	}
	p.SetOffline(true)
	return ch.Send(ctx, rendezvous.TRevoked, "", nil, 24*time.Hour)
}
