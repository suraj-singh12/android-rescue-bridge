package phone

// R0.10 file management inside an owner-approved change session.
//
// Every change requires, at the moment it is made: an active session with
// the paired computer (never an assisted session), a Writer, a scope the
// owner opened for changes, and an approval that has not ended. Names are
// single safe components; targets never silently replace anything; a
// "delete" is a move into the scope's trash folder; uploads land in a
// hidden part file, are checked against the SHA-256 the computer sent and
// only then take their final, collision-safe name.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
)

// Change is the owner's approval for file management in one session.
type Change struct {
	Writer Writer
	Scopes []string  // scopes opened for changes (subset of the session's)
	Until  time.Time // the approval ends here even if the session lasts longer
}

// spacer is implemented by sources that can report storage.
type spacer interface {
	Free(scope string) (free, total int64)
}

// UploadMargin is kept free on the phone beyond an upload's size.
var UploadMargin int64 = 32 << 20

var uploadIDRe = regexp.MustCompile(`^[a-z0-9]{8,32}$`)
var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (a *Agent) writable(scope string) *proto.Error {
	c := a.cfg.Change
	if c == nil || c.Writer == nil {
		return &proto.Error{Code: proto.ErrReadOnly, Message: "this session can only read files"}
	}
	if time.Now().After(c.Until) {
		return &proto.Error{Code: proto.ErrReadOnly, Message: "the owner's approval for changes has ended"}
	}
	for _, s := range c.Scopes {
		if s == scope {
			return nil
		}
	}
	return &proto.Error{Code: proto.ErrReadOnly, Message: "this folder is not open for changes"}
}

// WriteScopes reports the scopes open for changes now (HelloOK).
func (a *Agent) writeScopes() ([]string, int64) {
	c := a.cfg.Change
	if c == nil || c.Writer == nil || time.Now().After(c.Until) {
		return nil, 0
	}
	return append([]string(nil), c.Scopes...), c.Until.Unix()
}

func inTrash(rel string) bool {
	first, _, _ := strings.Cut(rel, "/")
	return strings.EqualFold(first, TrashName)
}

func badName() *proto.Error {
	return &proto.Error{Code: proto.ErrBadName, Message: "use a plain name without / \\ : or control characters"}
}

// freeName returns name, or "stem (n).ext" if it is taken in dir.
func (a *Agent) freeName(scope, dir, name string) (string, error) {
	return a.freeNameAs(scope, dir, name, false)
}

// freeNameAs is freeName; folders get the number at the end ("Trip.2024 (1)").
func (a *Agent) freeNameAs(scope, dir, name string, folder bool) (string, error) {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" || folder { // ".profile"-style names and folders
		stem, ext = name, ""
	}
	for i := 0; i < 1000; i++ {
		cand := name
		if i > 0 {
			cand = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		if _, err := a.src.Stat(scope, path.Join(dir, cand)); errors.Is(err, fs.ErrNotExist) {
			return cand, nil
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			if mapFSErr(err).Code == proto.ErrNotFound {
				return cand, nil
			}
			return "", err
		}
	}
	return "", ErrExists
}

func (a *Agent) folder(scope, dir string) *proto.Error {
	st, err := a.src.Stat(scope, dir)
	if err != nil {
		return mapFSErr(err)
	}
	if !st.Dir {
		return &proto.Error{Code: proto.ErrNotFound, Message: "not a folder"}
	}
	return nil
}

func (a *Agent) changed(op string) {
	a.Stats.Changes.Add(1)
	a.emit("change", map[string]any{"op": op})
}

func writeErr(err error) *proto.Error {
	switch {
	case errors.Is(err, ErrExists):
		return &proto.Error{Code: proto.ErrExists}
	case errors.Is(err, ErrCrossScope):
		return &proto.Error{Code: proto.ErrUnsupported, Message: ErrCrossScope.Error()}
	case errors.Is(err, ErrProtectedPath):
		return &proto.Error{Code: proto.ErrProtected, Message: "protected by Android"}
	case errors.Is(err, ErrScope):
		return &proto.Error{Code: proto.ErrScope, Message: "path escapes scope"}
	case errors.Is(err, fs.ErrNotExist):
		return &proto.Error{Code: proto.ErrNotFound}
	}
	return &proto.Error{Code: proto.ErrInternal, Message: "the phone's storage refused the change"}
}

