// Command tbench runs one endpoint of a Go transport candidate.
//
//	tbench -cand pion-dc|pion-dc-tuned|ice-quic -role desktop|phone \
//	       -listen 127.0.0.1:41001 -advertise 127.0.0.1:41012 -sig-dir DIR \
//	       [-size N -cap 30s -seed S -out result.json -tune k=v,...]
//
// -listen is this process's fixed UDP port. -advertise is the address the
// PEER must use to reach this process (the udpem socket facing the peer).
// All local candidates are removed from the signaling message and replaced
// by one host candidate at -advertise, so the peer's only remote candidate
// is the forwarder.
//
// desktop = receiver (WebRTC offerer / ICE controlling / QUIC client),
// phone = sender (WebRTC answerer / ICE controlled / QUIC server).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pion/datachannel"
	"github.com/pion/ice/v4"
	"github.com/pion/stun/v4"
	"github.com/pion/webrtc/v4"

	"arr/r03/bench/transport/icequic"
	"arr/r03/bench/transport/internal/bench"
)

var (
	cand      = flag.String("cand", "ice-quic", "pion-dc | pion-dc-tuned | ice-quic")
	role      = flag.String("role", "desktop", "desktop (receiver) | phone (sender)")
	listen    = flag.String("listen", "", "fixed local UDP address")
	advertise = flag.String("advertise", "", "address the peer uses to reach us (udpem)")
	sigDir    = flag.String("sig-dir", "", "signaling directory")
	size      = flag.Uint64("size", 256<<20, "bytes to transfer")
	capDur    = flag.Duration("cap", 30*time.Second, "transfer time cap (receiver)")
	seed      = flag.Uint64("seed", 0x5EED0003, "data PRNG seed")
	out       = flag.String("out", "", "result JSON path (default stdout)")
	tune      = flag.String("tune", "", "pion-dc-tuned overrides: rbuf,rtomin,rtomax,mincwnd,fastrtx,castep,chunk,high,low,zerocsum,stale,iced,icef,keep")
)

var (
	res   bench.Result
	resMu sync.Mutex
)

func main() {
	flag.Parse()
	res = bench.Result{Role: *role, Cand: *cand, Info: map[string]any{}}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		finish("killed by signal")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var conn io.ReadWriteCloser
	var err error
	switch *cand {
	case "pion-dc", "pion-dc-tuned":
		conn, err = runPion(ctx, *cand == "pion-dc-tuned")
	case "ice-quic":
		conn, err = runIceQuic(ctx)
	default:
		err = fmt.Errorf("unknown candidate %q", *cand)
	}
	if err != nil {
		res.Error = "connect: " + err.Error()
		res.ErrorUnixMs = bench.UnixMs(time.Now())
		finish("")
	}
	res.ReadyUnixMs = bench.UnixMs(time.Now())
	if *role == "desktop" {
		bench.Receive(conn, func() { _ = conn.Close() }, *size, *seed, *capDur, &res)
	} else {
		if err := bench.Send(conn, *seed, &res); err != nil {
			res.Error = err.Error()
			res.ErrorUnixMs = bench.UnixMs(time.Now())
		}
		res.CPUmsAtEnd = bench.CPUms()
	}
	if extra != nil {
		extra()
	}
	_ = conn.Close()
	finish("")
}

var extra func()

var finishOnce sync.Once

func finish(reason string) {
	finishOnce.Do(func() {
		resMu.Lock()
		if reason != "" && res.Error == "" {
			res.Error = reason
			res.ErrorUnixMs = bench.UnixMs(time.Now())
		}
		if res.CPUmsAtEnd == 0 {
			res.CPUmsAtEnd = bench.CPUms()
		}
		res.RSSMiB = bench.VmHWMMiB()
		res.Write(*out)
		resMu.Unlock()
		os.Exit(0)
	})
	select {}
}

func peerFile() (mine, theirs string) {
	if *role == "desktop" {
		return filepath.Join(*sigDir, "desktop.json"), filepath.Join(*sigDir, "phone.json")
	}
	return filepath.Join(*sigDir, "phone.json"), filepath.Join(*sigDir, "desktop.json")
}

// ---------------------------------------------------------------- ice-quic

