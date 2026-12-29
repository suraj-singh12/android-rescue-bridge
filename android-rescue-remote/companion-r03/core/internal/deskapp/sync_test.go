package deskapp

// R0.12 host simulation of integrated synchronisation: the desktop app
// and a simulated phone running Companion's engine code (mobile.SyncEngine)
// with a real Syncthing program (ARR_SYNCTHING; ARR_STRELAYSRV for the
// relay case) over an in-memory paired mailbox. No discovery or public
// relays. Without the programs the tests are skipped, never faked.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/r07sim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/mobile"
)

func needProg(t *testing.T, env string) string {
	t.Helper()
	p := os.Getenv(env)
	if p == "" {
		t.Skipf("%s not set: real Syncthing not available", env)
	}
	return p
}

func freeLoopback(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// privateRelay runs strelaysrv on loopback (no public pool).
func privateRelay(t *testing.T, rate int) string {
	t.Helper()
	args := []string{"-pools=", "-listen", fmt.Sprintf("127.0.0.1:%d", freeLoopback(t)), "-keys", t.TempDir(), "-status-srv", ""}
	if rate > 0 {
		args = append(args, "-per-session-rate", fmt.Sprint(rate))
	}
	cmd := exec.Command(needProg(t, "ARR_STRELAYSRV"), args...)
	out, _ := cmd.StderrPipe()
	cmd.Stdout = cmd.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	re := regexp.MustCompile(`URI: (relay://\S+)`)
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if m := re.FindStringSubmatch(sc.Text()); m != nil {
			go io.Copy(io.Discard, out)
			return m[1]
		}
	}
	t.Fatal("relay did not start")
	return ""
}

type syncEnv struct {
	*liveEnv
	sync   *r07sim.Sync
	events atomic.Value // last sync event
	app    *App
}

// newSyncEnv: one paired simulated phone with Camera (DCIM) and Documents
// chosen for synchronisation; relay "" means direct loopback TCP.
func newSyncEnv(t *testing.T, relay string) *syncEnv { return newSyncEnvOpt(t, relay, true, nil) }

// newSyncEnvOpt: enabled is the simulated owner's switch at start; prep
// writes extra files into the phone's folders before anything runs.
func newSyncEnvOpt(t *testing.T, relay string, enabled bool, prep func(scopes map[string]string)) *syncEnv {
	t.Helper()
	st := needProg(t, "ARR_SYNCTHING")
	work := t.TempDir()
	server := rendezvous.RegisterMemory("sync-"+strings.ReplaceAll(t.Name(), "/", "-"), &rendezvous.Memory{Delay: 5 * time.Millisecond})
	scopes, err := synth.Phone(filepath.Join(work, "phone"))
	if err != nil {
		t.Fatal(err)
	}
	loop := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	phoneListen := []string{fmt.Sprintf("tcp://127.0.0.1:%d", freeLoopback(t))}
	macListen := fmt.Sprintf("tcp://127.0.0.1:%d", freeLoopback(t))
	if relay != "" {
		phoneListen, macListen = []string{relay}, relay
	}
	if prep != nil {
		prep(scopes)
	}
	e := &syncEnv{}
	sy := &r07sim.Sync{Binary: st, Home: filepath.Join(work, "ph"), Listen: phoneListen, Relays: relay != "", Enabled: enabled, IdleS: 60,
		Folders: []mobile.SyncFolderConfig{{ID: "arr-cam0001", Label: "Camera", Path: scopes["DCIM"]},
			{ID: "arr-doc0001", Label: "Documents", Path: scopes["Documents"]}},
		Events: func(j string) {
			if strings.Contains(j, `"type":"sync"`) {
				e.events.Store(j)
			}
		}}
	p := &r07sim.Phone{Name: "Sim", Scopes: scopes, Servers: []string{server}, Interval: 300 * time.Millisecond, Direct: loop, Logf: t.Logf,
		Sync: sy, Presence: rendezvous.Presence{Battery: 70, Charging: true, Network: "wifi", Unmetered: true, CheckinS: 1}}
	store := &remote.FileStore{Path: filepath.Join(work, "devices.json")}
	d := p.Enrol()
	if err := store.Add(d); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		time.Sleep(1500 * time.Millisecond) // engines exit before the folders are removed
	})
	app := &App{Store: store, Root: filepath.Join(work, "Mac"), Direct: loop, NoPortMap: true, Logf: t.Logf}
	app.Sync = NewSyncLoopback(st, filepath.Join(app.Root, ".state"), macListen)
	u, err := app.Start(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	go p.Run(ctx)
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 60 * time.Second}
	if r, err := hc.Get(u); err != nil {
		t.Fatal(err)
	} else {
		r.Body.Close()
	}
	pu, _ := url.Parse(u)
	e.liveEnv = &liveEnv{t: t, base: "http://" + pu.Host, http: hc, dev: d.ID, scopes: scopes, root: app.Root, phone: p}
	e.sync, e.app = sy, app
	return e
}

