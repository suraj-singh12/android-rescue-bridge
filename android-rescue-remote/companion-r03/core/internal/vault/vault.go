// Package vault keeps encrypted, versioned saved copies of a paired
// phone's files in a restic repository (R0.9).
//
// restic is an established, maintained open-source backup program
// (BSD-2-Clause). This package only drives its documented command line
// with JSON output; it implements no cryptography and no storage format.
// Repository passwords reach restic through inherited pipes
// (/dev/fd/N), never through arguments or the environment.
//
// One repository holds every phone of one computer; snapshots are
// separated by host (the phone's device id) and tagged "arr9". Each
// snapshot carries its own manifest, /.arr-saved-copy.json, with the
// SHA-256 the phone reported for every file, so a restore can be
// verified end to end, also from an off-computer copy on another Mac.
package vault

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"time"
)

// Tag marks snapshots made by Android Rescue.
const Tag = "arr9"

// ManifestName is the manifest file at the root of every snapshot.
const ManifestName = ".arr-saved-copy.json"

// Errors classified from restic's output. Messages are owner-facing.
var (
	ErrNoSpace     = errors.New("not enough space where saved copies are kept")
	ErrWrongKey    = errors.New("the saved copies could not be unlocked with this key or recovery code")
	ErrLocked      = errors.New("saved copies are busy; try again in a few minutes")
	ErrAppendOnly  = errors.New("this location keeps every earlier copy (append-only); remove old copies on that device itself")
	ErrDamaged     = errors.New("part of the saved copies is damaged")
	ErrNotFound    = errors.New("no saved copies at this location yet")
	ErrUnreachable = errors.New("the location of the saved copies cannot be reached")
	ErrNoRestic    = errors.New("the restic program is missing")
)

// Vault is one restic repository.
type Vault struct {
	Restic string   // path to the restic binary
	Repo   string   // repository: a folder, rest:URL, sftp:… or rclone:remote:path
	Env    []string // extra environment, e.g. RCLONE_CONFIG; never secrets
	// Password returns the repository password (from the Keychain helper
	// or a recovery code). Called once per restic invocation.
	Password func() ([]byte, error)
	Logf     func(string, ...any)
	// CacheDir holds restic's local cache (encrypted data only); empty
	// disables the cache.
	CacheDir string

	mu sync.Mutex // serialises commands that change keys or prune
}

func (v *Vault) logf(f string, a ...any) {
	if v.Logf != nil {
		v.Logf(f, a...)
	}
}

// run executes restic with the repository password on fd 3 and any extra
// secrets on fd 4, 5, … and returns standard output.
func (v *Vault) run(ctx context.Context, dir string, extra [][]byte, args ...string) ([]byte, error) {
	if v.Restic == "" {
		return nil, ErrNoRestic
	}
	pw, err := v.Password()
	if err != nil {
		return nil, ErrWrongKey
	}
	secrets := append([][]byte{pw}, extra...)
	full := []string{"-r", v.Repo, "--password-file", "/dev/fd/3", "--retry-lock", "1m"}
	if v.CacheDir != "" {
		full = append(full, "--cache-dir", v.CacheDir)
	} else {
		full = append(full, "--no-cache")
	}
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, v.Restic, full...)
	cmd.Dir = dir
	cmd.Env = append(baseEnv(), v.Env...)
	var closers []io.Closer
	defer func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}()
	for _, s := range secrets {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		closers = append(closers, r)
		cmd.ExtraFiles = append(cmd.ExtraFiles, r)
		go func(w *os.File, s []byte) { _, _ = w.Write(s); _ = w.Close() }(w, s)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	cmd.WaitDelay = 5 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return out.Bytes(), ctx.Err()
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) {
			return nil, ErrNoRestic
		}
		return out.Bytes(), Classify(errb.String() + out.String())
	}
	return out.Bytes(), nil
}

