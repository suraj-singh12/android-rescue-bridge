package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	tpt "github.com/pion/transport/v5"
	"github.com/pion/webrtc/v4"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/netsim"
)

// R0.1 differential diagnosis. The R0.1 package was not available in this
// workspace, so each plausible cause of a deterministic 6/6 failure is
// reproduced in isolation with raw Pion WebRTC, next to a control that
// differs only in the suspected factor.

type variant struct {
	name            string
	hypothesis      string
	waitGather      bool // send SDP after gathering completes
	trickleOfferer  bool // forward offerer candidates as they appear
	trickleAnswerer bool
	negMismatch     bool // offerer negotiated:true, answerer expects in-band
	stripHost       bool // remove host candidates (unreachable across networks)
	expectOK        bool
}

type side struct {
	net  tpt.Net
	ice  []webrtc.ICEServer
	loop bool
}

func mkAPI(s side) *webrtc.API {
	se := webrtc.SettingEngine{}
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	se.SetICETimeouts(3*time.Second, 6*time.Second, time.Second)
	if s.net != nil {
		se.SetNet(s.net)
	}
	if s.loop {
		se.SetIncludeLoopbackCandidate(true)
		se.SetInterfaceFilter(func(n string) bool { return n == "lo" })
	}
	return webrtc.NewAPI(webrtc.WithSettingEngine(se))
}

func stripHostCandidates(sdp string) string {
	var out []string
	for _, l := range strings.Split(sdp, "\r\n") {
		if strings.HasPrefix(l, "a=candidate:") && strings.Contains(l, " typ host") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\r\n")
}

func rawAttempt(v variant, so, sa side, timeout time.Duration) Rec {
	r := Rec{"case": v.name, "hypothesis": v.hypothesis, "expected_ok": v.expectOK}
	t0 := time.Now()
	pcO, err := mkAPI(so).NewPeerConnection(webrtc.Configuration{ICEServers: so.ice})
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	defer pcO.Close()
	pcA, err := mkAPI(sa).NewPeerConnection(webrtc.Configuration{ICEServers: sa.ice})
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	defer pcA.Close()

	var mu sync.Mutex
	typesO, typesA := map[string]int{}, map[string]int{}
	var pendO, pendA []webrtc.ICECandidateInit
	remoteSetO, remoteSetA := false, false
	pcO.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		typesO[c.Typ.String()]++
		if v.trickleOfferer && !(v.stripHost && c.Typ == webrtc.ICECandidateTypeHost) {
			if remoteSetA {
				_ = pcA.AddICECandidate(c.ToJSON())
			} else {
				pendO = append(pendO, c.ToJSON())
			}
		}
	})
	pcA.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		typesA[c.Typ.String()]++
		if v.trickleAnswerer && !(v.stripHost && c.Typ == webrtc.ICECandidateTypeHost) {
			if remoteSetO {
				_ = pcO.AddICECandidate(c.ToJSON())
			} else {
				pendA = append(pendA, c.ToJSON())
			}
		}
	})
	var states []string
	pcO.OnICEConnectionStateChange(func(s webrtc.ICEConnectionState) { mu.Lock(); states = append(states, s.String()); mu.Unlock() })

	echoed := make(chan struct{})
	var once sync.Once
	pcA.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(func(m webrtc.DataChannelMessage) { _ = dc.Send(m.Data) })
	})
	var init *webrtc.DataChannelInit
	if v.negMismatch {
		neg, id := true, uint16(0)
		init = &webrtc.DataChannelInit{Negotiated: &neg, ID: &id}
	}
	dc, err := pcO.CreateDataChannel("probe", init)
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	opened := make(chan struct{})
	dc.OnOpen(func() {
		close(opened)
		go func() {
			for i := 0; i < 20; i++ {
				_ = dc.SendText("ping")
				time.Sleep(200 * time.Millisecond)
			}
		}()
	})
	dc.OnMessage(func(webrtc.DataChannelMessage) { once.Do(func() { close(echoed) }) })

	offer, _ := pcO.CreateOffer(nil)
	_ = pcO.SetLocalDescription(offer)
	if v.waitGather {
		<-webrtc.GatheringCompletePromise(pcO)
	}
	sdpO := pcO.LocalDescription().SDP
	if v.stripHost {
		sdpO = stripHostCandidates(sdpO)
	}
	r["offer_candidates_in_sdp"] = strings.Count(sdpO, "a=candidate:")
	if err := pcA.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sdpO}); err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	ans, _ := pcA.CreateAnswer(nil)
	_ = pcA.SetLocalDescription(ans)
	if v.waitGather {
		<-webrtc.GatheringCompletePromise(pcA)
	}
	sdpA := pcA.LocalDescription().SDP
	if v.stripHost {
		sdpA = stripHostCandidates(sdpA)
	}
	r["answer_candidates_in_sdp"] = strings.Count(sdpA, "a=candidate:")
	if err := pcO.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdpA}); err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	mu.Lock()
	remoteSetA, remoteSetO = true, true
	for _, c := range pendO {
		_ = pcA.AddICECandidate(c)
	}
	for _, c := range pendA {
		_ = pcO.AddICECandidate(c)
	}
	mu.Unlock()

	dcOpen := false
	select {
	case <-echoed:
		dcOpen = true
		r["ok"] = true
	case <-time.After(timeout):
		select {
		case <-opened:
			dcOpen = true
		default:
		}
		r["ok"] = false
		r["err"] = "no application data round trip"
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	r["offerer_gathered"], r["answerer_gathered"], r["ice_states"] = typesO, typesA, states
	mu.Unlock()
	r["dc_open"] = dcOpen
	r["elapsed_ms"] = time.Since(t0).Milliseconds()
	return r
}

