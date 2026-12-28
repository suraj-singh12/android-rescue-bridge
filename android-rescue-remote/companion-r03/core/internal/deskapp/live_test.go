package deskapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/r07sim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// R0.10 host simulation: the desktop app against a simulated phone over
// an in-memory mailbox and loopback ICE. The phone side is the real agent
// with a simulated owner; not evidence about Android.

type liveEnv struct {
	t      *testing.T
	base   string
	http   *http.Client
	dev    string
	scopes map[string]string
	root   string
	phone  *r07sim.Phone
}

func newLiveEnv(t *testing.T, owner func(string) ([]string, time.Duration, bool)) *liveEnv {
	t.Helper()
	work := t.TempDir()
	server := rendezvous.RegisterMemory("live-"+strings.ReplaceAll(t.Name(), "/", "-"), &rendezvous.Memory{Delay: 5 * time.Millisecond})
	scopes, err := synth.Phone(filepath.Join(work, "phone"))
	if err != nil {
		t.Fatal(err)
	}
	if err := r07sim.Samples(scopes); err != nil {
		t.Fatal(err)
	}
	loop := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	p := &r07sim.Phone{Name: "Sim", Scopes: scopes, Servers: []string{server}, Interval: 300 * time.Millisecond, Direct: loop, Owner: owner,
		Logf: t.Logf}
	store := &remote.FileStore{Path: filepath.Join(work, "devices.json")}
	d := p.Enrol()
	if err := store.Add(d); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		time.Sleep(500 * time.Millisecond) // journals and receipts settle before the folder is removed
	})
	go p.Run(ctx)
	app := &App{Store: store, Root: filepath.Join(work, "Mac"), Direct: loop, NoPortMap: true, Logf: t.Logf}
	u, err := app.Start(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 60 * time.Second}
	if r, err := hc.Get(u); err != nil {
		t.Fatal(err)
	} else {
		r.Body.Close()
	}
	pu, _ := url.Parse(u)
	return &liveEnv{t: t, base: "http://" + pu.Host, http: hc, dev: d.ID, scopes: scopes, root: app.Root, phone: p}
}

func (e *liveEnv) do(method, path string, body any, out any) int {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, e.base+path, rd)
	r, err := e.http.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			e.t.Fatalf("%s %s: %d %s", method, path, r.StatusCode, b)
		}
	}
	return r.StatusCode
}

func (e *liveEnv) start(manage bool) string {
	var r map[string]string
	if c := e.do("POST", "/api/devices/"+e.dev+"/live", map[string]bool{"manage": manage}, &r); c != 200 {
		e.t.Fatalf("start: %d %v", c, r)
	}
	return r["id"]
}