// baseEnv keeps only what restic and rclone need; no inherited RESTIC_*
// variables can redirect the repository or the password.
func baseEnv() []string {
	var env []string
	for _, k := range []string{"HOME", "PATH", "TMPDIR", "USER", "LANG", "RCLONE_CONFIG", "SSH_AUTH_SOCK"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return append(env, "RESTIC_PROGRESS_FPS=0.2")
}

// Classify maps restic's diagnostics to owner-facing errors. Unknown
// failures keep a short, path-free description.
func Classify(s string) error {
	// Paths (which may contain any word) never influence the outcome.
	l := strings.ToLower(redactPaths(s))
	switch {
	case strings.Contains(l, "no space left"), strings.Contains(l, "(507)"), strings.Contains(l, "insufficient storage"),
		strings.Contains(l, "quota exceeded"), strings.Contains(l, "over quota"), strings.Contains(l, "storage quota"), strings.Contains(l, "disk full"):
		return ErrNoSpace
	case strings.Contains(l, "wrong password"), strings.Contains(l, "no key found"):
		return ErrWrongKey
	case strings.Contains(l, "repository is already locked"), strings.Contains(l, "unable to create lock"):
		return ErrLocked
	case strings.Contains(l, "is not a repository"), strings.Contains(l, "repository does not exist"),
		strings.Contains(l, "config file does not exist"), strings.Contains(l, "unable to open config file"):
		return ErrNotFound
	case strings.Contains(l, "(403)"), strings.Contains(l, "403 forbidden"), strings.Contains(l, "append-only"):
		return ErrAppendOnly
	case strings.Contains(l, "ciphertext verification failed"), strings.Contains(l, "hash does not match"),
		strings.Contains(l, "integrity"), strings.Contains(l, "damaged"), strings.Contains(l, "unexpected eof"),
		strings.Contains(l, "invalid data returned"), strings.Contains(l, "data blob") && strings.Contains(l, "not found"):
		return ErrDamaged
	case strings.Contains(l, "connection refused"), strings.Contains(l, "no such host"), strings.Contains(l, "i/o timeout"),
		strings.Contains(l, "network is unreachable"), strings.Contains(l, "dial tcp"):
		return ErrUnreachable
	}
	line := strings.TrimSpace(s)
	if i := strings.IndexByte(line, '\n'); i > 0 {
		line = line[:i]
	}
	if len(line) > 160 {
		line = line[:160]
	}
	return fmt.Errorf("saved copies: %s", redactPaths(line))
}

func redactPaths(s string) string {
	f := strings.Fields(s)
	for i, w := range f {
		if strings.Contains(w, "/") {
			f[i] = "…"
		}
	}
	return strings.Join(f, " ")
}

// Version reports the restic version string ("restic 0.20.0 …").
func Version(ctx context.Context, restic string) (string, error) {
	out, err := exec.CommandContext(ctx, restic, "version").Output()
	if err != nil {
		return "", ErrNoRestic
	}
	return strings.TrimSpace(string(out)), nil
}

// Exists reports whether a repository is initialised at Repo and
// readable with the password.
func (v *Vault) Exists(ctx context.Context) (bool, error) {
	_, err := v.run(ctx, "", nil, "cat", "config")
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Init creates the repository. The initial key restic writes carries the
// computer's host and user names in plain text; Init replaces it with a
// key labelled "arr" so an off-computer location never learns them.
func (v *Vault) Init(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.run(ctx, "", nil, "init", "-q"); err != nil {
		return err
	}
	first, err := v.currentKey(ctx)
	if err != nil {
		return err
	}
	pw, err := v.Password()
	if err != nil {
		return err
	}
	if _, err := v.run(ctx, "", [][]byte{pw}, "key", "add", "--host", "arr", "--user", "arr", "--new-password-file", "/dev/fd/4"); err != nil {
		return err
	}
	ks, err := v.Keys(ctx)
	if err != nil {
		return err
	}
	for _, k := range ks {
		if k.ID != first {
			// Open with the new key so the initial one can be removed.
			_, err = v.run(ctx, "", nil, "key", "remove", first, "--key-hint", k.ID)
			if errors.Is(err, ErrAppendOnly) {
				v.logf("saved copies: this location is append-only; its first key keeps the computer's name")
				return nil
			}
			return err
		}
	}
	return errors.New("saved copies: new key not found")
}

// Key is one access key of the repository.
type Key struct {
	ID      string `json:"id"`
	Current bool   `json:"current"`
	Host    string `json:"hostName"`
	Created string `json:"created"`
}

// Keys lists the repository's keys.
func (v *Vault) Keys(ctx context.Context) ([]Key, error) {
	out, err := v.run(ctx, "", nil, "key", "list", "--json")
	if err != nil {
		return nil, err
	}
	var ks []Key
	if err := json.Unmarshal(out, &ks); err != nil {
		return nil, Classify(string(out))
	}
	return ks, nil
}

func (v *Vault) currentKey(ctx context.Context) (string, error) {
	ks, err := v.Keys(ctx)
	if err != nil {
		return "", err
	}
	for _, k := range ks {
		if k.Current {
			return k.ID, nil
		}
	}
	return "", errors.New("saved copies: no current key")
}

// AddKey adds a second way to open the repository (the owner's recovery
// code) and returns its key id.
func (v *Vault) AddKey(ctx context.Context, secret []byte) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	before, err := v.Keys(ctx)
	if err != nil {
		return "", err
	}
	if _, err := v.run(ctx, "", [][]byte{secret}, "key", "add", "--host", "arr", "--user", "recovery", "--new-password-file", "/dev/fd/4"); err != nil {
		return "", err
	}
	after, err := v.Keys(ctx)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	for _, k := range before {
		seen[k.ID] = true
	}
	for _, k := range after {
		if !seen[k.ID] {
			return k.ID, nil
		}
	}
	return "", errors.New("saved copies: new key not found")
}

// RemoveKey removes a key other than the current one.
func (v *Vault) RemoveKey(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	_, err := v.run(ctx, "", nil, "key", "remove", id)
	return err
}

// NewRecoveryCode returns a random 150-bit code in six groups of five
// base32 characters. It opens the saved copies on any computer with
// restic, without this app, the Mac or the phone.
func NewRecoveryCode() string {
	b := make([]byte, 19)
	_, _ = rand.Read(b)
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)[:30]
	var g []string
	for i := 0; i < 6; i++ {
		g = append(g, s[i*5:i*5+5])
	}
	return strings.Join(g, "-")
}

