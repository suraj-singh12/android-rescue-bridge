package mobile

// R0.10 phone.Writer over the Java FileManager (Storage Access Framework).

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
)

var errReadOnly = errors.New("read-only session")

func (s *safSource) writer() (FileManager, error) {
	if s.fm == nil {
		return nil, errReadOnly
	}
	return s.fm, nil
}

func mapJavaWriteErr(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "exists") {
		return phone.ErrExists
	}
	return mapJavaErr(err)
}

func (s *safSource) fdFile(open func() (int, error), name string) (phone.WFile, error) {
	fd, err := openFdBounded(open)
	if err != nil {
		return nil, mapJavaWriteErr(err)
	}
	if fd < 0 {
		return nil, errors.New("storage provider returned no descriptor")
	}
	f := os.NewFile(uintptr(fd), name)
	if f == nil {
		return nil, errors.New("invalid descriptor")
	}
	return f, nil
}

func (s *safSource) Create(scope, dir, name string) (phone.WFile, error) {
	fm, err := s.writer()
	if err != nil {
		return nil, err
	}
	return s.fdFile(func() (int, error) { return fm.CreateFd(scope, javaPath(dir), name) }, name)
}

func (s *safSource) Append(scope, rel string) (phone.WFile, error) {
	fm, err := s.writer()
	if err != nil {
		return nil, err
	}
	return s.fdFile(func() (int, error) { return fm.AppendFd(scope, javaPath(rel)) }, rel)
}

func (s *safSource) do(f func(FileManager) error) error {
	fm, err := s.writer()
	if err != nil {
		return err
	}
	_, err = call(func() (struct{}, error) { return struct{}{}, f(fm) })
	return mapJavaWriteErr(err)
}

func (s *safSource) Mkdir(scope, dir, name string) error {
	return s.do(func(fm FileManager) error { return fm.Mkdir(scope, javaPath(dir), name) })
}

func (s *safSource) Rename(scope, rel, name string) error {
	return s.do(func(fm FileManager) error { return fm.Rename(scope, javaPath(rel), name) })
}

func (s *safSource) Move(scope, rel, dstScope, dstDir, name string) error {
	return s.do(func(fm FileManager) error { return fm.Move(scope, javaPath(rel), dstScope, javaPath(dstDir), name) })
}

func (s *safSource) Copy(scope, rel, dstScope, dstDir, name string) error {
	return s.do(func(fm FileManager) error { return fm.Copy(scope, javaPath(rel), dstScope, javaPath(dstDir), name) })
}

func (s *safSource) Remove(scope, rel string) error {
	return s.do(func(fm FileManager) error { return fm.Remove(scope, javaPath(rel)) })
}

// Free reports storage behind a scope: live in change sessions, otherwise
// as measured by the app when the window started.
func (s *safSource) Free(scope string) (int64, int64) {
	if s.fm != nil {
		js, err := call(func() (string, error) { return s.fm.SpaceJSON(scope) })
		var sp phone.SpaceInfo
		if err == nil && json.Unmarshal([]byte(js), &sp) == nil {
			return sp.Free, sp.Total
		}
	}
	if sp, ok := s.space[scope]; ok {
		return sp.Free, sp.Total
	}
	return -1, -1
}
