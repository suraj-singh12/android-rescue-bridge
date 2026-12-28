// Package proto defines the recovery protocol spoken inside the
// end-to-end TLS channel. The operation set is closed.
//
// Recovery (always available in an approved session): hello, list, get,
// space, ping.
//
// File management (R0.10): put, mkdir, rename, copy, move, trash. These
// exist only in a session the phone owner approved for file management,
// only in the folders the owner authorised for changes, and only until
// the approval ends; the phone refuses them otherwise. "trash" moves an
// item into a recoverable folder on the phone; there is no permanent
// delete operation. There is deliberately no shell, install, ADB,
// permission or settings op.
package proto

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

// Frame types.
const (
	THello   byte = 1 // desktop -> phone: Hello
	THelloOK byte = 2 // phone -> desktop: HelloOK
	TReq     byte = 3 // desktop -> phone: Request
	TResp    byte = 4 // phone -> desktop: JSON response (list)
	TData    byte = 5 // phone -> desktop: raw file bytes
	TEnd     byte = 6 // phone -> desktop: End
	TErr     byte = 7 // phone -> desktop: Error
	TPing    byte = 8
	TPong    byte = 9
	TClose   byte = 10 // phone -> desktop: session closing (revoked/expired)
	// R0.10 uploads: desktop -> phone file bytes and the closing hash.
	TUpData byte = 11
	TUpEnd  byte = 12
)

// MaxFrame bounds memory per frame.
const MaxFrame = 1 << 20

// Hello is the desktop's first message.
type Hello struct {
	Version int    `json:"v"`
	Secret  []byte `json:"secret"`
	Name    string `json:"name"`
}

// HelloOK reports approval and the scopes the owner granted.
type HelloOK struct {
	Scopes    []string `json:"scopes"`
	ExpiresAt int64    `json:"expires_at"`
	Approved  bool     `json:"approved"`
	// R0.10: scopes the owner opened for changes in this session, and
	// until when (unix seconds). Empty: read-only recovery.
	Write      []string `json:"write,omitempty"`
	WriteUntil int64    `json:"write_until,omitempty"`
	// R0.11: optional features this phone supports. Older phones send
	// none; computers must not use a feature that is not listed.
	Caps []string `json:"caps,omitempty"`
	// R0.11: "shared" when the scopes are the phone's whole shared
	// storage (the owner approved broad access for this window).
	Storage string `json:"storage,omitempty"`
}

// R0.11 capabilities.
const (
	CapListOffset  = "list_offset"  // list honours Request.Offset over a name-sorted listing
	CapReplaceCopy = "replace_copy" // copy and move honour Request.Replace (old file to the trash)
	CapRestore     = "restore"      // op "restore" puts a trashed item back where it was
)

// Request is one operation.
type Request struct {
	Op     string `json:"op"` // list | get | space | put | mkdir | rename | copy | move | trash
	Scope  string `json:"scope,omitempty"`
	Path   string `json:"path,omitempty"`
	Offset int64  `json:"offset,omitempty"` // get: byte offset; list (CapListOffset): first entry
	// For resume: the source identity seen on the first attempt.
	ExpectSize  int64 `json:"expect_size,omitempty"`
	ExpectMtime int64 `json:"expect_mtime,omitempty"`
	// R0.10 file management. Path names the item (rename, copy, move,
	// trash) or the destination folder (put, mkdir). Name is one plain
	// name component. DstScope/DstPath name the destination folder of a
	// copy or move.
	Name     string `json:"name,omitempty"`
	DstScope string `json:"dst_scope,omitempty"`
	DstPath  string `json:"dst_path,omitempty"`
	// Put: total size and SHA-256 of the file, a resumable upload id and
	// whether an existing file of that name is replaced (the old one is
	// moved to the phone's trash first, never destroyed).
	Size     int64  `json:"size,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	UploadID string `json:"upload_id,omitempty"`
	Replace  bool   `json:"replace,omitempty"`
}

// Write operations (R0.10).
var WriteOps = map[string]bool{"put": true, "mkdir": true, "rename": true, "copy": true, "move": true, "trash": true, "restore": true}

// PutStart answers a put: the byte offset the phone already holds for
// this upload id (resume) and the name it will be saved under.
type PutStart struct {
	Offset int64  `json:"offset"`
	Name   string `json:"name"`
}

// UpEnd closes the data of a put.
type UpEnd struct {
	Size int64 `json:"size"`
}

// OpResult reports a completed change: the final name inside the folder
// (collision-safe) and, for trash, where the item can be restored from.
type OpResult struct {
	Name    string `json:"name"`
	Size    int64  `json:"size,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Trashed string `json:"trashed,omitempty"` // path inside the scope's trash folder
}

