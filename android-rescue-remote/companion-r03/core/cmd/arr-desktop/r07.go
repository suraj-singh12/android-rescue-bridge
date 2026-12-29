package main

// R0.7 ongoing personal recovery modes. The assisted (helper) and R0.6
// modes in main.go are unchanged.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/deskapp"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/paircode"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/portmap"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

var (
	storeFile    = flag.String("store-file", "", "R0.7: insecure evaluation device store (needs --insecure-file-store)")
	insecureFile = flag.Bool("insecure-file-store", false, "R0.7: allow the evaluation file store on hosts without a keychain")
	deviceID     = flag.String("device", "", "R0.7: paired phone id (see --mode devices)")
	filter       = flag.String("filter", "all", "R0.7: all | photos | videos | documents | audio")
	appPort      = flag.Int("port", 0, "R0.7 app: loopback port (0 = any)")
	noBrowser    = flag.Bool("no-browser", false, "R0.7 app: print the link instead of opening a browser")
	root         = flag.String("root", "", "R0.7: data folder (default ~/Android Rescue R07)")
	phoneName    = flag.String("name", "My phone", "R0.7 pair: name for the phone")
	waitFor      = flag.Duration("wait", 72*time.Hour, "R0.7 recover/backup: how long to wait for the phone")
	importR06    = flag.Bool("import-r06", false, "R0.7: explicitly import the R0.6 Keychain pairing")
	fallbackOK   = flag.Bool("fallback", false, "R0.8 recover: allow the slow encrypted mailbox fallback for small files")
	noPortMap    = flag.Bool("no-portmap", false, "R0.8: do not ask the home router for a port mapping")
)

var r07Modes = map[string]bool{"app": true, "devices": true, "recover": true, "backup": true, "forget": true, "stop-code": true, "pair7": true}

