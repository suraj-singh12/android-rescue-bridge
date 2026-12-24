// Package proto defines the read-only recovery protocol spoken inside the
// end-to-end TLS channel. The operation set is closed: hello, list, get,
// ping. There is deliberately no write, delete, install, shell or ADB op.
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
}

// Request is one operation.
type Request struct {
	Op     string `json:"op"` // "list" | "get" | "ping"
	Scope  string `json:"scope,omitempty"`
	Path   string `json:"path,omitempty"`
	Offset int64  `json:"offset,omitempty"`
	// For resume: the source identity seen on the first attempt.
	ExpectSize  int64 `json:"expect_size,omitempty"`
	ExpectMtime int64 `json:"expect_mtime,omitempty"`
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
	case ErrDenied, ErrRevoked, ErrExpired, ErrBadSecret, ErrScope, ErrNotFound, ErrUnsupported:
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
