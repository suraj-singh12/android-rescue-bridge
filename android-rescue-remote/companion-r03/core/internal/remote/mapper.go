package remote

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"

	"github.com/pion/ice/v4"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/icequic"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/portmap"
)

// Mapper adds router-mapped candidates to the Mac's ICE offers (R0.8).
// It maps only the Mac's own private IPv4 host candidates, through its own
// default gateway, and only while a recovery window is being connected.
type Mapper struct {
	Client PortMapper
	Logf   func(string, ...any)

	mu      sync.Mutex
	granted []string // external candidates added, for receipts
}

// PortMapper is implemented by *portmap.Client (and fakes in simulations).
type PortMapper interface {
	Map(ctx context.Context, proto portmap.Proto, internal netip.AddrPort) (*portmap.Mapping, error)
	Close() error
}

// Augment implements transport.DirectConfig.Augment.
func (m *Mapper) Augment(ctx context.Context, off *icequic.Offer) {
	if m == nil || m.Client == nil {
		return
	}
	var extra []string
	for _, s := range off.Candidates {
		c, err := ice.UnmarshalCandidate(s)
		if err != nil || c.Type() != ice.CandidateTypeHost {
			continue
		}
		ip, err := netip.ParseAddr(c.Address())
		if err != nil || !ip.Is4() || !ip.IsPrivate() {
			continue
		}
		proto := portmap.UDP
		if c.NetworkType().IsTCP() {
			if c.TCPType() != ice.TCPTypePassive {
				continue
			}
			proto = portmap.TCP
		}
		mp, err := m.Client.Map(ctx, proto, netip.AddrPortFrom(ip, uint16(c.Port())))
		if err != nil {
			if m.Logf != nil && !strings.Contains(err.Error(), "no router") {
				m.Logf("portmap: %v", err)
			}
			if errors.Is(err, portmap.ErrNoGateway) || ctx.Err() != nil {
				break
			}
			continue
		}
		if !portmap.Usable(mp.External.Addr()) {
			continue // the router itself is behind carrier NAT
		}
		cand, err := mappedCandidate(c, mp.External)
		if err == nil {
			extra = append(extra, cand)
		}
	}
	if len(extra) > 0 {
		off.Candidates = append(extra, off.Candidates...)
		m.mu.Lock()
		m.granted = append(m.granted, extra...)
		m.mu.Unlock()
	}
}

// Granted reports whether any mapping was used.
func (m *Mapper) Granted() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.granted)
}

// Close removes the mappings.
func (m *Mapper) Close() {
	if m != nil && m.Client != nil {
		_ = m.Client.Close()
	}
}

func mappedCandidate(host ice.Candidate, ext netip.AddrPort) (string, error) {
	if host.NetworkType().IsTCP() {
		c, err := ice.NewCandidateHost(&ice.CandidateHostConfig{Network: "tcp", Address: ext.Addr().String(), Port: int(ext.Port()),
			Component: ice.ComponentRTP, TCPType: ice.TCPTypePassive})
		if err != nil {
			return "", err
		}
		return c.Marshal(), nil
	}
	c, err := ice.NewCandidateServerReflexive(&ice.CandidateServerReflexiveConfig{Network: "udp", Address: ext.Addr().String(),
		Port: int(ext.Port()), Component: ice.ComponentRTP, RelAddr: host.Address(), RelPort: host.Port()})
	if err != nil {
		return "", err
	}
	return c.Marshal(), nil
}

// TCPListener opens the Mac's ICE-TCP listener for one job. The phone
// connects to it only when UDP is blocked and the router forwards it.
func TCPListener() (ice.TCPMux, func(), error) {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{})
	if err != nil {
		return nil, nil, err
	}
	mux := ice.NewTCPMuxDefault(ice.TCPMuxParams{Listener: l, ReadBufferSize: 64})
	return mux, func() { _ = mux.Close(); _ = l.Close() }, nil
}
