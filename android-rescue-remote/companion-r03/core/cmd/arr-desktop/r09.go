package main

// R0.9 saved copies and optional Syncthing on the command line. Restores
// from saved copies never contact the phone.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/deskapp"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/saved"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/vault"
)

var (
	resticPath   = flag.String("restic", "", "R0.9: restic program (default: beside this program, then PATH)")
	syncthingBin = flag.String("syncthing", "", "R0.9: Syncthing program for optional continuous copies (default: none)")
	vaultHelper  = flag.String("vault-keychain", "", "R0.9: macOS Keychain helper for saved-copies keys (vault9)")
	snapshotID   = flag.String("snapshot", "latest", "R0.9 restore: saved copy id or latest")
	sourceName   = flag.String("source", "mac", "R0.9 restore: mac | offmac")
	repoFlag     = flag.String("repo", "", "R0.9: saved-copies folder (saved-on) or repository to restore from on a new computer (restore)")
	codeFile     = flag.String("recovery-code-file", "", "R0.9 restore: file holding the recovery code (new computer)")
	policyFlag   = flag.String("policy", "1y", "R0.9 saved-on: keep earlier copies 3m | 1y | 2y | forever")
)

var r09Modes = map[string]bool{"saved-on": true, "saved": true, "restore": true, "saved-verify": true, "saved-offmac": true}

// findRestic looks beside this program first (the kit), then PATH.
func findRestic() string {
	if *resticPath != "" {
		return *resticPath
	}
	if exe, err := os.Executable(); err == nil {
		for _, n := range []string{"restic-darwin-arm64", "restic"} {
			p := filepath.Join(filepath.Dir(exe), n)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				return p
			}
		}
	}
	if p, err := exec.LookPath("restic"); err == nil {
		return p
	}
	return ""
}

func secretsFor() (vault.Secrets, error) {
	switch {
	case *vaultHelper != "":
		return &vault.HelperSecrets{Helper: *vaultHelper}, nil
	case *insecureFile:
		return &vault.FileSecrets{Dir: filepath.Join(dataRoot(), ".state")}, nil
	}
	return nil, errors.New("saved copies need --vault-keychain HELPER (macOS) or --insecure-file-store")
}

// savedManager returns the saved-copies manager, or nil without restic.
func savedManager(logf func(string, ...any)) *saved.Manager {
	r := findRestic()
	if r == "" {
		return nil
	}
	sec, err := secretsFor()
	if err != nil {
		return nil
	}
	m := &saved.Manager{Restic: r, Secrets: sec, StateDir: filepath.Join(dataRoot(), ".state"), Logf: logf}
	if err := m.Load(); err != nil {
		logf("saved copies: %v", err)
	}
	return m
}

func appExtras(app *deskapp.App, logf func(string, ...any)) {
	app.Saved = savedManager(logf)
	if *syncthingBin != "" {
		app.Sync = deskapp.NewSync(*syncthingBin, filepath.Join(dataRoot(), ".state"))
	}
}

