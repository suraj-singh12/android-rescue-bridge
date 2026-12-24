// Package udpem is a userspace UDP impairment forwarder for loopback
// transport benchmarks.
//
// Static two-socket design:
//
//	desktop ──► Sd (F1, desktop-facing) ──[d2p impairments]──► Sp (F2) ──► phone
//	desktop ◄── Sd (F1)                 ◄─[p2d impairments]─── Sp (F2) ◄── phone
//
// A packet received on Sd is sent from Sp to the configured phone address; a
// packet received on Sp is sent from Sd to the configured desktop address.
// The desktop therefore reaches the phone only at F1 and the phone reaches
// the desktop only at F2.
//
// Per direction: one-way delay, jitter without reordering, Bernoulli loss,
// Gilbert-Elliott burst loss, a rate limit (serialising link at RateBps with
// a drop-tail queue bounded in milliseconds of line rate), timed blackouts,
// and REBIND (Sd is replaced by a fresh socket on a new port; packets from
// the phone then reach the desktop from the new port, and the desktop must
// send to the new port, as after a NAT rebinding seen by the desktop).
//
// All randomness is seeded (one PCG stream per direction).
package udpem

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/ipv4"
)

// Impair configures one direction.
type Impair struct {
	Delay   time.Duration `json:"delay_ns"`
	Jitter  time.Duration `json:"jitter_ns"` // uniform [0,Jitter) added to Delay, FIFO preserved
	Loss    float64       `json:"loss"`      // Bernoulli drop probability
	GEP     float64       `json:"ge_p"`      // Gilbert-Elliott P(good->bad) per packet (0 = off)
	GER     float64       `json:"ge_r"`      // Gilbert-Elliott P(bad->good) per packet
	GELossB float64       `json:"ge_loss_bad"`
	RateBps int64         `json:"rate_bps"` // 0 = unlimited
	QueueMs float64       `json:"queue_ms"` // drop-tail bound in ms of line rate (default 100)
}

func (im Impair) needsQueue() bool {
	return im.Delay > 0 || im.Jitter > 0 || im.RateBps > 0
}

// Config configures a Forwarder.
type Config struct {
	DesktopListen string // F1: Sd bind address (desktop-facing)
	PhoneListen   string // F2: Sp bind address (phone-facing)
	Desktop       string // desktop's real address (packets from Sp go here via Sd)
	Phone         string // phone's real address
	RebindListen  string // address for the replacement Sd on REBIND (default 127.0.0.1:0)
	D2P, P2D      Impair
	Seed          uint64
	// Overhead is added to each payload for rate accounting (IPv4+UDP = 28).
	Overhead int
	// SockBuf sets SO_RCVBUF/SO_SNDBUF on both sockets (best effort).
	SockBuf int
}

// DirStats counts one direction.
type DirStats struct {
	RxPkts       uint64 `json:"rx_pkts"`
	RxBytes      uint64 `json:"rx_bytes"`
	FwdPkts      uint64 `json:"fwd_pkts"`
	FwdBytes     uint64 `json:"fwd_bytes"`
	DropLoss     uint64 `json:"drop_loss"`
	DropGE       uint64 `json:"drop_ge"`
	DropQueue    uint64 `json:"drop_queue"`
	DropBlackout uint64 `json:"drop_blackout"`
	DropOverflow uint64 `json:"drop_overflow"`
	SendErr      uint64 `json:"send_err"`
	ForeignSrc   uint64 `json:"foreign_src"` // packets whose source was not the configured peer
}

// Event is a timestamped control event.
type Event struct {
	UnixMs float64 `json:"unix_ms"`
	Kind   string  `json:"kind"`
	Detail string  `json:"detail,omitempty"`
}

// Stats is the JSON stats dump.
type Stats struct {
	F1      string   `json:"f1"`
	F1Now   string   `json:"f1_now"`
	F2      string   `json:"f2"`
	D2P     DirStats `json:"d2p"`
	P2D     DirStats `json:"p2d"`
	Events  []Event  `json:"events"`
	Config  Config   `json:"config"`
	Started float64  `json:"started_unix_ms"`
}

type dirCounters struct {
	rxPkts, rxBytes, fwdPkts, fwdBytes                      atomic.Uint64
	dropLoss, dropGE, dropQueue, dropBlackout, dropOverflow atomic.Uint64
	sendErr, foreign                                        atomic.Uint64
}

