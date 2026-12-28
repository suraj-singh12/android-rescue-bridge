package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

// dirFM imitates the Java SafFileManager over host folders.
type dirFM struct{ fs *dirFS }

func (d *dirFM) path(scope, dir, name string) (string, error) {
	base, err := d.fs.resolve(scope, dir)
	if err != nil {
		return "", err
	}
	if name == "" {
		return base, nil
	}
	return filepath.Join(base, name), nil
}

func (d *dirFM) CreateFd(scope, dir, name string) (int, error) {
	p, err := d.path(scope, dir, name)
	if err != nil {
		return -1, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return -1, errors.New("already exists")
		}
		return -1, err
	}
	return dupFd(f)
}

func (d *dirFM) AppendFd(scope, path string) (int, error) {
	p, err := d.path(scope, path, "")
	if err != nil {
		return -1, err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return -1, err
	}
	return dupFd(f)
}

func (d *dirFM) Mkdir(scope, dir, name string) error {
	p, err := d.path(scope, dir, name)
	if err != nil {
		return err
	}
	if err := os.Mkdir(p, 0o700); errors.Is(err, os.ErrExist) {
		return errors.New("already exists")
	} else {
		return err
	}
}

func (d *dirFM) Rename(scope, path, name string) error {
	p, err := d.path(scope, path, "")
	if err != nil {
		return err
	}
	return os.Rename(p, filepath.Join(filepath.Dir(p), name))
}

func (d *dirFM) Move(scope, path, dstScope, dstDir, name string) error {
	p, err := d.path(scope, path, "")
	if err != nil {
		return err
	}
	q, err := d.path(dstScope, dstDir, name)
	if err != nil {
		return err
	}
	return os.Rename(p, q)
}

func (d *dirFM) Copy(scope, path, dstScope, dstDir, name string) error {
	p, err := d.path(scope, path, "")
	if err != nil {
		return err
	}
	q, err := d.path(dstScope, dstDir, name)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return os.WriteFile(q, b, 0o600)
}

func (d *dirFM) Remove(scope, path string) error {
	p, err := d.path(scope, path, "")
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func (d *dirFM) SpaceJSON(scope string) (string, error) {
	return `{"free":10737418240,"total":68719476736}`, nil
}

func dupFd(f *os.File) (int, error) {
	// Hand over a detached descriptor like ParcelFileDescriptor.detachFd().
	fd, err := dupDetach(f)
	f.Close()
	return fd, err
}

func TestManageSessionValidation(t *testing.T) {
	w := `{"seed":"` + strings.Repeat("A", 43) + `=","secret":"` + strings.Repeat("A", 22) + `=="}`
	base := `{"scopes":["Documents"],"ttl_seconds":600,"personal_window":` + w
	fs, fm := &dirFS{roots: map[string]string{"Documents": t.TempDir()}}, &dirFM{}
	if _, err := NewManageSession(base+`}`, fs, fm, &ui{}); err == nil {
		t.Fatal("file manager without an approval accepted")
	}
	if _, err := NewSession(base+`,"manage":{"scopes":["Documents"],"until_ms":9999999999999}}`, fs, &ui{}); err == nil {
		t.Fatal("approval without a file manager accepted")
	}
	if _, err := NewManageSession(base+`,"mailbox":["memory:x"],"job":"j","manage":{"scopes":["Documents"],"until_ms":9999999999999}}`, fs, fm, &ui{}); err == nil {
		t.Fatal("change session without the paired computer's pin accepted")
	}
	if _, err := NewManageSession(base+`,"manage":{"scopes":["Documents"],"until_ms":1}}`, fs, fm, &ui{}); err == nil {
		t.Fatal("expired approval accepted")
	}
}

// TestManageRequestNeedsOwnerApproval: the computer asks for changes; the
// phone's check-in never serves it unattended, only asks; after the owner
// approves, the window allows changes in the opened folder; a recovery
// window for the same computer stays read-only; a decline ends the
// computer's request.
func TestManageRequestNeedsOwnerApproval(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	p, dev, _ := pairOverMailbox(t, ctx, "manage")
	box, _ := rendezvous.OpenServers(dev.Servers)
	tr := remote.NewTracker(dev, box, "")
	go tr.Run(ctx)
	src := filepath.Join(t.TempDir(), "from-mac.pdf")
	want, _ := synth.WriteFile(src, 2<<20, 42)
	var res proto.OpResult
	var write []string
	run := &remote.Runner{Tracker: tr, Direct: loop, Live: func(ctx context.Context, j *remote.Journal, c *desktop.Client) error {
		write = c.Write
		var err error
		res, err = c.Upload(ctx, src, "Documents", "", "from-mac.pdf", desktop.NewUploadID(), false, nil)
		return err
	}}
	j, _ := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindManage, Dest: t.TempDir()})
	done := make(chan error, 1)
	go func() { done <- run.Run(ctx, j) }()
	time.Sleep(200 * time.Millisecond)
	r := p.checkIn("", nil)
	if r.Action != personal.ActAsk || r.Job != j.Spec.ID || r.Kind != rendezvous.KindManage {
		t.Fatalf("expected the phone to ask its owner, got %+v", r)
	}
	if r2 := p.checkIn("", nil); r2.Action == personal.ActServe || r2.Action == personal.ActAsk {
		t.Fatalf("a change request was served or asked again unattended: %+v", r2)
	}
	// The owner approves for 15 minutes on the phone.
	until := time.Now().Add(15 * time.Minute).UnixMilli()
	wj, _ := json.Marshal(p.window)
	fs := &dirFS{roots: map[string]string{"Documents": p.scopes["Documents"]}}
	cfg := `{"scopes":["Documents"],"ttl_seconds":900,"stun":[],"loopback_candidates":true,"host":"foreground","mailbox":["` + p.box +
		`"],"job":"` + j.Spec.ID + `","personal_window":` + string(wj) + `,"manage":{"scopes":["Documents"],"until_ms":` + jsonInt(until) + `}}`
	u := &ui{}
	s, err := NewManageSession(cfg, fs, &dirFM{fs: fs}, u)
	if err != nil {
		t.Fatal(err)
	}
	u.sess = s
	t.Cleanup(s.Stop)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("manage job: %v (%s)", err, j.Phase)
		}
	case <-ctx.Done():
		t.Fatal("manage job did not finish")
	}
	if len(write) != 1 || write[0] != "Documents" || res.SHA256 != want {
		t.Fatalf("write scopes %v result %+v", write, res)
	}
	if got, _ := synth.SHA256File(filepath.Join(p.scopes["Documents"], "from-mac.pdf")); got != want {
		t.Fatal("uploaded file missing on the phone")
	}
	// A recovery window for the same computer is read-only.
	var roErr error
	run2 := &remote.Runner{Tracker: tr, Direct: loop, Live: func(ctx context.Context, j *remote.Journal, c *desktop.Client) error {
		_, roErr = c.Op(ctx, proto.Request{Op: "mkdir", Scope: "Documents", Name: "x"})
		return nil
	}}
	j2, _ := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindRecover, Filter: "live", Dest: t.TempDir()})
	go func() { done <- run2.Run(ctx, j2) }()
	time.Sleep(200 * time.Millisecond)
	if r := p.checkIn("", nil); r.Action != personal.ActServe {
		t.Fatalf("live recovery should be served unattended: %+v", r)
	}
	s2, _ := p.serve(j2.Spec.ID, "")
	<-done
	s2.Stop()
	var pe *proto.Error
	if !errors.As(roErr, &pe) || pe.Code != proto.ErrReadOnly {
		t.Fatalf("recovery window allowed a change: %v", roErr)
	}
	// A declined request ends the computer's job.
	j3, _ := remote.NewJournal(remote.Spec{Device: dev.ID, Kind: rendezvous.KindManage, Dest: t.TempDir()})
	go func() { done <- run.Run(ctx, j3) }()
	time.Sleep(200 * time.Millisecond)
	if r := p.checkIn("", nil); r.Action != personal.ActAsk {
		t.Fatalf("%+v", r)
	}
	ej, _ := json.Marshal(p.enrol)
	if e := DeclineRequest(string(ej), j3.Spec.ID); e != "" {
		t.Fatal(e)
	}
	if err := <-done; !errors.Is(err, remote.ErrDeclined) {
		t.Fatalf("decline: %v", err)
	}
}

