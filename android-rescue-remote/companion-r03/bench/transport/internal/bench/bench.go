// Package bench holds the transfer protocol shared by the Go candidates.
//
// Protocol (same as the iroh bench): the desktop (receiver) opens the stream
// and writes an 8-byte big-endian length L. The phone (sender) writes L bytes
// of ChaCha8 (math/rand/v2, seed from --seed) followed by their SHA-256. The
// receiver hashes what it reads; it stops at L+32 bytes or at the time cap.
package bench

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

const GenChunk = 256 << 10

func UnixMs(t time.Time) float64 { return float64(t.UnixNano()) / 1e6 }

// CPUms returns user+sys CPU of this process in ms.
func CPUms() float64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return float64(ru.Utime.Nano()+ru.Stime.Nano()) / 1e6
}

// VmHWMMiB reads peak RSS of this process.
func VmHWMMiB() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "VmHWM:") {
			var kb float64
			fmt.Sscan(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(l, "VmHWM:"), "kB")), &kb)
			return kb / 1024
		}
	}
	return 0
}

func newRNG(seed uint64) *rand.ChaCha8 {
	var s [32]byte
	binary.LittleEndian.PutUint64(s[:], seed)
	return rand.NewChaCha8(s)
}

// Gap is a pause in received data longer than GapThreshold.
type Gap struct {
	FromMs float64 `json:"from_unix_ms"`
	ToMs   float64 `json:"to_unix_ms"`
}

const GapThreshold = 200 * time.Millisecond

// Result is one process's report (JSON line).
type Result struct {
	Role        string         `json:"role"`
	Cand        string         `json:"candidate"`
	ReadyUnixMs float64        `json:"ready_unix_ms"` // stream usable
	StartUnixMs float64        `json:"transfer_start_unix_ms,omitempty"`
	EndUnixMs   float64        `json:"transfer_end_unix_ms,omitempty"`
	Requested   uint64         `json:"requested_bytes"`
	Bytes       uint64         `json:"bytes"`
	Complete    bool           `json:"complete"`
	Capped      bool           `json:"capped"`
	ShaOK       *bool          `json:"sha_ok"`    // trailer == local hash == regenerated (complete runs)
	PrefixOK    *bool          `json:"prefix_ok"` // received prefix == regenerated prefix (capped runs)
	Error       string         `json:"error,omitempty"`
	ErrorUnixMs float64        `json:"error_unix_ms,omitempty"`
	Gaps        []Gap          `json:"gaps,omitempty"`
	Bins100ms   []uint64       `json:"bins_100ms,omitempty"`
	LastReadMs  float64        `json:"last_read_unix_ms,omitempty"`
	FirstReadMs float64        `json:"first_read_unix_ms,omitempty"`
	CPUmsAtEnd  float64        `json:"cpu_ms_at_end"`
	RSSMiB      float64        `json:"vmhwm_mib"`
	Info        map[string]any `json:"info,omitempty"`
}

func (r *Result) Write(path string) {
	b, _ := json.Marshal(r)
	if path == "" {
		fmt.Println(string(b))
		return
	}
	_ = os.WriteFile(path+".tmp", append(b, '\n'), 0o644)
	_ = os.Rename(path+".tmp", path)
}

// Send runs the phone side on an established stream.
func Send(c io.ReadWriter, seed uint64, r *Result) error {
	var hdr [8]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	size := binary.BigEndian.Uint64(hdr[:])
	r.Requested = size
	r.StartUnixMs = UnixMs(time.Now())
	rng := newRNG(seed)
	h := sha256.New()
	buf := make([]byte, GenChunk)
	left := size
	for left > 0 {
		n := uint64(len(buf))
		if left < n {
			n = left
		}
		_, _ = rng.Read(buf[:n])
		h.Write(buf[:n])
		w, err := c.Write(buf[:n])
		r.Bytes += uint64(w)
		if err != nil {
			return fmt.Errorf("write: %w", err)
		}
		left -= n
	}
	if _, err := c.Write(h.Sum(nil)); err != nil {
		return fmt.Errorf("write trailer: %w", err)
	}
	r.EndUnixMs = UnixMs(time.Now())
	r.Complete = true
	// Wait for the receiver's 1-byte ack (so buffered data is not discarded
	// by closing early).
	var ack [1]byte
	_, _ = io.ReadFull(c, ack[:])
	return nil
}

