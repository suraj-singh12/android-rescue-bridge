// Package portmap asks the Mac's own home router to forward one port to
// the Mac for the duration of a recovery (R0.8). It speaks PCP (RFC 6887),
// NAT-PMP (RFC 6886) and UPnP IGD (WANIPConnection / WANPPPConnection),
// using the standard library only.
//
// A mapping only makes the Mac's ICE socket reachable; every packet still
// needs the ICE credentials from the sealed mailbox and then pinned TLS
// 1.3. Mappings are short-lived, removed when the job ends, and never
// requested on the phone.
package portmap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Proto is the mapped transport.
type Proto string

const (
	UDP Proto = "UDP"
	TCP Proto = "TCP"
)

// Mapping is one granted forward.
type Mapping struct {
	Proto    Proto
	Internal netip.AddrPort
	External netip.AddrPort
	Method   string // pcp | nat-pmp | upnp
	Lifetime time.Duration
	nonce    [12]byte
	upnp     *igd
}

// ErrNoGateway means no supported router answered.
var ErrNoGateway = errors.New("portmap: no router offered PCP, NAT-PMP or UPnP")

// Client discovers the router once and keeps the granted mappings so they
// can be removed. It is safe for concurrent use.
type Client struct {
	// Gateway overrides discovery (tests); zero uses the default route.
	Gateway netip.Addr
	// SSDP overrides the UPnP discovery address (tests).
	SSDP string
	// PMPPort overrides the PCP and NAT-PMP server port 5351 (tests).
	PMPPort uint16
	// Lifetime of each mapping (default one hour).
	Lifetime time.Duration
	// Max mappings kept at once; the oldest is removed first (default 8).
	Max         int
	Description string
	Logf        func(string, ...any)

	mu       sync.Mutex
	method   string // first working method, cached
	maps     []*Mapping
	igdCache *igd
	failed   time.Time
}

func (c *Client) logf(f string, a ...any) {
	if c.Logf != nil {
		c.Logf(f, a...)
	}
}

func (c *Client) gateway() (netip.AddrPort, error) {
	port := c.PMPPort
	if port == 0 {
		port = pmpPort
	}
	if c.Gateway.IsValid() {
		return netip.AddrPortFrom(c.Gateway, port), nil
	}
	gw, err := DefaultGateway()
	return netip.AddrPortFrom(gw, port), err
}

// Usable reports whether an external address can help a remote peer: it
// must be a public unicast address, not private, shared CGNAT space
// (100.64.0.0/10), loopback or link-local.
func Usable(a netip.Addr) bool {
	if !a.IsValid() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast() {
		return false
	}
	if a.Is4() {
		b := a.As4()
		if b[0] == 100 && b[1]&0xc0 == 64 {
			return false
		}
	}
	return true
}

// Map requests a forward of internal (a local IPv4 address and port) and
// returns the external address. With a known working method it asks
// once. Otherwise it probes PCP (falling back to NAT-PMP when the router
// answers "unsupported version") and UPnP in parallel, keeping the first
// grant; discovery without any router costs about 2.5 s. After a complete
// failure it does not probe again for five minutes.
func (c *Client) Map(ctx context.Context, proto Proto, internal netip.AddrPort) (*Mapping, error) {
	c.mu.Lock()
	if !c.failed.IsZero() && time.Since(c.failed) < 5*time.Minute {
		c.mu.Unlock()
		return nil, ErrNoGateway
	}
	method := c.method
	c.mu.Unlock()
	life := c.Lifetime
	if life <= 0 {
		life = time.Hour
	}
	gw, gerr := c.gateway()
	run := func(ctx context.Context, m string) (*Mapping, error) {
		switch m {
		case "pcp":
			if gerr != nil {
				return nil, gerr
			}
			mp, err := pcpMap(ctx, gw, proto, internal, life, 2)
			if errors.Is(err, errPCPUnsupported) {
				mp, err = natpmpMap(ctx, gw, proto, internal, life)
				if err == nil {
					mp.Method = "nat-pmp"
				}
				return mp, err
			}
			if err == nil {
				mp.Method = "pcp"
			}
			return mp, err
		case "nat-pmp":
			if gerr != nil {
				return nil, gerr
			}
			mp, err := natpmpMap(ctx, gw, proto, internal, life)
			if err == nil {
				mp.Method = "nat-pmp"
			}
			return mp, err
		default:
			mp, err := c.upnpMap(ctx, proto, internal, life)
			if err == nil {
				mp.Method = "upnp"
			}
			return mp, err
		}
	}
	if method != "" {
		if mp, err := run(ctx, method); err == nil {
			c.keep(mp)
			return mp, nil
		}
	}
	type res struct {
		m   *Mapping
		err error
	}
	pctx, cancel := context.WithCancel(ctx)
	ch := make(chan res, 2)
	go func() { m, err := run(pctx, "pcp"); ch <- res{m, err} }()
	go func() { m, err := run(pctx, "upnp"); ch <- res{m, err} }()
	var errs []error
	var won *Mapping
	left := 2
	for left > 0 && won == nil {
		r := <-ch
		left--
		if r.err != nil {
			errs = append(errs, r.err)
		} else {
			won = r.m
		}
	}
	cancel()
	if left > 0 {
		go func() {
			if r := <-ch; r.err == nil {
				_ = c.remove(context.Background(), r.m) // a second grant is not needed
			}
		}()
	}
	if won != nil {
		c.keep(won)
		c.logf("portmap: %s %s %s -> %s", won.Method, proto, internal, won.External)
		return won, nil
	}
	c.mu.Lock()
	c.failed = time.Now()
	c.mu.Unlock()
	return nil, fmt.Errorf("%w (%v)", ErrNoGateway, errors.Join(errs...))
}

