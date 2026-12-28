// arr-r07-sim runs the R0.7 desktop app against simulated enrolled phones
// on this computer. No phone, account or internet is needed. It is for
// rehearsal and screenshots only; results are host simulations.
package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/deskapp"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/r07sim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/vault"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/mobile"
)

func main() {
	work := flag.String("work", "", "scratch folder (created)")
	mailbox := flag.String("mailbox", "", "mailbox server (default: in-process memory; e.g. http://127.0.0.1:18080 for a local ntfy)")
	interval := flag.Duration("interval", 5*time.Second, "simulated check-in interval")
	port := flag.Int("port", 0, "app port")
	offline := flag.Bool("second-offline", true, "add a second phone that never checks in")
	restic := flag.String("restic", "", "R0.9: restic program; enables saved copies in the simulated app")
	stBin := flag.String("syncthing", "", "R0.9: Syncthing program for the optional continuous-copy panel")
	deadFile := flag.String("dead-file", "", "R0.9: while this file exists the simulated phone is unreachable (dead phone)")
	shared := flag.Bool("shared", false, "R0.11: approved windows show all shared storage of the simulated phone")
	approveDelay := flag.Duration("approve-delay", 0, "R0.10: simulated owner's time to answer a file-management request")
	syncBin := flag.String("sync-engine", "", "R0.12: Syncthing program for the simulated phone's built-in synchronisation (DCIM and Documents chosen by the simulated owner)")
	syncOff := flag.String("sync-off-file", "", "R0.12: while this file exists the simulated owner has synchronisation turned off")
	syncListen := flag.String("sync-listen", "tcp://127.0.0.1:22001", "R0.12: the simulated phone engine's loopback address (or a private relay:// URL)")
	macListen := flag.String("sync-mac-listen", "tcp://127.0.0.1:22000", "R0.12: this app's engine address in the simulation")
	approve := flag.String("approve", "", "R0.10: simulated owner answer to file-management requests: \"\" (allow 30 min), \"decline\", or a file whose existence means allow")
	flag.Parse()
	if *work == "" {
		d, _ := os.MkdirTemp("", "arr-r07-sim-")
		*work = d
	}
	if abs, err := filepath.Abs(*work); err == nil {
		*work = abs
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05 ")+f+"\n", a...) }
	server := *mailbox
	if server == "" {
		server = rendezvous.RegisterMemory("sim", &rendezvous.Memory{Delay: 120 * time.Millisecond})
	}
	scopes, err := synth.Phone(filepath.Join(*work, "phone"))
	if err != nil {
		panic(err)
	}
	if err := r07sim.Samples(scopes); err != nil {
		panic(err)
	}
	loop := transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	store := &remote.FileStore{Path: filepath.Join(*work, "devices.json")}
	p := &r07sim.Phone{Name: "Pixel test phone", Scopes: scopes, Servers: []string{server}, Interval: *interval, Direct: loop, Logf: logf, Fallback: true,
		Presence: rendezvous.Presence{Battery: 64, Charging: true, Network: "wifi", Unmetered: true, CheckinS: int(interval.Seconds()), Folders: 2,
			Version: "0.9.0-sim", Fast: true, Fallback: true}}
	if err := store.Add(p.Enrol()); err != nil {
		panic(err)
	}
	if *offline {
		q := &r07sim.Phone{Name: "Old Samsung", Servers: []string{server}}
		if err := store.Add(q.Enrol()); err != nil {
			panic(err)
		}
	}
	// R0.10: the simulated owner opens DCIM for changes; Documents stays read-only.
	p.Owner = func(job string) ([]string, time.Duration, bool) {
		time.Sleep(*approveDelay)
		switch {
		case *approve == "decline":
			return nil, 0, false
		case *approve != "":
			if _, err := os.Stat(*approve); err != nil {
				return nil, 0, false
			}
		}
		logf("sim phone: owner allowed changes for %s (simulated tap)", job)
		if *shared {
			return []string{"Internal storage"}, 30 * time.Minute, true
		}
		return []string{"DCIM"}, 30 * time.Minute, true
	}
	if *shared {
		vol := filepath.Join(*work, "phone")
		for _, d := range []string{"Download", "Recordings", "Android/data/com.example.bank", "Android/obb/com.example.game", "Android/media"} {
			_ = os.MkdirAll(filepath.Join(vol, d), 0o700)
		}
		_ = os.WriteFile(filepath.Join(vol, "Android/data/com.example.bank/private.db"), []byte("synthetic private app data"), 0o600)
		_ = os.WriteFile(filepath.Join(vol, "Download/boarding-pass.pdf"), []byte("%PDF-1.4 synthetic"), 0o600)
		_ = os.WriteFile(filepath.Join(vol, "Recordings/voice-note.m4a"), []byte("synthetic audio"), 0o600)
		p.Shared = []phone.SharedRoot{{Name: "Internal storage", Path: vol}}
	}
	if *syncBin != "" {
		if *stBin == "" {
			*stBin = *syncBin
		}
		p.Sync = &r07sim.Sync{Binary: *syncBin, Home: filepath.Join(*work, "phone-engine"), Listen: []string{*syncListen},
			Relays: strings.HasPrefix(*syncListen, "relay://"), Enabled: true, IdleS: 60,
			Folders: []mobile.SyncFolderConfig{{ID: "arr-simcam01", Label: "Camera", Path: scopes["DCIM"]},
				{ID: "arr-simdoc01", Label: "Documents", Path: scopes["Documents"]}}}
		if *syncOff != "" {
			go func() {
				for ctx.Err() == nil {
					_, err := os.Stat(*syncOff)
					p.Sync.Set(err != nil, nil)
					time.Sleep(500 * time.Millisecond)
				}
			}()
		}
	}
	go p.Run(ctx)
	if *deadFile != "" {
		go func() {
			for ctx.Err() == nil {
				_, err := os.Stat(*deadFile)
				p.SetOffline(err == nil)
				time.Sleep(500 * time.Millisecond)
			}
		}()
	}
	app := &deskapp.App{Store: store, Root: filepath.Join(*work, "Android Rescue R07"), Direct: loop, Logf: logf, NoPortMap: true,
		Pair: func(ctx context.Context, invite, name string, onSAS func(string)) (remote.Device, error) {
			onSAS("482 913")
			time.Sleep(6 * time.Second)
			q := &r07sim.Phone{Name: name, Servers: []string{server}}
			return q.Enrol(), nil
		}}
	if *restic != "" {
		state := filepath.Join(*work, "Android Rescue R07", ".state")
		app.Saved = &saved.Manager{Restic: *restic, Secrets: &vault.FileSecrets{Dir: state}, StateDir: state, Logf: logf}
	}
	if *stBin != "" {
		// Simulation: Syncthing on loopback only, no public discovery or relays.
		app.Sync = deskapp.NewSyncLoopback(*stBin, filepath.Join(*work, "Android Rescue R07", ".state"), *macListen)
	}
	url, err := app.Start(ctx, *port)
	if err != nil {
		panic(err)
	}
	var inv secure.Invite
	rand.Read(inv.PhoneFP[:])
	rand.Read(inv.Secret[:])
	inv.Expires, inv.Relay = time.Now().Add(30*time.Minute), secure.MailboxPrefix+server
	_ = os.WriteFile(filepath.Join(*work, "invite.txt"), []byte("ARRP-"+inv.Encode()[5:]), 0o600)
	fmt.Println(url)
	fmt.Fprintln(os.Stderr, "Simulation only. Work folder: "+*work)
	<-ctx.Done()
}
