package saved

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/vault"
)

// Retention choices offered to the owner.
var Policies = map[string]vault.Policy{
	"3m":      {Within: "14d", Daily: 30, Weekly: 13},
	"1y":      {Within: "14d", Daily: 30, Weekly: 26, Monthly: 12},
	"2y":      {Within: "14d", Daily: 30, Weekly: 26, Monthly: 24},
	"forever": {},
}

// KeepTag protects the saved copy made just before an unusual change
// (for example many files deleted or rewritten at once) from automatic
// clean-up until the owner releases it.
const KeepTag = "keep-before-change"

// HoldFor is how long automatic clean-up pauses after an unusual change.
var HoldFor = 30 * 24 * time.Hour

// Config is the persisted saved-copies setup of this computer. It holds
// locations and key ids, never passwords or recovery codes.
type Config struct {
	Enabled     bool     `json:"enabled"`
	Repo        string   `json:"repo"`
	Policy      string   `json:"policy"`
	Created     int64    `json:"created"`
	RecoveryKey string   `json:"recovery_key,omitempty"`
	CodeSet     int64    `json:"code_set,omitempty"`
	OffMac      string   `json:"offmac,omitempty"`
	OffMacKey   string   `json:"offmac_key,omitempty"`
	OffMacEnv   []string `json:"offmac_env,omitempty"` // e.g. RCLONE_CONFIG=…, never secrets
	LastPrune   int64    `json:"last_prune,omitempty"`
	LastCheck   int64    `json:"last_check,omitempty"`
	CheckErr    string   `json:"check_err,omitempty"`
}

// Status is what the owner sees about one phone's saved copies.
type Status struct {
	Last         int64  `json:"last,omitempty"` // newest saved copy, unix ms
	LastID       string `json:"last_id,omitempty"`
	Files        int    `json:"files"`
	Bytes        int64  `json:"bytes"`
	Partial      bool   `json:"partial,omitempty"`
	Pending      int    `json:"pending,omitempty"`
	Failed       int    `json:"failed,omitempty"` // files that could not be copied
	Unusual      bool   `json:"unusual,omitempty"`
	HoldUntil    int64  `json:"hold_until,omitempty"`
	LastVerified int64  `json:"last_verified,omitempty"` // last successful test restore
	Err          string `json:"error,omitempty"`
	OffMacLast   int64  `json:"offmac_last,omitempty"`
	OffMacErr    string `json:"offmac_error,omitempty"`
	Busy         string `json:"busy,omitempty"`
}

// Manager runs the saved-copies pipeline for the desktop app and the
// command line. Every restic call for one computer is serialised.
type Manager struct {
	Restic   string
	Secrets  vault.Secrets
	StateDir string // ~/Android Rescue R07/.state
	Logf     func(string, ...any)
	// Now is overridable in tests.
	Now func() time.Time

	mu     sync.Mutex // cfg and status
	pipe   sync.Mutex // restic work
	cfg    Config
	dev    map[string]*Status
	last   map[string]*Manifest
	hashes map[string]*HashCache
}

type persisted struct {
	Config Config             `json:"config"`
	Status map[string]*Status `json:"status"`
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) logf(f string, a ...any) {
	if m.Logf != nil {
		m.Logf(f, a...)
	}
}

func (m *Manager) path() string { return filepath.Join(m.StateDir, "saved.json") }

// Load reads the persisted setup.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dev, m.last = map[string]*Status{}, map[string]*Manifest{}
	b, err := os.ReadFile(m.path())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var p persisted
	if err := json.Unmarshal(b, &p); err != nil {
		return errors.New("saved-copies settings are damaged")
	}
	m.cfg = p.Config
	if p.Status != nil {
		m.dev = p.Status
	}
	for _, s := range m.dev {
		s.Busy = ""
	}
	return nil
}

func (m *Manager) saveLocked() {
	b, _ := json.MarshalIndent(persisted{Config: m.cfg, Status: m.dev}, "", " ")
	_ = os.MkdirAll(m.StateDir, 0o700)
	_ = os.WriteFile(m.path()+".tmp", b, 0o600)
	_ = os.Rename(m.path()+".tmp", m.path())
}

// Config returns a copy of the setup.
func (m *Manager) Config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

// Status returns the status of one phone.
func (m *Manager) Status(device string) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.dev[device]; s != nil {
		return *s
	}
	return Status{}
}

func (m *Manager) update(device string, f func(*Status)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.dev[device]
	if s == nil {
		s = &Status{}
		m.dev[device] = s
	}
	f(s)
	m.saveLocked()
}