func jsonInt(v int64) string { b, _ := json.Marshal(v); return string(b) }

func dupDetach(f *os.File) (int, error) { return syscall.Dup(int(f.Fd())) }

// TestBroadSessionValidation (R0.11): broad shared-storage windows exist
// only for the paired computer, from the mailbox job the owner approved,
// for at most an hour, over absolute volume paths; never through the
// read-only or file-manager entry points.
func TestBroadSessionValidation(t *testing.T) {
	w := `{"seed":"` + strings.Repeat("A", 43) + `=","secret":"` + strings.Repeat("A", 22) + `==","pin":"` + strings.Repeat("A", 43) + `="}`
	wNoPin := `{"seed":"` + strings.Repeat("A", 43) + `=","secret":"` + strings.Repeat("A", 22) + `=="}`
	vol := t.TempDir()
	until := time.Now().Add(30 * time.Minute).UnixMilli()
	server := rendezvous.RegisterMemory("broad-validation", &rendezvous.Memory{})
	broad := func(win string, untilMs int64, path string, extra string) string {
		return fmt.Sprintf(`{"ttl_seconds":1800,"mailbox":[%q],"job":"job-1","personal_window":%s,"broad":{"roots":[{"name":"Internal storage","path":%q}],"changes":true,"until_ms":%d}%s}`,
			server, win, path, untilMs, extra)
	}
	fs := &dirFS{roots: map[string]string{"Documents": t.TempDir()}}
	if _, err := NewSession(broad(w, until, vol, `,"scopes":["Documents"]`), fs, &ui{}); err == nil {
		t.Fatal("broad access through the read-only entry point")
	}
	if _, err := NewManageSession(broad(w, until, vol, `,"scopes":["Documents"]`), fs, &dirFM{}, &ui{}); err == nil {
		t.Fatal("broad access through the file-manager entry point")
	}
	s, err := NewBroadSession(broad(w, until, vol, ""), &ui{})
	if err != nil {
		t.Fatalf("valid broad approval refused: %v", err)
	}
	s.Stop()
	for name, cfg := range map[string]string{
		"no pin":        broad(wNoPin, until, vol, ""),
		"expired":       broad(w, 1, vol, ""),
		"too long":      broad(w, time.Now().Add(3*time.Hour).UnixMilli(), vol, ""),
		"relative path": broad(w, until, "storage/emulated/0", ""),
		"with manage":   broad(w, until, vol, `,"manage":{"scopes":["Internal storage"],"until_ms":`+fmt.Sprint(until)+`}`),
	} {
		if _, err := NewBroadSession(cfg, &ui{}); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
