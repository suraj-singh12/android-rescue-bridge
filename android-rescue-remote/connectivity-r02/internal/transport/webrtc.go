// Package transport provides the two candidate paths between phone and
// desktop: a direct WebRTC data channel (Pion) and the opaque relay room.
// Both yield a net.Conn; end-to-end security is layered above (package
// secure), so the path never needs to be trusted.
package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/pion/datachannel"
	"github.com/pion/ice/v4"
	tpt "github.com/pion/transport/v5"
	"github.com/pion/webrtc/v4"
)

// WebRTCConfig configures the P2P path.
type WebRTCConfig struct {
	ICEServers      []webrtc.ICEServer
	RelayOnly       bool     // force TURN (for comparison runs)
	Net             tpt.Net  // nil: OS network; vnet in simulations
	Interfaces      []string // optional interface allow-list
	IncludeLoopback bool
	GatherTimeout   time.Duration
	ConnectTimeout  time.Duration
	Disconnected    time.Duration
	Failed          time.Duration
	// Trickle=false sends one complete SDP after gathering (bounded by
	// GatherTimeout). Late or missing candidates were a known R0.1-class
	// defect; complete-SDP exchange removes that failure mode.
}

func (c *WebRTCConfig) defaults() {
	if c.GatherTimeout <= 0 {
		c.GatherTimeout = 3 * time.Second
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = 10 * time.Second
	}
	if c.Disconnected <= 0 {
		c.Disconnected = 3 * time.Second
	}
	if c.Failed <= 0 {
		c.Failed = 6 * time.Second
	}
}

func (c *WebRTCConfig) api() *webrtc.API {
	se := webrtc.SettingEngine{}
	se.DetachDataChannels()
	se.SetICETimeouts(c.Disconnected, c.Failed, time.Second)
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	// Defaults (1 MiB receive window, 60 s RTO cap) limit throughput on
	// long-RTT paths and recover slowly after short outages.
	se.SetSCTPMaxReceiveBufferSize(SCTPReceiveBuffer)
	se.SetSCTPRTOMax(3 * time.Second)
	if c.Net != nil {
		se.SetNet(c.Net)
	}
	if c.IncludeLoopback {
		se.SetIncludeLoopbackCandidate(true)
	}
	if len(c.Interfaces) > 0 {
		allow := map[string]bool{}
		for _, i := range c.Interfaces {
			allow[i] = true
		}
		se.SetInterfaceFilter(func(name string) bool { return allow[name] })
	}
	return webrtc.NewAPI(webrtc.WithSettingEngine(se))
}

func (c *WebRTCConfig) pcConfig() webrtc.Configuration {
	cfg := webrtc.Configuration{ICEServers: c.ICEServers}
	if c.RelayOnly {
		cfg.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	return cfg
}

// SCTPReceiveBuffer is the data-channel receive window (bytes).
var SCTPReceiveBuffer uint32 = 8 << 20

// ErrICEFailed means ICE found no working candidate pair.
var ErrICEFailed = errors.New("ICE failed: no working candidate pair")

func gather(ctx context.Context, pc *webrtc.PeerConnection, timeout time.Duration) {
	done := webrtc.GatheringCompletePromise(pc)
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	case <-ctx.Done():
	}
}

// waitOpen waits for the data channel to open or ICE to fail.
func waitOpen(ctx context.Context, pc *webrtc.PeerConnection, opened <-chan *webrtc.DataChannel, timeout time.Duration) (*webrtc.DataChannel, error) {
	failed := make(chan struct{})
	var once sync.Once
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			once.Do(func() { close(failed) })
		}
	})
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case dc := <-opened:
		return dc, nil
	case <-failed:
		return nil, ErrICEFailed
	case <-t.C:
		return nil, fmt.Errorf("%w (timeout %s)", ErrICEFailed, timeout)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SelectedPair returns "local-type/remote-type" of the nominated pair.
func SelectedPair(pc *webrtc.PeerConnection) string {
	sctp := pc.SCTP()
	if sctp == nil || sctp.Transport() == nil || sctp.Transport().ICETransport() == nil {
		return "unknown"
	}
	p, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || p == nil {
		return "unknown"
	}
	return p.Local.Typ.String() + "/" + p.Remote.Typ.String()
}