// runR09 handles the R0.9 modes.
func runR09(ctx context.Context, mode, helper, out string, logf func(string, ...any)) {
	switch mode {
	case "saved-on":
		m := savedManager(logf)
		if m == nil {
			must(errors.New("saved copies need restic and a key store (see --vault-keychain)"))
		}
		folder := *repoFlag
		if folder == "" {
			folder = filepath.Join(dataRoot(), "Saved copies")
		}
		code, err := m.Enable(ctx, folder, *policyFlag)
		must(err)
		// The recovery code goes to the terminal only, never to the JSON
		// result that scripts may store.
		fmt.Fprintf(os.Stderr, "\n  RECOVERY CODE:  %s\n\n  Write it down and keep it away from this Mac. With it and restic, the\n  saved copies open on any computer. It is shown only now.\n\n", code)
		emit(map[string]any{"event": "result", "ok": true, "stage": mode, "folder": folder, "policy": m.Config().Policy})
	case "saved-offmac":
		m := savedManager(logf)
		if m == nil {
			must(errors.New("saved copies need restic"))
		}
		var env []string
		if c := os.Getenv("RCLONE_CONFIG"); c != "" {
			env = []string{"RCLONE_CONFIG=" + c}
		}
		code, err := m.SetOffMac(ctx, *repoFlag, env)
		must(err)
		fmt.Fprintf(os.Stderr, "\n  NEW RECOVERY CODE:  %s\n\n  It now opens the saved copies on this Mac and at %s. The old code no longer works.\n\n", code, saved.Describe(*repoFlag))
		emit(map[string]any{"event": "result", "ok": true, "stage": mode, "offmac": saved.Describe(*repoFlag)})
	case "saved":
		m := savedManager(logf)
		if m == nil {
			must(errors.New("saved copies need restic"))
		}
		vs, err := m.Versions(ctx, *deviceID)
		must(err)
		emit(map[string]any{"event": "saved", "ok": true, "status": m.Status(*deviceID), "versions": vs})
	case "saved-verify":
		m := savedManager(logf)
		if m == nil {
			must(errors.New("saved copies need restic"))
		}
		err := m.Verify(ctx, "100%")
		emit(map[string]any{"event": "result", "ok": err == nil, "stage": mode, "error": errText(err)})
		if err != nil {
			os.Exit(2)
		}
	case "restore":
		restoreMode(ctx, out, logf)
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// restoreMode restores from saved copies: on this Mac (--source mac or
// offmac), or on a new computer from --repo with --recovery-code-file.
func restoreMode(ctx context.Context, out string, logf func(string, ...any)) {
	var src *saved.Repo
	device := *deviceID
	if *repoFlag != "" {
		if *codeFile == "" {
			must(errors.New("restoring on a new computer needs --recovery-code-file"))
		}
		b, err := os.ReadFile(*codeFile)
		must(err)
		code, err := vault.NormaliseCode(string(b))
		must(err)
		r := findRestic()
		if r == "" {
			must(vault.ErrNoRestic)
		}
		var env []string
		if c := os.Getenv("RCLONE_CONFIG"); c != "" {
			env = []string{"RCLONE_CONFIG=" + c}
		}
		src = &saved.Repo{V: &vault.Vault{Restic: r, Repo: *repoFlag, Env: env, Password: func() ([]byte, error) { return code, nil }}, Label: "offmac"}
	} else {
		m := savedManager(logf)
		if m == nil {
			must(errors.New("saved copies need restic"))
		}
		var err error
		src, err = m.Source(*sourceName, "")
		must(err)
	}
	stage = "saved"
	vs, err := src.Versions(ctx, device)
	must(err)
	if len(vs) == 0 {
		must(errors.New("no saved copies for this phone at that location"))
	}
	if device == "" {
		hosts := map[string]bool{}
		for _, v := range vs {
			m, err := src.Manifest(ctx, v.ID)
			if err == nil {
				hosts[m.Device] = true
				device = m.Device
			}
		}
		if len(hosts) != 1 {
			must(errors.New("several phones have saved copies here; choose one with --device"))
		}
	}
	pick := vs[0]
	if *snapshotID != "" && *snapshotID != "latest" {
		found := false
		for _, v := range vs {
			if v.ID == *snapshotID || strings.HasPrefix(v.ID, *snapshotID) {
				pick, found = v, true
			}
		}
		if !found {
			must(errors.New("no saved copy with that id"))
		}
	}
	m, err := src.Manifest(ctx, pick.ID)
	must(err)
	if m.Device != device {
		must(errors.New("this saved copy belongs to another phone"))
	}
	dest := out
	if dest == "" || dest == "recovered" {
		dest = filepath.Join(dataRoot(), "Recovered from saved copies", time.UnixMilli(m.Taken).Format("2006-01-02 1504"))
	}
	dest, _ = filepath.Abs(dest)
	j, err := saved.NewRestore(device, pick.ID, src.Label, m, nil, *filter, dest)
	must(err)
	stage = "restore"
	start := time.Now()
	err = src.Restore(ctx, j, func() {
		t := j.Totals()
		logf("restored %d/%d files", t.Done, t.Files)
	})
	p, reason := j.PhaseReason()
	emit(map[string]any{"event": "result", "ok": err == nil && p == remote.PhaseComplete && j.Totals().Failed == 0, "stage": p, "reason": reason,
		"totals": j.Totals(), "job": j.Spec.ID, "saved_at": m.Taken, "partial": !m.Complete, "seconds": time.Since(start).Seconds(), "dest": dest})
	if err != nil || p != remote.PhaseComplete || j.Totals().Failed > 0 {
		os.Exit(2)
	}
}