func dataRoot() string {
	if *root != "" {
		return *root
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Android Rescue R07")
}

func openStore(helper string) (remote.Store, error) {
	switch {
	case helper != "":
		return &remote.HelperStore{Helper: helper}, nil
	case *storeFile != "" && *insecureFile:
		return &remote.FileStore{Path: *storeFile}, nil
	case *storeFile != "":
		return nil, errors.New("--store-file needs --insecure-file-store (evaluation only)")
	}
	return nil, errors.New("need --keychain HELPER (macOS) or --store-file with --insecure-file-store")
}

func direct() transport.DirectConfig {
	if os.Getenv("ARR_REHEARSAL_LOOPBACK") == "1" {
		// Host rehearsal with simulated phones on this computer only.
		return transport.DirectConfig{IncludeLoopback: true, Interfaces: []string{"lo", "lo0"}}
	}
	return transport.DirectConfig{STUN: []string{"stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"}}
}

func emit(v any) {
	b, _ := json.Marshal(v)
	fmt.Println(string(b))
}

// runR07 handles an R0.7 mode and exits. It returns false for other modes.
// comparisonText is the terminal's first-trust check. It is printed once,
// unfiltered, next to the phone's identical screen; nobody types it.
func comparisonText(sas string) string {
	return "\n  Do these match?  " + sas + "\n  Visual check only: compare it with the phone and never type it anywhere.\n" +
		"  Tap Trust Mac on the phone only if every digit matches. Otherwise tap Deny.\n\n"
}

func runR07(mode, helper, invitePath, out string) bool {
	if mode == "pair" && invitePath != "" {
		if b, err := os.ReadFile(invitePath); err == nil {
			_, short := paircode.Normalize(string(b))
			if _, err := remote.ParsePairing(string(b)); short || err == nil {
				mode = "pair7"
			}
		}
	}
	if !r07Modes[mode] && !r09Modes[mode] && !r010Modes[mode] {
		return false
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	stage = mode
	if r010Modes[mode] {
		runR010(ctx, mode, helper, out, func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05 ")+f+"\n", a...) })
		return true
	}
	if r09Modes[mode] {
		runR09(ctx, mode, helper, out, func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05 ")+f+"\n", a...) })
		return true
	}
	if mode == "stop-code" {
		fmt.Fprint(os.Stderr, "Emergency stop code: ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		box, err := rendezvous.OpenServers(rendezvous.DefaultServers)
		must(err)
		must(rendezvous.PostStop(ctx, box, line, time.Now()))
		emit(map[string]any{"event": "result", "ok": true, "stage": mode})
		return true
	}
	st, err := openStore(helper)
	must(err)
	if *importR06 {
		hs, ok := st.(*remote.HelperStore)
		if !ok {
			must(errors.New("R0.6 import needs the Keychain helper"))
		}
		d, err := hs.ImportR06(*phoneName)
		must(err)
		must(st.Add(d))
		fmt.Fprintf(os.Stderr, "Imported %s. Turn on ongoing recovery on the phone to use it.\n", d.Name)
	}
	logf := func(f string, a ...any) { fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05 ")+f+"\n", a...) }
	switch mode {
	case "app":
		app := &deskapp.App{Store: st, Root: dataRoot(), Direct: direct(), Logf: logf, NoPortMap: *noPortMap || os.Getenv("ARR_REHEARSAL_LOOPBACK") == "1"}
		appExtras(app, logf)
		url, err := app.Start(ctx, *appPort)
		must(err)
		fmt.Fprintln(os.Stderr, "Android Rescue · My Devices is running on this Mac only.")
		fmt.Fprintln(os.Stderr, "Open: "+url)
		fmt.Fprintln(os.Stderr, "Keep this window open while recovering. Press Control-C to quit.")
		if !*noBrowser && runtime.GOOS == "darwin" {
			_ = exec.Command("/usr/bin/open", url).Start()
		}
		<-ctx.Done()
	case "pair7":
		var b []byte
		if invitePath == "-" {
			scanner := bufio.NewScanner(os.Stdin)
			if !scanner.Scan() {
				must(paircode.ErrCode)
			}
			b = scanner.Bytes()
			if _, ok := paircode.Normalize(string(b)); !ok {
				must(paircode.ErrCode)
			}
		} else {
			b, err = os.ReadFile(invitePath)
		}
		must(err)
		stage = "pairing"
		d, err := remote.Pair(ctx, string(b), *phoneName, direct(), func(sas string) {
			stage = "phone_confirmation"
			fmt.Fprint(os.Stderr, comparisonText(sas))
		})
		if errors.Is(err, paircode.ErrCode) || errors.Is(err, paircode.ErrMailbox) {
			fmt.Fprintln(os.Stderr, err)
			stage = "pairing_code"
		}
		must(err)
		stage = "keychain"
		must(st.Add(d))
		emit(map[string]any{"event": "result", "ok": true, "stage": "paired", "device": d.ID})
	case "devices":
		ds, err := st.List()
		must(err)
		var out []remote.Status
		for _, d := range ds {
			box, err := rendezvous.OpenServers(d.Servers)
			if err != nil {
				continue
			}
			t := remote.NewTracker(d, box, filepath.Join(dataRoot(), ".state"))
			pctx, pcancel := context.WithTimeout(ctx, 8*time.Second)
			t.Run(pctx)
			pcancel()
			s := t.Status()
			if s.Wake != nil {
				// The wake endpoint is a capability URL: report only that it is set.
				s.Wake = &rendezvous.Wake{Endpoint: "set"}
			}
			out = append(out, s)
		}
		emit(map[string]any{"event": "devices", "devices": out})
	case "forget":
		err := remote.ForgetWith(ctx, st, *deviceID, &remote.Tombstones{Path: filepath.Join(dataRoot(), ".state", "tombstones.json")})
		if err != nil && strings.Contains(err.Error(), "no paired phone") {
			must(err)
		}
		r := map[string]any{"event": "result", "ok": true, "stage": mode}
		if err != nil {
			r["note"] = "removed here; the phone could not be told, remove this computer on the phone too"
		}
		emit(r)
	case "recover", "backup":
		d, err := remote.Find(st, *deviceID)
		must(err)
		box, err := rendezvous.OpenServers(d.Servers)
		must(err)
		t := remote.NewTracker(d, box, filepath.Join(dataRoot(), ".state"))
		go t.Run(ctx)
		kind := rendezvous.KindRecover
		if mode == "backup" {
			kind, *filter = rendezvous.KindBackup, "all"
		}
		dest := out
		if dest == "" || dest == "recovered" {
			dest = filepath.Join(dataRoot(), d.Name+" "+d.ID[:4], map[string]string{"recover": "Recovered", "backup": "Backup"}[mode])
		}
		dest, _ = filepath.Abs(dest)
		j, err := remote.NewJournal(remote.Spec{Device: d.ID, Kind: kind, Filter: *filter, Dest: dest, Fallback: *fallbackOK && mode == "recover"})
		must(err)
		wctx, wcancel := context.WithTimeout(ctx, *waitFor)
		defer wcancel()
		last := ""
		var mapper *remote.Mapper
		rehearsal := os.Getenv("ARR_REHEARSAL_LOOPBACK") == "1"
		if !*noPortMap && !rehearsal {
			mapper = &remote.Mapper{Client: &portmap.Client{Logf: logf}, Logf: logf}
		}
		sm := savedManager(logf)
		r := &remote.Runner{Tracker: t, Direct: direct(), Logf: logf, Mapper: mapper, TCP: !*noPortMap && !rehearsal, DoneBody: func(j *remote.Journal) any {
			var versions, off bool
			if sm != nil {
				versions, off = sm.Config().Enabled, sm.Config().OffMac != ""
			}
			if sc := remote.SavedCopyOf(j, versions, off); sc != nil {
				return sc
			}
			return nil
		}, OnUpdate: func(j *remote.Journal) {
			p, reason := j.PhaseReason()
			tot := j.Totals()
			line := fmt.Sprintf("%s %s %d/%d", p, reason, tot.Done, tot.Files-tot.Skipped)
			if line != last {
				last = line
				logf("%s", strings.TrimSpace(line))
			}
		}}
		stage = "transfer"
		err = r.Run(wctx, j)
		p, reason := j.PhaseReason()
		var savedInfo any
		if mode == "backup" && sm != nil && sm.Config().Enabled {
			// R0.9: record the saved copy (also after an interruption).
			stage = "saved"
			serr := sm.AfterBackup(ctx, j, d.Name, filepath.Dir(dest), 0)
			st := sm.Status(d.ID)
			savedInfo = map[string]any{"ok": serr == nil, "error": errText(serr), "files": st.Files, "partial": st.Partial,
				"verified": st.LastVerified > 0, "offmac": st.OffMacLast > 0, "offmac_error": st.OffMacErr}
		}
		emit(map[string]any{"event": "result", "ok": err == nil && p == remote.PhaseComplete, "stage": p, "reason": reason,
			"totals": j.Totals(), "windows": j.Windows, "connects": j.Connects, "paths": j.Paths, "job": j.Spec.ID,
			"mailbox_files": j.ViaMailbox(), "wakes": j.Wakes, "portmaps": mapper.Granted(), "last_error": j.LastError, "saved": savedInfo})
		if err != nil || p != remote.PhaseComplete {
			os.Exit(2)
		}
	}
	return true
}
