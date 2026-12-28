package stsync

// Real Syncthing on loopback (ARR_SYNCTHING, and ARR_STRELAYSRV for the
// relay case). One instance plays the phone (Syncthing-Fork runs the same
// program), one the Mac, one an untrusted encrypted helper. Without the
// binaries these tests are skipped, never faked.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func bin(t *testing.T, env string) string {
	t.Helper()
	p := os.Getenv(env)
	if p == "" {
		t.Skipf("%s not set: real Syncthing not available", env)
	}
	return p
}

func TestNormaliseID(t *testing.T) {
	id := "MFZWI3D-BONSGYC-YLTMRWG-C43ENR5-QXGZDMM-FZWI3DP-BONSGYY-LTMRWAD"
	got, err := NormaliseID(strings.ToLower(strings.ReplaceAll(id, "-", " ")))
	if err != nil || got != id {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := NormaliseID("ABC"); err == nil {
		t.Fatal("short id accepted")
	}
}

type node struct {
	p    *Proc
	id   string
	port int
}

func start(t *testing.T, name string, listen []string) *node {
	t.Helper()
	port, _ := freePort()
	if listen == nil {
		listen = []string{fmt.Sprintf("tcp://127.0.0.1:%d", port)}
	}
	p, err := Start(t.Context(), Options{Binary: bin(t, "ARR_SYNCTHING"), Home: filepath.Join(t.TempDir(), name), Listen: listen, Offline: true,
		Relays: strings.HasPrefix(listen[0], "relay://")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Stop)
	id, err := p.MyID(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return &node{p: p, id: id, port: port}
}

func (n *node) addr() []string { return []string{fmt.Sprintf("tcp://127.0.0.1:%d", n.port)} }

func writeRand(t *testing.T, p string, n int64, seed uint64) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o700)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	r := rand.New(rand.NewPCG(seed, seed^0x9e37))
	buf := make([]byte, 1<<16)
	for left := n; left > 0; {
		k := min(int64(len(buf)), left)
		for i := range buf[:k] {
			buf[i] = byte(r.Uint32())
		}
		f.Write(buf[:k])
		h.Write(buf[:k])
		left -= k
	}
	f.Close()
	return hex.EncodeToString(h.Sum(nil))
}

func hashOf(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

// shareSendOnly configures the phone side the way an owner does in
// Syncthing-Fork: a send-only folder shared with the given devices.
func shareSendOnly(t *testing.T, n *node, id, path string, peers map[string]string) {
	t.Helper()
	var devs []map[string]string
	for d, pw := range peers {
		e := map[string]string{"deviceID": d}
		if pw != "" {
			e["encryptionPassword"] = pw
		}
		devs = append(devs, e)
	}
	if err := n.p.do(t.Context(), "PUT", "/rest/config/folders/"+id, map[string]any{
		"id": id, "label": "Camera", "path": path, "type": "sendonly", "devices": devs, "rescanIntervalS": 5, "fsWatcherEnabled": false,
	}, nil); err != nil {
		t.Fatal(err)
	}
}

func waitIdle(t *testing.T, n *node, folder string, files int, budget time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	for time.Since(start) < budget {
		s, err := n.p.FolderStatus(t.Context(), folder)
		if err == nil && s.State == "idle" && s.NeedFiles == 0 && s.InSyncFiles >= files && s.GlobalFiles >= files {
			return time.Since(start)
		}
		time.Sleep(250 * time.Millisecond)
	}
	s, _ := n.p.FolderStatus(t.Context(), folder)
	var errs, conns any
	n.p.do(t.Context(), "GET", "/rest/folder/errors?folder="+folder, nil, &errs)
	n.p.do(t.Context(), "GET", "/rest/system/connections", nil, &conns)
	t.Fatalf("folder %s not in sync after %s: %+v errors=%v conns=%v", folder, budget, s, errs, conns)
	return 0
}

func waitPending(t *testing.T, mac *node, phone string) Pending {
	t.Helper()
	for i := 0; i < 120; i++ {
		ps, _ := mac.p.PendingFolders(t.Context(), phone)
		if len(ps) > 0 {
			return ps[0]
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("folder offer did not arrive")
	return Pending{}
}

// TestRealSyncthingReceiveOnlyKeepsVersions: phone send-only → Mac
// receive-only with staggered versioning. Deleting or rewriting a file on
// the phone must leave the earlier version on the Mac.
func TestRealSyncthingReceiveOnlyKeepsVersions(t *testing.T) {
	ph, mac := start(t, "phone", nil), start(t, "mac", nil)
	ctx := t.Context()
	if err := mac.p.AddDevice(ctx, ph.id, "Test phone", ph.addr()); err != nil {
		t.Fatal(err)
	}
	if err := ph.p.AddDevice(ctx, mac.id, "Mac", mac.addr()); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	want := map[string]string{}
	for i := 0; i < 200; i++ {
		rel := fmt.Sprintf("Burst/IMG_%04d.jpg", i)
		want[rel] = writeRand(t, filepath.Join(src, rel), int64(2000+i*37), uint64(i))
	}
	want["VID_0001.mp4"] = writeRand(t, filepath.Join(src, "VID_0001.mp4"), 24<<20, 999)
	shareSendOnly(t, ph, "cam-abc12", src, map[string]string{mac.id: ""})
	p := waitPending(t, mac, ph.id)
	if p.Label != "Camera" {
		t.Fatalf("offer label %q", p.Label)
	}
	dst := filepath.Join(t.TempDir(), "Synced", "Camera")
	t0 := time.Now()
	if err := mac.p.AcceptFolder(ctx, p.ID, p.Label, dst, ph.id); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, mac, p.ID, len(want), 3*time.Minute)
	el := time.Since(t0)
	for rel, h := range want {
		if got := hashOf(filepath.Join(dst, rel)); got != h {
			t.Fatalf("%s differs after sync", rel)
		}
	}
	t.Logf("direct loopback: %d files, 24.4 MiB in %s", len(want), el.Round(time.Millisecond))
	// The phone owner (or malware) deletes one file and rewrites another.
	os.Remove(filepath.Join(src, "Burst/IMG_0001.jpg"))
	writeRand(t, filepath.Join(src, "Burst/IMG_0002.jpg"), 5000, 4242)
	ph.p.do(ctx, "POST", "/rest/db/scan?folder=cam-abc12", nil, nil)
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		_, err := os.Stat(filepath.Join(dst, "Burst/IMG_0001.jpg"))
		if os.IsNotExist(err) && hashOf(filepath.Join(dst, "Burst/IMG_0002.jpg")) != want["Burst/IMG_0002.jpg"] {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	versions := map[string]string{}
	filepath.Walk(filepath.Join(dst, ".stversions"), func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			versions[filepath.Base(p)] = hashOf(p)
		}
		return nil
	})
	found := 0
	for name, h := range versions {
		if strings.HasPrefix(name, "IMG_0001") && h == want["Burst/IMG_0001.jpg"] ||
			strings.HasPrefix(name, "IMG_0002") && h == want["Burst/IMG_0002.jpg"] {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("earlier versions kept: %d of 2 (%v)", found, versions)
	}
	if c, relayed, err := mac.p.Connected(ctx, ph.id); err != nil || !c || relayed {
		t.Fatalf("connection: %v relayed=%v %v", c, relayed, err)
	}
	if png, err := mac.p.QR(ctx, mac.id); err != nil || len(png) < 100 {
		t.Fatalf("qr: %v", err)
	}
}

func startRelay(t *testing.T, rate int) string {
	t.Helper()
	port, _ := freePort()
	dir := t.TempDir()
	args := []string{"-pools=", "-listen", fmt.Sprintf("127.0.0.1:%d", port), "-keys", dir, "-status-srv", ""}
	if rate > 0 {
		args = append(args, "-per-session-rate", fmt.Sprint(rate))
	}
	cmd := exec.Command(bin(t, "ARR_STRELAYSRV"), args...)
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

// TestRealSyncthingThroughRelayOnly: neither side accepts direct
// connections (as behind double symmetric NAT or UDP blocking); a private
// relay on loopback with a per-session rate limit carries a large file.
// This models Syncthing's relay path, not the public relay pool.
func TestRealSyncthingThroughRelayOnly(t *testing.T) {
	rate := 4 << 20 // 4 MiB/s per session, a plausible public-relay limit
	relay := startRelay(t, rate)
	ph, mac := start(t, "phone", []string{relay}), start(t, "mac", []string{relay})
	ctx := t.Context()
	mac.p.AddDevice(ctx, ph.id, "Test phone", []string{relay})
	ph.p.AddDevice(ctx, mac.id, "Mac", []string{relay})
	src := t.TempDir()
	size := int64(48 << 20)
	want := writeRand(t, filepath.Join(src, "VID_large.mp4"), size, 7)
	shareSendOnly(t, ph, "vid-relay1", src, map[string]string{mac.id: ""})
	p := waitPending(t, mac, ph.id)
	dst := filepath.Join(t.TempDir(), "Camera")
	t0 := time.Now()
	mac.p.AcceptFolder(ctx, p.ID, p.Label, dst, ph.id)
	waitIdle(t, mac, p.ID, 1, 5*time.Minute)
	el := time.Since(t0)
	if hashOf(filepath.Join(dst, "VID_large.mp4")) != want {
		t.Fatal("relayed file differs")
	}
	c, relayed, _ := mac.p.Connected(ctx, ph.id)
	if !c || !relayed {
		t.Fatalf("expected a relayed connection, got connected=%v relayed=%v", c, relayed)
	}
	t.Logf("relay only, %d MiB/s session limit: 48 MiB in %s (%.2f MiB/s)", rate>>20, el.Round(time.Millisecond), 48/el.Seconds())
	if out := os.Getenv("ARR_R09_OUT"); out != "" {
		f, _ := os.OpenFile(out, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintf(f, "syncthing,relay-only,limit_mib_s=%d,48MiB,%d,%.2f\n", rate>>20, el.Milliseconds(), 48/el.Seconds())
		f.Close()
	}
}

// TestRealSyncthingUntrustedHelper: the phone sends to an untrusted
// always-on helper (for example an old computer or NAS at home) that
// stores only encrypted data; the phone then disappears for good, and the
// Mac, which was never online at the same time as the phone, receives
// and decrypts the files from the helper.
func TestRealSyncthingUntrustedHelper(t *testing.T) {
	ph, helper := start(t, "phone", nil), start(t, "helper", nil)
	ctx := t.Context()
	const pw = "folder-password-only-the-owner-knows"
	ph.p.AddDevice(ctx, helper.id, "Helper", helper.addr())
	helper.p.AddDevice(ctx, ph.id, "Phone", ph.addr())
	src := t.TempDir()
	want := map[string]string{}
	for i := 0; i < 30; i++ {
		rel := fmt.Sprintf("Documents/doc-%02d.pdf", i)
		want[rel] = writeRand(t, filepath.Join(src, rel), int64(10000+i*999), uint64(100+i))
	}
	shareSendOnly(t, ph, "docs-enc01", src, map[string]string{helper.id: pw})
	waitPending(t, helper, ph.id)
	encDir := filepath.Join(t.TempDir(), "encrypted")
	if err := helper.p.do(ctx, "PUT", "/rest/config/folders/docs-enc01", map[string]any{
		"id": "docs-enc01", "label": "phone-docs", "path": encDir, "type": "receiveencrypted",
		"devices": []map[string]string{{"deviceID": ph.id}}, "rescanIntervalS": 5,
	}, nil); err != nil {
		t.Fatal(err)
	}
	// Observed with v2.2.0: the first exchange for a newly accepted
	// encrypted folder starts only after a reconnect.
	helper.p.do(ctx, "PATCH", "/rest/config/devices/"+ph.id, map[string]any{"paused": true}, nil)
	time.Sleep(2 * time.Second)
	helper.p.do(ctx, "PATCH", "/rest/config/devices/"+ph.id, map[string]any{"paused": false}, nil)
	waitIdle(t, helper, "docs-enc01", len(want), 2*time.Minute)
	// The helper holds no readable copy of any file.
	filepath.Walk(encDir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			b, _ := os.ReadFile(p)
			if strings.Contains(filepath.Base(p), "doc-") || strings.Contains(string(b), "Documents") {
				t.Errorf("helper stores readable data: %s", filepath.Base(p))
			}
			for _, h := range want {
				if hashOf(p) == h {
					t.Errorf("helper stores a plaintext file")
				}
			}
		}
		return nil
	})
	// The phone is gone for good.
	ph.p.Stop()
	mac := start(t, "mac", nil)
	mac.p.AddDevice(ctx, helper.id, "Helper", helper.addr())
	helper.p.AddDevice(ctx, mac.id, "Mac", mac.addr())
	// The helper shares the encrypted folder with the Mac too.
	var f Folder
	helper.p.do(ctx, "GET", "/rest/config/folders/docs-enc01", nil, &f)
	if err := helper.p.do(ctx, "PATCH", "/rest/config/folders/docs-enc01", map[string]any{
		"devices": []map[string]string{{"deviceID": ph.id}, {"deviceID": mac.id}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "Documents")
	if err := mac.p.do(ctx, "PUT", "/rest/config/folders/docs-enc01", map[string]any{
		"id": "docs-enc01", "label": "Documents", "path": dst, "type": "receiveonly",
		"devices": []map[string]string{{"deviceID": helper.id, "encryptionPassword": pw}}, "rescanIntervalS": 5,
		"versioning": map[string]any{"type": "staggered", "params": map[string]string{"maxAge": "31536000"}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, mac, "docs-enc01", len(want), 2*time.Minute)
	for rel, h := range want {
		if hashOf(filepath.Join(dst, rel)) != h {
			t.Fatalf("%s not recovered through the helper", rel)
		}
	}
}