func (e *liveEnv) wait(job string, what string, ok func(liveView) bool) liveView {
	e.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	var v liveView
	for time.Now().Before(deadline) {
		v = liveView{}
		e.do("GET", "/api/live/"+job, nil, &v)
		if ok(v) {
			return v
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.t.Fatalf("timeout waiting for %s: %+v", what, v)
	return v
}

func (e *liveEnv) transfersSettled(job string) liveView {
	return e.wait(job, "transfers", func(v liveView) bool {
		for _, t := range v.Transfers {
			if t.State == "queued" || t.State == "running" {
				return false
			}
		}
		return len(v.Transfers) > 0
	})
}

func fileSum(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestR010LiveReadOnlyBrowseDownloadPreview(t *testing.T) {
	e := newLiveEnv(t, nil)
	job := e.start(false)
	v := e.wait(job, "live", func(v liveView) bool { return v.Connected })
	if v.Manage || len(v.Write) != 0 || len(v.Scopes) != 2 {
		t.Fatalf("read-only session: %+v", v)
	}
	var ls struct{ Entries []struct{ Name string } }
	if c := e.do("GET", "/api/live/"+job+"/list?scope=DCIM&path=Camera", nil, &ls); c != 200 || len(ls.Entries) < 3 {
		t.Fatalf("list: %d %+v", c, ls)
	}
	// Search walks subfolders.
	var hits struct {
		Hits []struct{ Scope, Path string }
	}
	e.do("GET", "/api/live/"+job+"/search?q=burst_000", nil, &hits)
	if len(hits.Hits) != 8 {
		t.Fatalf("search: %+v", hits)
	}
	// Preview: an image is served as an image; random bytes are refused.
	req, _ := http.NewRequest("GET", e.base+"/api/live/"+job+"/preview?scope=DCIM&path=Camera/Sunset_synthetic.png", nil)
	r, err := e.http.Do(req)
	if err != nil || r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("preview: %v %v", err, r)
	}
	r.Body.Close()
	var pe map[string]string
	if c := e.do("GET", "/api/live/"+job+"/preview?scope=DCIM&path=Camera/IMG_0001.jpg", nil, &pe); c != 415 {
		t.Fatalf("preview of non-image bytes: %d %v", c, pe)
	}
	// Multi-select download with verification and receipts.
	items := []map[string]any{{"Scope": "DCIM", "Path": "Camera/IMG_0001.jpg"}, {"Scope": "Documents", "Path": "notes.txt"}}
	e.do("POST", "/api/live/"+job+"/download", map[string]any{"items": items}, nil)
	v = e.transfersSettled(job)
	for _, tr := range v.Transfers {
		if tr.State != "done" || !tr.Verified || tr.SHA256 == "" {
			t.Fatalf("transfer: %+v", tr)
		}
		src := filepath.Join(e.scopes[tr.Scope], filepath.FromSlash(tr.Path))
		if fileSum(t, tr.SavedAs) != fileSum(t, src) || tr.SHA256 != fileSum(t, src) {
			t.Fatalf("content differs for %s", tr.Path)
		}
	}
	if b, err := os.ReadFile(v.Receipts); err != nil || strings.Count(string(b), "\n") != 2 {
		t.Fatalf("receipts: %v %q", err, b)
	}
	// Changes are refused here, both by this app and (tested in e2e) by the phone.
	var res map[string]string
	if c := e.do("POST", "/api/live/"+job+"/op", map[string]string{"op": "mkdir", "scope": "DCIM", "name": "x"}, &res); c != 409 {
		t.Fatalf("mkdir in read-only session: %d %v", c, res)
	}
	if c := e.do("POST", "/api/live/"+job+"/upload?scope=DCIM&path=&name=x.txt", []byte("x"), &res); c != 409 {
		t.Fatalf("upload in read-only session: %d %v", c, res)
	}
	if _, err := os.Stat(filepath.Join(e.scopes["DCIM"], "x")); err == nil {
		t.Fatal("folder created")
	}
	e.do("POST", "/api/live/"+job+"/close", map[string]any{}, nil)
	e.wait(job, "complete", func(v liveView) bool { return v.Phase == remote.PhaseComplete })
}

func TestR010ManageApprovedUploadsAndChanges(t *testing.T) {
	e := newLiveEnv(t, func(string) ([]string, time.Duration, bool) { return []string{"DCIM"}, 10 * time.Minute, true })
	job := e.start(true)
	v := e.wait(job, "approved", func(v liveView) bool { return v.Connected })
	if !v.Manage || len(v.Write) != 1 || v.Write[0] != "DCIM" || v.WriteUntil <= time.Now().UnixMilli() {
		t.Fatalf("manage session: %+v", v)
	}
	if e.phone.Asked != 1 {
		t.Fatalf("owner asked %d times", e.phone.Asked)
	}
	if v.Space["DCIM"].Total <= 0 || !v.Space["DCIM"].Writable || v.Space["Documents"].Writable {
		t.Fatalf("space: %+v", v.Space)
	}
	body := bytes.Repeat([]byte("R0.10 synthetic upload "), 50000) // ~1.1 MB
	sum := sha256.Sum256(body)
	up := func(name string, replace bool) {
		q := fmt.Sprintf("/api/live/%s/upload?scope=DCIM&path=Camera&name=%s&size=%d", job, url.QueryEscape(name), len(body))
		if replace {
			q += "&replace=1"
		}
		var r map[string]string
		if c := e.do("POST", q, body, &r); c != 200 {
			t.Fatalf("upload: %d %v", c, r)
		}
	}
	up("Holiday.bin", false)
	up("Holiday.bin", false) // collision: kept as "Holiday (1).bin"
	v = e.transfersSettled(job)
	up("Holiday.bin", true) // replace: the old one goes to the trash
	time.Sleep(200 * time.Millisecond)
	v = e.transfersSettled(job)
	finals := []string{}
	for _, tr := range v.Transfers {
		if tr.State != "done" || tr.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("upload transfer: %+v", tr)
		}
		finals = append(finals, tr.Final)
	}
	if strings.Join(finals, "|") != "Holiday.bin|Holiday (1).bin|Holiday.bin" || v.Transfers[2].Trashed == "" {
		t.Fatalf("names: %v trashed=%q", finals, v.Transfers[2].Trashed)
	}
	cam := filepath.Join(e.scopes["DCIM"], "Camera")
	for _, n := range []string{"Holiday.bin", "Holiday (1).bin"} {
		if fileSum(t, filepath.Join(cam, n)) != hex.EncodeToString(sum[:]) {
			t.Fatalf("%s differs on the phone", n)
		}
	}
	op := func(want int, m map[string]string) map[string]string {
		t.Helper()
		var r map[string]string
		if c := e.do("POST", "/api/live/"+job+"/op", m, &r); c != want {
			t.Fatalf("op %v: %d %v", m, c, r)
		}
		return r
	}
	op(200, map[string]string{"op": "mkdir", "scope": "DCIM", "path": "", "name": "Trip"})
	op(409, map[string]string{"op": "mkdir", "scope": "DCIM", "path": "", "name": "Trip"})
	op(200, map[string]string{"op": "rename", "scope": "DCIM", "path": "Camera/Holiday (1).bin", "name": "Beach.bin"})
	op(200, map[string]string{"op": "move", "scope": "DCIM", "path": "Camera/Beach.bin", "dst_scope": "DCIM", "dst_path": "Trip", "name": "Beach.bin"})
	// Copy from the read-only folder into the writable one; never the reverse.
	op(200, map[string]string{"op": "copy", "scope": "Documents", "path": "notes.txt", "dst_scope": "DCIM", "dst_path": "Trip", "name": "notes.txt"})
	r := op(409, map[string]string{"op": "copy", "scope": "DCIM", "path": "Trip/notes.txt", "dst_scope": "Documents", "dst_path": "", "name": "n2.txt"})
	if !strings.Contains(r["error"], "Not allowed") {
		t.Fatalf("read-only destination: %v", r)
	}
	op(409, map[string]string{"op": "trash", "scope": "Documents", "path": "notes.txt"})
	op(409, map[string]string{"op": "rename", "scope": "DCIM", "path": "Trip", "name": "../escape"})
	tr := op(200, map[string]string{"op": "trash", "scope": "DCIM", "path": "Trip/Beach.bin"})
	if !strings.HasPrefix(tr["trashed"], ".Android Rescue trash/") {
		t.Fatalf("trash: %v", tr)
	}
	if _, err := os.Stat(filepath.Join(e.scopes["DCIM"], filepath.FromSlash(tr["trashed"]))); err != nil {
		t.Fatalf("trashed file not kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.scopes["Documents"], "notes.txt")); err != nil {
		t.Fatal("read-only folder changed")
	}
	v = e.wait(job, "changes", func(v liveView) bool { return v.Changes >= 8 })
	e.do("POST", "/api/live/"+job+"/close", map[string]any{}, nil)
	e.wait(job, "complete", func(v liveView) bool { return v.Phase == remote.PhaseComplete })
	time.Sleep(time.Second)
	if e.phone.Asked != 1 {
		t.Fatalf("the owner was asked again (%d)", e.phone.Asked)
	}
}

func TestR010ManageDeclined(t *testing.T) {
	e := newLiveEnv(t, func(string) ([]string, time.Duration, bool) { return nil, 0, false })
	job := e.start(true)
	v := e.wait(job, "declined", func(v liveView) bool { return v.Phase == remote.PhaseStopped })
	if !strings.Contains(v.Reason, "declined") || v.Connected {
		t.Fatalf("declined: %+v", v)
	}
	var r map[string]string
	if c := e.do("GET", "/api/live/"+job+"/list?scope=DCIM", nil, &r); c != 404 {
		t.Fatalf("list after decline: %d", c)
	}
}

func TestR010TransferCancelAndRetry(t *testing.T) {
	e := newLiveEnv(t, func(string) ([]string, time.Duration, bool) { return []string{"DCIM"}, 10 * time.Minute, true })
	job := e.start(true)
	e.wait(job, "approved", func(v liveView) bool { return v.Connected })
	big := make([]byte, 64<<20)
	for i := range big {
		big[i] = byte(i * 7 % 251)
	}
	sum := sha256.Sum256(big)
	for _, n := range []string{"big-1.bin", "big-2.bin"} {
		var r map[string]string
		if c := e.do("POST", fmt.Sprintf("/api/live/%s/upload?scope=DCIM&path=&name=%s&size=%d", job, n, len(big)), big, &r); c != 200 {
			t.Fatalf("upload: %d %v", c, r)
		}
	}
	var v liveView
	e.do("GET", "/api/live/"+job, nil, &v)
	// Cancel both: the first may be running, the second is still queued.
	for _, tr := range v.Transfers {
		e.do("POST", "/api/live/"+job+"/transfers/"+tr.ID+"/cancel", map[string]any{}, nil)
	}
	v = e.transfersSettled(job)
	for _, tr := range v.Transfers {
		if tr.State != "cancelled" && tr.State != "done" {
			t.Fatalf("after cancel: %+v", tr)
		}
		if tr.State == "cancelled" {
			if _, err := os.Stat(filepath.Join(e.scopes["DCIM"], tr.Name)); err == nil {
				t.Fatalf("cancelled upload appeared: %s", tr.Name)
			}
			e.do("POST", "/api/live/"+job+"/transfers/"+tr.ID+"/retry", map[string]any{}, nil)
		}
	}
	time.Sleep(200 * time.Millisecond)
	v = e.transfersSettled(job)
	for _, tr := range v.Transfers {
		if tr.State != "done" || tr.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("after retry: %+v", tr)
		}
		if fileSum(t, filepath.Join(e.scopes["DCIM"], tr.Final)) != hex.EncodeToString(sum[:]) {
			t.Fatalf("%s differs", tr.Final)
		}
	}
	// Browsing still works on the session connection after the drops.
	var ls struct{ Entries []struct{ Name string } }
	if c := e.do("GET", "/api/live/"+job+"/list?scope=DCIM&path=", nil, &ls); c != 200 {
		t.Fatalf("list after cancel: %d", c)
	}
	for _, en := range ls.Entries {
		if strings.HasPrefix(en.Name, ".arr-upload-") {
			t.Fatalf("upload part visible: %s", en.Name)
		}
	}
}

func TestR010NewRequestRightAfterClose(t *testing.T) {
	e := newLiveEnv(t, func(string) ([]string, time.Duration, bool) { return []string{"DCIM"}, 10 * time.Minute, true })
	first := e.start(true)
	e.wait(first, "approved", func(v liveView) bool { return v.Connected })
	e.do("POST", "/api/live/"+first+"/close", map[string]any{}, nil)
	if second := e.start(true); second == first {
		t.Fatal("a closed session was handed out again")
	}
}