func (m *Manager) cacheDir() string { return filepath.Join(m.StateDir, "restic-cache") }

// Mac returns the repository on this computer.
func (m *Manager) Mac() *vault.Vault {
	c := m.Config()
	return &vault.Vault{Restic: m.Restic, Repo: c.Repo, Password: vault.Stored(m.Secrets, "vault"), Logf: m.Logf, CacheDir: m.cacheDir()}
}

// OffMac returns the off-computer repository, or nil.
func (m *Manager) OffMac() *vault.Vault {
	c := m.Config()
	if c.OffMac == "" {
		return nil
	}
	return &vault.Vault{Restic: m.Restic, Repo: c.OffMac, Env: c.OffMacEnv, Password: vault.Stored(m.Secrets, "offmac"), Logf: m.Logf, CacheDir: m.cacheDir()}
}

// Source returns "mac" or "offmac" as a recovery Source.
func (m *Manager) Source(name string, scratch string) (*Repo, error) {
	switch name {
	case "", "mac":
		if !m.Config().Enabled {
			return nil, errors.New("saved copies are not turned on")
		}
		return &Repo{V: m.Mac(), Label: "mac", Temp: scratch}, nil
	case "offmac":
		if v := m.OffMac(); v != nil {
			return &Repo{V: v, Label: "offmac", Temp: scratch}, nil
		}
	}
	return nil, errors.New("no such place for saved copies")
}

func (m *Manager) secret(name string) ([]byte, error) {
	s, err := m.Secrets.Get(name)
	if errors.Is(err, vault.ErrNoSecret) {
		s = vault.NewPassword()
		if err := m.Secrets.Put(name, s); err != nil {
			return nil, err
		}
		return s, nil
	}
	return s, err
}

// Enable creates (or reopens) the repository at repo on this computer and
// returns a new recovery code, which is shown to the owner once and never
// stored.
func (m *Manager) Enable(ctx context.Context, repo, policy string) (string, error) {
	if _, ok := Policies[policy]; !ok {
		policy = "1y"
	}
	if !filepath.IsAbs(repo) {
		return "", errors.New("choose a folder on this Mac for saved copies")
	}
	m.pipe.Lock()
	defer m.pipe.Unlock()
	if _, err := vault.Version(ctx, m.Restic); err != nil {
		return "", err
	}
	if _, err := m.secret("vault"); err != nil {
		return "", err
	}
	m.mu.Lock()
	m.cfg.Repo, m.cfg.Policy = repo, policy
	m.mu.Unlock()
	v := m.Mac()
	ok, err := v.Exists(ctx)
	if err != nil && !errors.Is(err, vault.ErrNotFound) {
		return "", err
	}
	if !ok {
		if err := os.MkdirAll(filepath.Dir(repo), 0o700); err != nil {
			return "", err
		}
		if err := v.Init(ctx); err != nil {
			return "", err
		}
	}
	m.mu.Lock()
	m.cfg.Enabled = true
	if m.cfg.Created == 0 {
		m.cfg.Created = m.now().UnixMilli()
	}
	m.saveLocked()
	m.mu.Unlock()
	return m.rotateLocked(ctx)
}

// NewCode replaces the recovery code on every repository.
func (m *Manager) NewCode(ctx context.Context) (string, error) {
	m.pipe.Lock()
	defer m.pipe.Unlock()
	return m.rotateLocked(ctx)
}

func (m *Manager) rotateLocked(ctx context.Context) (string, error) {
	code := vault.NewRecoveryCode()
	c := m.Config()
	id, err := m.Mac().AddKey(ctx, []byte(code))
	if err != nil {
		return "", err
	}
	if err := m.Mac().RemoveKey(ctx, c.RecoveryKey); err != nil {
		m.logf("saved copies: old recovery key not removed: %v", err)
	}
	offID := ""
	if off := m.OffMac(); off != nil {
		if offID, err = off.AddKey(ctx, []byte(code)); err != nil {
			return "", fmt.Errorf("off-Mac copy: %w", err)
		}
		if err := off.RemoveKey(ctx, c.OffMacKey); err != nil {
			m.logf("off-Mac copy: old recovery key not removed: %v", err)
		}
	}
	m.mu.Lock()
	m.cfg.RecoveryKey, m.cfg.OffMacKey, m.cfg.CodeSet = id, offID, m.now().UnixMilli()
	m.saveLocked()
	m.mu.Unlock()
	return code, nil
}

