package deskapp

// R0.12 measurements (ARR_R012_BENCH=1, ARR_R012_OUT=file.csv): the
// integrated path end to end on this Linux host: the simulated owner
// turns synchronisation on, the Mac sets itself up from the sealed offer,
// a window runs the phone engine (Companion's mobile.SyncEngine with the
// real Syncthing program) and the Mac's engine receives. Loopback TCP for
// "direct", a private loopback strelaysrv for "relay". Phone and Mac
// engine CPU and memory from /proc. Host overhead and protocol cost, not
// Android, Wi-Fi or public relay speed.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

func procTree(pid int) (cpuMs, rssKiB, hwmKiB int64) {
	read := func(p int) (int64, int64, int64, int) {
		var c, r, h int64
		pp := 0
		if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p)); err == nil {
			f := strings.Fields(string(b)[strings.LastIndexByte(string(b), ')')+2:])
			ut, _ := strconv.ParseInt(f[11], 10, 64)
			st, _ := strconv.ParseInt(f[12], 10, 64)
			c = (ut + st) * 10
			pp, _ = strconv.Atoi(f[1])
		}
		if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", p)); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				fs := strings.Fields(l)
				if len(fs) > 1 && fs[0] == "VmRSS:" {
					r, _ = strconv.ParseInt(fs[1], 10, 64)
				}
				if len(fs) > 1 && fs[0] == "VmHWM:" {
					h, _ = strconv.ParseInt(fs[1], 10, 64)
				}
			}
		}
		return c, r, h, pp
	}
	c, r, h, _ := read(pid)
	return c, r, h
}

type sampler struct {
	mu        sync.Mutex
	stop      chan struct{}
	pidPhone  func() int
	phoneCPU  int64 // summed over windows
	phonePeak int64
	lastRSS   int64 // the engine's resident memory in its last second (up to date, idle)
}

func (s *sampler) run() {
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	cur := 0
	var curCPU int64
	for {
		select {
		case <-s.stop:
			s.mu.Lock()
			s.phoneCPU += curCPU
			s.mu.Unlock()
			return
		case <-t.C:
		}
		p := s.pidPhone()
		if p != cur {
			s.mu.Lock()
			s.phoneCPU += curCPU
			s.mu.Unlock()
			cur, curCPU = p, 0
		}
		if p > 0 {
			c, r, h := procTree(p)
			s.mu.Lock()
			if c > curCPU {
				curCPU = c
			}
			if r > 0 {
				s.lastRSS = r
			}
			s.phonePeak = max(s.phonePeak, h)
			s.mu.Unlock()
		}
	}
}