func (a *Agent) handleWrite(pc *proto.Conn, req proto.Request) error {
	scope, rel, perr := a.resolve(req)
	if perr == nil && req.Op != "copy" {
		// A copy only reads its source; its destination is checked below.
		perr = a.writable(scope)
	}
	if perr == nil && req.Op == "copy" && a.cfg.Change == nil {
		perr = &proto.Error{Code: proto.ErrReadOnly}
	}
	if perr != nil {
		return pc.WriteJSON(proto.TErr, perr)
	}
	if req.Op != "put" {
		a.writeMu.Lock()
		defer a.writeMu.Unlock()
	}
	w := a.cfg.Change.Writer
	reply := func(res proto.OpResult, op string) error {
		a.changed(op)
		return pc.WriteJSON(proto.TResp, res)
	}
	switch req.Op {
	case "put":
		return a.put(pc, req, scope, rel)
	case "mkdir":
		if !SafeName(req.Name) {
			return pc.WriteJSON(proto.TErr, badName())
		}
		if inTrash(rel) {
			return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrProtected, Message: "the trash keeps deleted items only"})
		}
		if perr := a.folder(scope, rel); perr != nil {
			return pc.WriteJSON(proto.TErr, perr)
		}
		if err := w.Mkdir(scope, rel, req.Name); err != nil {
			return pc.WriteJSON(proto.TErr, writeErr(err))
		}
		return reply(proto.OpResult{Name: req.Name}, "mkdir")
	case "rename":
		if rel == "." || inTrash(rel) {
			return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrProtected})
		}
		if !SafeName(req.Name) {
			return pc.WriteJSON(proto.TErr, badName())
		}
		if _, err := a.src.Stat(scope, rel); err != nil {
			return pc.WriteJSON(proto.TErr, mapFSErr(err))
		}
		if err := w.Rename(scope, rel, req.Name); err != nil {
			return pc.WriteJSON(proto.TErr, writeErr(err))
		}
		return reply(proto.OpResult{Name: req.Name}, "rename")
	case "copy", "move":
		return a.copyMove(pc, req, scope, rel, reply)
	case "restore":
		return a.restore(pc, scope, rel, reply)
	case "trash":
		if rel == "." || inTrash(rel) {
			return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrProtected})
		}
		trashed, err := a.toTrash(scope, rel)
		if err != nil {
			return pc.WriteJSON(proto.TErr, writeErr(err))
		}
		return reply(proto.OpResult{Name: path.Base(rel), Trashed: trashed}, "trash")
	}
	return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrUnsupported})
}

// toTrash moves rel into the scope's trash folder under a free name and
// returns its path there.
func (a *Agent) toTrash(scope, rel string) (string, error) {
	w := a.cfg.Change.Writer
	if _, err := a.src.Stat(scope, rel); err != nil {
		return "", err
	}
	if err := w.Mkdir(scope, ".", TrashName); err != nil && !errors.Is(err, ErrExists) {
		return "", err
	}
	// One dated folder per deletion keeps the original name, so a native
	// move is possible and nothing in the trash is ever overwritten.
	stamp, err := a.freeNameAs(scope, TrashName, time.Now().Format("2006-01-02 15.04.05"), true)
	if err != nil {
		return "", err
	}
	if err := w.Mkdir(scope, TrashName, stamp); err != nil {
		return "", err
	}
	dir := TrashName + "/" + stamp
	if err := w.Move(scope, rel, scope, dir, path.Base(rel)); err != nil {
		return "", err
	}
	// R0.11: remember where the item came from so it can be put back.
	if f, err := w.Create(scope, dir, OriginName); err == nil {
		b, _ := json.Marshal(trashOrigin{From: path.Dir(rel), Name: path.Base(rel)})
		_, werr := f.Write(b)
		if cerr := f.Close(); werr != nil || cerr != nil {
			_ = w.Remove(scope, path.Join(dir, OriginName))
		}
	}
	return dir + "/" + path.Base(rel), nil
}

// OriginName records, inside each dated trash folder, where its item was.
const OriginName = ".arr-origin.json"

type trashOrigin struct {
	From string `json:"from"` // folder inside the scope ("." = root)
	Name string `json:"name"`
}

