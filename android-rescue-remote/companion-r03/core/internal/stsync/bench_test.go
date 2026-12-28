package stsync

// Comparative workload for R0.9 (ARR_R09_BENCH=1): the same synthetic
// phone dataset as bench/r09 (40 photos, 1,000 small documents, one
// 256 MiB video) synced by real Syncthing on loopback, directly and
// through a private relay limited to 4 MiB/s per session, plus one
// interrupted and resumed large transfer. Linux /proc figures only.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// procStats sums CPU over pid and its children (Syncthing runs a monitor
// and a worker process) and reports the largest peak resident size.
func procStats(pid int) (cpuMs int64, hwmKiB int64) {
	c, h := procOne(pid)
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		k, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", k))
		if err != nil {
			continue
		}
		f := strings.Fields(string(b)[strings.LastIndexByte(string(b), ')')+2:])
		if pp, _ := strconv.Atoi(f[1]); pp == pid {
			cc, hh := procStats(k)
			c += cc
			h = max(h, hh)
		}
	}
	return c, h
}

func procOne(pid int) (cpuMs int64, hwmKiB int64) {
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
		f := strings.Fields(string(b)[strings.LastIndexByte(string(b), ')')+2:])
		ut, _ := strconv.ParseInt(f[11], 10, 64)
		st, _ := strconv.ParseInt(f[12], 10, 64)
		cpuMs = (ut + st) * 10
	}
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid)); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "VmHWM:") {
				hwmKiB, _ = strconv.ParseInt(strings.Fields(l)[1], 10, 64)
			}
		}
	}
	return
}

func dataset(t *testing.T, root string) (int, int64) {
	n, total := 0, int64(0)
	for i := 1; i <= 40; i++ {
		sz := int64(60+i*23) << 10
		writeRand(t, filepath.Join(root, fmt.Sprintf("Camera/IMG_%04d.jpg", i)), sz, uint64(i))
		n, total = n+1, total+sz
	}
	for i := 1; i <= 1000; i++ {
		sz := int64(1024 + (i*37)%7168)
		writeRand(t, filepath.Join(root, fmt.Sprintf("Documents/note-%04d.txt", i)), sz, uint64(5000+i))
		n, total = n+1, total+sz
	}
	writeRand(t, filepath.Join(root, "Camera/VID_0001.mp4"), 256<<20, 77)
	return n + 1, total + 256<<20
}

