package mobile

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/stsync"
)

const testMacID = "MFZWI3D-BONSGYC-YLTMRWG-C43ENR5-QXGZDMM-FZWI3DP-BONSGYY-LTMRWAD"

type evUI struct{ events chan string }

func (u *evUI) OnApprovalRequest(int, string, string, string) {}
func (u *evUI) OnEvent(j string) {
	select {
	case u.events <- j:
	default:
	}
}

func syncCfg(t *testing.T, bin string, mutate func(map[string]any)) string {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "DCIM"), 0o700)
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	c := map[string]any{"binary": bin, "home": filepath.Join(dir, "st"), "tmp": filepath.Join(dir, "tmp"),
		"folders":  []map[string]string{{"id": "arr-cam1", "label": "Camera", "path": filepath.Join(dir, "DCIM")}},
		"mac":      map[string]any{"device": testMacID, "addresses": []string{"tcp://127.0.0.1:9"}},
		"until_ms": time.Now().Add(10 * time.Minute).UnixMilli(), "offline": true, "listen": []string{fmt.Sprintf("tcp://127.0.0.1:%d", port)}}
	if mutate != nil {
		mutate(c)
	}
	b, _ := json.Marshal(c)
	return string(b)
}

func TestSyncEngineRefusesUnsafeConfig(t *testing.T) {
	ui := &evUI{events: make(chan string, 64)}
	cases := map[string]func(map[string]any){
		"no folders":    func(c map[string]any) { c["folders"] = []any{} },
		"relative path": func(c map[string]any) { c["folders"] = []map[string]string{{"id": "a", "label": "A", "path": "DCIM"}} },
		"missing folder": func(c map[string]any) {
			c["folders"] = []map[string]string{{"id": "a", "label": "A", "path": "/nonexistent/x"}}
		},
		"id with slash":   func(c map[string]any) { c["folders"] = []map[string]string{{"id": "a/b", "label": "A", "path": "/"}} },
		"no computer":     func(c map[string]any) { c["mac"] = map[string]any{"device": "ABC"} },
		"window too long": func(c map[string]any) { c["until_ms"] = time.Now().Add(5 * time.Hour).UnixMilli() },
		"window over":     func(c map[string]any) { c["until_ms"] = time.Now().UnixMilli() },
		"listen online":   func(c map[string]any) { c["offline"] = false },
		"bad mailbox":     func(c map[string]any) { c["job"] = "s1" },
	}
	for name, m := range cases {
		if _, err := NewSyncEngine(syncCfg(t, "/bin/false", m), ui); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := NewSyncEngine(syncCfg(t, "/bin/false", nil), ui); err != nil {
		t.Fatal(err)
	}
}

func TestSyncOfferJSON(t *testing.T) {
	o, err := SyncOfferJSON(testMacID, `[{"id":"arr-cam1","label":"Camera","path":"/storage/emulated/0/DCIM"}]`)
	if err != nil || strings.Contains(o, "storage") {
		t.Fatalf("offer %s %v (paths never leave the phone)", o, err)
	}
	var off rendezvous.SyncOffer
	s, err := SyncOfferJSON(testMacID, `[]`)
	if err != nil || json.Unmarshal([]byte(s), &off) != nil || len(off.Folders) != 0 || off.Folders == nil {
		t.Fatalf("off offer %s %v", s, err)
	}
	var many []map[string]string
	for i := 0; i <= rendezvous.MaxSyncFolders; i++ {
		many = append(many, map[string]string{"id": fmt.Sprint("f", i), "label": "x"})
	}
	b, _ := json.Marshal(many)
	if _, err := SyncOfferJSON(testMacID, string(b)); err == nil {
		t.Fatal("too many folders accepted")
	}
}

func waitEvent(t *testing.T, u *evUI, d time.Duration, want string) string {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case j := <-u.events:
			if strings.Contains(j, want) {
				return j
			}
		case <-deadline:
			t.Fatalf("no event %s", want)
		}
	}
}

func alive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }

// TestSyncEngineLifecycle (real Syncthing): the control interface is a
// private socket, Stop ends the engine within seconds, and an engine left
// behind by a killed app is ended by the next window.
func TestSyncEngineLifecycle(t *testing.T) {
	bin := os.Getenv("ARR_SYNCTHING")
	if bin == "" {
		t.Skip("ARR_SYNCTHING not set")
	}
	home := filepath.Join(t.TempDir(), "st")
	cfg := syncCfg(t, bin, func(c map[string]any) { c["home"] = home })
	id, err := SyncIdentity(bin, home, "")
	if err != nil || len(id) != 63 {
		t.Fatal(id, err)
	}
	u := &evUI{events: make(chan string, 256)}
	e, err := NewSyncEngine(cfg, u)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	ready := time.Since(t0)
	if e.DeviceID() != id {
		t.Fatalf("identity changed: %s vs %s", e.DeviceID(), id)
	}
	if !strings.HasPrefix(e.proc.Client.Base, "http://syncthing") {
		t.Fatalf("control interface on %s, want a private socket", e.proc.Client.Base)
	}
	if st, err := os.Stat(filepath.Join(home, "gui.sock")); err != nil || st.Mode()&os.ModeSocket == 0 {
		t.Fatal("no private control socket", err)
	}
	waitEvent(t, u, 10*time.Second, `"type":"sync"`)
	// The app is killed: nobody stops the engine.
	orphan := e.proc.Pid()
	e2, err := NewSyncEngine(cfg, &evUI{events: make(chan string, 256)})
	if err != nil {
		t.Fatal(err)
	}
	if err := e2.Start(); err != nil {
		t.Fatal("second window after an orphaned engine:", err)
	}
	if alive(orphan) {
		// The orphan's own follower has seen the process end by now.
		time.Sleep(time.Second)
		if alive(orphan) {
			t.Fatal("orphaned engine still running")
		}
	}
	pid := e2.proc.Pid()
	t1 := time.Now()
	e2.Stop()
	if !e2.WaitEnded(15000) {
		t.Fatal("engine did not stop")
	}
	stopped := time.Since(t1)
	if alive(pid) {
		t.Fatal("engine process still running after Stop")
	}
	if e2.EndCause() != "stopped" {
		t.Fatal(e2.EndCause())
	}
	if _, err := os.Stat(filepath.Join(home, "engine.pid")); !os.IsNotExist(err) {
		t.Fatal("pid file left")
	}
	t.Logf("engine ready in %s, stopped in %s", ready.Round(time.Millisecond), stopped.Round(time.Millisecond))
}