func runIceQuic(ctx context.Context) (io.ReadWriteCloser, error) {
	udp, err := bench.ListenUDP(*listen)
	if err != nil {
		return nil, err
	}
	peer, err := icequic.NewPeer(icequic.Config{PacketConn: udp, IncludeLoopback: true})
	if err != nil {
		return nil, err
	}
	off, err := peer.LocalOffer(ctx)
	if err != nil {
		return nil, err
	}
	res.Info["gathered_candidates"] = off.Candidates
	ap, err := netip.ParseAddrPort(*advertise)
	if err != nil {
		return nil, err
	}
	hc, err := icequic.HostCandidate(ap)
	if err != nil {
		return nil, err
	}
	off.Candidates = []string{hc}
	mine, theirs := peerFile()
	if err := bench.WriteJSONFile(mine, off); err != nil {
		return nil, err
	}
	var remote icequic.Offer
	if err := bench.WaitJSONFile(theirs, &remote, 15*time.Second); err != nil {
		return nil, err
	}
	var s *icequic.Session
	if *role == "desktop" {
		s, err = peer.Dial(ctx, remote)
	} else {
		s, err = peer.Accept(ctx, remote)
	}
	if err != nil {
		return nil, err
	}
	ekm, _ := s.ExportKeyingMaterial("EXPORTER-arr-r03", nil, 16)
	st := s.TLSConnectionState()
	res.Info["tls_version"] = fmt.Sprintf("0x%04x", st.Version)
	res.Info["alpn"] = st.NegotiatedProtocol
	res.Info["ekm16"] = fmt.Sprintf("%x", ekm)
	res.Info["pair_at_connect"] = s.SelectedPair()
	extra = func() {
		res.Info["pair_at_end"] = s.SelectedPair()
		res.Info["pair_switches"] = s.PairSwitches()
		qs := s.Conn.ConnectionStats()
		res.Info["quic_stats"] = fmt.Sprintf("%+v", qs)
	}
	return s.NetConn(), nil
}

// ---------------------------------------------------------------- pion-dc

type pionTune struct {
	rbuf             uint32
	rtoMin, rtoMax   time.Duration
	minCwnd, fastRtx uint32
	caStep           uint32
	chunk            int
	high, low        uint64
	zeroCsum         bool
	stale            time.Duration
	iceD, iceF, keep time.Duration
}

// r02Tune is R0.2's configuration (webrtc.go): 8 MiB SCTP receive buffer,
// RTOMax 3 s, ICE timeouts 3 s / 6 s / keepalive 1 s, 32 KiB writes,
// bufferedAmount backpressure 4 MiB high / 1 MiB low.
var r02Tune = pionTune{rbuf: 8 << 20, rtoMax: 3 * time.Second, chunk: 32 << 10, high: 4 << 20, low: 1 << 20,
	iceD: 3 * time.Second, iceF: 6 * time.Second, keep: time.Second}

// tunedDefault is the pion-dc-tuned configuration chosen by the parameter
// search (variant J in results/tune/tune.txt). Overridable with -tune.
var tunedDefault = pionTune{rbuf: 8 << 20, rtoMin: 200 * time.Millisecond, rtoMax: time.Second,
	minCwnd: 256 << 10, fastRtx: 128 << 10, caStep: 0, chunk: 32 << 10, high: 4 << 20, low: 1 << 20, zeroCsum: true,
	stale: time.Second, iceD: 5 * time.Second, iceF: 10 * time.Second, keep: 500 * time.Millisecond}

func parseTune(t *pionTune, s string) error {
	for _, kv := range strings.Split(s, ",") {
		if kv == "" {
			continue
		}
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return fmt.Errorf("bad tune %q", kv)
		}
		u := func() uint64 { n, _ := strconv.ParseUint(v, 10, 64); return n }
		d := func() time.Duration { x, _ := time.ParseDuration(v); return x }
		switch k {
		case "rbuf":
			t.rbuf = uint32(u())
		case "rtomin":
			t.rtoMin = d()
		case "rtomax":
			t.rtoMax = d()
		case "mincwnd":
			t.minCwnd = uint32(u())
		case "fastrtx":
			t.fastRtx = uint32(u())
		case "castep":
			t.caStep = uint32(u())
		case "chunk":
			t.chunk = int(u())
		case "high":
			t.high = u()
		case "low":
			t.low = u()
		case "zerocsum":
			t.zeroCsum = v == "1" || v == "true"
		case "stale":
			t.stale = d()
		case "iced":
			t.iceD = d()
		case "icef":
			t.iceF = d()
		case "keep":
			t.keep = d()
		default:
			return fmt.Errorf("unknown tune key %q", k)
		}
	}
	return nil
}