// Space is free and total storage behind each scope (-1 unknown).
type Space struct {
	Scopes map[string]ScopeSpace `json:"scopes"`
}

// ScopeSpace is one scope's storage.
type ScopeSpace struct {
	Free     int64 `json:"free"`
	Total    int64 `json:"total"`
	Writable bool  `json:"writable"`
}

// Entry is a directory listing row.
type Entry struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
}

// ListResp is the list result.
type ListResp struct {
	Entries   []Entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

// GetStart precedes data frames of a get.
type GetStart struct {
	Size   int64 `json:"size"`
	Mtime  int64 `json:"mtime"`
	Offset int64 `json:"offset"`
}

// End completes a get with the source-side SHA-256 of the whole file.
type End struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Error codes.
const (
	ErrDenied        = "denied"
	ErrRevoked       = "revoked"
	ErrExpired       = "expired"
	ErrBadSecret     = "bad_secret"
	ErrNotApproved   = "not_approved"
	ErrScope         = "scope"
	ErrNotFound      = "not_found"
	ErrUnsupported   = "unsupported"
	ErrSourceChanged = "source_changed"
	ErrBusy          = "busy"
	ErrInternal      = "internal"
	// R0.10 file management.
	ErrReadOnly  = "read_only" // no approved change session for this scope
	ErrExists    = "exists"    // target name taken and replace not allowed
	ErrBadName   = "bad_name"  // name is not one safe component
	ErrNoSpace   = "no_space"  // not enough free storage on the phone
	ErrIntegrity = "integrity" // uploaded bytes did not match the hash
	ErrProtected = "protected" // the scope root or the trash itself
)

// Error is a protocol error.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// Fatal reports whether retrying the session cannot succeed.
func (e *Error) Fatal() bool {
	switch e.Code {
	case ErrDenied, ErrRevoked, ErrExpired, ErrBadSecret, ErrScope, ErrNotFound, ErrUnsupported,
		ErrReadOnly, ErrExists, ErrBadName, ErrNoSpace, ErrProtected:
		return true
	}
	return false
}

// Conn frames messages over a reliable byte stream. Writes are serialized.
type Conn struct {
	rw  io.ReadWriter
	wmu sync.Mutex
	hdr [5]byte
	buf []byte
}

// NewConn wraps a stream.
func NewConn(rw io.ReadWriter) *Conn { return &Conn{rw: rw, buf: make([]byte, 64*1024)} }

// Write sends one frame.
func (c *Conn) Write(t byte, payload []byte) error {
	if len(payload) > MaxFrame {
		return errors.New("frame too large")
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	var h [5]byte
	binary.BigEndian.PutUint32(h[:4], uint32(len(payload)+1))
	h[4] = t
	if len(payload) < 16*1024 {
		// One write for small frames keeps TLS records compact.
		b := make([]byte, 0, 5+len(payload))
		b = append(append(b, h[:]...), payload...)
		_, err := c.rw.Write(b)
		return err
	}
	if _, err := c.rw.Write(h[:]); err != nil {
		return err
	}
	_, err := c.rw.Write(payload)
	return err
}

// WriteJSON sends a JSON frame.
func (c *Conn) WriteJSON(t byte, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.Write(t, b)
}

// Read returns the next frame. The payload is valid until the next Read.
func (c *Conn) Read() (byte, []byte, error) {
	if _, err := io.ReadFull(c.rw, c.hdr[:]); err != nil {
		return 0, nil, err
	}
	n := int(binary.BigEndian.Uint32(c.hdr[:4]))
	if n < 1 || n > MaxFrame+1 {
		return 0, nil, errors.New("invalid frame length")
	}
	n--
	if cap(c.buf) < n {
		c.buf = make([]byte, n)
	}
	b := c.buf[:n]
	if _, err := io.ReadFull(c.rw, b); err != nil {
		return 0, nil, err
	}
	return c.hdr[4], b, nil
}
