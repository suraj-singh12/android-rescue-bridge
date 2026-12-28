package phone

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"
)

// WFile is a file opened for writing by an approved change session.
type WFile interface {
	io.Writer
	io.Closer
}

// Writer changes owner-authorised folders (R0.10 file management). The
// agent validates every path and name, enforces the owner's approval and
// chooses collision-safe names before calling it. rel and dir are cleaned
// relative paths ("." = scope root); name is one safe component.
// Implementations: DirSource (host directories, os.Root confined) and the
// Android Storage Access Framework bridge in package mobile.
type Writer interface {
	// Create makes a new empty file dir/name; it fails if the name exists.
	Create(scope, dir, name string) (WFile, error)
	// Append opens an existing file for appending (upload resume).
	Append(scope, rel string) (WFile, error)
	Mkdir(scope, dir, name string) error
	// Rename gives rel a new name in the same folder.
	Rename(scope, rel, name string) error
	// Move moves rel into the folder dstDir of dstScope under name.
	Move(scope, rel, dstScope, dstDir, name string) error
	// Copy copies the file rel into dstDir of dstScope under name.
	Copy(scope, rel, dstScope, dstDir, name string) error
	// Remove deletes one file. The agent uses it only for its own
	// incomplete upload parts; owner-visible deletes become moves to trash.
	Remove(scope, rel string) error
	// Free reports free and total bytes behind a scope (-1 unknown).
	Free(scope string) (free, total int64)
}

// ErrExists reports that the target name is taken.
var ErrExists = errors.New("name already exists")

func (d *DirSource) Create(scope, dir, name string) (WFile, error) {
	r, err := d.root(scope)
	if err != nil {
		return nil, err
	}
	f, err := r.OpenFile(path.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil, ErrExists
	}
	return f, mapRootErr(err)
}

func (d *DirSource) Append(scope, rel string) (WFile, error) {
	r, err := d.root(scope)
	if err != nil {
		return nil, err
	}
	f, err := r.OpenFile(rel, os.O_WRONLY|os.O_APPEND, 0)
	return f, mapRootErr(err)
}

func (d *DirSource) Mkdir(scope, dir, name string) error {
	r, err := d.root(scope)
	if err != nil {
		return err
	}
	err = r.Mkdir(path.Join(dir, name), 0o700)
	if errors.Is(err, fs.ErrExist) {
		return ErrExists
	}
	return mapRootErr(err)
}

// rename refuses to replace an existing target (os.Rename would).
func (d *DirSource) rename(from *os.Root, src string, to *os.Root, dst string) error {
	if _, err := to.Lstat(dst); err == nil {
		return ErrExists
	}
	if from == to {
		return mapRootErr(from.Rename(src, dst))
	}
	// Different scopes are different roots. A single file is copied and
	// then removed; a folder is refused, because copyBetween skips links
	// and the source would then be removed with them (R0.11). Computers
	// move folders across scopes by copying, then trashing the source.
	st, err := from.Lstat(src)
	if err != nil {
		return mapRootErr(err)
	}
	if !st.Mode().IsRegular() {
		return ErrCrossScope
	}
	if err := copyBetween(from, src, to, dst); err != nil {
		return err
	}
	return from.Remove(src)
}

// ErrCrossScope refuses moving a folder between scopes in one step.
var ErrCrossScope = errors.New("move folders between storage areas by copying them")

func (d *DirSource) Rename(scope, rel, name string) error {
	r, err := d.root(scope)
	if err != nil {
		return err
	}
	return d.rename(r, rel, r, path.Join(path.Dir(rel), name))
}

func (d *DirSource) Move(scope, rel, dstScope, dstDir, name string) error {
	from, err := d.root(scope)
	if err != nil {
		return err
	}
	to, err := d.root(dstScope)
	if err != nil {
		return err
	}
	return d.rename(from, rel, to, path.Join(dstDir, name))
}

func copyBetween(from *os.Root, src string, to *os.Root, dst string) error {
	st, err := from.Lstat(src)
	if err != nil {
		return mapRootErr(err)
	}
	if st.IsDir() {
		if err := to.Mkdir(dst, 0o700); err != nil {
			return mapRootErr(err)
		}
		f, err := from.Open(src)
		if err != nil {
			return mapRootErr(err)
		}
		ents, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := copyBetween(from, path.Join(src, e.Name()), to, path.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !st.Mode().IsRegular() {
		return nil // links and devices are never followed or copied
	}
	in, err := from.Open(src)
	if err != nil {
		return mapRootErr(err)
	}
	defer in.Close()
	out, err := to.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return ErrExists
	}
	if err != nil {
		return mapRootErr(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = to.Remove(dst)
		return err
	}
	return out.Close()
}

func (d *DirSource) Copy(scope, rel, dstScope, dstDir, name string) error {
	from, err := d.root(scope)
	if err != nil {
		return err
	}
	to, err := d.root(dstScope)
	if err != nil {
		return err
	}
	return copyBetween(from, rel, to, path.Join(dstDir, name))
}

func (d *DirSource) Remove(scope, rel string) error {
	r, err := d.root(scope)
	if err != nil {
		return err
	}
	return mapRootErr(r.Remove(rel))
}

func (d *DirSource) Free(scope string) (int64, int64) {
	r, err := d.root(scope)
	if err != nil {
		return -1, -1
	}
	if FreeOverride != nil {
		return FreeOverride(scope)
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(r.Name(), &st); err != nil {
		return -1, -1
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize)
}

// FreeOverride replaces DirSource free-space reports (tests: full storage).
var FreeOverride func(scope string) (int64, int64)

// SafeName reports whether n can be used as one file or folder name on
// every platform the files may reach: no separators, NUL, control or
// bidirectional-override characters, not "." or "..", no leading or
// trailing space, at most 255 bytes, and not one of the names the phone
// reserves for its trash and upload parts.
func SafeName(n string) bool {
	if n == "" || n == "." || n == ".." || len(n) > 255 || strings.TrimSpace(n) != n {
		return false
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' || r == ':' ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return false
		}
	}
	return !IsReserved(n)
}

// TrashName is the recoverable trash folder at each scope's root.
const TrashName = ".Android Rescue trash"

// IsReserved reports names the agent manages itself.
func IsReserved(n string) bool {
	l := strings.ToLower(n)
	// R0.11: every ".arr-" name is the agent's own (upload parts, trash records).
	return l == strings.ToLower(TrashName) || strings.HasPrefix(l, ".arr-")
}

// SpaceInfo is storage reported by a platform (bytes, -1 unknown).
type SpaceInfo struct {
	Free  int64 `json:"free"`
	Total int64 `json:"total"`
}