// restore puts a trashed item back where it was (R0.11). Missing folders
// on the way are created again; a taken name gets a free one.
func (a *Agent) restore(pc *proto.Conn, scope, rel string, reply func(proto.OpResult, string) error) error {
	parts := strings.Split(rel, "/")
	if len(parts) < 2 || !strings.EqualFold(parts[0], TrashName) {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrBadName, Message: "choose an item in the trash"})
	}
	stamp := path.Join(parts[0], parts[1])
	f, _, err := a.src.Open(scope, path.Join(stamp, OriginName))
	if err != nil {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrNotFound, Message: "where this item came from is not known; move it yourself"})
	}
	var o trashOrigin
	derr := json.NewDecoder(io.LimitReader(f, 4096)).Decode(&o)
	f.Close()
	from := path.Clean(o.From)
	if derr != nil || !SafeName(o.Name) || path.IsAbs(from) || from == ".." || strings.HasPrefix(from, "../") || inTrash(from) {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrBadName, Message: "the trash record is damaged"})
	}
	if _, err := a.src.Stat(scope, path.Join(stamp, o.Name)); err != nil {
		return pc.WriteJSON(proto.TErr, mapFSErr(err))
	}
	w := a.cfg.Change.Writer
	cur := "."
	if from != "." {
		for _, seg := range strings.Split(from, "/") {
			if !SafeName(seg) {
				return pc.WriteJSON(proto.TErr, badName())
			}
			next := path.Join(cur, seg)
			if st, err := a.src.Stat(scope, next); err != nil {
				if err := w.Mkdir(scope, cur, seg); err != nil && !errors.Is(err, ErrExists) {
					return pc.WriteJSON(proto.TErr, writeErr(err))
				}
			} else if !st.Dir {
				return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrExists, Message: "a file now has the name of its folder"})
			}
			cur = next
		}
	}
	src, _ := a.src.Stat(scope, path.Join(stamp, o.Name))
	name, err := a.freeNameAs(scope, from, o.Name, src.Dir)
	if err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	if err := w.Move(scope, path.Join(stamp, o.Name), scope, from, name); err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	_ = w.Remove(scope, path.Join(stamp, OriginName))
	return reply(proto.OpResult{Name: name, Trashed: path.Join(from, name)}, "restore")
}

func (a *Agent) copyMove(pc *proto.Conn, req proto.Request, scope, rel string, reply func(proto.OpResult, string) error) error {
	// Items may be moved out of the trash (restore), but the trash folder
	// itself stays where the owner expects it, and nothing is copied from it.
	if rel == "." || strings.EqualFold(rel, TrashName) || (req.Op == "copy" && inTrash(rel)) {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrProtected})
	}
	dstScope, dstDir, perr := a.resolve(proto.Request{Scope: req.DstScope, Path: req.DstPath})
	if perr == nil {
		perr = a.writable(dstScope)
	}
	if perr != nil {
		return pc.WriteJSON(proto.TErr, perr)
	}
	if inTrash(dstDir) {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrProtected, Message: "use delete to move items to the trash"})
	}
	if dstScope == scope && (dstDir == rel || strings.HasPrefix(dstDir, rel+"/")) {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrBadName, Message: "a folder cannot go inside itself"})
	}
	st, err := a.src.Stat(scope, rel)
	if err != nil {
		return pc.WriteJSON(proto.TErr, mapFSErr(err))
	}
	if req.Op == "copy" && st.Dir {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrUnsupported, Message: "copy files one by one"})
	}
	if perr := a.folder(dstScope, dstDir); perr != nil {
		return pc.WriteJSON(proto.TErr, perr)
	}
	want := path.Base(rel)
	if req.Name != "" {
		if !SafeName(req.Name) {
			return pc.WriteJSON(proto.TErr, badName())
		}
		want = req.Name
	}
	srcSt, _ := a.src.Stat(scope, rel)
	trashed := ""
	// A copy needs room like an upload does (R0.11: folder copies). Checked
	// before anything is replaced, so a full phone never loses the old file.
	if req.Op == "copy" {
		if src, err := a.src.Stat(scope, rel); err == nil {
			if free, _ := a.cfg.Change.Writer.Free(dstScope); free >= 0 && free < src.Size+UploadMargin {
				return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrNoSpace, Message: "not enough free space on the phone"})
			}
		}
	}
	if dstScope == scope && path.Join(dstDir, want) == rel {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrExists, Message: "source and destination are the same"})
	}
	replace := false
	if old, err := a.src.Stat(dstScope, path.Join(dstDir, want)); err == nil && req.Replace {
		// R0.11 explicit replace; folders are never replaced.
		if old.Dir || srcSt.Dir {
			return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrExists, Message: "a folder has that name"})
		}
		replace = true
	}
	// The new file always lands under a free name first. Only then does the
	// old one go to the trash and the new one take its name, so a failure at
	// any step leaves both files, never neither.
	name, err := a.freeNameAs(dstScope, dstDir, want, srcSt.Dir)
	if err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	w := a.cfg.Change.Writer
	if req.Op == "copy" {
		err = w.Copy(scope, rel, dstScope, dstDir, name)
	} else {
		err = w.Move(scope, rel, dstScope, dstDir, name)
	}
	if err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	if replace {
		t, err := a.toTrash(dstScope, path.Join(dstDir, want))
		if err != nil {
			return reply(proto.OpResult{Name: name}, req.Op) // kept both
		}
		trashed = t
		if err := w.Rename(dstScope, path.Join(dstDir, name), want); err == nil {
			name = want
		}
	}
	return reply(proto.OpResult{Name: name, Trashed: trashed}, req.Op)
}