// NormaliseCode accepts a recovery code typed with any spacing or case.
func NormaliseCode(code string) ([]byte, error) {
	c := strings.ToUpper(strings.NewReplacer(" ", "", "\n", "", "\t", "").Replace(strings.TrimSpace(code)))
	raw := strings.ReplaceAll(c, "-", "")
	if len(raw) != 30 {
		return nil, errors.New("the recovery code has the wrong length")
	}
	for _, r := range raw {
		if !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') {
			return nil, errors.New("the recovery code contains invalid characters")
		}
	}
	var g []string
	for i := 0; i < 6; i++ {
		g = append(g, raw[i*5:i*5+5])
	}
	return []byte(strings.Join(g, "-")), nil
}

// Summary is restic's backup summary.
type Summary struct {
	SnapshotID string  `json:"snapshot_id"`
	FilesNew   int     `json:"files_new"`
	FilesChg   int     `json:"files_changed"`
	FilesSame  int     `json:"files_unmodified"`
	DataAdded  int64   `json:"data_added"`
	Packed     int64   `json:"data_added_packed"`
	Files      int     `json:"total_files_processed"`
	Bytes      int64   `json:"total_bytes_processed"`
	Duration   float64 `json:"total_duration"`
}

// Backup snapshots the tree at dir for device. Paths inside the snapshot
// are relative to dir ("/scope/path").
func (v *Vault) Backup(ctx context.Context, dir, device string, tags []string, at time.Time) (Summary, error) {
	args := []string{"backup", ".", "--json", "--host", device, "--tag", Tag, "--exclude-caches", "--time", at.UTC().Format("2006-01-02 15:04:05")}
	for _, t := range tags {
		args = append(args, "--tag", t)
	}
	out, err := v.run(ctx, dir, nil, args...)
	var s Summary
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m struct {
			Type string `json:"message_type"`
		}
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Type == "summary" {
			_ = json.Unmarshal(sc.Bytes(), &s)
		}
	}
	if err != nil {
		return s, err
	}
	if s.SnapshotID == "" {
		return s, errors.New("saved copies: restic reported no snapshot")
	}
	return s, nil
}