// DialWebRTC is the desktop (offerer) side.
func DialWebRTC(ctx context.Context, cfg WebRTCConfig, sig Signaler, id string) (net.Conn, string, error) {
	cfg.defaults()
	pc, err := cfg.api().NewPeerConnection(cfg.pcConfig())
	if err != nil {
		return nil, "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = pc.Close()
		}
	}()
	dc, err := pc.CreateDataChannel("arr", nil) // reliable, ordered
	if err != nil {
		return nil, "", err
	}
	opened := make(chan *webrtc.DataChannel, 1)
	dc.OnOpen(func() { opened <- dc })
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, "", err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		return nil, "", err
	}
	gather(ctx, pc, cfg.GatherTimeout)
	if err := sig.Send(ctx, SigMsg{T: "offer", ID: id, SDP: pc.LocalDescription().SDP}); err != nil {
		return nil, "", fmt.Errorf("signaling: %w", err)
	}
	actx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	for {
		m, err := sig.Recv(actx)
		if err != nil {
			return nil, "", fmt.Errorf("signaling: %w", err)
		}
		if m.T == "answer" && m.ID == id {
			if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.SDP}); err != nil {
				return nil, "", err
			}
			break
		}
	}
	d, err := waitOpen(actx, pc, opened, cfg.ConnectTimeout)
	if err != nil {
		return nil, "", err
	}
	conn, err := newDCConn(pc, d)
	if err != nil {
		return nil, "", err
	}
	ok = true
	return conn, SelectedPair(pc), nil
}

// AnswerWebRTC is the phone (answerer) side for one offer.
func AnswerWebRTC(ctx context.Context, cfg WebRTCConfig, offer SigMsg, sig Signaler) (net.Conn, string, error) {
	cfg.defaults()
	pc, err := cfg.api().NewPeerConnection(cfg.pcConfig())
	if err != nil {
		return nil, "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = pc.Close()
		}
	}()
	opened := make(chan *webrtc.DataChannel, 1)
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnOpen(func() { opened <- dc })
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		return nil, "", err
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		return nil, "", err
	}
	if err := pc.SetLocalDescription(ans); err != nil {
		return nil, "", err
	}
	gather(ctx, pc, cfg.GatherTimeout)
	if err := sig.Send(ctx, SigMsg{T: "answer", ID: offer.ID, SDP: pc.LocalDescription().SDP}); err != nil {
		return nil, "", err
	}
	d, err := waitOpen(ctx, pc, opened, cfg.ConnectTimeout)
	if err != nil {
		return nil, "", err
	}
	conn, err := newDCConn(pc, d)
	if err != nil {
		return nil, "", err
	}
	ok = true
	return conn, SelectedPair(pc), nil
}

// dcConn adapts a detached, message-oriented data channel to a stream
// with sender-side flow control on bufferedAmount.
type dcConn struct {
	pc   *webrtc.PeerConnection
	dc   *webrtc.DataChannel
	rwc  datachannel.ReadWriteCloser
	rbuf []byte
	left []byte
	low  chan struct{}
	done chan struct{}
	once sync.Once
}

const (
	dcChunk = 32 << 10
	dcHigh  = 4 << 20
	dcLow   = 1 << 20
)

func newDCConn(pc *webrtc.PeerConnection, dc *webrtc.DataChannel) (*dcConn, error) {
	rwc, err := dc.Detach()
	if err != nil {
		return nil, err
	}
	c := &dcConn{pc: pc, dc: dc, rwc: rwc, rbuf: make([]byte, 64<<10), low: make(chan struct{}, 1), done: make(chan struct{})}
	dc.SetBufferedAmountLowThreshold(dcLow)
	dc.OnBufferedAmountLow(func() {
		select {
		case c.low <- struct{}{}:
		default:
		}
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			_ = c.Close()
		}
	})
	return c, nil
}

func (c *dcConn) Read(p []byte) (int, error) {
	if len(c.left) == 0 {
		n, err := c.rwc.Read(c.rbuf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, io.EOF
			}
			return 0, err
		}
		c.left = c.rbuf[:n]
	}
	n := copy(p, c.left)
	c.left = c.left[n:]
	return n, nil
}

func (c *dcConn) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		for c.dc.BufferedAmount() > dcHigh {
			select {
			case <-c.low:
			case <-c.done:
				return total, net.ErrClosed
			case <-time.After(50 * time.Millisecond):
			}
		}
		n := len(p)
		if n > dcChunk {
			n = dcChunk
		}
		w, err := c.rwc.Write(p[:n])
		total += w
		if err != nil {
			return total, err
		}
		p = p[n:]
	}
	return total, nil
}

func (c *dcConn) Close() error {
	c.once.Do(func() {
		close(c.done)
		_ = c.rwc.Close()
		go c.pc.Close()
	})
	return nil
}

type dcAddr string

func (a dcAddr) Network() string { return "webrtc" }
func (a dcAddr) String() string  { return string(a) }

func (c *dcConn) LocalAddr() net.Addr                { return dcAddr("dc-local") }
func (c *dcConn) RemoteAddr() net.Addr               { return dcAddr("dc-peer") }
func (c *dcConn) SetDeadline(t time.Time) error      { return nil }
func (c *dcConn) SetReadDeadline(t time.Time) error  { return nil }
func (c *dcConn) SetWriteDeadline(t time.Time) error { return nil }