// staleSwitcher implements the same SwitchOnStale rule as icequic for the
// WebRTC ICE agent (only used by pion-dc-tuned).
type staleSwitcher struct {
	mu     sync.Mutex
	stale  time.Duration
	selKey string
	seen   map[string]ice.Candidate
	n      int
}

func candKey(addr string, port int) string { return net.JoinHostPort(addr, strconv.Itoa(port)) }

func (s *staleSwitcher) handler(_ *stun.Message, _, remote ice.Candidate, pair *ice.CandidatePair) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := candKey(remote.Address(), remote.Port())
	if _, ok := s.seen[k]; !ok {
		s.seen[k] = remote
	}
	sel, ok := s.seen[s.selKey]
	if !ok || pair == nil || k == s.selKey {
		return false
	}
	if time.Since(sel.LastReceived()) < s.stale {
		return false
	}
	s.n++
	s.selKey = k
	return true
}

func runPion(ctx context.Context, tuned bool) (io.ReadWriteCloser, error) {
	t := r02Tune
	if tuned {
		t = tunedDefault
		if err := parseTune(&t, *tune); err != nil {
			return nil, err
		}
	}
	res.Info["tune"] = fmt.Sprintf("%+v", t)
	udp, err := bench.ListenUDP(*listen)
	if err != nil {
		return nil, err
	}
	se := webrtc.SettingEngine{}
	se.DetachDataChannels()
	se.SetICETimeouts(t.iceD, t.iceF, t.keep)
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	se.SetSCTPMaxReceiveBufferSize(t.rbuf)
	se.SetSCTPRTOMax(t.rtoMax)
	if t.rtoMin > 0 {
		se.SetSCTPRTOMin(t.rtoMin)
	}
	if t.minCwnd > 0 {
		se.SetSCTPMinCwnd(t.minCwnd)
	}
	if t.fastRtx > 0 {
		se.SetSCTPFastRtxWnd(t.fastRtx)
	}
	if t.caStep > 0 {
		se.SetSCTPCwndCAStep(t.caStep)
	}
	if t.zeroCsum {
		se.EnableSCTPZeroChecksum(true)
	}
	se.SetIncludeLoopbackCandidate(true)
	se.SetICEUDPMux(webrtc.NewICEUDPMux(nil, udp))
	var sw *staleSwitcher
	if tuned && t.stale > 0 {
		sw = &staleSwitcher{stale: t.stale, seen: map[string]ice.Candidate{}}
		se.SetICEBindingRequestHandler(sw.handler)
	}
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	failed := make(chan struct{})
	var fonce sync.Once
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		res.Info["pc_state_"+s.String()] = bench.UnixMs(time.Now())
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			fonce.Do(func() { close(failed) })
		}
	})
	opened := make(chan *webrtc.DataChannel, 1)
	mine, theirs := peerFile()
	gather := func() {
		select {
		case <-webrtc.GatheringCompletePromise(pc):
		case <-time.After(3 * time.Second):
		}
	}
	if *role == "desktop" {
		dc, err := pc.CreateDataChannel("arr", nil) // reliable, ordered
		if err != nil {
			return nil, err
		}
		dc.OnOpen(func() { opened <- dc })
		offer, err := pc.CreateOffer(nil)
		if err != nil {
			return nil, err
		}
		if err := pc.SetLocalDescription(offer); err != nil {
			return nil, err
		}
		gather()
		sdp := pc.LocalDescription().SDP
		res.Info["gathered_sdp_candidates"] = sdpCandidates(sdp)
		if err := bench.WriteJSONFile(mine, map[string]string{"sdp": munge(sdp, *advertise)}); err != nil {
			return nil, err
		}
		var ans map[string]string
		if err := bench.WaitJSONFile(theirs, &ans, 15*time.Second); err != nil {
			return nil, err
		}
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: ans["sdp"]}); err != nil {
			return nil, err
		}
	} else {
		pc.OnDataChannel(func(dc *webrtc.DataChannel) { dc.OnOpen(func() { opened <- dc }) })
		var off map[string]string
		if err := bench.WaitJSONFile(theirs, &off, 15*time.Second); err != nil {
			return nil, err
		}
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: off["sdp"]}); err != nil {
			return nil, err
		}
		ans, err := pc.CreateAnswer(nil)
		if err != nil {
			return nil, err
		}
		if err := pc.SetLocalDescription(ans); err != nil {
			return nil, err
		}
		gather()
		sdp := pc.LocalDescription().SDP
		res.Info["gathered_sdp_candidates"] = sdpCandidates(sdp)
		if err := bench.WriteJSONFile(mine, map[string]string{"sdp": munge(sdp, *advertise)}); err != nil {
			return nil, err
		}
	}
	var dc *webrtc.DataChannel
	select {
	case dc = <-opened:
	case <-failed:
		return nil, errors.New("peer connection failed")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if sw != nil {
		it := pc.SCTP().Transport().ICETransport()
		if p, err := it.GetSelectedCandidatePair(); err == nil && p != nil {
			sw.mu.Lock()
			sw.selKey = candKey(p.Remote.Address, int(p.Remote.Port))
			sw.mu.Unlock()
		}
		it.OnSelectedCandidatePairChange(func(p *webrtc.ICECandidatePair) {
			sw.mu.Lock()
			sw.selKey = candKey(p.Remote.Address, int(p.Remote.Port))
			sw.mu.Unlock()
		})
	}
	res.Info["pair_at_connect"] = selectedPair(pc)
	extra = func() {
		res.Info["pair_at_end"] = selectedPair(pc)
		if sw != nil {
			sw.mu.Lock()
			res.Info["pair_switches"] = sw.n
			sw.mu.Unlock()
		}
	}
	return newDCConn(pc, dc, t)
}

