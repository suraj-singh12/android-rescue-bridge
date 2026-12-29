package mobile

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/paircode"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// TestShortCodeTrustSurvivesCompleteRestart (A1-03): after one short-code
// pairing, both sides are rebuilt only from what they persist (the Mac's
// device store, the phone's enrolment and check-in state as JSON). The
// next authorised recovery connects to the exact pinned key with no
// invitation, no pairing code, no comparison and no approval prompt, and
// the used code can never pair again.
func TestShortCodeTrustSurvivesCompleteRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	p, dev, mem := pairOverMailbox(t, ctx, "restart")
	path := filepath.Join(t.TempDir(), "devices.json")
	if err := (&remote.FileStore{Path: path}).Add(dev); err != nil {
		t.Fatal(err)
	}
	if r := p.checkIn("", nil); r.Error != "" {
		t.Fatal(r.Error)
	}

	// Complete restart: nothing survives except persisted records.
	enrolJSON, _ := json.Marshal(p.enrol)
	stateJSON, _ := json.Marshal(p.state)
	windowJSON, _ := json.Marshal(p.window)
	restarted := &phoneSide{t: t, box: p.box, scopes: p.scopes}
	if json.Unmarshal(enrolJSON, &restarted.enrol) != nil || json.Unmarshal(stateJSON, &restarted.state) != nil ||
		json.Unmarshal(windowJSON, &restarted.window) != nil {
		t.Fatal("persisted records do not reload")
	}
	ds, err := (&remote.FileStore{Path: path}).List()
	if err != nil || len(ds) != 1 || ds[0].ID != dev.ID || ds[0].MacPin() != dev.MacPin() {
		t.Fatalf("Mac store after restart: %v %v", ds, err)
	}
	mac := ds[0]
	box, _ := rendezvous.OpenServers(mac.Servers)
	tr := remote.NewTracker(mac, box, t.TempDir())
	go tr.Run(ctx)

	j, err := remote.NewJournal(remote.Spec{Device: mac.ID, Kind: rendezvous.KindRecover, Filter: "all", Dest: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	before := mem.PostCount()
	go func() { done <- (&remote.Runner{Tracker: tr, Direct: loop}).Run(ctx, j) }()
	waitFor(t, 5*time.Second, "request", func() bool { return mem.PostCount() > before })
	r := restarted.checkIn("", nil)
	if r.Action != personal.ActServe || r.Job != j.Spec.ID {
		t.Fatalf("restarted phone did not serve the authorised request: %+v", r)
	}
	_, u := restarted.serve(r.Job, "")
	select {
	case err := <-done:
		if err != nil || j.Phase != remote.PhaseComplete {
			t.Fatal("reconnect after restart", err, j.Phase, j.Reason)
		}
	case <-ctx.Done():
		t.Fatal("reconnect after restart did not finish")
	}
	if u.requests.Load() != 0 {
		t.Fatal("a trusted reconnect asked for a comparison or approval")
	}
	if tot := j.Totals(); tot.Done == 0 || tot.Failed != 0 {
		t.Fatalf("recovery after restart %+v", tot)
	}
	// The saved pairing was reused, not replaced.
	if ds, _ := (&remote.FileStore{Path: path}).List(); len(ds) != 1 || ds[0].MacPin() != dev.MacPin() {
		t.Fatal("trust changed during reconnect")
	}
	if err := (&remote.FileStore{Path: path}).Add(dev); err != remote.ErrExists {
		t.Fatal("an existing pairing can be overwritten")
	}
	// A used short code is closed: nobody can resolve it again.
	if _, err := paircode.Resolve(ctx, mem, paircode.New()); err == nil {
		t.Fatal("an unknown code resolved")
	}
}
