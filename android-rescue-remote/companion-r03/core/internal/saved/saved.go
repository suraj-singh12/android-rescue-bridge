// Package saved turns verified preventive copies into encrypted, dated
// saved copies and restores them when the phone is unavailable (R0.9).
//
// Each completed or interrupted automatic copy becomes one snapshot that
// lists exactly the files the phone had at that time. A file deleted or
// changed on the phone disappears or changes only in the newer snapshot;
// earlier snapshots keep their versions until the owner's retention rule
// removes them, and never because of a change on the phone. Restores are
// checked against the SHA-256 the phone reported for every file and are
// published without replacing existing files.
//
// Live recovery from the phone stays in remote.Runner. Both kinds of job
// share remote.Journal, its receipts, progress, pause, resume and cancel.
package saved

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/remote"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/vault"
)

// File is one file in a saved copy.
type File struct {
	Scope  string `json:"scope"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Mtime  int64  `json:"mtime"`
	SHA256 string `json:"sha256"`
	Saved  int64  `json:"saved"`           // when this version was verified, unix ms
	Stale  bool   `json:"stale,omitempty"` // the phone had a newer version not yet copied
}

// Key identifies a file across saved copies.
func (f File) Key() string { return f.Scope + "/" + f.Path }

// Manifest describes one saved copy. It is stored inside the encrypted
// snapshot, so every copy of the repository can verify its own restores.
type Manifest struct {
	V        int    `json:"v"`
	Device   string `json:"device"`
	Name     string `json:"name"`
	Source   string `json:"source"` // pull (copied from the phone by this Mac)
	Taken    int64  `json:"taken"`  // unix ms
	Job      string `json:"job,omitempty"`
	Complete bool   `json:"complete"`
	Pending  int    `json:"pending"` // files the phone had but this copy lacks
	Failed   int    `json:"failed"`
	Added    int    `json:"added"`
	Changed  int    `json:"changed"`
	Deleted  int    `json:"deleted"` // in the previous copy, gone from the phone
	Unusual  bool   `json:"unusual,omitempty"`
	Files    []File `json:"files"`
}

// Totals counts files and bytes.
func (m Manifest) Totals() (int, int64) {
	var b int64
	for _, f := range m.Files {
		b += f.Size
	}
	return len(m.Files), b
}

// FromJournal builds the manifest of a preventive copy job and returns
// the verified local copy of every file, keyed by File.Key. Files the
// phone listed but this Mac does not have yet count as pending; a file
// whose newer version is still pending keeps its previous verified copy,
// marked stale.
func FromJournal(j *remote.Journal, man map[string]remote.ManifestEntry, name string) (Manifest, map[string]string) {
	m := Manifest{V: 1, Name: name, Source: "pull", Taken: time.Now().UnixMilli()}
	src := map[string]string{}
	j.Mutate(func(j *remote.Journal) {
		m.Device, m.Job = j.Spec.Device, j.Spec.ID
		for _, it := range j.Items {
			key := it.Scope + "/" + it.Path
			switch it.State {
			case remote.ItemDone:
				m.Files = append(m.Files, File{Scope: it.Scope, Path: it.Path, Size: it.Size, Mtime: it.Mtime, SHA256: it.SHA256, Saved: j.Updated})
				src[key] = it.SavedAs
				continue
			case remote.ItemSkipped:
				if e, ok := man[key]; ok && e.SavedAs != "" {
					m.Files = append(m.Files, File{Scope: it.Scope, Path: it.Path, Size: e.Size, Mtime: e.Mtime, SHA256: e.SHA256, Saved: e.At})
					src[key] = e.SavedAs
					continue
				}
			case remote.ItemFailed:
				m.Failed++
			}
			if it.State != remote.ItemFailed {
				m.Pending++
			}
			if e, ok := man[key]; ok && e.SavedAs != "" {
				m.Files = append(m.Files, File{Scope: it.Scope, Path: it.Path, Size: e.Size, Mtime: e.Mtime, SHA256: e.SHA256, Saved: e.At, Stale: true})
				src[key] = e.SavedAs
			}
		}
	})
	// Files the phone refused (for example a link leaving the folder) are
	// counted in Failed; the copy is complete when nothing is waiting.
	m.Complete = m.Pending == 0
	sort.Slice(m.Files, func(a, b int) bool { return m.Files[a].Key() < m.Files[b].Key() })
	return m, src
}

// Compare fills Added, Changed and Deleted against the previous copy and
// flags unusual mass changes (more than half of at least 20 files changed
// or deleted), which pauses automatic clean-up of earlier copies.
func Compare(prev *Manifest, m *Manifest) {
	if prev == nil {
		m.Added = len(m.Files)
		return
	}
	old := map[string]File{}
	for _, f := range prev.Files {
		old[f.Key()] = f
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		seen[f.Key()] = true
		o, ok := old[f.Key()]
		switch {
		case !ok:
			m.Added++
		case o.SHA256 != f.SHA256:
			m.Changed++
		}
	}
	for k := range old {
		if !seen[k] {
			m.Deleted++
		}
	}
	// A partial copy cannot tell deleted from not yet listed.
	if !m.Complete && m.Pending > 0 {
		m.Deleted = 0
	}
	if n := len(prev.Files); n >= 20 && (m.Changed+m.Deleted)*2 > n {
		m.Unusual = true
	}
}

// Version is one saved copy as listed for the owner.
type Version struct {
	ID      string `json:"id"`
	Short   string `json:"short"`
	Time    int64  `json:"time"` // unix ms
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Partial bool   `json:"partial"`
	Unusual bool   `json:"unusual,omitempty"`
	Source  string `json:"source"` // mac | offmac
}

// Source is one place saved copies are kept. The Mac's own repository
// and an off-Mac copy (USB drive, NAS, or an owner-configured cloud
// remote) are both restic repositories behind the same interface.
type Source interface {
	Name() string
	Versions(ctx context.Context, device string) ([]Version, error)
	Manifest(ctx context.Context, snap string) (Manifest, error)
	Restore(ctx context.Context, j *remote.Journal, onUpdate func()) error
}

// Repo is a Source backed by a restic repository.
type Repo struct {
	V     *vault.Vault
	Label string // mac | offmac
	Temp  string // scratch folder on the same volume as restores
}

func (r *Repo) Name() string { return r.Label }

// Versions lists saved copies of device, newest first.
func (r *Repo) Versions(ctx context.Context, device string) ([]Version, error) {
	ss, err := r.V.Snapshots(ctx, device)
	if err != nil {
		return nil, err
	}
	var vs []Version
	for _, s := range ss {
		v := Version{ID: s.ID, Short: s.Short, Time: s.Time.UnixMilli(), Partial: s.HasTag("partial"), Unusual: s.HasTag("unusual"), Source: r.Label}
		for _, t := range s.Tags {
			if n, ok := strings.CutPrefix(t, "files:"); ok {
				v.Files, _ = strconv.Atoi(n)
			}
			if n, ok := strings.CutPrefix(t, "bytes:"); ok {
				v.Bytes, _ = strconv.ParseInt(n, 10, 64)
			}
		}
		vs = append(vs, v)
	}
	sort.Slice(vs, func(a, b int) bool { return vs[a].Time > vs[b].Time })
	return vs, nil
}

// Manifest reads the manifest stored in a snapshot.
func (r *Repo) Manifest(ctx context.Context, snap string) (Manifest, error) {
	b, err := r.V.Dump(ctx, snap, vault.ManifestName)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil || m.V != 1 {
		return Manifest{}, vault.ErrDamaged
	}
	return m, nil
}

func safeScope(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00") && !strings.HasPrefix(strings.ToLower(s), ".arr")
}

func safePath(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\\x00\n") || path.IsAbs(p) {
		return false
	}
	c := path.Clean(p)
	return c == p && c != "." && c != ".." && !strings.HasPrefix(c, "../")
}

// Save records a saved copy of the given manifest. tree is a scratch
// folder on the same volume as the local copies; it receives hard links
// (never data copies, unless the volume lacks links) and is removed.
func Save(ctx context.Context, v *vault.Vault, tree string, m Manifest, src map[string]string) (vault.Summary, error) {
	if err := os.RemoveAll(tree); err != nil {
		return vault.Summary{}, err
	}
	if err := os.MkdirAll(tree, 0o700); err != nil {
		return vault.Summary{}, err
	}
	defer os.RemoveAll(tree)
	var kept []File
	for _, f := range m.Files {
		from, ok := src[f.Key()]
		if !ok || !safeScope(f.Scope) || !safePath(f.Path) {
			continue
		}
		to := filepath.Join(tree, f.Scope, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return vault.Summary{}, err
		}
		if err := os.Link(from, to); err != nil {
			if err := copyFile(from, to); err != nil {
				// The verified local copy is gone (moved by the owner):
				// it is not part of this saved copy.
				m.Pending++
				m.Complete = false
				continue
			}
		}
		kept = append(kept, f)
	}
	m.Files = kept
	b, _ := json.MarshalIndent(m, "", " ")
	if err := os.WriteFile(filepath.Join(tree, vault.ManifestName), b, 0o600); err != nil {
		return vault.Summary{}, err
	}
	n, bytes := m.Totals()
	tags := []string{"source:" + m.Source, fmt.Sprintf("files:%d", n), fmt.Sprintf("bytes:%d", bytes)}
	if !m.Complete {
		tags = append(tags, "partial")
	}
	if m.Unusual {
		tags = append(tags, "unusual")
	}
	return v.Backup(ctx, tree, m.Device, tags, time.UnixMilli(m.Taken))
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func hashFile(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// VerifySample restores up to n files of a snapshot (preferring small
// ones, at most about 64 MiB) into scratch and compares them with the
// phone's SHA-256. It is the automatic "last verified recovery" proof.
func VerifySample(ctx context.Context, v *vault.Vault, snap string, m Manifest, scratch string, n int) (int, error) {
	files := append([]File{}, m.Files...)
	mrand.Shuffle(len(files), func(a, b int) { files[a], files[b] = files[b], files[a] })
	var pick []File
	var budget int64 = 64 << 20
	for _, f := range files {
		if len(pick) >= n {
			break
		}
		if f.Size <= budget && safeScope(f.Scope) && safePath(f.Path) {
			pick = append(pick, f)
			budget -= f.Size
		}
	}
	if len(pick) == 0 {
		return 0, nil
	}
	if err := os.RemoveAll(scratch); err != nil {
		return 0, err
	}
	defer os.RemoveAll(scratch)
	var paths []string
	for _, f := range pick {
		paths = append(paths, f.Key())
	}
	rerr := v.Restore(ctx, snap, scratch, paths)
	for _, f := range pick {
		got, _, err := hashFile(filepath.Join(scratch, f.Scope, filepath.FromSlash(f.Path)))
		if err != nil || got != f.SHA256 {
			if rerr != nil {
				return 0, rerr
			}
			return 0, vault.ErrDamaged
		}
	}
	return len(pick), nil
}

// RestoreBatch is the most files restored between journal saves.
var RestoreBatch = 400

// NewRestore creates a restore job for the chosen files of a saved copy
// (all files when keys is empty). Expected hashes come from the manifest.
func NewRestore(device, snap, source string, m Manifest, keys []string, filter string, dest string) (*remote.Journal, error) {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	var items []desktop.Item
	for _, f := range m.Files {
		if (len(want) == 0 || want[f.Key()]) && remote.Matches(filter, f.Path) {
			items = append(items, desktop.Item{Scope: f.Scope, Path: f.Path})
		}
	}
	if len(items) == 0 {
		return nil, errors.New("no files in this saved copy match your choice")
	}
	j, err := remote.NewJournal(remote.Spec{Device: device, Kind: remote.KindRestore, Filter: "selected", Items: items,
		Dest: dest, Snapshot: snap, Source: source, SavedAt: m.Taken})
	if err != nil {
		return nil, err
	}
	idx := map[string]File{}
	for _, f := range m.Files {
		idx[f.Key()] = f
	}
	j.Mutate(func(j *remote.Journal) {
		j.Listed = true
		for i := range j.Items {
			f := idx[j.Items[i].Scope+"/"+j.Items[i].Path]
			j.Items[i].Size, j.Items[i].Mtime, j.Items[i].SHA256 = f.Size, f.Mtime, f.SHA256
		}
	})
	return j, j.Save()
}

// Restore restores the pending files of a restore job. Each batch goes
// to a staging folder inside the destination, is checked against the
// phone's SHA-256 and is published without replacing existing files.
// Interrupting it leaves the job paused; running it again continues.
func (r *Repo) Restore(ctx context.Context, j *remote.Journal, onUpdate func()) error {
	if onUpdate == nil {
		onUpdate = func() {}
	}
	var dest, snap, id string
	j.Mutate(func(j *remote.Journal) { dest, snap, id = j.Spec.Dest, j.Spec.Snapshot, j.Spec.ID })
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	stageRel := filepath.Join(".arr-restore", id)
	stage := filepath.Join(dest, stageRel)
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	j.SetPhase(remote.PhaseCopying, "")
	j.Mutate(func(j *remote.Journal) { j.Paths = []string{"saved:" + r.Label} })
	onUpdate()
	batchFiles, batchBytes := RestoreBatch, int64(1<<30)
	for {
		var batch []remote.ItemState
		var bytes int64
		j.Mutate(func(j *remote.Journal) {
			for _, it := range j.Items {
				if it.State != remote.ItemPending {
					continue
				}
				if len(batch) > 0 && (len(batch) >= batchFiles || bytes+it.Size > batchBytes) {
					break
				}
				batch = append(batch, it)
				bytes += it.Size
			}
		})
		if len(batch) == 0 {
			break
		}
		var paths []string
		for _, it := range batch {
			if safeScope(it.Scope) && safePath(it.Path) {
				paths = append(paths, it.Scope+"/"+it.Path)
			}
		}
		if free, err := remote.FreeBytes(dest); err == nil && free < bytes+64<<20 {
			j.SetPhase(remote.PhaseFailed, vault.ErrNoSpace.Error()+" (destination)")
			_ = j.Save()
			onUpdate()
			return vault.ErrNoSpace
		}
		rerr := r.V.Restore(ctx, snap, stage, paths)
		if ctx.Err() != nil {
			j.SetPhase(remote.PhasePaused, "paused on this computer")
			_ = j.Save()
			onUpdate()
			return ctx.Err()
		}
		if rerr != nil && !errors.Is(rerr, vault.ErrDamaged) {
			if errors.Is(rerr, vault.ErrNoSpace) || errors.Is(rerr, vault.ErrWrongKey) || errors.Is(rerr, vault.ErrNotFound) {
				j.SetPhase(remote.PhaseFailed, rerr.Error())
				_ = j.Save()
				onUpdate()
				return rerr
			}
		}
		j.Mutate(func(j *remote.Journal) {
			pos := map[string]int{}
			for i, it := range j.Items {
				pos[it.Scope+"\x00"+it.Path] = i
			}
			for _, b := range batch {
				it := &j.Items[pos[b.Scope+"\x00"+b.Path]]
				it.Tries++
				it.Via = "saved"
				if !safeScope(it.Scope) || !safePath(it.Path) {
					it.State, it.Err = remote.ItemFailed, "unsafe name"
					continue
				}
				rel := filepath.Join(stageRel, it.Scope, filepath.FromSlash(it.Path))
				got, n, err := hashFile(filepath.Join(dest, rel))
				switch {
				case err != nil && rerr != nil:
					it.Err = "damaged"
					if errors.Is(rerr, vault.ErrDamaged) || it.Tries >= 3 {
						it.State = remote.ItemFailed
					}
					continue
				case err != nil:
					it.Err = "missing"
					if it.Tries >= 3 {
						it.State = remote.ItemFailed
					}
					continue
				case got != it.SHA256:
					// Never publish content that differs from what the
					// phone reported.
					_ = os.Remove(filepath.Join(dest, rel))
					it.State, it.Err = remote.ItemFailed, "damaged"
					continue
				}
				saved, err := desktop.Publish(root, rel, filepath.Join(it.Scope, filepath.FromSlash(it.Path)))
				if err != nil {
					it.State, it.Err = remote.ItemFailed, "destination"
					continue
				}
				it.State, it.SavedAs, it.Size, it.Err = remote.ItemDone, filepath.Join(dest, saved), n, ""
			}
		})
		_ = j.Save()
		onUpdate()
	}
	_ = os.RemoveAll(stage)
	_ = root.Remove(".arr-restore")
	t := j.Totals()
	if t.Failed > 0 {
		j.SetPhase(remote.PhaseComplete, fmt.Sprintf("%d files could not be restored from this saved copy; try an earlier one or the off-Mac copy", t.Failed))
	} else {
		j.SetPhase(remote.PhaseComplete, "")
	}
	_ = j.Save()
	onUpdate()
	return nil
}

// HashCache avoids rehashing unchanged files of synced folders.
type HashCache struct {
	m map[string]hashEntry
}

type hashEntry struct {
	size, mtime int64
	sum         string
}

func (c *HashCache) sum(p string, fi os.FileInfo) (string, error) {
	if c.m == nil {
		c.m = map[string]hashEntry{}
	}
	if e, ok := c.m[p]; ok && e.size == fi.Size() && e.mtime == fi.ModTime().UnixMilli() {
		return e.sum, nil
	}
	s, _, err := hashFile(p)
	if err == nil {
		c.m[p] = hashEntry{fi.Size(), fi.ModTime().UnixMilli(), s}
	}
	return s, err
}

// skipSynced reports Syncthing's own files, which are not phone files.
func skipSynced(name string) bool {
	return name == ".stversions" || name == ".stfolder" || name == ".stignore" || strings.HasPrefix(name, ".syncthing.") ||
		strings.HasPrefix(name, "~syncthing~") || strings.HasPrefix(strings.ToLower(name), ".arr")
}

// FromFolders builds the manifest of folders kept up to date by
// Syncthing (label -> local path). Earlier versions Syncthing moved to
// .stversions are not part of the phone's current files.
func FromFolders(device, name string, folders map[string]string, cache *HashCache) (Manifest, map[string]string, error) {
	m := Manifest{V: 1, Device: device, Name: name, Source: "synced", Taken: time.Now().UnixMilli(), Complete: true}
	src := map[string]string{}
	for label, root := range folders {
		if !safeScope(label) {
			continue
		}
		err := filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if p != root && skipSynced(fi.Name()) {
				if fi.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !fi.Mode().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if !safePath(rel) {
				return nil
			}
			sum, err := cache.sum(p, fi)
			if err != nil {
				m.Pending++
				m.Complete = false
				return nil
			}
			m.Files = append(m.Files, File{Scope: label, Path: rel, Size: fi.Size(), Mtime: fi.ModTime().UnixMilli(), SHA256: sum, Saved: m.Taken})
			src[label+"/"+rel] = p
			return nil
		})
		if err != nil {
			return m, nil, err
		}
	}
	sort.Slice(m.Files, func(a, b int) bool { return m.Files[a].Key() < m.Files[b].Key() })
	return m, src, nil
}

// Fingerprint summarises folders cheaply (count, bytes, newest change)
// to decide whether a new saved copy is needed.
func Fingerprint(folders map[string]string) string {
	var n, b, newest int64
	for _, root := range folders {
		_ = filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if p != root && skipSynced(fi.Name()) {
				if fi.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if fi.Mode().IsRegular() {
				n++
				b += fi.Size()
				newest = max(newest, fi.ModTime().UnixNano())
			}
			return nil
		})
	}
	return fmt.Sprintf("%d/%d/%d", n, b, newest)
}