func (e *syncEnv) view() *syncView {
	var st struct {
		Devices []struct {
			ID     string    `json:"id"`
			Synced *syncView `json:"synced"`
		} `json:"devices"`
	}
	e.do("GET", "/api/state", nil, &st)
	for _, d := range st.Devices {
		if d.ID == e.dev {
			return d.Synced
		}
	}
	return nil
}

func (e *syncEnv) waitView(what string, budget time.Duration, ok func(*syncView) bool) *syncView {
	e.t.Helper()
	deadline := time.Now().Add(budget)
	var v *syncView
	for time.Now().Before(deadline) {
		if v = e.view(); v != nil && ok(v) {
			return v
		}
		time.Sleep(200 * time.Millisecond)
	}
	b, _ := json.Marshal(v)
	e.t.Fatalf("timeout waiting for %s: %s", what, b)
	return nil
}

func (e *syncEnv) macPath(label string, rel ...string) string {
	return filepath.Join(append([]string{e.root, "Sim " + e.dev[:4], "Synced", label}, rel...)...)
}

func upToDate(v *syncView) bool {
	if len(v.Folders) != 2 {
		return false
	}
	for _, f := range v.Folders {
		if f.State != "up to date" {
			return false
		}
	}
	return true
}

func treeSums(t *testing.T, root string) map[string]string {
	out := map[string]string{}
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if fi.IsDir() && (strings.HasPrefix(fi.Name(), ".st") || strings.HasPrefix(fi.Name(), ".arr-")) {
			return filepath.SkipDir
		}
		if fi.Mode().IsRegular() && !strings.HasPrefix(fi.Name(), ".st") {
			out[rel] = fileSum(t, p)
		}
		return nil
	})
	return out
}

func sameSynced(t *testing.T, src, dst string) {
	t.Helper()
	a, b := treeSums(t, src), treeSums(t, dst)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("tree sizes differ: %d vs %d (%v)", len(a), len(b), b)
	}
	for k, v := range a {
		if b[k] != v {
			t.Fatalf("%s differs or is missing on the Mac", k)
		}
	}
}

