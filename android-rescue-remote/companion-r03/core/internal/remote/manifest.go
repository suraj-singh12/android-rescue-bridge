package remote

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ManifestEntry records the last verified preventive copy of one file.
type ManifestEntry struct {
	Size    int64  `json:"size"`
	Mtime   int64  `json:"mtime"`
	SHA256  string `json:"sha256"`
	SavedAs string `json:"saved_as"`
	At      int64  `json:"at"`
}

func manifestPath(dest string) string { return filepath.Join(dest, ".arr-backup", "manifest.json") }

// ReadManifest returns the last verified preventive copy of every file
// under dest (R0.9 builds saved-copy snapshots from it).
func ReadManifest(dest string) (map[string]ManifestEntry, error) { return readManifest(dest) }

func readManifest(dest string) (map[string]ManifestEntry, error) {
	b, err := os.ReadFile(manifestPath(dest))
	if err != nil {
		return map[string]ManifestEntry{}, err
	}
	m := map[string]ManifestEntry{}
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]ManifestEntry{}, err
	}
	return m, nil
}

// writeManifest merges verified files of a backup job and writes a
// receipt. Existing copies are never replaced: a changed file is saved
// under a new name by the receiver, so earlier versions remain.
func writeManifest(j *Journal) error {
	m, _ := readManifest(j.Spec.Dest)
	now := time.Now().UnixMilli()
	var receipt []ItemState
	j.mu.Lock()
	for _, it := range j.Items {
		if it.State == ItemDone {
			m[it.Scope+"/"+it.Path] = ManifestEntry{Size: it.Size, Mtime: it.Mtime, SHA256: it.SHA256, SavedAs: it.SavedAs, At: now}
		}
		receipt = append(receipt, it)
	}
	id := j.Spec.ID
	j.mu.Unlock()
	dir := filepath.Dir(manifestPath(j.Spec.Dest))
	if err := os.MkdirAll(filepath.Join(dir, "receipts"), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", " ")
	if err := os.WriteFile(manifestPath(j.Spec.Dest)+".tmp", b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(manifestPath(j.Spec.Dest)+".tmp", manifestPath(j.Spec.Dest)); err != nil {
		return err
	}
	rb, _ := json.MarshalIndent(map[string]any{"job": id, "finished": now, "items": receipt}, "", " ")
	return os.WriteFile(filepath.Join(dir, "receipts", id+".json"), rb, 0o600)
}

// FreeBytes reports the space available to this user at path.
func FreeBytes(path string) (int64, error) { return freeBytes(path) }

func freeBytes(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
