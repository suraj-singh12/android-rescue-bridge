package mobile

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/paircode"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

var loop = transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}

// phoneSide models what the Android app persists between processes.
type phoneSide struct {
	t      *testing.T
	box    string
	window phone.PersonalWindow
	state  personal.State
	enrol  personal.Enrolment
	scopes map[string]string
}

func (p *phoneSide) checkIn(presence string, mutate func(*personal.Input)) personal.Result {
	in := personal.Input{Enrolment: p.enrol, State: p.state, PresenceEveryS: 1,
		Presence: rendezvous.Presence{Battery: 80, Charging: true, Network: "wifi", Unmetered: true, CheckinS: 900, Folders: 2}}
	if mutate != nil {
		mutate(&in)
	}
	b, _ := json.Marshal(in)
	var r personal.Result
	if err := json.Unmarshal([]byte(CheckIn(string(b))), &r); err != nil {
		p.t.Fatal(err)
	}
	p.state = r.State
	return r
}

// serve starts the visible serving session the app would start.
func (p *phoneSide) serve(job string, extra string) (*Session, *ui) {
	w, _ := json.Marshal(p.window)
	u := &ui{}
	cfg := `{"scopes":["DCIM","Documents"],"ttl_seconds":600,"stun":[],"loopback_candidates":true,"host":"foreground",` +
		`"mailbox":["` + p.box + `"],"job":"` + job + `","personal_window":` + string(w) + extra + `}`
	s, err := NewSession(cfg, &dirFS{roots: p.scopes}, u)
	if err != nil {
		p.t.Fatal(err)
	}
	u.sess = s
	p.t.Cleanup(s.Stop)
	if err := s.Start(); err != nil {
		p.t.Fatal(err)
	}
	return s, u
}

func pairOverMailbox(t *testing.T, ctx context.Context, name string) (*phoneSide, remote.Device, *rendezvous.Memory) {
	t.Helper()
	mem := &rendezvous.Memory{}
	base := rendezvous.RegisterMemory(name, mem)
	p := &phoneSide{t: t, box: base, window: phone.PersonalWindow{Seed: make([]byte, 32), Secret: make([]byte, 16)}}
	rand.Read(p.window.Seed)
	rand.Read(p.window.Secret)
	w, _ := json.Marshal(p.window)
	s, u, scopes := newPhone(t, "", `,"mailbox":["`+base+`"],"personal_window":`+string(w))
	p.scopes = scopes
	inv := s.Invite()
	if !strings.HasPrefix(inv, "ARRP-") {
		t.Fatal("missing legacy simulation invitation")
	}
	// Exercise the same one-shot bootstrap against the synthetic mailbox.
	s.pairCode = paircode.New()
	short := s.Invite()
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	resolved, e := paircode.Resolve(ctx, mem, short)
	if e != nil || resolved != inv {
		t.Fatal("short pairing bootstrap", e)
	}
	inv = resolved
	var shown string
	dev, err := remote.Pair(ctx, inv, "Test phone", loop, func(sas string) { shown = sas })
	if err != nil {
		t.Fatal("pair", err)
	}
	u.mu.Lock()
	same := u.requests.Load() == 1 && shown != "" && shown == u.sas
	u.mu.Unlock()
	if !same {
		t.Fatal("pairing did not show the same code on both ends")
	}
	s.Stop()
	pin := dev.MacPin()
	p.window.Pin = pin[:]
	p.enrol = personal.Enrolment{Seed: p.window.Seed, Secret: p.window.Secret, MacPin: pin[:], Servers: []string{base}, Since: time.Now().Unix() - 1}
	return p, dev, mem
}

func waitFor(t *testing.T, d time.Duration, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for " + what)
}

func TestPersistentRecoveryLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	p, dev, mem := pairOverMailbox(t, ctx, "lifecycle")

	// Computer: track availability.
	store := &remote.FileStore{Path: filepath.Join(t.TempDir(), "devices.json")}
	if err := store.Add(dev); err != nil {
		t.Fatal(err)
	}
	if err := store.Add(dev); err != remote.ErrExists {
		t.Fatal("an existing pairing was replaced")
	}
	box, _ := rendezvous.OpenServers(dev.Servers)
	tr := remote.NewTracker(dev, box, t.TempDir())
	go tr.Run(ctx)

	// Phone: first check-in after enabling ongoing recovery.
	if r := p.checkIn("", nil); r.Error != "" || !r.PostedPresence || r.Action != personal.ActNone {
		t.Fatalf("first check-in %+v", r)
	}
	waitFor(t, 5*time.Second, "online", func() bool { return tr.Status().State == "online" })

	// Computer: request recovery of everything while the phone is idle.
	dest := t.TempDir()
	j, err := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindRecover, Filter: "all", Dest: dest})
	if err != nil {
		t.Fatal(err)
	}
	run := &remote.Runner{Tracker: tr, Direct: loop}
	done := make(chan error, 1)
	before := mem.PostCount()
	go func() { done <- run.Run(ctx, j) }()
	waitFor(t, 5*time.Second, "request posted", func() bool { return mem.PostCount() > before })

	// Phone: the next check-in sees the request and decides to serve.
	r := p.checkIn("", nil)
	if r.Action != personal.ActServe || r.Job != j.Spec.ID || r.Kind != rendezvous.KindRecover {
		t.Fatalf("expected serve, got %+v", r)
	}
	s, u := p.serve(r.Job, "")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("job", err, j.Reason)
		}
	case <-ctx.Done():
		t.Fatal("job did not finish", j.Phase, j.Reason)
	}
	tot := j.Totals()
	if j.Phase != remote.PhaseComplete || tot.Pending != 0 || tot.Failed != 0 || tot.Done == 0 {
		t.Fatalf("job %s %+v", j.Phase, tot)
	}
	if u.requests.Load() != 0 {
		t.Fatal("trusted recovery prompted the owner")
	}
	for _, it := range j.Items {
		if _, err := os.Stat(it.SavedAs); err != nil {
			t.Fatal("missing recovered file")
		}
	}
	s.StopWithReason("window")
	p.state.Served(r.Job, "window", time.Now())

	// Completed jobs are never served again, even if replayed.
	if r := p.checkIn("", nil); r.Action != personal.ActNone || p.state.Jobs[j.Spec.ID].Status != personal.JobDone {
		t.Fatalf("done job served again: %+v %+v", r, p.state.Jobs[j.Spec.ID])
	}

	// Pause and restrictions are reported, not served.
	j2, _ := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindRecover, Filter: "documents", Dest: t.TempDir()})
	ctx2, stop2 := context.WithCancel(ctx)
	go run.Run(ctx2, j2)
	before = mem.PostCount()
	waitFor(t, 5*time.Second, "second request", func() bool { return mem.PostCount() > before })
	if r := p.checkIn("", func(in *personal.Input) { in.Paused = true }); r.Action != personal.ActNone {
		t.Fatal("served while paused")
	}
	waitFor(t, 5*time.Second, "paused status", func() bool { return tr.Status().State == "paused" })
	if r := p.checkIn("", func(in *personal.Input) { in.Blocked = true; in.Presence.Restrictions = []string{"notifications"} }); r.Action != personal.ActNone {
		t.Fatal("served while blocked")
	}
	waitFor(t, 5*time.Second, "restricted status", func() bool { return tr.Status().State == "restricted" })
	stop2()

	// Forget on the computer reaches the phone at its next check-in.
	if err := remote.Forget(ctx, store, dev.ID); err != nil {
		t.Fatal(err)
	}
	if r := p.checkIn("", nil); r.Action != personal.ActForget {
		t.Fatalf("forget not seen: %+v", r)
	}
}

func TestPersistentStopAndEmergencyCode(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	p, dev, _ := pairOverMailbox(t, ctx, "stop")
	big := filepath.Join(p.scopes["Documents"], "large.bin")
	f, _ := os.Create(big)
	f.Truncate(96 << 20)
	f.Close()
	box, _ := rendezvous.OpenServers(dev.Servers)
	tr := remote.NewTracker(dev, box, "")
	go tr.Run(ctx)
	j, _ := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindRecover, Filter: "selected", Dest: t.TempDir(),
		Items: []desktop.Item{{Scope: "Documents", Path: "large.bin"}}})
	run := &remote.Runner{Tracker: tr, Direct: loop}
	done := make(chan error, 1)
	go func() { done <- run.Run(ctx, j) }()
	time.Sleep(200 * time.Millisecond)
	r := p.checkIn("", nil)
	if r.Action != personal.ActServe {
		t.Fatalf("%+v", r)
	}
	s, _ := p.serve(r.Job, "")
	waitFor(t, 20*time.Second, "copying", func() bool { return s.agent.Stats.BytesServed.Load() > 1<<20 })
	start := time.Now()
	s.StopWithReason("stopped") // owner taps Stop in the notification
	select {
	case err := <-done:
		if err != remote.ErrStoppedOnPhone || j.Phase != remote.PhaseStopped {
			t.Fatalf("want stopped, got %v %s", err, j.Phase)
		}
	case <-ctx.Done():
		t.Fatal("stop not honoured")
	}
	if el := time.Since(start); el > 10*time.Second {
		t.Fatal("stop took", el)
	}
	if entries, _ := os.ReadDir(j.Spec.Dest); len(entries) != 1 { // only .arr-jobs and partial dir allowed
		for _, e := range entries {
			if e.Name() != ".arr-jobs" && e.Name() != ".arr-partial" {
				t.Fatal("published after stop:", e.Name())
			}
		}
	}
	p.state.Served(r.Job, "stopped", time.Now())
	if r := p.checkIn("", nil); r.Action == personal.ActServe {
		t.Fatal("stopped job served again")
	}

	// Emergency stop code from any computer ends ongoing recovery.
	code := NewStopCode()
	kj, err := StopKeysJSON(code)
	if err != nil {
		t.Fatal(err)
	}
	var k rendezvous.StopKeys
	json.Unmarshal([]byte(kj), &k)
	p.enrol.Stop = &k
	if r := p.checkIn("", nil); r.Action == personal.ActStop {
		t.Fatal("stop without code use")
	}
	if err := rendezvous.PostStop(ctx, box, code, time.Now()); err != nil {
		t.Fatal(err)
	}
	if r := p.checkIn("", nil); r.Action != personal.ActStop {
		t.Fatalf("emergency stop not honoured: %+v", r)
	}
}

