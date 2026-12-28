package stsync

// R0.11 embedding prototype (ARR_R011_BENCH=1): Syncthing as it would run
// inside Companion, on demand instead of continuously. A "phone" Syncthing
// starts only for an approved window, offers one send-only folder, syncs
// with the Mac's receive-only folder, and stops; a second window after a
// few changes measures an incremental run. Real Syncthing, loopback, no
// discovery or relays: a host model of the Android lifecycle, not Android.

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestR011SyncthingOnDemand(t *testing.T) {
	if os.Getenv("ARR_R011_BENCH") == "" {
		t.Skip("ARR_R011_BENCH not set")
	}
	out, _ := os.OpenFile(os.Getenv("ARR_R09_OUT"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	defer out.Close()
	src := t.TempDir()
	files, bytes := dataset(t, src)
	mac := start(t, "mac-ondemand", nil)
	phHome := filepath.Join(t.TempDir(), "phone-ondemand")
	port, _ := freePort()
	listen := []string{fmt.Sprintf("tcp://127.0.0.1:%d", port)}
	window := func(label string, wantFiles int, first bool) {
		t0 := time.Now()
		ph, err := Start(t.Context(), Options{Binary: bin(t, "ARR_SYNCTHING"), Home: phHome, Listen: listen, Offline: true})
		if err != nil {
			t.Fatal(err)
		}
		id, err := ph.MyID(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		ready := time.Since(t0)
		n := &node{p: ph, id: id, port: port}
		var folder string
		if first {
			mac.p.AddDevice(t.Context(), id, "phone", n.addr())
			ph.AddDevice(t.Context(), mac.id, "mac", mac.addr())
			shareSendOnly(t, n, "ondemand", src, map[string]string{mac.id: ""})
			p := waitPending(t, mac, id)
			mac.p.AcceptFolder(t.Context(), p.ID, p.Label, filepath.Join(t.TempDir(), "dst"), id)
			folder = p.ID
		} else {
			folder = "ondemand"
		}
		synced := waitIdle(t, mac, folder, wantFiles, 15*time.Minute)
		cpu, hwm := procStats(ph.cmd.Process.Pid)
		total := time.Since(t0)
		ph.Stop()
		t.Logf("on-demand %s: engine ready %s, in sync %s after start (%s waiting), phone-side CPU %d ms, peak RSS %d MiB",
			label, ready.Round(time.Millisecond), total.Round(time.Millisecond), synced.Round(time.Millisecond), cpu, hwm>>10)
		fmt.Fprintf(out, "syncthing-ondemand,%s,%d,%.1f,%d,%d,%d,%d\n", label, wantFiles, float64(bytes)/(1<<20), ready.Milliseconds(), total.Milliseconds(), cpu, hwm>>10)
	}
	window("first", files, true)
	// Between windows the phone changes a little: 5 edits and 1 new photo.
	for i := 1; i <= 5; i++ {
		writeRand(t, filepath.Join(src, fmt.Sprintf("Documents/note-%04d.txt", i)), 2048, uint64(900+i))
	}
	writeRand(t, filepath.Join(src, "Camera/IMG_9001.jpg"), 400<<10, 9001)
	window("incremental", files+1, false)
}