// Snapshot is one saved copy.
type Snapshot struct {
	ID      string    `json:"id"`
	Short   string    `json:"short_id"`
	Time    time.Time `json:"time"`
	Host    string    `json:"hostname"`
	Tags    []string  `json:"tags"`
	Summary *Summary  `json:"summary,omitempty"`
}

// HasTag reports whether the snapshot carries t.
func (s Snapshot) HasTag(t string) bool {
	for _, x := range s.Tags {
		if x == t {
			return true
		}
	}
	return false
}

// Snapshots lists saved copies of device, oldest first.
func (v *Vault) Snapshots(ctx context.Context, device string) ([]Snapshot, error) {
	args := []string{"snapshots", "--json", "--tag", Tag}
	if device != "" {
		args = append(args, "--host", device)
	}
	out, err := v.run(ctx, "", nil, args...)
	if err != nil {
		return nil, err
	}
	var ss []Snapshot
	if err := json.Unmarshal(out, &ss); err != nil {
		return nil, Classify(string(out))
	}
	return ss, nil
}

// Dump returns one file of a snapshot (used for the manifest).
func (v *Vault) Dump(ctx context.Context, snap, file string) ([]byte, error) {
	return v.run(ctx, "", nil, "dump", snap, "/"+strings.TrimPrefix(file, "/"))
}