// hashPart returns the SHA-256 state and size of an existing part file.
func (a *Agent) hashPart(scope, rel string) ([]byte, int64, error) {
	f, st, err := a.src.Open(scope, rel)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return nil, 0, err
	}
	if n != st.Size {
		return nil, 0, errors.New("part changed while reading")
	}
	return h.Sum(nil), n, nil
}

func (a *Agent) put(pc *proto.Conn, req proto.Request, scope, dir string) error {
	if !SafeName(req.Name) {
		return pc.WriteJSON(proto.TErr, badName())
	}
	if inTrash(dir) {
		return pc.WriteJSON(proto.TErr, &proto.Error{Code: proto.ErrProtected})
	}
	if req.Size < 0 || !sha256Re.MatchString(req.SHA256) || !uploadIDRe.MatchString(req.UploadID) {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrUnsupported, Message: "invalid upload"})
	}
	if perr := a.folder(scope, dir); perr != nil {
		return pc.WriteJSON(proto.TErr, perr)
	}
	// A resumed upload can arrive while the phone still handles the cut
	// attempt of the same upload id; let that one finish first.
	release, ok := a.lockUpload(req.UploadID, 20*time.Second)
	if !ok {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrBusy, Message: "the previous attempt is still ending; try again"})
	}
	defer release()
	w := a.cfg.Change.Writer
	part := path.Join(dir, ".arr-upload-"+req.UploadID+".part")
	var offset int64
	if st, err := a.src.Stat(scope, part); err == nil && !st.Dir {
		offset = st.Size
		if offset > req.Size {
			_ = w.Remove(scope, part)
			offset = -1
		}
	} else {
		offset = -1
	}
	if free, _ := w.Free(scope); free >= 0 && free < req.Size-max(offset, 0)+UploadMargin {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrNoSpace,
			Message: fmt.Sprintf("the phone has %d MB free", free>>20)})
	}
	var out WFile
	var err error
	h := sha256.New()
	if offset < 0 {
		offset = 0
		out, err = w.Create(scope, dir, path.Base(part))
	} else {
		// Resume: hash what the phone already holds.
		f, _, oerr := a.src.Open(scope, part)
		if oerr == nil {
			var n int64
			n, err = io.Copy(h, f)
			f.Close()
			if err == nil && n != offset {
				err = errors.New("part changed")
			}
		} else {
			err = oerr
		}
		if err == nil {
			out, err = w.Append(scope, part)
		}
	}
	if err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	preview, _ := a.freeName(scope, dir, req.Name)
	if err := pc.WriteJSON(proto.TResp, proto.PutStart{Offset: offset, Name: preview}); err != nil {
		out.Close()
		return err
	}
	got := offset
	for {
		t, payload, rerr := pc.Read()
		if rerr != nil {
			out.Close() // the part stays for resume
			return rerr
		}
		switch t {
		case proto.TPing:
			if err := pc.Write(proto.TPong, payload); err != nil {
				out.Close()
				return err
			}
			continue
		case proto.TUpData:
			if got+int64(len(payload)) > req.Size {
				out.Close()
				_ = w.Remove(scope, part)
				return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrIntegrity, Message: "more data than announced"})
			}
			if _, err := out.Write(payload); err != nil {
				out.Close()
				return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrNoSpace, Message: "the phone could not store the data"})
			}
			h.Write(payload)
			got += int64(len(payload))
			if perr := a.active(); perr != nil {
				out.Close()
				return perr
			}
			if perr := a.writable(scope); perr != nil {
				out.Close()
				return pc.WriteJSON(proto.TErr, perr)
			}
			continue
		case proto.TUpEnd:
		default:
			out.Close()
			return errors.New("unexpected frame during upload")
		}
		break
	}
	if err := out.Close(); err != nil {
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrNoSpace, Message: "the phone could not store the data"})
	}
	sum := hex.EncodeToString(h.Sum(nil))
	// The part must hold exactly what was hashed (no other writer).
	if st, err := a.src.Stat(scope, part); err != nil || st.Size != got || got != req.Size || sum != req.SHA256 {
		_ = w.Remove(scope, part)
		return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrIntegrity, Message: "the uploaded file did not match; nothing was saved"})
	}
	if perr := a.writable(scope); perr != nil {
		return pc.WriteJSON(proto.TErr, perr) // the part stays hidden; approval ended before saving
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	// The verified part takes a free name first; only then does an old file
	// go to the trash (replace) and the new one take its name, so a failure
	// at any step leaves both files visible, never neither.
	name, trashed, replace := req.Name, "", false
	if req.Replace {
		if st, err := a.src.Stat(scope, path.Join(dir, name)); err == nil {
			if st.Dir {
				return pc.WriteJSON(proto.TErr, proto.Error{Code: proto.ErrExists, Message: "a folder has that name"})
			}
			replace = true
		}
	}
	if name, err = a.freeName(scope, dir, req.Name); err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	if err := w.Rename(scope, part, name); err != nil {
		return pc.WriteJSON(proto.TErr, writeErr(err))
	}
	if replace {
		if t, err := a.toTrash(scope, path.Join(dir, req.Name)); err == nil {
			trashed = t
			if err := w.Rename(scope, path.Join(dir, name), req.Name); err == nil {
				name = req.Name
			}
		}
	}
	a.Stats.BytesReceived.Add(got - offset)
	a.changed("put")
	return pc.WriteJSON(proto.TResp, proto.OpResult{Name: name, Size: got, SHA256: sum, Trashed: trashed})
}