// TestSyncGatingOnPhone: the phone serves a synchronisation request only
// while its owner keeps synchronisation on, after the paired computer
// answered, and within the owner's Wi-Fi, charging and battery choices;
// it sends an offer only when the owner's choice changed.
func TestSyncGatingOnPhone(t *testing.T) {
	ctx := t.Context()
	p, dev, _ := pairOverMailbox(t, ctx, "syncgate")
	box, _ := rendezvous.OpenServers(dev.Servers)
	mac := dev.Channel(box)
	var offers []rendezvous.SyncOffer
	collect := func() {
		msgs, _, _ := mac.Poll(ctx, 0)
		offers = offers[:0]
		for _, m := range msgs {
			var o rendezvous.SyncOffer
			if m.Type == rendezvous.TSyncOffer && m.Decode(&o) == nil {
				offers = append(offers, o)
			}
		}
	}
	on := &personal.SyncInput{Enabled: true, WifiOnly: true, ChargingOnly: false,
		Offer: &rendezvous.SyncOffer{Device: testMacID, Folders: []rendezvous.SyncFolder{{ID: "arr-cam1", Label: "Camera"}}}}
	withSync := func(y *personal.SyncInput, f func(*personal.Input)) func(*personal.Input) {
		return func(in *personal.Input) {
			in.Sync = y
			if f != nil {
				f(in)
			}
		}
	}
	if err := mac.Send(ctx, rendezvous.TRequest, "s1", rendezvous.Request{Kind: rendezvous.KindSync, Created: time.Now().Unix()}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if r := p.checkIn("", nil); r.Action == personal.ActServe {
		t.Fatal("served with synchronisation off")
	}
	if r := p.checkIn("", withSync(on, nil)); r.Action == personal.ActServe {
		t.Fatal("served before the computer answered")
	}
	p.checkIn("", withSync(on, nil))
	collect()
	if len(offers) != 1 || offers[0].Folders[0].Label != "Camera" {
		t.Fatalf("offer sent %d times, want once: %+v", len(offers), offers)
	}
	link := rendezvous.SyncLink{Device: testMacID, At: time.Now().UnixMilli()}
	mac.Send(ctx, rendezvous.TSyncLink, "", link, time.Hour)
	if r := p.checkIn("", withSync(on, func(in *personal.Input) { in.Presence.Unmetered = false })); r.Action == personal.ActServe {
		t.Fatal("served on a metered network with Wi-Fi only")
	}
	if r := p.checkIn("", withSync(on, func(in *personal.Input) { in.Presence.Charging, in.Presence.Battery = false, 15 })); r.Action == personal.ActServe {
		t.Fatal("served on a low battery")
	}
	off := *on
	off.Enabled = false
	if r := p.checkIn("", withSync(&off, nil)); r.Action == personal.ActServe {
		t.Fatal("served with synchronisation switched off")
	}
	r := p.checkIn("", withSync(on, nil))
	if r.Action != personal.ActServe || r.Kind != rendezvous.KindSync || r.Job != "s1" {
		t.Fatalf("not served when allowed: %+v", r)
	}
	p.state.Served("s1", "done", time.Now())
	// The computer stops receiving; an older answer replayed later never
	// brings it back.
	mac.Send(ctx, rendezvous.TSyncLink, "", rendezvous.SyncLink{At: time.Now().UnixMilli()}, time.Hour)
	mac.Send(ctx, rendezvous.TRequest, "s2", rendezvous.Request{Kind: rendezvous.KindSync, Created: time.Now().Unix()}, time.Hour)
	if r := p.checkIn("", withSync(on, nil)); r.Action == personal.ActServe || p.state.SyncMac != nil {
		t.Fatalf("served after the computer stopped receiving: %+v", r)
	}
	mac.Send(ctx, rendezvous.TSyncLink, "", link, time.Hour) // replay of the old answer
	if r := p.checkIn("", withSync(on, nil)); r.Action == personal.ActServe {
		t.Fatal("an old answer revived synchronisation")
	}
	// Choosing another folder sends a new offer.
	two := *on
	o2 := *on.Offer
	o2.Folders = append(o2.Folders, rendezvous.SyncFolder{ID: "arr-doc1", Label: "Documents"})
	two.Offer = &o2
	p.checkIn("", withSync(&two, nil))
	collect()
	if len(offers) != 1 || len(offers[0].Folders) != 2 { // the channel returns only messages not seen before
		t.Fatalf("changed choice: %d new offers %+v", len(offers), offers)
	}
}

func TestSyncCleanFoldersRemovesOnlyOurIgnoreFile(t *testing.T) {
	ours, theirs := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(ours, ".stignore"), []byte(stsync.IgnoresMark+"\n(?d).arr-*\n"), 0o600)
	os.WriteFile(filepath.Join(theirs, ".stignore"), []byte("*.tmp\n"), 0o600) // the owner's own Syncthing file
	b, _ := json.Marshal([]SyncFolderConfig{{ID: "a", Path: ours}, {ID: "b", Path: theirs}, {ID: "c", Path: "relative"}})
	if n := SyncCleanFolders(string(b)); n != 1 {
		t.Fatal(n)
	}
	if _, err := os.Stat(filepath.Join(ours, ".stignore")); !os.IsNotExist(err) {
		t.Fatal("ours kept")
	}
	if _, err := os.Stat(filepath.Join(theirs, ".stignore")); err != nil {
		t.Fatal("removed a file Companion did not write")
	}
}