func (c *dirCounters) snapshot() DirStats {
	return DirStats{
		RxPkts: c.rxPkts.Load(), RxBytes: c.rxBytes.Load(),
		FwdPkts: c.fwdPkts.Load(), FwdBytes: c.fwdBytes.Load(),
		DropLoss: c.dropLoss.Load(), DropGE: c.dropGE.Load(), DropQueue: c.dropQueue.Load(),
		DropBlackout: c.dropBlackout.Load(), DropOverflow: c.dropOverflow.Load(),
		SendErr: c.sendErr.Load(), ForeignSrc: c.foreign.Load(),
	}
}

type pkt struct {
	due  time.Time
	data []byte
}

// dir is one forwarding direction.
type dir struct {
	f        *Forwarder
	mu       sync.Mutex // guards rng/geBad/linkFree/lastDue (two readers overlap briefly after Rebind)
	name     string
	im       Impair
	rng      *rand.Rand
	geBad    bool
	c        dirCounters
	q        chan pkt
	linkFree time.Time
	lastDue  time.Time
	dst      *net.UDPAddr
	src      *net.UDPAddr // expected source (for ForeignSrc counting)
	egress   func() *ipv4.PacketConn
}

// Forwarder is a running impairment forwarder.
type Forwarder struct {
	cfg     Config
	sp      *net.UDPConn
	spB     *ipv4.PacketConn
	mu      sync.Mutex
	sd      *net.UDPConn
	sdB     atomic.Pointer[ipv4.PacketConn]
	d2p     *dir
	p2d     *dir
	boUntil atomic.Int64 // unix nanos; packets dropped while now < boUntil
	boFrom  atomic.Int64
	events  []Event
	evMu    sync.Mutex
	started time.Time
	closed  atomic.Bool
	wg      sync.WaitGroup
	total   atomic.Uint64 // forwarded bytes, both directions (for schedules)
}

func unixMs(t time.Time) float64 { return float64(t.UnixNano()) / 1e6 }

// New binds Sd and Sp and returns a forwarder; call Start to run it.
func New(cfg Config) (*Forwarder, error) {
	if cfg.Overhead == 0 {
		cfg.Overhead = 28
	}
	if cfg.RebindListen == "" {
		cfg.RebindListen = "127.0.0.1:0"
	}
	if cfg.SockBuf == 0 {
		cfg.SockBuf = 8 << 20
	}
	for _, im := range []*Impair{&cfg.D2P, &cfg.P2D} {
		if im.QueueMs == 0 {
			im.QueueMs = 100
		}
		if im.GEP > 0 && im.GELossB == 0 {
			im.GELossB = 1
		}
	}
	desk, err := net.ResolveUDPAddr("udp", cfg.Desktop)
	if err != nil {
		return nil, fmt.Errorf("desktop addr: %w", err)
	}
	phone, err := net.ResolveUDPAddr("udp", cfg.Phone)
	if err != nil {
		return nil, fmt.Errorf("phone addr: %w", err)
	}
	f := &Forwarder{cfg: cfg}
	if f.sd, err = listen(cfg.DesktopListen, cfg.SockBuf); err != nil {
		return nil, err
	}
	if f.sp, err = listen(cfg.PhoneListen, cfg.SockBuf); err != nil {
		f.sd.Close()
		return nil, err
	}
	f.sdB.Store(ipv4.NewPacketConn(f.sd))
	f.spB = ipv4.NewPacketConn(f.sp)
	f.d2p = &dir{f: f, name: "d2p", im: cfg.D2P, rng: rand.New(rand.NewPCG(cfg.Seed, 1)),
		dst: phone, src: desk, egress: func() *ipv4.PacketConn { return f.spB }}
	f.p2d = &dir{f: f, name: "p2d", im: cfg.P2D, rng: rand.New(rand.NewPCG(cfg.Seed, 2)),
		dst: desk, src: phone, egress: func() *ipv4.PacketConn { return f.sdB.Load() }}
	for _, d := range []*dir{f.d2p, f.p2d} {
		if d.im.needsQueue() {
			d.q = make(chan pkt, 1<<18)
		}
	}
	return f, nil
}