func selectedPair(pc *webrtc.PeerConnection) string {
	s := pc.SCTP()
	if s == nil || s.Transport() == nil || s.Transport().ICETransport() == nil {
		return "unknown"
	}
	p, err := s.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || p == nil {
		return "none"
	}
	return p.String()
}

func sdpCandidates(sdp string) []string {
	var c []string
	for _, l := range strings.Split(sdp, "\r\n") {
		if strings.HasPrefix(l, "a=candidate:") {
			c = append(c, l)
		}
	}
	return c
}

// munge drops every candidate line and adds one host candidate at adv.
func munge(sdp, adv string) string {
	host, port, _ := net.SplitHostPort(adv)
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(sdp, "\r\n"), "\r\n") {
		if strings.HasPrefix(l, "a=candidate:") || l == "a=end-of-candidates" {
			continue
		}
		b.WriteString(l + "\r\n")
	}
	fmt.Fprintf(&b, "a=candidate:1 1 udp 2130706431 %s %s typ host\r\na=end-of-candidates\r\n", host, port)
	return b.String()
}

// dcConn is R0.2's detached data channel stream adapter (webrtc.go) with
// configurable chunk size and bufferedAmount thresholds.
type dcConn struct {
	pc   *webrtc.PeerConnection
	dc   *webrtc.DataChannel
	rwc  datachannel.ReadWriteCloser
	rbuf []byte
	left []byte
	low  chan struct{}
	done chan struct{}
	once sync.Once
	t    pionTune
}

func newDCConn(pc *webrtc.PeerConnection, dc *webrtc.DataChannel, t pionTune) (*dcConn, error) {
	rwc, err := dc.Detach()
	if err != nil {
		return nil, err
	}
	c := &dcConn{pc: pc, dc: dc, rwc: rwc, rbuf: make([]byte, 64<<10+1024), low: make(chan struct{}, 1),
		done: make(chan struct{}), t: t}
	dc.SetBufferedAmountLowThreshold(t.low)
	dc.OnBufferedAmountLow(func() {
		select {
		case c.low <- struct{}{}:
		default:
		}
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		res.Info["pc_state_"+s.String()] = bench.UnixMs(time.Now())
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
		for c.dc.BufferedAmount() > c.t.high {
			select {
			case <-c.low:
			case <-c.done:
				return total, net.ErrClosed
			case <-time.After(50 * time.Millisecond):
			}
		}
		n := len(p)
		if n > c.t.chunk {
			n = c.t.chunk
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
