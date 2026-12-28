package netsim

// R0.8 dual-stack and port-mapping topologies. IPv6 runs on a separate
// virtual WAN without NAT, as on real carriers and home routers, and each
// endpoint may sit behind a stateful firewall (RFC 6092 style). A dual-stack
// endpoint is a DualNet that routes IPv4 sockets to its IPv4 attachment and
// IPv6 sockets to its IPv6 attachment.
//
// This is a simulation, not evidence about any physical network.

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/pion/logging"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/vnet"
)

// V6 describes an endpoint's IPv6 access.
type V6 string

const (
	V6None     V6 = ""          // no IPv6
	V6Open     V6 = "v6-open"   // global address, no inbound filtering
	V6Firewall V6 = "v6-fw"     // global address, stateful address+port dependent filtering
	V6Blocked  V6 = "v6-udp-no" // IPv6 present but UDP dropped
)

// Topology is an R0.8 cell.
type Topology struct {
	Phone, Desktop     NAT // IPv4 access; "" means no IPv4 (IPv6-only)
	PhoneV6, DesktopV6 V6
	// DesktopPortMap models a home router that granted the Mac a UPnP or
	// PCP port mapping: the Mac's innermost NAT forwards its ports and
	// filters nothing (vnet 1:1 mode). An outer carrier NAT is unchanged.
	DesktopPortMap bool
	Impair         Impair
}

const (
	v6WAN       = "2001:db8::/32"
	phoneV6IP   = "2001:db8:1::10"
	desktopV6IP = "2001:db8:2::20"
	noV4        = NAT("none")
)

// Label names a topology for reports.
func (t Topology) Label() string {
	p, d := string(t.Phone), string(t.Desktop)
	if t.Phone == "" {
		p = "no-ipv4"
	}
	if t.Desktop == "" {
		d = "no-ipv4"
	}
	if t.DesktopPortMap {
		d += "+portmap"
	}
	if t.PhoneV6 != V6None {
		p += "+" + string(t.PhoneV6)
	}
	if t.DesktopV6 != V6None {
		d += "+" + string(t.DesktopV6)
	}
	return p + "/" + d
}

// NewTopology builds an R0.8 cell. PhoneNet and DesktopNet are the
// transport.Net each endpoint should use.
func NewTopology(t Topology) (*Sim, error) {
	lf := logging.NewDefaultLoggerFactory()
	lf.DefaultLogLevel = logging.LogLevelError
	wan, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "0.0.0.0/0", LoggerFactory: lf, QueueSize: 4096})
	if err != nil {
		return nil, err
	}
	s := &Sim{WAN: wan, imp: t.Impair, phoneIP: phoneIP, TURNUser: "sim", TURNPass: "sim-pass"}
	wan.AddChunkFilter(func(c vnet.Chunk) bool {
		if !s.phoneDown.Load() {
			return true
		}
		src, _, _ := net.SplitHostPort(c.SourceAddr().String())
		dst, _, _ := net.SplitHostPort(c.DestinationAddr().String())
		return src != s.phoneIP && dst != s.phoneIP
	})
	if err := s.startTURN(lf); err != nil {
		return nil, err
	}
	var p4, d4 *vnet.Net
	if t.Phone != "" {
		if p4, err = s.attach(wan, t.Phone, phoneIP, "10.1.0.0/24", "100.64.1.0/24", lf); err != nil {
			return nil, err
		}
	}
	if t.Desktop != "" {
		if t.DesktopPortMap {
			d4, err = s.attachMapped(wan, t.Desktop, desktopIP, lf)
		} else {
			d4, err = s.attach(wan, t.Desktop, desktopIP, "10.2.0.0/24", "100.64.2.0/24", lf)
		}
		if err != nil {
			return nil, err
		}
	}
	var p6, d6 *vnet.Net
	if t.PhoneV6 != V6None || t.DesktopV6 != V6None {
		wan6, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: v6WAN, LoggerFactory: lf, QueueSize: 4096})
		if err != nil {
			return nil, err
		}
		fw := newFirewall()
		wan6.AddChunkFilter(func(c vnet.Chunk) bool {
			if s.phoneDown.Load() && (hostOf(c.SourceAddr()) == phoneV6IP || hostOf(c.DestinationAddr()) == phoneV6IP) {
				return false
			}
			return fw.allow(c)
		})
		add := func(ip string, mode V6) (*vnet.Net, error) {
			if mode == V6None {
				return nil, nil
			}
			n, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{ip}})
			if err != nil {
				return nil, err
			}
			fw.set(ip, mode)
			nic, err := s.impaired(n)
			if err != nil {
				return nil, err
			}
			return n, wan6.AddNet(nic)
		}
		if p6, err = add(phoneV6IP, t.PhoneV6); err != nil {
			return nil, err
		}
		if d6, err = add(desktopV6IP, t.DesktopV6); err != nil {
			return nil, err
		}
		if err := wan6.Start(); err != nil {
			return nil, err
		}
		s.closers = append(s.closers, func() { _ = wan6.Stop() })
	}
	if err := wan.Start(); err != nil {
		return nil, err
	}
	s.Phone, s.Desktop = p4, d4
	s.PhoneNet, s.DesktopNet = join(p4, p6), join(d4, d6)
	return s, nil
}

