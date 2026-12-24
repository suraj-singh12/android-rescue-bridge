package phone

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"
)

// Entry describes one file or folder inside a scope.
type Entry struct {
	Name  string
	Dir   bool
	Size  int64
	Mtime time.Time
}

// File is an open, read-only source file.
type File interface {
	io.Reader
	io.Closer
}

// Source gives read-only access to owner-selected scopes. rel is already
// validated by the agent (relative, cleaned, no "..").
// Implementations: DirSource (host directories via os.Root, used by
// simulations and tests) and the Android Storage Access Framework bridge
// in package mobile.
type Source interface {
	Scopes() []string
	List(scope, rel string) ([]Entry, error)
	Stat(scope, rel string) (Entry, error)
	Open(scope, rel string) (File, Entry, error)
	Close() error
}

// ErrScope reports an unknown scope or a path escaping it.
var ErrScope = errors.New("path outside the approved scope")

// DirSource serves host directories with os.Root confinement (no "..",
// no absolute paths, no symlink escapes).
type DirSource struct{ roots map[string]*os.Root }

// NewDirSource opens scope name -> directory.
func NewDirSource(scopes map[string]string) (*DirSource, error) {
	d := &DirSource{roots: map[string]*os.Root{}}
	for name, dir := range scopes {
		if name == "" || strings.ContainsAny(name, "/\\\x00") {
			d.Close()
			return nil, errors.New("invalid scope name " + name)
		}
		r, err := os.OpenRoot(dir)
		if err != nil {
			d.Close()
			return nil, err
		}
		d.roots[name] = r
	}
	return d, nil
}

func (d *DirSource) Scopes() []string {
	var s []string
	for n := range d.roots {
		s = append(s, n)
	}
	sort.Strings(s)
	return s
}

func (d *DirSource) root(scope string) (*os.Root, error) {
	r, ok := d.roots[scope]
	if !ok {
		return nil, ErrScope
	}
	return r, nil
}

func mapRootErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "escapes") {
		return ErrScope
	}
	return err
}

func (d *DirSource) List(scope, rel string) ([]Entry, error) {
	r, err := d.root(scope)
	if err != nil {
		return nil, err
	}
	f, err := r.Open(rel)
	if err != nil {
		return nil, mapRootErr(err)
	}
	defer f.Close()
	ents, err := f.ReadDir(-1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	out := make([]Entry, 0, len(ents))
	for _, e := range ents {
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Entry{Name: e.Name(), Dir: e.IsDir(), Size: info.Size(), Mtime: info.ModTime()})
	}
	return out, nil
}

func (d *DirSource) Stat(scope, rel string) (Entry, error) {
	r, err := d.root(scope)
	if err != nil {
		return Entry{}, err
	}
	st, err := r.Stat(rel)
	if err != nil {
		return Entry{}, mapRootErr(err)
	}
	return Entry{Name: st.Name(), Dir: st.IsDir(), Size: st.Size(), Mtime: st.ModTime()}, nil
}

func (d *DirSource) Open(scope, rel string) (File, Entry, error) {
	r, err := d.root(scope)
	if err != nil {
		return nil, Entry{}, err
	}
	f, err := r.Open(rel)
	if err != nil {
		return nil, Entry{}, mapRootErr(err)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, Entry{}, fs.ErrNotExist
	}
	return f, Entry{Name: st.Name(), Size: st.Size(), Mtime: st.ModTime()}, nil
}

func (d *DirSource) Close() error {
	for _, r := range d.roots {
		_ = r.Close()
	}
	return nil
}