// TestR012SyncSetupDirectDeletionAndOff covers the owner journey: the
// phone's owner turns synchronisation on with two folders, the Mac sets
// itself up from the sealed offer, a window copies everything directly
// and ends by itself; later edits and a deletion arrive with the earlier
// versions kept; the Mac never changes the phone; turning synchronisation
// off stops the window at once and the Mac stops receiving, keeping files.
func TestR012SyncSetupDirectDeletionAndOff(t *testing.T) {
	e := newSyncEnv(t, "")
	cam, docs := e.scopes["DCIM"], e.scopes["Documents"]
	// Nested and empty folders, duplicates, unusual names.
	os.MkdirAll(filepath.Join(cam, "Empty", "Deeper"), 0o700)
	synth.WriteFile(filepath.Join(cam, "Nested", "a", "b", "c", "deep.jpg"), 70000, 77)
	synth.WriteFile(filepath.Join(cam, "Duplicates", "copy-1.jpg"), 300000, 5)
	synth.WriteFile(filepath.Join(cam, "Duplicates", "copy-2.jpg"), 300000, 5)
	synth.WriteFile(filepath.Join(docs, "Ünïcode naïve – файл.txt"), 1234, 9)
	// Android Rescue's trash and private state never leave the phone.
	synth.WriteFile(filepath.Join(cam, ".Android Rescue trash", "old.jpg"), 1000, 1)
	synth.WriteFile(filepath.Join(cam, ".arr-state", "x.json"), 100, 2)
	t0 := time.Now()
	v := e.waitView("first synchronisation", 3*time.Minute, func(v *syncView) bool { return v.Auto && upToDate(v) && v.Connected })
	t.Logf("set up and synchronised in %s (%d folders)", time.Since(t0).Round(time.Millisecond), len(v.Folders))
	if _, err := os.Stat(e.macPath("Camera", ".Android Rescue trash")); !os.IsNotExist(err) {
		t.Fatal("trash was synchronised")
	}
	if _, err := os.Stat(e.macPath("Camera", ".arr-state")); !os.IsNotExist(err) {
		t.Fatal("private state was synchronised")
	}
	os.RemoveAll(filepath.Join(cam, ".Android Rescue trash"))
	os.RemoveAll(filepath.Join(cam, ".arr-state"))
	sameSynced(t, cam, e.macPath("Camera"))
	sameSynced(t, docs, e.macPath("Documents"))
	for _, d := range []string{cam, docs} {
		if _, err := os.Stat(filepath.Join(d, ".stfolder")); !os.IsNotExist(err) {
			t.Fatal("the engine left a marker in the phone's folder")
		}
	}
	if st, err := os.Stat(e.macPath("Camera", "Empty", "Deeper")); err != nil || !st.IsDir() {
		t.Fatal("empty nested folder missing on the Mac")
	}
	// The window ends by itself once the Mac has everything.
	waitFor(t, 60*time.Second, "window end", func() bool { return !e.sync.Running() && len(e.sync.Causes()) > 0 })
	if c := e.sync.Causes()[0]; c != "done" {
		t.Fatalf("first window ended %q", c)
	}
	// The Mac can never change the phone: a file written into the Mac's
	// receive-only copy does not reach the phone at the next window.
	synth.WriteFile(e.macPath("Camera", "from-mac.jpg"), 5000, 3)
	// The phone's owner edits one photo and deletes another.
	before := fileSum(t, filepath.Join(cam, "Camera", "IMG_0002.jpg"))
	removed := fileSum(t, filepath.Join(cam, "Camera", "IMG_0001.jpg"))
	synth.WriteFile(filepath.Join(cam, "Camera", "IMG_0002.jpg.new"), 2<<20, 4242)
	os.Rename(filepath.Join(cam, "Camera", "IMG_0002.jpg.new"), filepath.Join(cam, "Camera", "IMG_0002.jpg"))
	os.Remove(filepath.Join(cam, "Camera", "IMG_0001.jpg"))
	after := fileSum(t, filepath.Join(cam, "Camera", "IMG_0002.jpg"))
	if c := e.do("POST", "/api/devices/"+e.dev+"/sync/now", map[string]string{}, nil); c != 200 {
		t.Fatal("sync now", c)
	}
	waitFor(t, 2*time.Minute, "second window", func() bool { return len(e.sync.Causes()) >= 2 })
	if c := e.sync.Causes(); c[1] != "done" {
		t.Fatalf("second window ended %q (all: %v)", c[1], c)
	}
	if _, err := os.Stat(e.macPath("Camera", "Camera", "IMG_0001.jpg")); !os.IsNotExist(err) {
		t.Fatal("deletion not mirrored")
	}
	if fileSum(t, e.macPath("Camera", "Camera", "IMG_0002.jpg")) != after {
		t.Fatal("edit not received")
	}
	versions := treeVersions(t, e.macPath("Camera", ".stversions"))
	if !versions[removed] || !versions[before] {
		t.Fatalf("earlier versions not kept on the Mac: %v", versions)
	}
	if _, err := os.Stat(filepath.Join(cam, "from-mac.jpg")); !os.IsNotExist(err) {
		t.Fatal("a file from the Mac reached the phone")
	}
	// Turning synchronisation off: the next check-in tells the Mac, which
	// stops receiving and keeps every file.
	e.sync.Set(false, nil)
	waitFor(t, time.Minute, "Mac stops receiving", func() bool { return e.view() == nil })
	waitFor(t, 30*time.Second, "engine file removed from the phone's folders", func() bool {
		_, err1 := os.Stat(filepath.Join(cam, ".stignore"))
		_, err2 := os.Stat(filepath.Join(docs, ".stignore"))
		return os.IsNotExist(err1) && os.IsNotExist(err2)
	})
	waitFor(t, 20*time.Second, "Mac engine forgets the phone's folders", func() bool {
		fs, err := e.app.syncClient().Folders(t.Context())
		return err == nil && len(fs) == 0
	})
	if fileSum(t, e.macPath("Camera", "Camera", "IMG_0002.jpg")) != after {
		t.Fatal("files were removed from the Mac when synchronisation was turned off")
	}
	if c := e.do("POST", "/api/devices/"+e.dev+"/sync/now", map[string]string{}, nil); c != 409 {
		t.Fatal("sync request accepted while off", c)
	}
	// Live recovery works with synchronisation off.
	job := e.start(false)
	e.wait(job, "live recovery with sync off", func(v liveView) bool { return v.Connected })
	e.do("POST", "/api/live/"+job+"/download", map[string]any{"items": []map[string]any{{"Scope": "Documents", "Path": "notes.txt"}}}, nil)
	lv := e.transfersSettled(job)
	if len(lv.Transfers) != 1 || lv.Transfers[0].State != "done" || !lv.Transfers[0].Verified {
		t.Fatalf("live download with sync off: %+v", lv.Transfers)
	}
	e.do("POST", "/api/live/"+job+"/close", nil, nil)
	// On again: set up again from a fresh offer, same folders on the Mac.
	n := len(e.sync.Causes())
	e.sync.Set(true, nil)
	e.waitView("re-enabled", 2*time.Minute, func(v *syncView) bool { return upToDate(v) })
	waitFor(t, time.Minute, "third window", func() bool { return len(e.sync.Causes()) > n })
	// The phone removes this Mac: the Mac stops receiving at once.
	if err := e.phone.RemoveComputer(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Minute, "Mac drops the removed phone", func() bool { return e.view() == nil })
}