// Restore restores the given snapshot paths into target and verifies the
// restored content against the repository. Re-running it on the same
// target resumes: content already present and correct is kept.
func (v *Vault) Restore(ctx context.Context, snap, target string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	f, err := os.CreateTemp("", "arr-include-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	for _, p := range paths {
		if strings.ContainsAny(p, "\n\x00") {
			continue
		}
		// --include-file patterns are glob patterns: escape metacharacters.
		fmt.Fprintln(f, escapeGlob("/"+strings.TrimPrefix(p, "/")))
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = v.run(ctx, "", nil, "restore", snap, "--target", target, "--include-file", f.Name(), "--verify", "--overwrite", "if-changed", "--json")
	return err
}

func escapeGlob(p string) string {
	var b strings.Builder
	for _, r := range p {
		if strings.ContainsRune(`*?[]\`, r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Check verifies the repository structure and reads the given share of
// the stored data ("10%", "1/5"); an empty subset reads only metadata.
func (v *Vault) Check(ctx context.Context, subset string) error {
	args := []string{"check"}
	if subset != "" {
		args = append(args, "--read-data-subset", subset)
	}
	_, err := v.run(ctx, "", nil, args...)
	return err
}

// Policy is the retention of earlier saved copies. The zero value keeps
// everything.
type Policy struct {
	Within  string `json:"within,omitempty"` // restic duration, e.g. "14d" ("m" means months)
	Daily   int    `json:"daily,omitempty"`
	Weekly  int    `json:"weekly,omitempty"`
	Monthly int    `json:"monthly,omitempty"`
}

// Forever reports whether the policy keeps everything.
func (p Policy) Forever() bool {
	return p.Within == "" && p.Daily == 0 && p.Weekly == 0 && p.Monthly == 0
}

// Forget applies the policy to device's snapshots and prunes unreferenced
// data. The newest snapshot is always kept by restic's policy rules.
func (v *Vault) Forget(ctx context.Context, device string, p Policy, keep []string) (int, error) {
	if p.Forever() {
		return 0, nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	args := []string{"forget", "--json", "--prune", "--tag", Tag, "--host", device, "--keep-last", "1"}
	if p.Within != "" {
		args = append(args, "--keep-within", p.Within)
	}
	if p.Daily > 0 {
		args = append(args, "--keep-daily", fmt.Sprint(p.Daily))
	}
	if p.Weekly > 0 {
		args = append(args, "--keep-weekly", fmt.Sprint(p.Weekly))
	}
	if p.Monthly > 0 {
		args = append(args, "--keep-monthly", fmt.Sprint(p.Monthly))
	}
	for _, t := range keep {
		args = append(args, "--keep-tag", t)
	}
	out, err := v.run(ctx, "", nil, args...)
	if err != nil {
		return 0, err
	}
	// The JSON output is a list of groups, followed by prune text.
	removed := 0
	if i := bytes.IndexByte(out, '\n'); i > 0 {
		out = out[:i]
	}
	var groups []struct {
		Remove []Snapshot `json:"remove"`
	}
	if json.Unmarshal(out, &groups) == nil {
		for _, g := range groups {
			removed += len(g.Remove)
		}
	}
	return removed, nil
}

// CopyTo copies device's snapshots that dst does not have yet. Both
// repositories keep their own keys; dst may be on another device.
func (v *Vault) CopyTo(ctx context.Context, dst *Vault, device string) error {
	pw, err := v.Password()
	if err != nil {
		return ErrWrongKey
	}
	args := []string{"copy", "--from-repo", v.Repo, "--from-password-file", "/dev/fd/4", "--tag", Tag}
	if device != "" {
		args = append(args, "--host", device)
	}
	d := &Vault{Restic: dst.Restic, Repo: dst.Repo, Password: dst.Password, Logf: dst.Logf, CacheDir: dst.CacheDir,
		Env: append(append([]string{}, dst.Env...), v.Env...)}
	_, err = d.run(ctx, "", [][]byte{pw}, args...)
	return err
}

// AddTag adds a tag to one snapshot.
func (v *Vault) AddTag(ctx context.Context, snap, tag string) error {
	_, err := v.run(ctx, "", nil, "tag", "--add", tag, snap)
	return err
}

// Stats reports the stored size of the repository in bytes.
func (v *Vault) Stats(ctx context.Context) (int64, error) {
	out, err := v.run(ctx, "", nil, "stats", "--mode", "raw-data", "--json")
	if err != nil {
		return 0, err
	}
	var s struct {
		Total int64 `json:"total_size"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		return 0, Classify(string(out))
	}
	return s.Total, nil
}

// Unlock removes stale locks left by an interrupted run (restic removes
// only locks whose process is gone or that are older than 30 minutes).
func (v *Vault) Unlock(ctx context.Context) error {
	_, err := v.run(ctx, "", nil, "unlock")
	return err
}

// Node is one entry of a snapshot listing.
type Node struct {
	Path  string    `json:"path"`
	Type  string    `json:"type"`
	Size  int64     `json:"size"`
	Mtime time.Time `json:"mtime"`
}

// List lists the files of a snapshot.
func (v *Vault) List(ctx context.Context, snap string) ([]Node, error) {
	out, err := v.run(ctx, "", nil, "ls", "--json", snap)
	if err != nil {
		return nil, err
	}
	var ns []Node
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var n struct {
			Node
			Kind string `json:"struct_type"`
		}
		if json.Unmarshal(sc.Bytes(), &n) == nil && n.Kind == "node" && n.Type == "file" {
			n.Node.Path = path.Clean(n.Node.Path)
			ns = append(ns, n.Node)
		}
	}
	return ns, nil
}
