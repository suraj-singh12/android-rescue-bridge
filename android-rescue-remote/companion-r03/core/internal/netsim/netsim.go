// Package netsim builds virtual Internet topologies with Pion vnet:
// NAT/CGNAT behaviours per RFC 4787, UDP-blocking firewalls, latency,
// loss, bandwidth limits, blackouts and network changes. A STUN/TURN
// server (pion/turn) runs on the virtual WAN.
//
// Only the UDP P2P path runs inside vnet. The relay path (WebSocket over
// TCP to workerd) uses the host loopback; a UDP-blocked side therefore
// still reaches the relay, modelling a firewall that allows TCP/443 only.
//
// This is a simulation. It is not evidence about any physical network.
package netsim

import (
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/pion/logging"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/vnet"
	"github.com/pion/turn/v5"
)

// NAT is a named network-attachment model.
type NAT string

// Models. Mapping/filtering use RFC 4787 terms: EIM/ADM/APDM, EIF/ADF/APDF.
const (
	Open           NAT = "open"            // public address, no NAT (e.g. IPv6-like reachability)
	FullCone       NAT = "full-cone"       // EIM + EIF
	RestrictedCone NAT = "restricted-cone" // EIM + ADF
	PortRestricted NAT = "port-restricted" // EIM + APDF (most home routers)
	Symmetric      NAT = "symmetric"       // APDM + APDF (some enterprise/carrier NATs)
	CGNATEIM       NAT = "cgnat-eim"       // device directly behind carrier NAT, EIM + APDF (RFC 6888 compliant)
	CGNATSym       NAT = "cgnat-symmetric" // device directly behind carrier NAT, APDM + APDF
	DoubleNAT      NAT = "double-nat"      // home port-restricted router behind carrier EIM NAT
	DoubleNATSym   NAT = "double-nat-sym"  // home port-restricted router behind carrier symmetric NAT
	UDPBlocked     NAT = "udp-blocked"     // port-restricted NAT and a firewall dropping all UDP
)

// AllPhone and AllDesktop are the default qualification axes.
var (
	AllPhone   = []NAT{Open, FullCone, PortRestricted, Symmetric, CGNATEIM, CGNATSym, DoubleNATSym, UDPBlocked}
	AllDesktop = []NAT{Open, PortRestricted, Symmetric, DoubleNAT, UDPBlocked}
)

func natType(k NAT) *vnet.NATType {
	m := func(mb, fb vnet.EndpointDependencyType) *vnet.NATType {
		return &vnet.NATType{MappingBehavior: mb, FilteringBehavior: fb, MappingLifeTime: 120 * time.Second}
	}
	switch k {
	case FullCone:
		return m(vnet.EndpointIndependent, vnet.EndpointIndependent)
	case RestrictedCone:
		return m(vnet.EndpointIndependent, vnet.EndpointAddrDependent)
	case PortRestricted, UDPBlocked, CGNATEIM, DoubleNAT, DoubleNATSym:
		return m(vnet.EndpointIndependent, vnet.EndpointAddrPortDependent)
	case Symmetric, CGNATSym:
		return m(vnet.EndpointAddrPortDependent, vnet.EndpointAddrPortDependent)
	}
	return nil
}

// Impair describes symmetric link impairment applied at both endpoints'
// inbound interfaces (so each direction is impaired once).
type Impair struct {
	OneWayDelay time.Duration
	LossPct     int
	RateBps     int // bits per second, 0 = unlimited
}

// Sim is one virtual Internet with a phone and a desktop attachment.
type Sim struct {
	WAN       *vnet.Router
	Phone     *vnet.Net
	Desktop   *vnet.Net
	// PhoneNet and DesktopNet are what endpoints should use: the IPv4
	// attachment, or a DualNet when the topology has IPv6 (R0.8).
	PhoneNet   transport.Net
	DesktopNet transport.Net
	STUNURL   string
	TURNURL   string
	TURNUser  string
	TURNPass  string
	turn      *turn.Server
	phoneIP   string
	phoneDown atomic.Bool
	closers   []func()
	routers   []*vnet.Router
	imp       Impair
	moves     int
}

const (
	stunIP    = "203.0.113.3"
	phoneIP   = "198.51.100.10"
	desktopIP = "192.0.2.20"
	realm     = "arr.sim"
)

// New builds a topology.
func New(phone, desktop NAT, imp Impair) (*Sim, error) {
	lf := logging.NewDefaultLoggerFactory()
	lf.DefaultLogLevel = logging.LogLevelError
	wan, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "0.0.0.0/0", LoggerFactory: lf, QueueSize: 4096})
	if err != nil {
		return nil, err
	}
	s := &Sim{WAN: wan, imp: imp, phoneIP: phoneIP, TURNUser: "sim", TURNPass: "sim-pass"}
	// Blackout switch for the phone's public address (link loss).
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
	if s.Phone, err = s.attach(wan, phone, phoneIP, "10.1.0.0/24", "100.64.1.0/24", lf); err != nil {
		return nil, err
	}
	if s.Desktop, err = s.attach(wan, desktop, desktopIP, "10.2.0.0/24", "100.64.2.0/24", lf); err != nil {
		return nil, err
	}
	if err := wan.Start(); err != nil {
		return nil, err
	}
	s.PhoneNet, s.DesktopNet = s.Phone, s.Desktop
	return s, nil
}