func (c *Client) keep(m *Mapping) {
	c.mu.Lock()
	c.method = m.Method
	c.maps = append(c.maps, m)
	max := c.Max
	if max <= 0 {
		max = 8
	}
	var drop []*Mapping
	for len(c.maps) > max {
		drop = append(drop, c.maps[0])
		c.maps = c.maps[1:]
	}
	c.mu.Unlock()
	for _, d := range drop {
		c.remove(context.Background(), d)
	}
}

// Mappings returns the active mappings.
func (c *Client) Mappings() []Mapping {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Mapping, 0, len(c.maps))
	for _, m := range c.maps {
		out = append(out, *m)
	}
	return out
}

// Close removes every mapping this client created.
func (c *Client) Close() error {
	c.mu.Lock()
	maps := c.maps
	c.maps = nil
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var errs []error
	for _, m := range maps {
		if err := c.remove(ctx, m); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (c *Client) remove(ctx context.Context, m *Mapping) error {
	gw, err := c.gateway()
	switch m.Method {
	case "pcp":
		if err != nil {
			return err
		}
		_, err = pcpRequest(ctx, gw, m.Proto, m.Internal, 0, m.nonce)
		return err
	case "nat-pmp":
		if err != nil {
			return err
		}
		_, err = natpmpRequest(ctx, gw, m.Proto, m.Internal, 0)
		return err
	case "upnp":
		if m.upnp == nil {
			return nil
		}
		return m.upnp.delete(ctx, m.Proto, m.External.Port())
	}
	return nil
}

// LocalIPFor returns the local address used to reach the gateway.
func LocalIPFor(gw netip.Addr) (netip.Addr, error) {
	c, err := net.Dial("udp", netip.AddrPortFrom(gw, 9).String())
	if err != nil {
		return netip.Addr{}, err
	}
	defer c.Close()
	ap, err := netip.ParseAddrPort(c.LocalAddr().String())
	if err != nil {
		return netip.Addr{}, err
	}
	return ap.Addr().Unmap(), nil
}

// exchange sends req to addr over UDP with RFC 6886 style retries
// (250 ms doubling, at most four tries) and returns the first reply that
// passes accept.
func exchange(ctx context.Context, addr netip.AddrPort, req []byte, accept func([]byte) bool) ([]byte, error) {
	return exchangeN(ctx, addr, req, accept, 4)
}

func exchangeN(ctx context.Context, addr netip.AddrPort, req []byte, accept func([]byte) bool, tries int) ([]byte, error) {
	conn, err := net.ListenUDP("udp", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	to := net.UDPAddrFromAddrPort(addr)
	wait := 250 * time.Millisecond
	buf := make([]byte, 1100)
	for i := 0; i < tries; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, err := conn.WriteToUDP(req, to); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(wait)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		_ = conn.SetReadDeadline(deadline)
		for {
			n, from, err := conn.ReadFromUDPAddrPort(buf)
			if err != nil {
				break
			}
			if from.Addr().Unmap() != addr.Addr().Unmap() || from.Port() != addr.Port() {
				continue // only the router may answer
			}
			if accept(buf[:n]) {
				return append([]byte(nil), buf[:n]...), nil
			}
		}
		wait *= 2
	}
	return nil, errors.New("no answer")
}
