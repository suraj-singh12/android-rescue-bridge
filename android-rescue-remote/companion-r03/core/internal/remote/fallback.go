package remote

// R0.8 Mac side of the store-and-forward fallback through the sealed
// mailbox. Used only when no direct path could be made in a serving
// window, the job allows it and the phone's owner allowed it. Files arrive
// in encrypted chunks of at most 1.5 MiB, are appended to private partial
// files, checked against the phone's SHA-256 and published without
// replacing anything. Large files wait for a direct connection.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// errFbPaused means the phone paused the fallback (budget or pacing).
var errFbPaused = errors.New("fallback paused")

func filterExts(filter string) []string { return filterExt[filter] }

func fbKey(scope, path string) string {
	k := sha256.Sum256([]byte("fb\x00" + scope + "\x00" + path))
	return hex.EncodeToString(k[:16])
}

type fbSink struct {
	root  *os.Root
	dest  string
	parts map[string]*os.File
}

func (s *fbSink) part(scope, path string) string {
	return filepath.Join(".arr-partial", "fb-"+fbKey(scope, path)+".part")
}

func (s *fbSink) offset(scope, path string) int64 {
	if st, err := s.root.Stat(s.part(scope, path)); err == nil && st.Mode().IsRegular() {
		return st.Size()
	}
	return 0
}

func (s *fbSink) close() {
	for _, f := range s.parts {
		_ = f.Close()
	}
}

func (s *fbSink) append(scope, path string, off int64, data []byte) error {
	if err := s.root.MkdirAll(".arr-partial", 0o700); err != nil {
		return err
	}
	p := s.part(scope, path)
	f := s.parts[p]
	if f == nil {
		var err error
		if f, err = s.root.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600); err != nil {
			return err
		}
		s.parts[p] = f
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() != off {
		return fmt.Errorf("chunk at %d, partial has %d", off, st.Size())
	}
	if _, err := f.WriteAt(data, off); err != nil {
		return err
	}
	return nil
}

func (s *fbSink) finish(scope, path, want string) (string, string, error) {
	p := s.part(scope, path)
	if f := s.parts[p]; f != nil {
		if err := f.Sync(); err != nil {
			return "", "", err
		}
		_ = f.Close()
		delete(s.parts, p)
	} else {
		// zero-length file: create an empty partial
		f, err := s.root.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return "", "", err
		}
		_ = f.Close()
	}
	f, err := s.root.Open(p)
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return "", "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if sum != want {
		_ = s.root.Rename(p, p+".quarantine")
		return "", "", errIntegrity
	}
	name, err := desktop.Publish(s.root, p, filepath.Join(scope, filepath.FromSlash(path)))
	if err != nil {
		return "", "", err
	}
	return filepath.Join(s.dest, name), sum, nil
}

var errIntegrity = errors.New("SHA-256 mismatch; quarantined")

