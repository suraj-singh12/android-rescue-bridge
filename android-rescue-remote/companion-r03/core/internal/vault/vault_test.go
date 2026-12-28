package vault

// These tests drive the real restic program (ARR_RESTIC or restic on
// PATH). Without it they are skipped, never faked.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func resticBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("ARR_RESTIC"); p != "" {
		return p
	}
	p, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("restic not available (set ARR_RESTIC)")
	}
	return p
}

func newVault(t *testing.T, repo string, pw string) *Vault {
	return &Vault{Restic: resticBin(t), Repo: repo, Password: func() ([]byte, error) { return []byte(pw), nil }}
}

func TestRecoveryCode(t *testing.T) {
	c := NewRecoveryCode()
	if len(c) != 35 || strings.Count(c, "-") != 5 {
		t.Fatalf("code shape %q", c)
	}
	n, err := NormaliseCode(strings.ToLower(strings.ReplaceAll(c, "-", " ")))
	if err != nil || string(n) != c {
		t.Fatalf("normalise: %q %v", n, err)
	}
	if _, err := NormaliseCode("ABCDE-12345"); err == nil {
		t.Fatal("short code accepted")
	}
	if NewRecoveryCode() == c {
		t.Fatal("codes repeat")
	}
}

func TestClassify(t *testing.T) {
	for in, want := range map[string]error{
		"Save(<data/f76da16197>) failed: unexpected HTTP response (507): 507 Insufficient Storage": ErrNoSpace,
		"write /x/data/ab: no space left on device":                                                ErrNoSpace,
		"Fatal: wrong password or no key found":                                                    ErrWrongKey,
		"Fatal: unable to open config file: stat /x/config: no such file or directory":             ErrNotFound,
		"ciphertext verification failed":                                                           ErrDamaged,
		"dial tcp 127.0.0.1:1: connect: connection refused":                                        ErrUnreachable,
	} {
		if got := Classify(in); !errors.Is(got, want) {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
	if err := Classify("Fatal: unable to open config file: stat /tmp/TestQuota507/config: no such file or directory"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("path words changed the outcome: %v", err)
	}
	if s := Classify("Fatal: something at /Users/name/secret/place").Error(); strings.Contains(s, "/Users") {
		t.Fatalf("path leaked: %s", s)
	}
}

func TestVaultLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	v := newVault(t, repo, "machine-password-1")
	if ok, err := v.Exists(ctx); ok || err != nil {
		t.Fatalf("exists before init: %v %v", ok, err)
	}
	if err := v.Init(ctx); err != nil {
		t.Fatal(err)
	}
	ks, err := v.Keys(ctx)
	if err != nil || len(ks) != 1 || ks[0].Host != "arr" {
		t.Fatalf("keys after init should be one 'arr' key: %+v %v", ks, err)
	}
	// Plain-text key files must not carry this computer's host name.
	host, _ := os.Hostname()
	entries, _ := os.ReadDir(filepath.Join(repo, "keys"))
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(repo, "keys", e.Name()))
		if host != "" && bytes.Contains(b, []byte(host)) {
			t.Fatalf("key file contains the host name")
		}
	}
	code := NewRecoveryCode()
	id, err := v.AddKey(ctx, []byte(code))
	if err != nil || id == "" {
		t.Fatalf("add recovery key: %v", err)
	}
	tree := filepath.Join(dir, "tree")
	os.MkdirAll(filepath.Join(tree, "DCIM", "Camera"), 0o700)
	os.WriteFile(filepath.Join(tree, "DCIM", "Camera", "a [1].jpg"), bytes.Repeat([]byte("x"), 100000), 0o600)
	os.WriteFile(filepath.Join(tree, ManifestName), []byte(`{"v":1}`), 0o600)
	s, err := v.Backup(ctx, tree, "abcdef012345", []string{"files:1"}, time.Now().Add(-time.Hour))
	if err != nil || s.SnapshotID == "" {
		t.Fatalf("backup: %+v %v", s, err)
	}
	// The recovery code opens the same repository without the machine key.
	rv := newVault(t, repo, code)
	ss, err := rv.Snapshots(ctx, "abcdef012345")
	if err != nil || len(ss) != 1 || !ss[0].HasTag("files:1") {
		t.Fatalf("snapshots via recovery code: %+v %v", ss, err)
	}
	ns, err := rv.List(ctx, ss[0].ID)
	if err != nil || len(ns) != 2 {
		t.Fatalf("list: %+v %v", ns, err)
	}
	b, err := rv.Dump(ctx, ss[0].ID, ManifestName)
	if err != nil || string(b) != `{"v":1}` {
		t.Fatalf("dump: %q %v", b, err)
	}
	out := filepath.Join(dir, "out")
	if err := rv.Restore(ctx, ss[0].ID, out, []string{"DCIM/Camera/a [1].jpg"}); err != nil {
		t.Fatalf("restore (glob characters in name): %v", err)
	}
	if fi, err := os.Stat(filepath.Join(out, "DCIM", "Camera", "a [1].jpg")); err != nil || fi.Size() != 100000 {
		t.Fatalf("restored file: %v", err)
	}
	// A wrong password is reported as such.
	if _, err := newVault(t, repo, "nope").Snapshots(ctx, ""); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("wrong key: %v", err)
	}
	// Retention keeps the newest copy.
	if _, err := v.Backup(ctx, tree, "abcdef012345", nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	n, err := v.Forget(ctx, "abcdef012345", Policy{Within: "1h"}, nil)
	if err != nil || n != 1 {
		t.Fatalf("forget removed %d: %v", n, err)
	}
	if ss, _ := v.Snapshots(ctx, ""); len(ss) != 1 {
		t.Fatalf("after forget: %d snapshots", len(ss))
	}
	if err := v.Check(ctx, "100%"); err != nil {
		t.Fatalf("check: %v", err)
	}
	if sz, err := v.Stats(ctx); err != nil || sz <= 0 {
		t.Fatalf("stats: %d %v", sz, err)
	}
	// Removing the recovery key stops the code from working.
	if err := v.RemoveKey(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := rv.Snapshots(ctx, ""); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("removed code still works: %v", err)
	}
	// Copy to a second repository with its own key.
	dst := newVault(t, filepath.Join(dir, "offmac"), "other-password")
	if err := dst.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if err := v.CopyTo(ctx, dst, "abcdef012345"); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if ss, err := dst.Snapshots(ctx, "abcdef012345"); err != nil || len(ss) != 1 {
		t.Fatalf("copied snapshots: %d %v", len(ss), err)
	}
}