// SetPolicy changes how long earlier copies are kept.
func (m *Manager) SetPolicy(p string) error {
	if _, ok := Policies[p]; !ok {
		return errors.New("unknown retention choice")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.Policy = p
	m.saveLocked()
	return nil
}

// SetOffMac adds an off-computer location (a folder such as a USB drive,
// or a restic repository string such as rest:…, sftp:… or rclone:…) and
// returns the new recovery code that now opens both locations.
func (m *Manager) SetOffMac(ctx context.Context, repo string, env []string) (string, error) {
	repo = strings.TrimSpace(repo)
	if repo == "" || strings.ContainsAny(repo, "\n\x00") {
		return "", errors.New("enter a folder or a restic repository")
	}
	if !m.Config().Enabled {
		return "", errors.New("turn on saved copies on this Mac first")
	}
	if !filepath.IsAbs(repo) && !strings.Contains(repo, ":") {
		return "", errors.New("enter a full folder path, or a repository such as rest:https://… or rclone:remote:folder")
	}
	m.pipe.Lock()
	defer m.pipe.Unlock()
	if _, err := m.secret("offmac"); err != nil {
		return "", err
	}
	m.mu.Lock()
	prev, prevEnv, prevKey := m.cfg.OffMac, m.cfg.OffMacEnv, m.cfg.OffMacKey
	m.cfg.OffMac, m.cfg.OffMacEnv, m.cfg.OffMacKey = repo, env, ""
	m.mu.Unlock()
	restore := func() {
		m.mu.Lock()
		m.cfg.OffMac, m.cfg.OffMacEnv, m.cfg.OffMacKey = prev, prevEnv, prevKey
		m.mu.Unlock()
	}
	off := m.OffMac()
	ok, err := off.Exists(ctx)
	if err != nil {
		restore()
		if errors.Is(err, vault.ErrWrongKey) {
			return "", errors.New("that location already holds saved copies this Mac cannot open; choose an empty folder")
		}
		return "", err
	}
	if !ok {
		if filepath.IsAbs(repo) {
			_ = os.MkdirAll(filepath.Dir(repo), 0o700)
		}
		if err := off.Init(ctx); err != nil {
			restore()
			return "", err
		}
	}
	code, err := m.rotateLocked(ctx)
	if err != nil {
		restore()
		return "", err
	}
	return code, nil
}

// RemoveOffMac stops copying to the off-computer location. Its data is
// left in place for the owner to keep or delete.
func (m *Manager) RemoveOffMac() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.OffMac, m.cfg.OffMacEnv, m.cfg.OffMacKey = "", nil, ""
	m.saveLocked()
}

// Describe returns an owner-facing description of a repository string
// without credentials.
func Describe(repo string) string {
	switch {
	case repo == "":
		return ""
	case filepath.IsAbs(repo):
		return repo
	case strings.HasPrefix(repo, "rest:"):
		if u, err := url.Parse(strings.TrimPrefix(repo, "rest:")); err == nil {
			return "Your server " + u.Host + u.Path
		}
	case strings.HasPrefix(repo, "rclone:"):
		r := strings.TrimPrefix(repo, "rclone:")
		if i := strings.IndexByte(r, ':'); i > 0 {
			return "Your storage “" + r[:i] + "” (rclone)"
		}
	case strings.HasPrefix(repo, "sftp:"):
		r := strings.TrimPrefix(repo, "sftp:")
		if i := strings.IndexByte(r, '@'); i >= 0 {
			r = r[i+1:]
		}
		if i := strings.IndexByte(r, ':'); i > 0 {
			r = r[:i]
		}
		return "Your computer " + r + " (SFTP)"
	}
	if i := strings.IndexByte(repo, ':'); i > 0 {
		return "Your storage (" + repo[:i] + ")"
	}
	return "Your storage"
}

// LocalBytes is the size of the repository on this computer (0 if it is
// not a local folder).
func (m *Manager) LocalBytes() int64 {
	c := m.Config()
	if !c.Enabled || !filepath.IsAbs(c.Repo) {
		return 0
	}
	return remote.DirSize(c.Repo)
}

func (m *Manager) lastManifest(ctx context.Context, device string) *Manifest {
	m.mu.Lock()
	if lm := m.last[device]; lm != nil {
		m.mu.Unlock()
		return lm
	}
	id := ""
	if s := m.dev[device]; s != nil {
		id = s.LastID
	}
	m.mu.Unlock()
	if id == "" {
		return nil
	}
	r := &Repo{V: m.Mac(), Label: "mac"}
	man, err := r.Manifest(ctx, id)
	if err != nil || man.Source != "pull" {
		return nil // compare like with like only
	}
	return &man
}

