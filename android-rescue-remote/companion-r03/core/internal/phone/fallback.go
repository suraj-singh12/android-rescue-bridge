package phone

// R0.8 store-and-forward fallback. When no direct path exists, the trusted
// computer may ask for small files through the sealed mailbox; the phone
// reads them here with the same scope checks as the direct protocol and
// only while the session is active. Read-only, like everything else.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strings"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
)

// FbEntry is one listed file.
type FbEntry struct {
	Scope string `json:"scope"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"` // unix ns, as in the direct protocol
}

// ErrFallbackState means the session is not active.
var ErrFallbackState = errors.New("session not active")

func (a *Agent) fbReady(scope, rel string) (string, string, error) {
	if perr := a.active(); perr != nil {
		return "", "", ErrFallbackState
	}
	sc, r, perr := a.resolve(proto.Request{Scope: scope, Path: rel})
	if perr != nil {
		return "", "", perr
	}
	return sc, r, nil
}

// FallbackList walks the approved folders (or the requested subset) and
// returns files whose extension is in exts (all files when empty), at most
// max entries and depth 32. Truncated reports that the limit was reached.
func (a *Agent) FallbackList(scopes, exts []string, max int) ([]FbEntry, bool, error) {
	if perr := a.active(); perr != nil {
		return nil, false, ErrFallbackState
	}
	if max <= 0 || max > 10000 {
		max = 10000
	}
	allowed := map[string]bool{}
	for _, s := range a.src.Scopes() {
		allowed[s] = true
	}
	want := map[string]bool{}
	for _, e := range exts {
		want[strings.ToLower(e)] = true
	}
	var out []FbEntry
	truncated := false
	var walk func(scope, dir string, depth int) error
	walk = func(scope, dir string, depth int) error {
		if depth > 32 || truncated {
			return nil
		}
		rel := dir
		if rel == "" {
			rel = "."
		}
		ents, err := a.src.List(scope, rel)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if e.Name == "" || e.Name == "." || e.Name == ".." || strings.ContainsAny(e.Name, "/\\\x00") {
				continue
			}
			p := e.Name
			if dir != "" {
				p = dir + "/" + e.Name
			}
			if e.Dir {
				if err := walk(scope, p, depth+1); err != nil {
					return err
				}
				continue
			}
			if len(want) > 0 && !want[strings.ToLower(path.Ext(e.Name))] {
				continue
			}
			if len(out) >= max {
				truncated = true
				return nil
			}
			out = append(out, FbEntry{Scope: scope, Path: p, Size: e.Size, Mtime: e.Mtime.UnixNano()})
		}
		return nil
	}
	list := scopes
	if len(list) == 0 {
		list = a.src.Scopes()
	}
	for _, s := range list {
		if !allowed[s] {
			continue // never widen: unknown or unauthorised folders are ignored
		}
		if err := walk(s, "", 0); err != nil {
			return nil, false, err
		}
	}
	return out, truncated, nil
}

// FallbackRead returns up to n bytes at offset. The file must still have
// the listed size and modification time.
func (a *Agent) FallbackRead(scope, rel string, offset int64, n int, size, mtime int64) ([]byte, error) {
	sc, r, err := a.fbReady(scope, rel)
	if err != nil {
		return nil, err
	}
	f, st, err := a.src.Open(sc, r)
	if err != nil {
		return nil, mapFSErr(err)
	}
	defer f.Close()
	if st.Size != size || st.Mtime.UnixNano() != mtime || offset < 0 || offset > size {
		return nil, &proto.Error{Code: proto.ErrSourceChanged}
	}
	if s, ok := f.(io.Seeker); ok {
		if _, err := s.Seek(offset, io.SeekStart); err != nil {
			return nil, &proto.Error{Code: proto.ErrInternal, Message: "read failed"}
		}
	} else if _, err := io.CopyN(io.Discard, f, offset); err != nil {
		return nil, &proto.Error{Code: proto.ErrInternal, Message: "read failed"}
	}
	if rest := size - offset; int64(n) > rest {
		n = int(rest)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(f, buf); err != nil {
		return nil, &proto.Error{Code: proto.ErrSourceChanged}
	}
	a.Stats.BytesServed.Add(int64(n))
	return buf, nil
}

// FallbackHash returns the SHA-256 of the whole file if it is unchanged.
func (a *Agent) FallbackHash(scope, rel string, size, mtime int64) (string, error) {
	sc, r, err := a.fbReady(scope, rel)
	if err != nil {
		return "", err
	}
	f, st, err := a.src.Open(sc, r)
	if err != nil {
		return "", mapFSErr(err)
	}
	defer f.Close()
	if st.Size != size || st.Mtime.UnixNano() != mtime {
		return "", &proto.Error{Code: proto.ErrSourceChanged}
	}
	h := sha256.New()
	if n, err := io.Copy(h, f); err != nil || n != size {
		return "", &proto.Error{Code: proto.ErrSourceChanged}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