func listen(addr string, buf int) (*net.UDPConn, error) {
	a, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp", a)
	if err != nil {
		return nil, err
	}
	_ = c.SetReadBuffer(buf)
	_ = c.SetWriteBuffer(buf)
	return c, nil
}

// F1 is the current desktop-facing address (changes after Rebind).
func (f *Forwarder) F1() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sd.LocalAddr().String()
}

// F2 is the phone-facing address.
func (f *Forwarder) F2() string { return f.sp.LocalAddr().String() }

func (f *Forwarder) event(kind, detail string) {
	f.evMu.Lock()
	f.events = append(f.events, Event{UnixMs: unixMs(time.Now()), Kind: kind, Detail: detail})
	f.evMu.Unlock()
}

// Start runs the forwarding goroutines.
func (f *Forwarder) Start() {
	f.started = time.Now()
	f.event("start", fmt.Sprintf("F1=%s F2=%s", f.F1(), f.F2()))
	f.mu.Lock()
	sd := f.sdB.Load()
	f.mu.Unlock()
	f.wg.Add(2)
	go f.reader(sd, f.d2p)
	go f.reader(f.spB, f.p2d)
	for _, d := range []*dir{f.d2p, f.p2d} {
		if d.q != nil {
			f.wg.Add(1)
			go d.sender()
		}
	}
}

// ForwardedBytes is the total bytes forwarded in both directions.
func (f *Forwarder) ForwardedBytes() uint64 { return f.total.Load() }

// Blackout drops every packet in both directions for d, starting now.
func (f *Forwarder) Blackout(d time.Duration) {
	now := time.Now()
	f.boFrom.Store(now.UnixNano())
	f.boUntil.Store(now.Add(d).UnixNano())
	f.event("blackout_start", d.String())
	time.AfterFunc(d, func() { f.event("blackout_end", d.String()) })
}

// Rebind replaces Sd with a fresh socket and closes the old one.
func (f *Forwarder) Rebind() (string, error) {
	nc, err := listen(f.cfg.RebindListen, f.cfg.SockBuf)
	if err != nil {
		f.event("rebind_error", err.Error())
		return "", err
	}
	f.mu.Lock()
	old := f.sd
	f.sd = nc
	nb := ipv4.NewPacketConn(nc)
	f.sdB.Store(nb)
	f.mu.Unlock()
	f.wg.Add(1)
	go f.reader(nb, f.d2p)
	_ = old.Close()
	f.event("rebind", fmt.Sprintf("%s -> %s", old.LocalAddr(), nc.LocalAddr()))
	return nc.LocalAddr().String(), nil
}

// Close stops the forwarder.
func (f *Forwarder) Close() {
	if f.closed.Swap(true) {
		return
	}
	f.event("stop", "")
	f.mu.Lock()
	_ = f.sd.Close()
	f.mu.Unlock()
	_ = f.sp.Close()
	for _, d := range []*dir{f.d2p, f.p2d} {
		if d.q != nil {
			close(d.q)
		}
	}
	f.wg.Wait()
}

// Stats returns a snapshot.
func (f *Forwarder) Stats() Stats {
	f.evMu.Lock()
	ev := append([]Event(nil), f.events...)
	f.evMu.Unlock()
	return Stats{F1: f.cfg.DesktopListen, F1Now: f.F1(), F2: f.F2(), D2P: f.d2p.c.snapshot(),
		P2D: f.p2d.c.snapshot(), Events: ev, Config: f.cfg, Started: unixMs(f.started)}
}

const batch = 64