// stunProbe sends a raw RFC 5389 Binding Request over real UDP.
func stunProbe(host string) Rec {
	r := Rec{"case": "runtime-stun-probe|" + host}
	t0 := time.Now()
	addr, err := net.ResolveUDPAddr("udp4", host)
	if err != nil {
		r["ok"], r["err"], r["dns_ok"] = false, err.Error(), false
		return r
	}
	r["dns_ok"] = true
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	defer c.Close()
	req := make([]byte, 20)
	binary.BigEndian.PutUint16(req[0:], 0x0001)
	binary.BigEndian.PutUint32(req[4:], 0x2112A442)
	_, _ = rand.Read(req[8:20])
	buf := make([]byte, 1500)
	for i := 0; i < 3; i++ {
		_, _ = c.WriteToUDP(req, addr)
		_ = c.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		if n, _, err := c.ReadFromUDP(buf); err == nil && n >= 20 && binary.BigEndian.Uint16(buf) == 0x0101 {
			r["ok"], r["rtt_ms"] = true, time.Since(t0).Milliseconds()
			return r
		}
	}
	r["ok"], r["err"] = false, "no STUN response (UDP egress blocked or filtered)"
	return r
}

func suiteDoctor(ctx context.Context, q *Q) {
	trials := 6
	if q.quick {
		trials = 2
	}
	loop := side{loop: true}
	impl := []variant{
		{name: "control-complete-sdp", hypothesis: "control", waitGather: true, expectOK: true},
		{name: "control-trickle-both", hypothesis: "control", trickleOfferer: true, trickleAnswerer: true, expectOK: true},
		{name: "bug-offer-before-gathering-no-trickle", hypothesis: "H3 implementation: SDP sent without candidates and candidates never forwarded", expectOK: false},
		{name: "bug-trickle-offerer-only", hypothesis: "H4 implementation: answerer candidates dropped by signaling", trickleOfferer: true, expectOK: true},
		{name: "bug-datachannel-negotiated-mismatch", hypothesis: "H5 implementation: negotiated:true on one side only", waitGather: true, negMismatch: true, expectOK: false},
	}
	for _, v := range impl {
		for t := 0; t < trials; t++ {
			r := rawAttempt(v, loop, loop, 8*time.Second)
			r["trial"], r["network"] = t, "host loopback (same machine)"
			q.ev.Write("doctor", r)
		}
	}
	// Network-condition hypotheses inside vnet with STUN only (no TURN, no relay).
	nets := []struct {
		v      variant
		ph, dk netsim.NAT
	}{
		{variant{name: "control-vnet-port-restricted-both", hypothesis: "control", waitGather: true, expectOK: true}, netsim.PortRestricted, netsim.PortRestricted},
		{variant{name: "net-cgnat-symmetric-phone-vs-home-router", hypothesis: "H1 network: symmetric carrier NAT with no relay", waitGather: true, expectOK: false}, netsim.CGNATSym, netsim.PortRestricted},
		{variant{name: "net-symmetric-both", hypothesis: "H1 network: symmetric NAT on both sides", waitGather: true, expectOK: false}, netsim.Symmetric, netsim.Symmetric},
		{variant{name: "net-udp-blocked-phone", hypothesis: "H2 network/runtime: UDP egress blocked", waitGather: true, expectOK: false}, netsim.UDPBlocked, netsim.PortRestricted},
	}
	for _, n := range nets {
		for t := 0; t < trials; t++ {
			sim, err := netsim.New(n.ph, n.dk, netsim.Impair{})
			if err != nil {
				q.ev.Write("doctor", Rec{"case": n.v.name, "ok": false, "err": err.Error()})
				continue
			}
			stun := []webrtc.ICEServer{{URLs: []string{sim.STUNURL}}}
			r := rawAttempt(n.v, side{net: sim.Phone, ice: stun}, side{net: sim.Desktop, ice: stun}, 10*time.Second)
			r["trial"], r["network"] = t, string(n.ph)+" <-> "+string(n.dk)+" (vnet)"
			q.ev.Write("doctor", r)
			sim.Close()
		}
	}
	// This runtime, real network: public STUN reachability and a
	// cross-network attempt (host candidates removed, as they would be
	// unreachable between different networks).
	for _, h := range []string{"stun.l.google.com:19302", "stun.cloudflare.com:3478", "global.stun.twilio.com:3478"} {
		r := stunProbe(h)
		r["network"] = "REAL network of this execution environment (not simulated)"
		q.ev.Write("doctor", r)
	}
	pub := []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"}}}
	for t := 0; t < trials; t++ {
		r := rawAttempt(variant{name: "runtime-real-cross-network-stun-only", hypothesis: "H2 runtime: this environment blocks UDP egress, so no server-reflexive candidates exist",
			waitGather: true, stripHost: true, expectOK: false}, side{ice: pub}, side{ice: pub}, 8*time.Second)
		r["trial"], r["network"] = t, "REAL network of this execution environment (not simulated)"
		q.ev.Write("doctor", r)
	}
}