// attachMapped models a Mac whose router honours a port mapping: 1:1 NAT
// on the home router (ports preserved, no inbound filtering). For a double
// NAT Mac, the carrier NAT in front is kept unchanged.
func (s *Sim) attachMapped(wan *vnet.Router, kind NAT, public string, lf logging.LoggerFactory) (*vnet.Net, error) {
	const local = "10.2.0.20"
	n, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{local}})
	if err != nil {
		return nil, err
	}
	nic, err := s.impaired(n)
	if err != nil {
		return nil, err
	}
	one := &vnet.NATType{Mode: vnet.NATModeNAT1To1}
	switch kind {
	case DoubleNAT, DoubleNATSym:
		carrierKind := CGNATEIM
		if kind == DoubleNATSym {
			carrierKind = CGNATSym
		}
		cr, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "100.64.2.0/24", StaticIPs: []string{public}, NATType: natType(carrierKind), LoggerFactory: lf, QueueSize: 4096})
		if err != nil {
			return nil, err
		}
		if err := wan.AddRouter(cr); err != nil {
			return nil, err
		}
		home, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "10.2.0.0/24", StaticIPs: []string{"100.64.2.50/" + local}, NATType: one, LoggerFactory: lf, QueueSize: 4096})
		if err != nil {
			return nil, err
		}
		if err := cr.AddRouter(home); err != nil {
			return nil, err
		}
		s.routers = append(s.routers, cr, home)
		return n, home.AddNet(nic)
	case UDPBlocked:
		return nil, errors.New("port mapping does not apply to a UDP-blocked Mac")
	}
	r, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "10.2.0.0/24", StaticIPs: []string{public + "/" + local}, NATType: one, LoggerFactory: lf, QueueSize: 4096})
	if err != nil {
		return nil, err
	}
	if err := wan.AddRouter(r); err != nil {
		return nil, err
	}
	s.routers = append(s.routers, r)
	return n, r.AddNet(nic)
}

func hostOf(a net.Addr) string {
	h, _, _ := net.SplitHostPort(a.String())
	return h
}

// firewall is a stateful IPv6 filter per protected host: outbound always
// passes and opens a pinhole for the exact remote address and port;
// inbound needs a pinhole. Pinholes expire after two minutes idle.
type firewall struct {
	mu    sync.Mutex
	mode  map[string]V6
	holes map[string]time.Time // "local|remote"
}

func newFirewall() *firewall { return &firewall{mode: map[string]V6{}, holes: map[string]time.Time{}} }

func (f *firewall) set(ip string, m V6) { f.mu.Lock(); f.mode[ip] = m; f.mu.Unlock() }

func (f *firewall) allow(c vnet.Chunk) bool {
	src, dst := c.SourceAddr().String(), c.DestinationAddr().String()
	sh, dh := hostOf(c.SourceAddr()), hostOf(c.DestinationAddr())
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.mode[sh] == V6Blocked || f.mode[dh] == V6Blocked {
		return c.Network() != "udp"
	}
	now := time.Now()
	if _, ok := f.mode[sh]; ok {
		f.holes[src+"|"+dst] = now
	}
	switch f.mode[dh] {
	case V6Firewall:
		t, ok := f.holes[dst+"|"+src]
		return ok && now.Sub(t) < 2*time.Minute
	default:
		return true
	}
}

// HasIPv6 lets the transport enable IPv6 gathering in simulations.
func (d *DualNet) HasIPv6() bool { return d.V6 != nil }

// DualNet presents an IPv4 and an IPv6 attachment as one host.
type DualNet struct {
	V4, V6 *vnet.Net
	once   sync.Once
	ifs    []*transport.Interface
}

func join(v4, v6 *vnet.Net) transport.Net {
	switch {
	case v6 == nil && v4 == nil:
		return nil
	case v6 == nil:
		return v4
	}
	// Always a DualNet when IPv6 exists, so gathering includes UDP6.
	return &DualNet{V4: v4, V6: v6}
}

var errNoFamily = errors.New("dualnet: address family not available")

func (d *DualNet) pick(v6 bool) (*vnet.Net, error) {
	if v6 {
		if d.V6 == nil {
			return nil, errNoFamily
		}
		return d.V6, nil
	}
	if d.V4 == nil {
		return nil, errNoFamily
	}
	return d.V4, nil
}