// AfterBackup turns a finished or interrupted preventive copy into a
// saved copy: snapshot, test restore, off-Mac copy and retention. It
// never deletes the local copies the job made. limit is the owner's
// storage limit for this phone in bytes (0 = none) covering the local
// copies and the saved copies together.
func (m *Manager) AfterBackup(ctx context.Context, j *remote.Journal, name, deviceDir string, limit int64) error {
	if !m.Config().Enabled || j.Spec.Kind != "backup" {
		return nil
	}
	m.pipe.Lock()
	defer m.pipe.Unlock()
	dev := j.Spec.Device
	man, _ := remote.ReadManifest(j.Spec.Dest)
	cur, src := FromJournal(j, man, name)
	if len(cur.Files) == 0 {
		return nil
	}
	prev := m.lastManifest(ctx, dev)
	Compare(prev, &cur)
	if prev != nil && !cur.Complete && cur.Added == 0 && cur.Changed == 0 {
		return nil // an interrupted copy that saved nothing new
	}
	if limit > 0 {
		if used := remote.DirSize(j.Spec.Dest) + m.LocalBytes(); used > limit {
			msg := fmt.Sprintf("storage limit reached (%s of %s); earlier saved copies are kept, new ones wait", gib(used), gib(limit))
			m.update(dev, func(s *Status) { s.Err = msg })
			return errors.New(msg)
		}
	}
	m.update(dev, func(s *Status) { s.Busy = "Saving an encrypted copy" })
	defer m.update(dev, func(s *Status) { s.Busy = "" })
	v := m.Mac()
	_ = v.Unlock(ctx)
	if cur.Unusual {
		// Keep the copy from before the change until the owner releases it.
		if id := m.Status(dev).LastID; id != "" {
			if err := v.AddTag(ctx, id, KeepTag); err != nil {
				m.logf("saved copies: could not protect the previous copy: %v", err)
			}
		}
	}
	sum, err := Save(ctx, v, filepath.Join(deviceDir, ".arr-snapshot"), cur, src)
	if err != nil {
		m.update(dev, func(s *Status) { s.Err = err.Error() })
		return err
	}
	n, b := cur.Totals()
	now := m.now()
	m.update(dev, func(s *Status) {
		s.Last, s.LastID, s.Files, s.Bytes, s.Partial, s.Pending, s.Unusual, s.Err = cur.Taken, sum.SnapshotID, n, b, !cur.Complete, cur.Pending, cur.Unusual, ""
		s.Failed = cur.Failed
		if cur.Unusual {
			s.HoldUntil = now.Add(HoldFor).UnixMilli()
		}
	})
	m.mu.Lock()
	m.last[dev] = &cur
	m.mu.Unlock()
	m.logf("saved copy %s: %d files, %d new or changed, %d gone from the phone", sum.SnapshotID[:8], n, cur.Added+cur.Changed, cur.Deleted)
	// Proof that the copy can be restored, without the phone.
	m.update(dev, func(s *Status) { s.Busy = "Checking that the saved copy restores" })
	if k, err := VerifySample(ctx, v, sum.SnapshotID, cur, filepath.Join(deviceDir, ".arr-verify"), 3); err != nil {
		m.update(dev, func(s *Status) { s.Err = "test restore failed: " + err.Error() })
	} else if k > 0 {
		m.update(dev, func(s *Status) { s.LastVerified = m.now().UnixMilli() })
	}
	if off := m.OffMac(); off != nil {
		m.update(dev, func(s *Status) { s.Busy = "Copying to the off-Mac location" })
		if err := v.CopyTo(ctx, off, dev); err != nil {
			m.update(dev, func(s *Status) { s.OffMacErr = err.Error() })
		} else {
			m.update(dev, func(s *Status) { s.OffMacLast, s.OffMacErr = m.now().UnixMilli(), "" })
		}
	}
	m.retentionLocked(ctx, dev)
	return nil
}

