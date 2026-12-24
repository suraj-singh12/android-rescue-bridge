// Package netem is a userspace TCP impairment proxy placed in front of the
// relay: added one-way delay, bandwidth limit, hard cuts, blackholes and a
// byte tap. TCP packet loss cannot be emulated in userspace without root;
// loss is exercised on the UDP P2P path inside vnet instead.
package netem

import (
	"bytes"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// Proxy forwards 127.0.0.1:Port to Target with impairments.
type Proxy struct {
	Target string
	ln     net.Listener
	Addr   string

	delay     atomic.Int64 // one-way, ns
	limiter   atomic.Pointer[rate.Limiter]
	refuse    atomic.Bool
	blackhole atomic.Bool

	mu    sync.Mutex
	conns map[net.Conn]struct{}

	tapMu  sync.Mutex
	tap    []byte // first bytes seen client->relay (bounded)
	tapMax int
	Bytes  atomic.Int64
}

// New starts a proxy.
func New(target string) (*Proxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &Proxy{Target: target, ln: ln, Addr: ln.Addr().String(), conns: map[net.Conn]struct{}{}, tapMax: 64 << 20}
	go p.accept()
	return p, nil
}

// SetDelay sets one-way delay per direction.
func (p *Proxy) SetDelay(d time.Duration) { p.delay.Store(int64(d)) }

// SetRate limits each direction to bps bits/s (0 = unlimited).
func (p *Proxy) SetRate(bps int) {
	if bps <= 0 {
		p.limiter.Store(nil)
		return
	}
	p.limiter.Store(rate.NewLimiter(rate.Limit(bps/8), 256<<10))
}

// Cut closes all connections; refuse=true also refuses new ones (outage).
func (p *Proxy) Cut(refuse bool) {
	p.refuse.Store(refuse)
	p.mu.Lock()
	for c := range p.conns {
		_ = c.Close()
	}
	p.mu.Unlock()
}

// Restore accepts connections again.
func (p *Proxy) Restore() { p.refuse.Store(false); p.blackhole.Store(false) }

// Blackhole stops forwarding without closing (silent path death).
func (p *Proxy) Blackhole(on bool) { p.blackhole.Store(on) }

// TapContains reports whether the tapped client->relay bytes contain s.
func (p *Proxy) TapContains(s string) bool {
	p.tapMu.Lock()
	defer p.tapMu.Unlock()
	return bytes.Contains(p.tap, []byte(s))
}

// TapLen returns how many bytes were tapped.
func (p *Proxy) TapLen() int { p.tapMu.Lock(); defer p.tapMu.Unlock(); return len(p.tap) }

// Close stops the proxy.
func (p *Proxy) Close() { _ = p.ln.Close(); p.Cut(true) }

func (p *Proxy) accept() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		if p.refuse.Load() {
			_ = c.Close()
			continue
		}
		go p.handle(c)
	}
}

func (p *Proxy) track(c net.Conn, add bool) {
	p.mu.Lock()
	if add {
		p.conns[c] = struct{}{}
	} else {
		delete(p.conns, c)
	}
	p.mu.Unlock()
}

func (p *Proxy) handle(c net.Conn) {
	u, err := net.Dial("tcp", p.Target)
	if err != nil {
		_ = c.Close()
		return
	}
	p.track(c, true)
	p.track(u, true)
	done := make(chan struct{}, 2)
	go func() { p.pipe(u, c, true); done <- struct{}{} }()
	go func() { p.pipe(c, u, false); done <- struct{}{} }()
	<-done
	_ = c.Close()
	_ = u.Close()
	<-done
	p.track(c, false)
	p.track(u, false)
}

type chunk struct {
	b   []byte
	due time.Time
}

// pipe copies src->dst applying delay (preserving throughput via a queue)
// and the rate limit.
func (p *Proxy) pipe(dst, src net.Conn, upstream bool) {
	q := make(chan chunk, 4096)
	go func() {
		defer close(q)
		buf := make([]byte, 32<<10)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				b := append([]byte(nil), buf[:n]...)
				if upstream {
					p.tapMu.Lock()
					if len(p.tap) < p.tapMax {
						p.tap = append(p.tap, b...)
					}
					p.tapMu.Unlock()
				}
				q <- chunk{b: b, due: time.Now().Add(time.Duration(p.delay.Load()))}
			}
			if err != nil {
				return
			}
		}
	}()
	for ch := range q {
		for p.blackhole.Load() {
			time.Sleep(10 * time.Millisecond)
		}
		if d := time.Until(ch.due); d > 0 {
			time.Sleep(d)
		}
		if l := p.limiter.Load(); l != nil {
			b := ch.b
			for len(b) > 0 {
				n := len(b)
				if n > l.Burst() {
					n = l.Burst()
				}
				r := l.ReserveN(time.Now(), n)
				time.Sleep(r.Delay())
				if _, err := dst.Write(b[:n]); err != nil {
					return
				}
				b = b[n:]
			}
		} else if _, err := dst.Write(ch.b); err != nil {
			return
		}
		p.Bytes.Add(int64(len(ch.b)))
	}
	_ = io.EOF
}