func TestPersistentIdleWindowAndExpiry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	p, dev, _ := pairOverMailbox(t, ctx, "idle")
	box, _ := rendezvous.OpenServers(dev.Servers)
	ch := dev.Channel(box)
	if err := ch.Send(ctx, rendezvous.TRequest, "job-idle-000001", rendezvous.Request{Kind: rendezvous.KindRecover}, time.Hour); err != nil {
		t.Fatal(err)
	}
	r := p.checkIn("", nil)
	if r.Action != personal.ActServe {
		t.Fatal(r)
	}
	// Computer asleep: nobody connects; the window ends itself as idle.
	s, _ := p.serve(r.Job, `,"idle_serve_seconds":2`)
	waitFor(t, 10*time.Second, "idle end", func() bool { return s.State() != "active" })
	if s.EndCause() != "idle" {
		t.Fatal("cause", s.EndCause())
	}
	p.state.Served(r.Job, "idle", time.Now())
	if r := p.checkIn("", nil); r.Action == personal.ActServe {
		t.Fatal("idle job retried immediately; expected spacing")
	}
	// Consent period over: the app is told to end ongoing recovery.
	p.enrol.Until = time.Now().Add(-time.Second).UnixMilli()
	if r := p.checkIn("", nil); r.Action != personal.ActExpire {
		t.Fatal("expiry", r)
	}
}

func TestBackupPreferencesEnforcedOnPhone(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	p, dev, _ := pairOverMailbox(t, ctx, "backup")
	box, _ := rendezvous.OpenServers(dev.Servers)
	tr := remote.NewTracker(dev, box, "")
	go tr.Run(ctx)
	dest := t.TempDir()
	run := &remote.Runner{Tracker: tr, Direct: loop, Logf: func(f string, a ...any) { t.Logf(time.Now().Format("05.000 ")+f, a...) }}
	backup := func() (*remote.Journal, chan error) {
		j, err := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindBackup, Filter: "all", Dest: dest})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- run.Run(ctx, j) }()
		time.Sleep(150 * time.Millisecond)
		return j, done
	}
	j, done := backup()
	// Owner has not enabled scheduled copies: never served.
	if r := p.checkIn("", nil); r.Action == personal.ActServe {
		t.Fatal("backup served without owner preference")
	}
	p.enrol.Backup = &rendezvous.Backup{Enabled: true, WifiOnly: true, ChargingOnly: true}
	if r := p.checkIn("", func(in *personal.Input) { in.Presence.Charging = false }); r.Action == personal.ActServe {
		t.Fatal("backup served while not charging")
	}
	r := p.checkIn("", nil)
	if r.Action != personal.ActServe || r.Kind != rendezvous.KindBackup {
		t.Fatal(r)
	}
	s, _ := p.serve(r.Job, "")
	if err := <-done; err != nil || j.Phase != remote.PhaseComplete {
		t.Fatal(err, j.Phase)
	}
	first := j.Totals()
	s.StopWithReason("window")
	p.state.Served(r.Job, "window", time.Now())

	// Incremental: unchanged files are skipped; one changed file is
	// fetched as a new version, never replacing the earlier copy.
	changed := filepath.Join(p.scopes["Documents"], "notes.txt")
	if err := os.WriteFile(changed, []byte("changed synthetic content"), 0o600); err != nil {
		t.Fatal(err)
	}
	j2, done2 := backup()
	r = p.checkIn("", nil)
	if r.Action != personal.ActServe {
		t.Fatal(r)
	}
	p.serve(r.Job, "")
	if err := <-done2; err != nil {
		t.Fatal(err)
	}
	second := j2.Totals()
	if second.Done != 1 || second.Skipped != first.Done+first.Skipped-1 {
		t.Fatalf("incremental: first %+v second %+v", first, second)
	}
	if _, err := os.Stat(filepath.Join(dest, ".arr-backup", "receipts", j2.Spec.ID+".json")); err != nil {
		t.Fatal("receipt", err)
	}
}