// AfterSync saves a copy of folders Syncthing keeps up to date for this
// phone (label -> local path). The snapshot lists the phone's files as of
// the last completed sync; Syncthing's own versions are not included.
func (m *Manager) AfterSync(ctx context.Context, device, name, deviceDir string, folders map[string]string) error {
	if !m.Config().Enabled || len(folders) == 0 {
		return nil
	}
	m.pipe.Lock()
	defer m.pipe.Unlock()
	m.mu.Lock()
	if m.hashes == nil {
		m.hashes = map[string]*HashCache{}
	}
	hc := m.hashes[device]
	if hc == nil {
		hc = &HashCache{}
		m.hashes[device] = hc
	}
	prev := m.last[device+"|synced"]
	m.mu.Unlock()
	cur, src, err := FromFolders(device, name, folders, hc)
	if err != nil {
		return err
	}
	Compare(prev, &cur)
	m.update(device, func(s *Status) { s.Busy = "Saving an encrypted copy of synced folders" })
	defer m.update(device, func(s *Status) { s.Busy = "" })
	v := m.Mac()
	if cur.Unusual && prev != nil {
		if id := m.Status(device).LastID; id != "" {
			_ = v.AddTag(ctx, id, KeepTag)
		}
	}
	sum, err := Save(ctx, v, filepath.Join(deviceDir, ".arr-snapshot"), cur, src)
	if err != nil {
		m.update(device, func(s *Status) { s.Err = err.Error() })
		return err
	}
	n, b := cur.Totals()
	now := m.now()
	m.update(device, func(s *Status) {
		s.Last, s.LastID, s.Files, s.Bytes, s.Partial, s.Pending, s.Unusual, s.Err = cur.Taken, sum.SnapshotID, n, b, !cur.Complete, cur.Pending, cur.Unusual, ""
		if cur.Unusual {
			s.HoldUntil = now.Add(HoldFor).UnixMilli()
		}
	})
	m.mu.Lock()
	m.last[device+"|synced"] = &cur
	m.mu.Unlock()
	if k, err := VerifySample(ctx, v, sum.SnapshotID, cur, filepath.Join(deviceDir, ".arr-verify"), 3); err != nil {
		m.update(device, func(s *Status) { s.Err = "test restore failed: " + err.Error() })
	} else if k > 0 {
		m.update(device, func(s *Status) { s.LastVerified = m.now().UnixMilli() })
	}
	if off := m.OffMac(); off != nil {
		if err := v.CopyTo(ctx, off, device); err != nil {
			m.update(device, func(s *Status) { s.OffMacErr = err.Error() })
		} else {
			m.update(device, func(s *Status) { s.OffMacLast, s.OffMacErr = m.now().UnixMilli(), "" })
		}
	}
	m.retentionLocked(ctx, device)
	return nil
}

// retentionLocked removes earlier copies that the owner's rule no longer
// keeps, at most once a day, never during an unusual-change hold.
func (m *Manager) retentionLocked(ctx context.Context, dev string) {
	c := m.Config()
	p := Policies[c.Policy]
	st := m.Status(dev)
	now := m.now()
	if p.Forever() || st.HoldUntil > now.UnixMilli() || now.Sub(time.UnixMilli(c.LastPrune)) < 24*time.Hour {
		return
	}
	m.update(dev, func(s *Status) { s.Busy = "Removing copies older than your setting" })
	if n, err := m.Mac().Forget(ctx, dev, p, []string{KeepTag}); err != nil {
		m.logf("retention: %v", err)
	} else if n > 0 {
		m.logf("retention: %d earlier saved copies removed", n)
	}
	if off := m.OffMac(); off != nil {
		if _, err := off.Forget(ctx, dev, p, []string{KeepTag}); err != nil && !errors.Is(err, vault.ErrAppendOnly) {
			m.logf("retention off-Mac: %v", err)
		}
	}
	m.mu.Lock()
	m.cfg.LastPrune = now.UnixMilli()
	m.saveLocked()
	m.mu.Unlock()
}

// Verify checks every repository and reads part of the stored data.
func (m *Manager) Verify(ctx context.Context, subset string) error {
	m.pipe.Lock()
	defer m.pipe.Unlock()
	err := m.Mac().Check(ctx, subset)
	if off := m.OffMac(); off != nil && err == nil {
		if e := off.Check(ctx, subset); e != nil {
			err = fmt.Errorf("off-Mac copy: %w", e)
		}
	}
	m.mu.Lock()
	m.cfg.LastCheck, m.cfg.CheckErr = m.now().UnixMilli(), ""
	if err != nil {
		m.cfg.CheckErr = err.Error()
	}
	m.saveLocked()
	m.mu.Unlock()
	return err
}

// Versions lists a phone's saved copies from every location, newest first.
func (m *Manager) Versions(ctx context.Context, device string) ([]Version, error) {
	var out []Version
	var firstErr error
	for _, name := range []string{"mac", "offmac"} {
		r, err := m.Source(name, "")
		if err != nil {
			continue
		}
		vs, err := r.Versions(ctx, device)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", map[string]string{"mac": "this Mac", "offmac": "off-Mac copy"}[name], err)
			}
			continue
		}
		out = append(out, vs...)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Time > out[b].Time })
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func gib(b int64) string { return fmt.Sprintf("%.1f GB", float64(b)/(1<<30)) }