// Receive runs the desktop side. closer is called when the cap expires to
// unblock a pending Read.
func Receive(c io.ReadWriter, closer func(), size uint64, seed uint64, capDur time.Duration, r *Result) {
	r.Requested = size
	var hdr [8]byte
	binary.BigEndian.PutUint64(hdr[:], size)
	if _, err := c.Write(hdr[:]); err != nil {
		r.Error = "write request: " + err.Error()
		r.ErrorUnixMs = UnixMs(time.Now())
		return
	}
	start := time.Now()
	r.StartUnixMs = UnixMs(start)
	var mu sync.Mutex
	capped := false
	timer := time.AfterFunc(capDur, func() {
		mu.Lock()
		capped = true
		mu.Unlock()
		closer()
	})
	defer timer.Stop()
	h := sha256.New()
	trailer := make([]byte, 0, 32)
	buf := make([]byte, GenChunk)
	var got uint64
	last := time.Time{}
	var rerr error
	for got < size+32 {
		n, err := c.Read(buf)
		if n > 0 {
			now := time.Now()
			if last.IsZero() {
				r.FirstReadMs = UnixMs(now)
			} else if now.Sub(last) > GapThreshold {
				r.Gaps = append(r.Gaps, Gap{FromMs: UnixMs(last), ToMs: UnixMs(now)})
			}
			last = now
			bi := int(now.Sub(start) / (100 * time.Millisecond))
			for len(r.Bins100ms) <= bi {
				r.Bins100ms = append(r.Bins100ms, 0)
			}
			r.Bins100ms[bi] += uint64(n)
			b := buf[:n]
			if got < size {
				k := uint64(n)
				if got+k > size {
					k = size - got
				}
				h.Write(b[:k])
				b = b[k:]
				got += k
			}
			if len(b) > 0 {
				trailer = append(trailer, b...)
				got += uint64(len(b))
			}
		}
		if err != nil {
			rerr = err
			break
		}
	}
	end := time.Now()
	timer.Stop()
	mu.Lock()
	r.Capped = capped
	mu.Unlock()
	r.CPUmsAtEnd = CPUms()
	r.LastReadMs = UnixMs(last)
	r.EndUnixMs = UnixMs(end)
	data := got
	if data > size {
		data = size
	}
	r.Bytes = data
	if got >= size+32 {
		r.Complete = true
		// ack so the sender can exit cleanly
		_, _ = c.Write([]byte{1})
	} else if rerr != nil && !r.Capped {
		r.Error = rerr.Error()
		r.ErrorUnixMs = UnixMs(end)
	}
	local := h.Sum(nil)
	exp := regen(seed, data)
	if r.Complete {
		ok := hex.EncodeToString(trailer[:32]) == hex.EncodeToString(local) && string(exp) == string(local)
		r.ShaOK = &ok
	} else {
		ok := string(exp) == string(local)
		r.PrefixOK = &ok
	}
}

func regen(seed, n uint64) []byte {
	rng := newRNG(seed)
	var h hash.Hash = sha256.New()
	buf := make([]byte, GenChunk)
	for n > 0 {
		k := uint64(len(buf))
		if n < k {
			k = n
		}
		_, _ = rng.Read(buf[:k])
		h.Write(buf[:k])
		n -= k
	}
	return h.Sum(nil)
}

// WriteJSONFile atomically writes v to path.
func WriteJSONFile(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// WaitJSONFile polls for path (2 ms) and decodes it into v.
func WaitJSONFile(path string, v any, timeout time.Duration) error {
	end := time.Now().Add(timeout)
	for {
		b, err := os.ReadFile(path)
		if err == nil {
			return json.Unmarshal(b, v)
		}
		if time.Now().After(end) {
			return fmt.Errorf("timeout waiting for %s", path)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// ListenUDP binds a fixed UDP address with large buffers.
func ListenUDP(addr string) (*net.UDPConn, error) {
	a, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp4", a)
	if err != nil {
		return nil, err
	}
	_ = c.SetReadBuffer(8 << 20)
	_ = c.SetWriteBuffer(8 << 20)
	return c, nil
}

var ErrTimeout = errors.New("timeout")
