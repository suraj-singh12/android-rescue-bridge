package desktop

// R0.10 file management requests. The phone decides: every change is
// refused unless its owner approved changes for that folder and the
// approval is still running.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
)

// CanWrite reports whether the owner opened scope for changes.
func (c *Client) CanWrite(scope string) bool {
	if c.WriteUntil <= time.Now().Unix() {
		return false
	}
	for _, s := range c.Write {
		if s == scope {
			return true
		}
	}
	return false
}

// Space asks for free and total storage behind each scope.
func (c *Client) Space(ctx context.Context) (proto.Space, error) {
	var sp proto.Space
	if c.pc == nil {
		return sp, errors.New("not connected")
	}
	if err := c.pc.WriteJSON(proto.TReq, proto.Request{Op: "space"}); err != nil {
		return sp, err
	}
	f, err := c.next(ctx, c.cfg.IdleTimeout)
	if err != nil {
		return sp, err
	}
	return sp, json.Unmarshal(f.b, &sp)
}

// Op runs one change (mkdir, rename, copy, move, trash) and returns the
// phone's result.
func (c *Client) Op(ctx context.Context, req proto.Request) (proto.OpResult, error) {
	var res proto.OpResult
	if !proto.WriteOps[req.Op] || req.Op == "put" {
		return res, errors.New("not a change operation")
	}
	if c.pc == nil {
		return res, errors.New("not connected")
	}
	if err := c.pc.WriteJSON(proto.TReq, req); err != nil {
		return res, err
	}
	f, err := c.next(ctx, c.cfg.IdleTimeout*4)
	if err != nil {
		return res, err
	}
	return res, json.Unmarshal(f.b, &res)
}

// NewUploadID returns a random id for a resumable upload.
func NewUploadID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// HashFile returns the SHA-256 and size of a local file.
func HashFile(p string) (string, int64, error) {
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

// Upload sends the local file src into scope/dir as name. The same
// uploadID resumes an interrupted upload from what the phone holds. The
// phone checks the SHA-256 before the file appears under its final,
// collision-safe name (or, with replace, after moving the old file to the
// phone's trash). progress receives bytes the phone holds.
func (c *Client) Upload(ctx context.Context, src, scope, dir, name, uploadID string, replace bool, progress func(int64)) (proto.OpResult, error) {
	var res proto.OpResult
	sum, size, err := HashFile(src)
	if err != nil {
		return res, err
	}
	if c.pc == nil {
		return res, errors.New("not connected")
	}
	f, err := os.Open(src)
	if err != nil {
		return res, err
	}
	defer f.Close()
	if err := c.pc.WriteJSON(proto.TReq, proto.Request{Op: "put", Scope: scope, Path: dir, Name: name, Size: size,
		SHA256: sum, UploadID: uploadID, Replace: replace}); err != nil {
		return res, err
	}
	fr, err := c.next(ctx, c.cfg.IdleTimeout)
	if err != nil {
		return res, err
	}
	var start proto.PutStart
	if err := json.Unmarshal(fr.b, &start); err != nil {
		return res, err
	}
	if start.Offset < 0 || start.Offset > size {
		return res, errors.New("phone reported an invalid resume point")
	}
	if _, err := f.Seek(start.Offset, io.SeekStart); err != nil {
		return res, err
	}
	sent := start.Offset
	if progress != nil {
		progress(sent)
	}
	buf := make([]byte, 256<<10)
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			if err := c.pc.Write(proto.TUpData, buf[:n]); err != nil {
				return res, err
			}
			sent += int64(n)
			if progress != nil {
				progress(sent)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return res, rerr
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		// An early refusal (approval ended, storage full) stops the upload.
		select {
		case fr, ok := <-c.frames:
			if !ok {
				return res, io.ErrUnexpectedEOF
			}
			if fr.err != nil {
				return res, fr.err
			}
		default:
		}
	}
	if err := c.pc.WriteJSON(proto.TUpEnd, proto.UpEnd{Size: sent}); err != nil {
		return res, err
	}
	// The phone re-reads and hashes the whole part before answering.
	fr, err = c.next(ctx, c.cfg.IdleTimeout+time.Duration(size>>20)*time.Second)
	if err != nil {
		return res, err
	}
	return res, json.Unmarshal(fr.b, &res)
}

// SetOnProgress sets the download progress hook. Call it before starting
// downloads or opening lanes (lanes copy the configuration).
func (c *Client) SetOnProgress(f func(scope, rel string, have int64)) { c.cfg.OnProgress = f }

// Has reports whether the phone advertised capability name.
func (c *Client) Has(name string) bool {
	for _, x := range c.Caps {
		if x == name {
			return true
		}
	}
	return false
}

// MaxListPages bounds ListAll (each page holds up to 10,000 entries).
const MaxListPages = 50

// ListAll returns every entry of a folder, paging through big folders when
// the phone supports it. complete is false when entries are missing (an
// older phone cut the listing, or the folder is beyond MaxListPages), so
// callers never treat a partial listing as the whole folder.
func (c *Client) ListAll(ctx context.Context, scope, p string) (ents []proto.Entry, complete bool, err error) {
	var off int64
	for page := 0; page < MaxListPages; page++ {
		ls, err := c.listAt(ctx, scope, p, off)
		if err != nil {
			return ents, false, err
		}
		ents = append(ents, ls.Entries...)
		if !ls.Truncated {
			return ents, true, nil
		}
		if !c.Has(proto.CapListOffset) || len(ls.Entries) == 0 {
			return ents, false, nil
		}
		off += int64(len(ls.Entries))
	}
	return ents, false, nil
}