func treeVersions(t *testing.T, root string) map[string]bool {
	out := map[string]bool{}
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			out[fileSum(t, p)] = true
		}
		return nil
	})
	return out
}

func waitFor(t *testing.T, d time.Duration, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timed out waiting for " + what)
}

type syncEvent struct {
	Connected bool  `json:"connected"`
	Relayed   bool  `json:"relayed"`
	Need      int64 `json:"need_bytes"`
	Total     int64 `json:"total_bytes"`
	Sent      int64 `json:"sent_bytes"`
	Rate      int64 `json:"rate"`
	ETA       int64 `json:"eta_s"`
}

func (e *syncEnv) lastEvent() syncEvent {
	var ev syncEvent
	if j, ok := e.events.Load().(string); ok {
		json.Unmarshal([]byte(j), &ev)
	}
	return ev
}

// TestR012SyncRelayInterruptResume: no direct path; a private loopback
// relay with a per-session rate limit carries a large video. The owner
// presses Stop part-way: the engine exits and the Mac keeps the partial
// data; "Synchronise now" resumes without starting over, and the file
// arrives intact. Progress, speed and time left are reported throughout.
func TestR012SyncRelayInterruptResume(t *testing.T) {
	relay := privateRelay(t, 8<<20)
	size := int64(96 << 20)
	e := newSyncEnv(t, relay)
	want, err := synth.WriteFile(filepath.Join(e.scopes["DCIM"], "Camera", "VID_big.mp4"), size, 4711)
	if err != nil {
		t.Fatal(err)
	}
	_ = want
	waitFor(t, 2*time.Minute, "relayed transfer under way", func() bool {
		ev := e.lastEvent()
		return ev.Connected && ev.Relayed && ev.Sent > 72<<20 && ev.Need > 0
	})
	mid := e.lastEvent()
	if mid.Rate <= 0 || mid.ETA <= 0 || mid.Total < size {
		t.Fatalf("progress not reported: %+v", mid)
	}
	t.Logf("relay: %.1f MiB sent, %.2f MiB/s, %d s left", float64(mid.Sent)/(1<<20), float64(mid.Rate)/(1<<20), mid.ETA)
	v := e.view()
	if v == nil || !v.Slow || v.NeedBytes == 0 {
		t.Fatalf("Mac view during relay: %+v", v)
	}
	e.sync.Stop()
	waitFor(t, 20*time.Second, "engine exit after Stop", func() bool { return !e.sync.Running() })
	if c := e.sync.Causes()[len(e.sync.Causes())-1]; c != "stopped" {
		t.Fatalf("window ended %q", c)
	}
	gone := e.waitView("Mac sees the phone gone", time.Minute, func(v *syncView) bool { return !v.Connected && v.NeedBytes > 0 })
	firstSent := mid.Sent
	left := gone.NeedBytes
	if left >= gone.Total {
		t.Fatalf("nothing kept from the first window: %+v", gone)
	}
	t0 := time.Now()
	e.phone.SyncNow(t.Context())
	e.waitView("resumed and complete", 3*time.Minute, func(v *syncView) bool { return upToDate(v) && v.Connected })
	el := time.Since(t0)
	waitFor(t, time.Minute, "second window end", func() bool { return !e.sync.Running() })
	second := e.lastEvent().Sent
	// Starting the video over would send its first part twice.
	if firstSent+second > gone.Total+gone.Total/8 {
		t.Fatalf("resume re-sent data the Mac already had: %d + %d for %d", firstSent, second, gone.Total)
	}
	if fileSum(t, e.macPath("Camera", "Camera", "VID_big.mp4")) != fileSum(t, filepath.Join(e.scopes["DCIM"], "Camera", "VID_big.mp4")) {
		t.Fatal("relayed file differs")
	}
	// This Mac removes the phone: its engine forgets the phone and the
	// folders, and the files stay.
	if c := e.do("POST", "/api/devices/"+e.dev+"/forget", nil, nil); c != 200 {
		t.Fatal("forget", c)
	}
	if ds, _ := e.app.syncClient().Devices(t.Context()); len(ds) > 1 {
		t.Fatalf("engine still knows the removed phone: %v", ds)
	}
	if fs, _ := e.app.syncClient().Folders(t.Context()); len(fs) != 0 {
		t.Fatalf("engine still has the removed phone's folders: %v", fs)
	}
	if _, err := os.Stat(e.macPath("Camera", "Camera", "VID_big.mp4")); err != nil {
		t.Fatal("files removed with the phone")
	}
	t.Logf("resume through relay: %.1f MiB left of %.1f MiB after Stop; second window sent %.1f MiB in %s (first window had sent %.1f MiB)",
		float64(left)/(1<<20), float64(gone.Total)/(1<<20), float64(second)/(1<<20), el.Round(time.Millisecond), float64(firstSent)/(1<<20))
}