func (s *Sim) startTURN(lf logging.LoggerFactory) error {
	tn, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{stunIP}})
	if err != nil {
		return err
	}
	if err := s.WAN.AddNet(tn); err != nil {
		return err
	}
	pc, err := tn.ListenPacket("udp4", stunIP+":3478")
	if err != nil {
		return err
	}
	key := turn.GenerateAuthKey(s.TURNUser, realm, s.TURNPass)
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm:         realm,
		LoggerFactory: lf,
		AuthHandler: func(ra *turn.RequestAttributes) (string, []byte, bool) {
			if ra.Username == s.TURNUser {
				return ra.Username, key, true
			}
			return "", nil, false
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn:            pc,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{RelayAddress: net.ParseIP(stunIP), Address: stunIP, Net: tn},
		}},
	})
	if err != nil {
		return err
	}
	s.turn = srv
	s.STUNURL = "stun:" + stunIP + ":3478"
	s.TURNURL = "turn:" + stunIP + ":3478?transport=udp"
	s.closers = append(s.closers, func() { _ = srv.Close() })
	return nil
}

func (s *Sim) impaired(n *vnet.Net) (vnet.NIC, error) {
	var nic vnet.NIC = n
	if s.imp.RateBps > 0 {
		q, err := vnet.NewQueue(nic, vnet.NewTBFQueue(s.imp.RateBps, 64*1024, 256*1024))
		if err != nil {
			return nil, err
		}
		s.closers = append(s.closers, func() { _ = q.Close() })
		nic = q
	}
	if s.imp.OneWayDelay > 0 {
		d, err := vnet.NewDelayFilter(nic, vnet.WithDelay(s.imp.OneWayDelay))
		if err != nil {
			return nil, err
		}
		s.closers = append(s.closers, func() { _ = d.Close() })
		nic = d
	}
	if s.imp.LossPct > 0 {
		l, err := vnet.NewLossFilter(nic, s.imp.LossPct)
		if err != nil {
			return nil, err
		}
		nic = l
	}
	return nic, nil
}

// attach builds the access network for one endpoint.
func (s *Sim) attach(wan *vnet.Router, kind NAT, public, lan, carrier string, lf logging.LoggerFactory) (*vnet.Net, error) {
	n, err := vnet.NewNet(&vnet.NetConfig{})
	if kind == Open {
		n, err = vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{public}})
	}
	if err != nil {
		return nil, err
	}
	nic, err := s.impaired(n)
	if err != nil {
		return nil, err
	}
	switch kind {
	case Open:
		return n, wan.AddNet(nic)
	case FullCone, RestrictedCone, PortRestricted, Symmetric, UDPBlocked, CGNATEIM, CGNATSym:
		cidr := lan
		if kind == CGNATEIM || kind == CGNATSym {
			cidr = carrier
		}
		r, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: cidr, StaticIPs: []string{public}, NATType: natType(kind), LoggerFactory: lf, QueueSize: 4096})
		if err != nil {
			return nil, err
		}
		if kind == UDPBlocked {
			r.AddChunkFilter(func(c vnet.Chunk) bool { return c.Network() != "udp" })
		}
		if err := wan.AddRouter(r); err != nil {
			return nil, err
		}
		s.routers = append(s.routers, r)
		return n, r.AddNet(nic)
	case DoubleNAT, DoubleNATSym:
		carrierKind := CGNATEIM
		if kind == DoubleNATSym {
			carrierKind = CGNATSym
		}
		cr, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: carrier, StaticIPs: []string{public}, NATType: natType(carrierKind), LoggerFactory: lf, QueueSize: 4096})
		if err != nil {
			return nil, err
		}
		if err := wan.AddRouter(cr); err != nil {
			return nil, err
		}
		home, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: lan, NATType: natType(PortRestricted), LoggerFactory: lf, QueueSize: 4096})
		if err != nil {
			return nil, err
		}
		if err := cr.AddRouter(home); err != nil {
			return nil, err
		}
		s.routers = append(s.routers, cr, home)
		return n, home.AddNet(nic)
	}
	return nil, fmt.Errorf("unknown NAT model %q", kind)
}

// SetPhoneLink simulates loss (false) or restoration (true) of the phone's
// connectivity at the WAN edge.
func (s *Sim) SetPhoneLink(up bool) { s.phoneDown.Store(!up) }

// MovePhone attaches a new phone interface on a different access network
// (for example Wi-Fi to mobile data). The old attachment is cut.
func (s *Sim) MovePhone(kind NAT) (*vnet.Net, error) {
	s.moves++
	s.SetPhoneLink(false)
	lf := logging.NewDefaultLoggerFactory()
	lf.DefaultLogLevel = logging.LogLevelError
	newPublic := fmt.Sprintf("198.51.100.%d", 50+s.moves)
	n, err := s.attach(s.WAN, kind, newPublic, fmt.Sprintf("10.%d.0.0/24", 10+s.moves), fmt.Sprintf("100.64.%d.0/24", 10+s.moves), lf)
	if err != nil {
		return nil, err
	}
	// Routers added after Start must be started explicitly.
	for _, r := range s.routers {
		_ = r.Start()
	}
	s.Phone = n
	if d, ok := s.PhoneNet.(*DualNet); ok {
		s.PhoneNet = &DualNet{V4: n, V6: d.V6}
	} else {
		s.PhoneNet = n
	}
	return n, nil
}

// Close stops the simulation.
func (s *Sim) Close() {
	for _, c := range s.closers {
		c()
	}
	_ = s.WAN.Stop()
}
