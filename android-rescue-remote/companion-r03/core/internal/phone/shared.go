package phone

// R0.11 broad access: the phone's whole shared storage (internal shared
// storage and mounted removable volumes), served only inside a window its
// owner approved on the phone. Android already blocks other apps' private
// folders; SharedSource refuses them again, and the system folders under
// the volume root, so a bug elsewhere cannot widen access.

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

// SharedRoot is one storage volume: a display name and its absolute path.
type SharedRoot struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// SharedSource is a DirSource over storage volumes with Android's
// protected locations removed.
type SharedSource struct{ *DirSource }

// ErrProtectedPath is returned for Android's protected locations.
var ErrProtectedPath = errors.New("protected by Android")

// protectedDirs are refused at any volume root (compared case-insensitively;
// shared storage usually ignores case).
var protectedDirs = []string{"Android/data", "Android/obb", "Android/media/.thumbnails-private", ".android_secure", "lost+found", "LOST.DIR"}

// ProtectedPath reports whether rel (relative to a volume root) is or lies
// inside a location Android protects.
func ProtectedPath(rel string) bool {
	r := strings.ToLower(strings.Trim(path.Clean("/"+rel), "/"))
	for _, p := range protectedDirs {
		p = strings.ToLower(p)
		if r == p || strings.HasPrefix(r, p+"/") {
			return true
		}
	}
	return false
}

// NewSharedSource opens the volumes. Paths must be absolute; names must be
// plain and distinct.
func NewSharedSource(roots []SharedRoot) (*SharedSource, error) {
	if len(roots) == 0 {
		return nil, errors.New("no storage volume")
	}
	m := map[string]string{}
	for _, r := range roots {
		if !SafeName(r.Name) || !filepath.IsAbs(r.Path) || m[r.Name] != "" {
			return nil, errors.New("invalid storage volume")
		}
		m[r.Name] = filepath.Clean(r.Path)
	}
	d, err := NewDirSource(m)
	if err != nil {
		return nil, err
	}
	return &SharedSource{d}, nil
}

// holdsProtected reports whether moving, renaming or deleting rel would
// carry a protected location with it (the volume root, "Android").
func holdsProtected(rel string) bool {
	r := strings.ToLower(strings.Trim(path.Clean("/"+rel), "/"))
	if r == "" {
		return true
	}
	for _, p := range protectedDirs {
		if strings.HasPrefix(strings.ToLower(p), r+"/") {
			return true
		}
	}
	return false
}

func guardTree(rel string) error {
	if holdsProtected(rel) {
		return ErrProtectedPath
	}
	return nil
}

func guard(rels ...string) error {
	for _, r := range rels {
		if ProtectedPath(r) {
			return ErrProtectedPath
		}
	}
	return nil
}

func (s *SharedSource) List(scope, rel string) ([]Entry, error) {
	if err := guard(rel); err != nil {
		return nil, err
	}
	ents, err := s.DirSource.List(scope, rel)
	if err != nil {
		return nil, err
	}
	kept := ents[:0]
	for _, e := range ents {
		if !guardOK(path.Join(rel, e.Name)) {
			continue
		}
		kept = append(kept, e)
	}
	return kept, nil
}

func guardOK(rel string) bool { return !ProtectedPath(rel) }

func (s *SharedSource) Stat(scope, rel string) (Entry, error) {
	if err := guard(rel); err != nil {
		return Entry{}, fs.ErrNotExist
	}
	return s.DirSource.Stat(scope, rel)
}

func (s *SharedSource) Open(scope, rel string) (File, Entry, error) {
	if err := guard(rel); err != nil {
		return nil, Entry{}, fs.ErrNotExist
	}
	return s.DirSource.Open(scope, rel)
}

func (s *SharedSource) Create(scope, dir, name string) (WFile, error) {
	if err := guard(path.Join(dir, name)); err != nil {
		return nil, err
	}
	return s.DirSource.Create(scope, dir, name)
}

func (s *SharedSource) Append(scope, rel string) (WFile, error) {
	if err := guard(rel); err != nil {
		return nil, err
	}
	return s.DirSource.Append(scope, rel)
}

func (s *SharedSource) Mkdir(scope, dir, name string) error {
	if err := guard(path.Join(dir, name)); err != nil {
		return err
	}
	return s.DirSource.Mkdir(scope, dir, name)
}

func (s *SharedSource) Rename(scope, rel, name string) error {
	if err := guard(rel, path.Join(path.Dir(rel), name)); err != nil {
		return err
	}
	if err := guardTree(rel); err != nil {
		return err
	}
	return s.DirSource.Rename(scope, rel, name)
}

func (s *SharedSource) Move(scope, rel, dstScope, dstDir, name string) error {
	if err := guard(rel, path.Join(dstDir, name)); err != nil {
		return err
	}
	if err := guardTree(rel); err != nil {
		return err
	}
	return s.DirSource.Move(scope, rel, dstScope, dstDir, name)
}

func (s *SharedSource) Copy(scope, rel, dstScope, dstDir, name string) error {
	if err := guard(rel, path.Join(dstDir, name)); err != nil {
		return err
	}
	if err := guardTree(rel); err != nil {
		return err
	}
	return s.DirSource.Copy(scope, rel, dstScope, dstDir, name)
}

func (s *SharedSource) Remove(scope, rel string) error {
	if err := guard(rel); err != nil {
		return err
	}
	if err := guardTree(rel); err != nil {
		return err
	}
	return s.DirSource.Remove(scope, rel)
}