func TestR09BenchSyncthing(t *testing.T) {
	if os.Getenv("ARR_R09_BENCH") == "" {
		t.Skip("ARR_R09_BENCH not set")
	}
	out, _ := os.OpenFile(os.Getenv("ARR_R09_OUT"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	defer out.Close()
	src := t.TempDir()
	files, bytes := dataset(t, src)
	for _, mode := range []string{"direct", "relay-4MiBps"} {
		var ph, mac *node
		if mode == "direct" {
			ph, mac = start(t, "phone-"+mode, nil), start(t, "mac-"+mode, nil)
			mac.p.AddDevice(t.Context(), ph.id, "phone", ph.addr())
			ph.p.AddDevice(t.Context(), mac.id, "mac", mac.addr())
		} else {
			r := startRelay(t, 4<<20)
			ph, mac = start(t, "phone-"+mode, []string{r}), start(t, "mac-"+mode, []string{r})
			mac.p.AddDevice(t.Context(), ph.id, "phone", []string{r})
			ph.p.AddDevice(t.Context(), mac.id, "mac", []string{r})
		}
		id := "bench-" + strings.SplitN(mode, "-", 2)[0]
		shareSendOnly(t, ph, id, src, map[string]string{mac.id: ""})
		p := waitPending(t, mac, ph.id)
		dst := filepath.Join(t.TempDir(), "dst")
		c0, _ := procStats(mac.p.cmd.Process.Pid)
		t0 := time.Now()
		mac.p.AcceptFolder(t.Context(), p.ID, p.Label, dst, ph.id)
		waitIdle(t, mac, p.ID, files, 15*time.Minute)
		el := time.Since(t0)
		c1, hwm := procStats(mac.p.cmd.Process.Pid)
		pc, phwm := procStats(ph.p.cmd.Process.Pid)
		bad := 0
		filepath.Walk(src, func(pth string, fi os.FileInfo, err error) error {
			if err == nil && fi.Mode().IsRegular() {
				rel, _ := filepath.Rel(src, pth)
				if strings.HasPrefix(rel, ".st") {
					return nil // Syncthing's own folder marker
				}
				if hashOf(pth) != hashOf(filepath.Join(dst, rel)) {
					bad++
				}
			}
			return nil
		})
		if bad > 0 {
			t.Fatalf("%s: %d files differ", mode, bad)
		}
		mib := float64(bytes) / (1 << 20)
		t.Logf("syncthing %s: %d files %.1f MiB in %s (%.1f MiB/s); Mac CPU %d ms, peak RSS %d MiB; phone-side CPU %d ms, RSS %d MiB",
			mode, files, mib, el.Round(time.Millisecond), mib/el.Seconds(), c1-c0, hwm>>10, pc, phwm>>10)
		fmt.Fprintf(out, "syncthing,%s,%d,%.1f,%d,%.2f,%d,%d,%d,%d\n", mode, files, mib, el.Milliseconds(), mib/el.Seconds(), c1-c0, hwm>>10, pc, phwm>>10)
		ph.p.Stop()
		mac.p.Stop()
	}
	// Interrupted large transfer: the phone disappears mid-file and returns.
	big := t.TempDir()
	writeRand(t, filepath.Join(big, "VID_big.mp4"), 512<<20, 99)
	r := startRelay(t, 16<<20)
	phHome := filepath.Join(t.TempDir(), "phone-resume")
	ph, err := Start(t.Context(), Options{Binary: bin(t, "ARR_SYNCTHING"), Home: phHome, Listen: []string{r}, Offline: true, Relays: true})
	if err != nil {
		t.Fatal(err)
	}
	phID, _ := ph.MyID(t.Context())
	mac := start(t, "mac-resume", []string{r})
	mac.p.AddDevice(t.Context(), phID, "phone", []string{r})
	ph.AddDevice(t.Context(), mac.id, "mac", []string{r})
	phn := &node{p: ph, id: phID}
	shareSendOnly(t, phn, "bench-resume", big, map[string]string{mac.id: ""})
	p := waitPending(t, mac, phID)
	dst := filepath.Join(t.TempDir(), "dst")
	t0 := time.Now()
	mac.p.AcceptFolder(t.Context(), p.ID, p.Label, dst, phID)
	for time.Since(t0) < 3*time.Minute {
		s, _ := mac.p.FolderStatus(t.Context(), p.ID)
		if s.NeedBytes > 0 && s.NeedBytes < 300<<20 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	before, _ := mac.p.FolderStatus(t.Context(), p.ID)
	ph.Stop() // phone gone mid-transfer
	time.Sleep(5 * time.Second)
	ph2, err := Start(t.Context(), Options{Binary: bin(t, "ARR_SYNCTHING"), Home: phHome, Listen: []string{r}, Offline: true, Relays: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ph2.Stop)
	t1 := time.Now()
	waitIdle(t, mac, p.ID, 1, 10*time.Minute)
	resume := time.Since(t1)
	if hashOf(filepath.Join(dst, "VID_big.mp4")) != hashOf(filepath.Join(big, "VID_big.mp4")) {
		t.Fatal("resumed file differs")
	}
	doneMiB := float64(512<<20-before.NeedBytes) / (1 << 20)
	t.Logf("syncthing interrupted 512 MiB at %.0f MiB done; resumed and finished in %s (%.0f MiB remaining at 16 MiB/s)", doneMiB, resume.Round(time.Millisecond), 512-doneMiB)
	fmt.Fprintf(out, "syncthing,resume-512MiB,1,512,%d,%.0f,,,,\n", resume.Milliseconds(), doneMiB)
}