// fallback runs one mailbox fallback session inside a serving window.
func (r *Runner) fallback(ctx context.Context, j *Journal, fb <-chan rendezvous.Message) error {
	ch := r.Tracker.Channel()
	job := j.Spec.ID
	wait := func(want string, d time.Duration) (rendezvous.Message, error) {
		t := time.NewTimer(d)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return rendezvous.Message{}, ctx.Err()
			case <-t.C:
				return rendezvous.Message{}, errors.New("the phone did not answer by mailbox")
			case m := <-fb:
				if m.Type == want || m.Type == rendezvous.TFbError || m.Type == rendezvous.TFbPause || m.Type == rendezvous.TFbChunk {
					return m, nil
				}
			}
		}
	}
	j.setPhase(PhaseFallback, "no direct path; using the slow encrypted mailbox")
	r.update(j)
	if !j.Listed {
		if err := ch.Send(ctx, rendezvous.TFbList, job, rendezvous.FbList{Scopes: j.Spec.Scopes, Exts: filterExts(j.Spec.Filter), Max: 10000}, time.Hour); err != nil {
			return err
		}
		m, err := wait(rendezvous.TFbListing, 3*time.Minute)
		if err != nil {
			return err
		}
		if m.Type == rendezvous.TFbError {
			var e rendezvous.FbError
			_ = m.Decode(&e)
			if e.Code == "fallback_off" {
				return errors.New("the phone's owner has not allowed the mailbox fallback")
			}
			return errors.New("the phone could not list files")
		}
		var meta rendezvous.FbListing
		if m.Decode(&meta) != nil || m.Attachment == "" {
			return errors.New("invalid listing")
		}
		ct, err := ch.Fetch(ctx, m.Attachment)
		if err != nil {
			return err
		}
		plain, err := rendezvous.OpenFile(ch.Keys, job, "listing", meta.SHA256, ct)
		if err != nil {
			return err
		}
		var ents []phone.FbEntry
		if json.Unmarshal(plain, &ents) != nil {
			return errors.New("invalid listing")
		}
		var items []ItemState
		for _, e := range ents {
			if safeName(e.Scope) && matches(j.Spec.Filter, e.Path) {
				items = append(items, ItemState{Scope: e.Scope, Path: e.Path, Size: e.Size, Mtime: e.Mtime, State: ItemPending})
			}
		}
		j.mu.Lock()
		j.Items, j.Listed = items, true
		if meta.Truncated {
			j.Reason = "listing was shortened to fit the mailbox"
		}
		j.mu.Unlock()
		r.update(j)
	}
	if j.Spec.Filter == "browse" && !j.Chosen {
		if r.Choose == nil {
			return errors.New("browsing needs the desktop app")
		}
		j.setPhase(PhaseChoosing, "")
		r.update(j)
		picked, err := r.Choose(ctx, j)
		if err != nil {
			return err
		}
		j.choose(picked)
		j.setPhase(PhaseFallback, "no direct path; using the slow encrypted mailbox")
		r.update(j)
	}
	if err := r.checkSpace(j); err != nil {
		return err
	}
	if err := os.MkdirAll(j.Spec.Dest, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(j.Spec.Dest)
	if err != nil {
		return err
	}
	defer root.Close()
	sink := &fbSink{root: root, dest: j.Spec.Dest, parts: map[string]*os.File{}}
	defer sink.close()
	// Ask for everything small enough, smallest first; the phone paces.
	var req rendezvous.FbGet
	j.mu.Lock()
	for _, it := range j.Items {
		if it.State == ItemPending && it.Size <= rendezvous.FbMaxFile && len(req.Items) < 512 {
			req.Items = append(req.Items, rendezvous.FbItem{Scope: it.Scope, Path: it.Path, Size: it.Size, Mtime: it.Mtime})
		}
	}
	j.mu.Unlock()
	if len(req.Items) == 0 {
		return errors.New("remaining files are too large for the mailbox fallback; they wait for a direct connection")
	}
	for i := range req.Items {
		req.Items[i].Offset = sink.offset(req.Items[i].Scope, req.Items[i].Path)
		if req.Items[i].Offset > req.Items[i].Size {
			_ = root.Remove(sink.part(req.Items[i].Scope, req.Items[i].Path))
			req.Items[i].Offset = 0
		}
	}
	if err := ch.Send(ctx, rendezvous.TFbGet, job, req, time.Hour); err != nil {
		return err
	}
	remaining := len(req.Items)
	for remaining > 0 {
		m, err := wait(rendezvous.TFbChunk, 4*time.Minute)
		if err != nil {
			return err
		}
		switch m.Type {
		case rendezvous.TFbPause:
			var p rendezvous.FbPause
			_ = m.Decode(&p)
			j.setPhase(PhaseWaiting, fmt.Sprintf("slow fallback paused by ntfy.sh limits until %s", time.UnixMilli(p.After).Format("15:04")))
			r.update(j)
			return errFbPaused
		case rendezvous.TFbError:
			var e rendezvous.FbError
			if m.Decode(&e) != nil {
				continue
			}
			if e.Code == "too_large" {
				remaining--
				continue
			}
			j.markFailed(e.Scope, e.Path, e.Code)
			remaining--
			r.update(j)
		case rendezvous.TFbChunk:
			var c rendezvous.FbChunk
			if m.Decode(&c) != nil || m.Attachment == "" || !safeName(c.Scope) || c.Len < 0 || c.Len > rendezvous.FbChunkSize {
				continue
			}
			if !j.isPending(c.Scope, c.Path, c.Size, c.Mtime) {
				continue // not requested, or a stale duplicate
			}
			if sink.offset(c.Scope, c.Path) != c.Offset {
				continue // already have it (duplicate) or a gap; the next request resumes
			}
			ct, err := ch.Fetch(ctx, m.Attachment)
			if err != nil {
				return err
			}
			data, err := rendezvous.OpenFile(ch.Keys, job, rendezvous.FileLabel(c.Scope, c.Path, c.Offset), c.SHA256, ct)
			if err != nil || len(data) != c.Len {
				j.markFailed(c.Scope, c.Path, "integrity")
				remaining--
				continue
			}
			if err := sink.append(c.Scope, c.Path, c.Offset, data); err != nil {
				return err
			}
			if c.FileSHA != "" && c.Offset+int64(c.Len) == c.Size {
				saved, sum, err := sink.finish(c.Scope, c.Path, c.FileSHA)
				if errors.Is(err, errIntegrity) {
					j.markFailed(c.Scope, c.Path, "integrity")
				} else if err != nil {
					return err
				} else {
					j.markDone(c.Scope, c.Path, saved, sum)
				}
				remaining--
				r.update(j)
			}
		}
	}
	return nil
}

func safeName(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s
}

func (j *Journal) find(scope, path string) *ItemState {
	for i := range j.Items {
		if j.Items[i].Scope == scope && j.Items[i].Path == path {
			return &j.Items[i]
		}
	}
	return nil
}

func (j *Journal) isPending(scope, path string, size, mtime int64) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	it := j.find(scope, path)
	return it != nil && it.State == ItemPending && it.Size == size && it.Mtime == mtime
}

func (j *Journal) markFailed(scope, path, code string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if it := j.find(scope, path); it != nil && it.State == ItemPending {
		it.State, it.Err = ItemFailed, code
	}
}

func (j *Journal) markDone(scope, path, saved, sum string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if it := j.find(scope, path); it != nil {
		it.State, it.SavedAs, it.SHA256, it.Err, it.Via = ItemDone, saved, sum, "", "mailbox"
	}
}