func (f *Forwarder) reader(in *ipv4.PacketConn, d *dir) {
	defer f.wg.Done()
	msgs := make([]ipv4.Message, batch)
	for i := range msgs {
		msgs[i].Buffers = [][]byte{make([]byte, 65536)}
	}
	out := make([]ipv4.Message, 0, batch)
	for {
		n, err := in.ReadBatch(msgs, 0)
		if err != nil {
			if errors.Is(err, net.ErrClosed) || f.closed.Load() {
				return
			}
			continue
		}
		now := time.Now()
		out = out[:0]
		for i := 0; i < n; i++ {
			m := &msgs[i]
			data := m.Buffers[0][:m.N]
			d.c.rxPkts.Add(1)
			d.c.rxBytes.Add(uint64(m.N))
			if ua, ok := m.Addr.(*net.UDPAddr); ok && (ua.Port != d.src.Port || !ua.IP.Equal(d.src.IP)) {
				d.c.foreign.Add(1)
			}
			d.mu.Lock()
			ok := d.admit(now, len(data))
			var due time.Time
			if ok && d.q != nil {
				due = d.schedule(now, len(data))
			}
			d.mu.Unlock()
			if !ok {
				continue
			}
			if d.q == nil {
				out = append(out, ipv4.Message{Buffers: [][]byte{data}, Addr: d.dst})
				continue
			}
			if due.IsZero() {
				continue
			}
			cp := make([]byte, len(data))
			copy(cp, data)
			select {
			case d.q <- pkt{due: due, data: cp}:
			default:
				d.c.dropOverflow.Add(1)
			}
		}
		if len(out) > 0 {
			d.write(out)
		}
	}
}

// admit applies blackout and random loss. Called from the single reader of
// this direction (after Rebind there may briefly be two readers on d2p; the
// old one exits on Close of its socket).
func (d *dir) admit(now time.Time, size int) bool {
	f := d.f
	if until := f.boUntil.Load(); until != 0 && now.UnixNano() < until && now.UnixNano() >= f.boFrom.Load() {
		d.c.dropBlackout.Add(1)
		return false
	}
	if d.im.GEP > 0 {
		if d.geBad {
			if d.rng.Float64() < d.im.GER {
				d.geBad = false
			}
		} else if d.rng.Float64() < d.im.GEP {
			d.geBad = true
		}
		if d.geBad && d.rng.Float64() < d.im.GELossB {
			d.c.dropGE.Add(1)
			return false
		}
	}
	if d.im.Loss > 0 && d.rng.Float64() < d.im.Loss {
		d.c.dropLoss.Add(1)
		return false
	}
	return true
}

// schedule returns the delivery time, or zero if the drop-tail queue overflows.
func (d *dir) schedule(now time.Time, size int) time.Time {
	dep := now
	if d.im.RateBps > 0 {
		start := now
		if d.linkFree.After(now) {
			start = d.linkFree
		}
		if start.Sub(now) > time.Duration(d.im.QueueMs*float64(time.Millisecond)) {
			d.c.dropQueue.Add(1)
			return time.Time{}
		}
		tx := time.Duration(float64(size+d.f.cfg.Overhead) * 8 / float64(d.im.RateBps) * 1e9)
		d.linkFree = start.Add(tx)
		dep = d.linkFree
	}
	due := dep.Add(d.im.Delay)
	if d.im.Jitter > 0 {
		due = due.Add(time.Duration(d.rng.Int64N(int64(d.im.Jitter))))
	}
	if due.Before(d.lastDue) {
		due = d.lastDue // no reordering
	}
	d.lastDue = due
	return due
}

func (d *dir) write(out []ipv4.Message) {
	eg := d.egress()
	for len(out) > 0 {
		n, err := eg.WriteBatch(out, 0)
		if err != nil {
			d.c.sendErr.Add(uint64(len(out)))
			return
		}
		for i := 0; i < n; i++ {
			sz := uint64(len(out[i].Buffers[0]))
			d.c.fwdPkts.Add(1)
			d.c.fwdBytes.Add(sz)
			d.f.total.Add(sz)
		}
		out = out[n:]
	}
}

func (d *dir) sender() {
	defer d.f.wg.Done()
	out := make([]ipv4.Message, 0, batch)
	var held *pkt
	for {
		var p pkt
		if held != nil {
			p, held = *held, nil
		} else {
			var ok bool
			p, ok = <-d.q
			if !ok {
				return
			}
		}
		if w := time.Until(p.due); w > 0 {
			time.Sleep(w)
		}
		out = append(out[:0], ipv4.Message{Buffers: [][]byte{p.data}, Addr: d.dst})
		limit := time.Now().Add(50 * time.Microsecond)
	drain:
		for len(out) < batch {
			select {
			case q, ok := <-d.q:
				if !ok {
					break drain
				}
				if q.due.After(limit) {
					held = &q
					break drain
				}
				out = append(out, ipv4.Message{Buffers: [][]byte{q.data}, Addr: d.dst})
			default:
				break drain
			}
		}
		d.write(out)
	}
}
