package netsim

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/icequic"
)

// TestDiagnoseCells records, for each R0.7 network cell, which candidate
// pairs exchanged checks. It explains why a cell fails; it asserts nothing.
func TestDiagnoseCells(t *testing.T) {
	if os.Getenv("ARR_DIAG") == "" {
		t.Skip("set ARR_DIAG=1")
	}
	cells := [][2]NAT{{PortRestricted, PortRestricted}, {Symmetric, PortRestricted}, {CGNATSym, PortRestricted}, {DoubleNATSym, DoubleNAT}, {UDPBlocked, PortRestricted}}
	for _, c := range cells {
		sim, err := New(c[0], c[1], Impair{OneWayDelay: 50 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		ph, _ := icequic.NewPeer(icequic.Config{STUNURLs: []string{sim.STUNURL}, FailedTimeout: 8 * time.Second, ExtraAgentOptions: []ice.AgentOption{ice.WithNet(sim.Phone)}})
		dk, _ := icequic.NewPeer(icequic.Config{STUNURLs: []string{sim.STUNURL}, FailedTimeout: 8 * time.Second, ExtraAgentOptions: []ice.AgentOption{ice.WithNet(sim.Desktop)}})
		ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
		po, _ := ph.LocalOffer(ctx)
		do, _ := dk.LocalOffer(ctx)
		errc := make(chan error, 2)
		go func() { _, err := ph.Accept(ctx, do); errc <- err }()
		go func() { _, err := dk.Dial(ctx, po); errc <- err }()
		snap := make(chan string, 1)
		go func() {
			time.Sleep(6 * time.Second)
			snap <- stats(ph, dk)
		}()
		e1, e2 := <-errc, <-errc
		cancel()
		line := fmt.Sprintf("CELL %s/%s ok=%v\n", c[0], c[1], e1 == nil && e2 == nil)
		select {
		case s := <-snap:
			line += s
		case <-time.After(7 * time.Second):
		}
		t.Log(line)
		ph.Close()
		dk.Close()
		sim.Close()
	}
}

func stats(ph, dk *icequic.Peer) string {
	line := ""
	{
		for name, p := range map[string]*icequic.Peer{"phone": ph, "mac": dk} {
			for _, s := range p.Agent().GetCandidatePairsStats() {
				line += fmt.Sprintf("  %s pair %s->%s req_sent=%d resp_recv=%d req_recv=%d state=%s\n", name, s.LocalCandidateID[:6], s.RemoteCandidateID[:6], s.RequestsSent, s.ResponsesReceived, s.RequestsReceived, s.State)
			}
			for _, lc := range must(p.Agent().GetLocalCandidates()) {
				line += fmt.Sprintf("  %s local %s %s\n", name, lc.ID()[:6], lc.String())
			}
			for _, rc := range must(p.Agent().GetRemoteCandidates()) {
				line += fmt.Sprintf("  %s remote %s %s\n", name, rc.ID()[:6], rc.String())
			}
		}
	}
	return line
}

func must[T any](v T, _ error) T { return v }