func isV6(network string, ip net.IP) bool {
	if strings.HasSuffix(network, "6") {
		return true
	}
	if strings.HasSuffix(network, "4") {
		return false
	}
	return ip != nil && ip.To4() == nil && !ip.IsUnspecified()
}

func (d *DualNet) ListenPacket(network, address string) (net.PacketConn, error) {
	h, _, _ := net.SplitHostPort(address)
	n, err := d.pick(isV6(network, net.ParseIP(h)))
	if err != nil {
		return nil, err
	}
	return n.ListenPacket(network, address)
}

func (d *DualNet) ListenUDP(network string, l *net.UDPAddr) (transport.UDPConn, error) {
	var ip net.IP
	if l != nil {
		ip = l.IP
	}
	n, err := d.pick(isV6(network, ip))
	if err != nil {
		return nil, err
	}
	return n.ListenUDP(network, l)
}

func (d *DualNet) ListenTCP(network string, l *net.TCPAddr) (transport.TCPListener, error) {
	return nil, transport.ErrNotSupported
}

func (d *DualNet) Dial(network, address string) (net.Conn, error) {
	h, _, _ := net.SplitHostPort(address)
	n, err := d.pick(isV6(network, net.ParseIP(h)))
	if err != nil {
		return nil, err
	}
	return n.Dial(network, address)
}

func (d *DualNet) DialUDP(network string, l, r *net.UDPAddr) (transport.UDPConn, error) {
	var ip net.IP
	if r != nil {
		ip = r.IP
	}
	n, err := d.pick(isV6(network, ip))
	if err != nil {
		return nil, err
	}
	return n.DialUDP(network, l, r)
}

func (d *DualNet) DialTCP(string, *net.TCPAddr, *net.TCPAddr) (transport.TCPConn, error) {
	return nil, transport.ErrNotSupported
}

func (d *DualNet) ResolveIPAddr(network, address string) (*net.IPAddr, error) {
	n, err := d.pick(isV6(network, net.ParseIP(address)))
	if err != nil {
		return nil, err
	}
	return n.ResolveIPAddr(network, address)
}

func (d *DualNet) ResolveUDPAddr(network, address string) (*net.UDPAddr, error) {
	h, _, _ := net.SplitHostPort(address)
	v6 := isV6(network, net.ParseIP(h))
	if ip := net.ParseIP(h); ip != nil && network == "udp6" && ip.To4() != nil {
		return nil, fmt.Errorf("dualnet: %s is not IPv6", h)
	}
	n, err := d.pick(v6)
	if err != nil {
		return nil, err
	}
	return n.ResolveUDPAddr(network, address)
}

func (d *DualNet) ResolveTCPAddr(network, address string) (*net.TCPAddr, error) {
	return nil, transport.ErrNotSupported
}

// Interfaces merges both attachments: IPv4 lo0 and eth0, IPv6 as eth1.
func (d *DualNet) Interfaces() ([]*transport.Interface, error) {
	var err error
	d.once.Do(func() {
		add := func(n *vnet.Net, rename string, index int, skipLo bool) {
			if n == nil {
				return
			}
			ifs, e := n.Interfaces()
			if e != nil {
				err = e
				return
			}
			for _, i := range ifs {
				if i.Flags&net.FlagLoopback != 0 && skipLo {
					continue
				}
				ni := i.Interface
				if i.Flags&net.FlagLoopback == 0 && rename != "" {
					ni.Name, ni.Index = rename, index
				}
				c := transport.NewInterface(ni)
				addrs, _ := i.Addrs()
				for _, a := range addrs {
					c.AddAddress(a)
				}
				d.ifs = append(d.ifs, c)
			}
		}
		add(d.V4, "", 0, false)
		add(d.V6, "eth1", 3, d.V4 != nil)
	})
	return d.ifs, err
}

func (d *DualNet) InterfaceByIndex(index int) (*transport.Interface, error) {
	ifs, err := d.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		if i.Index == index {
			return i, nil
		}
	}
	return nil, errors.New("dualnet: no such interface")
}

func (d *DualNet) InterfaceByName(name string) (*transport.Interface, error) {
	ifs, err := d.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		if i.Name == name {
			return i, nil
		}
	}
	return nil, errors.New("dualnet: no such interface")
}

func (d *DualNet) CreateDialer(nd *net.Dialer) transport.Dialer {
	if d.V4 != nil {
		return d.V4.CreateDialer(nd)
	}
	return d.V6.CreateDialer(nd)
}

func (d *DualNet) CreateListenConfig(lc *net.ListenConfig) transport.ListenConfig {
	if d.V4 != nil {
		return d.V4.CreateListenConfig(lc)
	}
	return d.V6.CreateListenConfig(lc)
}