func TestR012BenchIntegratedSync(t *testing.T) {
	if os.Getenv("ARR_R012_BENCH") == "" {
		t.Skip("ARR_R012_BENCH not set")
	}
	out, err := os.OpenFile(os.Getenv("ARR_R012_OUT"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if st, _ := out.Stat(); st.Size() == 0 {
		fmt.Fprintln(out, "scenario,path,files,mib,setup_s,transfer_s,total_s,mib_per_s,phone_cpu_s,phone_peak_mib,phone_idle_mib,mac_cpu_s,mac_peak_mib,engine_ready_ms,stop_ms,sent_mib,phone_engine_storage_mib")
	}
	type scen struct {
		name, relay string
		rate        int
		prep        func(dcim string) (int, int64)
	}
	dataset := func(dcim string) (int, int64) {
		n, total := 0, int64(0)
		for i := 1; i <= 40; i++ {
			sz := int64(60+i*23) << 10
			synth.WriteFile(filepath.Join(dcim, "Bench", fmt.Sprintf("IMG_%04d.jpg", i)), sz, uint64(i))
			n, total = n+1, total+sz
		}
		for i := 1; i <= 1000; i++ {
			sz := int64(1024 + (i*37)%7168)
			synth.WriteFile(filepath.Join(dcim, "Bench", "Documents", fmt.Sprintf("note-%04d.txt", i)), sz, uint64(5000+i))
			n, total = n+1, total+sz
		}
		synth.WriteFile(filepath.Join(dcim, "Bench", "VID_0001.mp4"), 256<<20, 77)
		return n + 1, total + 256<<20
	}
	gib := func(dcim string) (int, int64) {
		synth.WriteFile(filepath.Join(dcim, "Bench", "VID_1GiB.mp4"), 1<<30, 1024)
		return 1, 1 << 30
	}
	small := func(dcim string) (int, int64) {
		total := int64(0)
		for i := 0; i < 5000; i++ {
			sz := int64(500 + (i*53)%4000)
			synth.WriteFile(filepath.Join(dcim, "Bench", fmt.Sprintf("d%02d", i%50), fmt.Sprintf("f-%05d.txt", i)), sz, uint64(9000+i))
			total += sz
		}
		return 5000, total
	}
	scens := []scen{
		{"dataset-1041-files-281MiB", "", 0, dataset},
		{"one-1GiB-video", "", 0, gib},
		{"5000-small-files", "", 0, small},
		{"one-1GiB-video", "relay", 0, gib},
		{"dataset-1041-files-281MiB", "relay-4MiBps", 4 << 20, dataset},
	}
	if only := os.Getenv("ARR_R012_ONLY"); only != "" {
		var keep []scen
		for _, s := range scens {
			if strings.Contains(s.name+"/"+s.relay, only) {
				keep = append(keep, s)
			}
		}
		scens = keep
	}
	for _, sc := range scens {
		relay := ""
		if sc.relay != "" {
			relay = privateRelay(t, sc.rate)
		}
		var files int
		var bytes int64
		e := newSyncEnvOpt(t, relay, false, func(scopes map[string]string) { files, bytes = sc.prep(scopes["DCIM"]) })
		var mu sync.Mutex
		var connectedAt time.Time
		var readyMs, stopMs, sentLast int64 = -1, -1, 0
		e.sync.Events = func(j string) {
			var ev struct {
				Type, State string
				ReadyMs     int64 `json:"ready_ms"`
				StopMs      int64 `json:"stop_ms"`
				Sent        int64 `json:"sent_bytes"`
				Connected   bool  `json:"connected"`
				Need        int64 `json:"need_bytes"`
			}
			if json.Unmarshal([]byte(j), &ev) != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case ev.Type == "state" && ev.State == "waiting" && ev.ReadyMs > 0 && readyMs < 0:
				readyMs = ev.ReadyMs
			case ev.Type == "state" && ev.State == "connected" && connectedAt.IsZero():
				connectedAt = time.Now()
			case ev.Type == "state" && ev.State == "ended":
				if ev.StopMs >= 0 && stopMs < 0 {
					stopMs = ev.StopMs
				}
				sentLast += ev.Sent
			}
		}
		smp := &sampler{stop: make(chan struct{}), pidPhone: e.sync.EnginePid}
		go smp.run()
		macPid := func() int {
			e.app.Sync.mu.Lock()
			defer e.app.Sync.mu.Unlock()
			if e.app.Sync.proc == nil {
				return 0
			}
			return e.app.Sync.proc.Pid()
		}
		var mac0 int64
		t0 := time.Now()
		e.sync.Set(true, nil)
		var done time.Time
		relayed := false
		deadline := time.Now().Add(20 * time.Minute)
		for time.Now().Before(deadline) {
			v := e.view()
			if v != nil && v.Connected && v.Slow {
				relayed = true
			}
			if v != nil && upToDate(v) && v.Connected && v.Total >= bytes {
				done = time.Now()
				break
			}
			if mac0 == 0 {
				if p := macPid(); p > 0 {
					mac0, _, _ = procTree(p)
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		if done.IsZero() {
			t.Fatalf("%s/%s: not complete", sc.name, sc.relay)
		}
		macCPU, _, macHWM := procTree(macPid())
		waitFor(t, 2*time.Minute, "window end", func() bool { return !e.sync.Running() })
		close(smp.stop)
		time.Sleep(200 * time.Millisecond)
		// The files arrived intact.
		sameSynced(t, filepath.Join(e.scopes["DCIM"], "Bench"), e.macPath("Camera", "Bench"))
		mu.Lock()
		setup := connectedAt.Sub(t0)
		transfer := done.Sub(connectedAt)
		path := "direct"
		if relay != "" {
			path = sc.relay
		}
		if relayed != (relay != "") {
			t.Fatalf("%s: measured relayed=%v", sc.name, relayed)
		}
		mib := float64(bytes) / (1 << 20)
		var home int64
		filepath.Walk(e.sync.Home, func(_ string, fi os.FileInfo, err error) error {
			if err == nil && fi.Mode().IsRegular() {
				home += fi.Size()
			}
			return nil
		})
		row := fmt.Sprintf("%s,%s,%d,%.1f,%.2f,%.2f,%.2f,%.1f,%.2f,%d,%d,%.2f,%d,%d,%d,%.1f,%.1f", sc.name, path, files, mib, setup.Seconds(), transfer.Seconds(),
			done.Sub(t0).Seconds(), mib/transfer.Seconds(), float64(smp.phoneCPU)/1000, smp.phonePeak>>10, smp.lastRSS>>10, float64(macCPU-mac0)/1000, macHWM>>10,
			readyMs, stopMs, float64(sentLast)/(1<<20), float64(home)/(1<<20))
		mu.Unlock()
		t.Log(row)
		fmt.Fprintln(out, row)
		if sc.name == "dataset-1041-files-281MiB" && relay == "" {
			// Incremental window: 5 edits and 1 new photo.
			for i := 1; i <= 5; i++ {
				synth.WriteFile(filepath.Join(e.scopes["DCIM"], "Bench", "Documents", fmt.Sprintf("note-%04d.txt", i)), 2048, uint64(900+i))
			}
			synth.WriteFile(filepath.Join(e.scopes["DCIM"], "Bench", "IMG_9001.jpg"), 400<<10, 9001)
			n := len(e.sync.Causes())
			t1 := time.Now()
			e.phone.SyncNow(t.Context())
			waitFor(t, 5*time.Minute, "incremental window end", func() bool { return len(e.sync.Causes()) > n && !e.sync.Running() })
			el := time.Since(t1)
			sameSynced(t, filepath.Join(e.scopes["DCIM"], "Bench"), e.macPath("Camera", "Bench"))
			row := fmt.Sprintf("incremental-5-edits-1-new,direct,6,0.4,,,%.2f,,,,,,,,,,", el.Seconds())
			t.Log(row)
			fmt.Fprintln(out, row)
		}
	}
}