func (a *Agent) space(pc *proto.Conn) error {
	out := proto.Space{Scopes: map[string]proto.ScopeSpace{}}
	ws, _ := a.writeScopes()
	open := map[string]bool{}
	for _, s := range ws {
		open[s] = true
	}
	for _, s := range a.src.Scopes() {
		sp := proto.ScopeSpace{Free: -1, Total: -1, Writable: open[s]}
		if f, ok := a.src.(spacer); ok {
			sp.Free, sp.Total = f.Free(s)
		}
		out.Scopes[s] = sp
	}
	b, _ := json.Marshal(out)
	return pc.Write(proto.TResp, b)
}

// lockUpload serialises handlers of one upload id (R0.11 race fix).
func (a *Agent) lockUpload(id string, wait time.Duration) (func(), bool) {
	deadline := time.Now().Add(wait)
	for {
		a.upMu.Lock()
		if a.uploads == nil {
			a.uploads = map[string]chan struct{}{}
		}
		busy, held := a.uploads[id]
		if !held {
			ch := make(chan struct{})
			a.uploads[id] = ch
			a.upMu.Unlock()
			return func() {
				a.upMu.Lock()
				delete(a.uploads, id)
				a.upMu.Unlock()
				close(ch)
			}, true
		}
		a.upMu.Unlock()
		left := time.Until(deadline)
		if left <= 0 {
			return nil, false
		}
		select {
		case <-busy:
		case <-time.After(left):
		}
	}
}
