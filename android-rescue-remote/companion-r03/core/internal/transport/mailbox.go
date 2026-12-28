package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// MailboxSignaler carries ICE signaling for one job through the sealed
// rendezvous channel (R0.7). Offers, answers and moved notices are short
// lived; the mailbox never carries file data.
type MailboxSignaler struct {
	ch     *rendezvous.Channel
	job    string
	in     chan SigMsg
	cancel context.CancelFunc
	once   sync.Once
	done   chan struct{}
}

// SignalTTL bounds how long an offer or answer stays valid in the mailbox.
const SignalTTL = 2 * time.Minute

// DialMailboxSignal subscribes to the channel for job. The subscription
// replays a few seconds of cache so an answer posted while the stream is
// still opening is not lost; older offers are rejected by the channel's
// duplicate filter or by ICE credentials that no longer exist.
func DialMailboxSignal(ctx context.Context, ch *rendezvous.Channel, job string) (*MailboxSignaler, error) {
	sctx, cancel := context.WithCancel(ctx)
	s := &MailboxSignaler{ch: ch, job: job, in: make(chan SigMsg, 32), cancel: cancel, done: make(chan struct{})}
	since := time.Now().Add(-3 * time.Second).Unix()
	go func() {
		ch.Subscribe(sctx, since, func(m rendezvous.Message) {
			if m.Type != rendezvous.TSignal || m.Job != job {
				return
			}
			var sm SigMsg
			if m.Decode(&sm) != nil || (sm.T != "offer" && sm.T != "answer" && sm.T != "moved") || len(sm.SDP) > 3500 {
				return
			}
			select {
			case s.in <- sm:
			default:
			}
		})
		s.Close()
	}()
	return s, nil
}

// Send posts one signal. A rate-limited post waits for the mailbox's
// Retry-After (at most 10 s each time, three tries): a lost offer or answer
// would otherwise cost the whole serving window.
func (s *MailboxSignaler) Send(ctx context.Context, m SigMsg) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if err = s.ch.Send(ctx, rendezvous.TSignal, s.job, m, SignalTTL); err == nil {
			return nil
		}
		var rl *rendezvous.ErrRateLimited
		if !errors.As(err, &rl) {
			return err
		}
		wait := min(rl.RetryAfter, 10*time.Second)
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		}
	}
	return err
}

func (s *MailboxSignaler) Recv(ctx context.Context) (SigMsg, error) {
	select {
	case m := <-s.in:
		return m, nil
	case <-s.done:
		return SigMsg{}, net.ErrClosed
	case <-ctx.Done():
		return SigMsg{}, ctx.Err()
	}
}

func (s *MailboxSignaler) Close() error {
	s.once.Do(func() { s.cancel(); close(s.done) })
	return nil
}

// TrimOffer keeps the most useful candidates when an offer must fit the
// mailbox: server or peer reflexive first, then global IPv6 host
// addresses (reachable without NAT on most carriers), then other hosts.
// Duplicates of the same address and port are removed.
func TrimOffer(cands []string, max int) []string {
	rank := func(c string) int {
		cd, err := ice.UnmarshalCandidate(c)
		if err != nil {
			return 9
		}
		switch cd.Type() {
		case ice.CandidateTypeServerReflexive, ice.CandidateTypePeerReflexive:
			return 0
		case ice.CandidateTypeRelay:
			return 4
		}
		ip := net.ParseIP(cd.Address())
		switch {
		case ip == nil:
			return 8
		case ip.To4() == nil && ip.IsGlobalUnicast() && !isULA(ip):
			return 1
		case isOverlay(ip):
			// R0.9: a private network the owner already runs (Tailscale or
			// Headscale) reaches across any NAT; keep it in short offers.
			return 1
		case ip.To4() != nil:
			return 2
		}
		return 3
	}
	seen := map[string]bool{}
	var keep []string
	for r := 0; r <= 9; r++ {
		for _, c := range cands {
			if rank(c) != r {
				continue
			}
			key := c
			if cd, err := ice.UnmarshalCandidate(c); err == nil {
				key = cd.NetworkType().String() + cd.Address() + ":" + fmt.Sprint(cd.Port()) + cd.Type().String()
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			if max > 0 && len(keep) >= max {
				return keep
			}
			keep = append(keep, c)
		}
	}
	return keep
}

func isULA(ip net.IP) bool { return len(ip) == net.IPv6len && ip[0]&0xfe == 0xfc }

// overlayNet is the IPv6 prefix Tailscale assigns, also Headscale's
// default (prefixes.v6). Its IPv4 range, 100.64.0.0/10, is shared with
// carrier NAT and therefore not ranked.
var overlayNet = &net.IPNet{IP: net.ParseIP("fd7a:115c:a1e0::"), Mask: net.CIDRMask(48, 128)}

func isOverlay(ip net.IP) bool { return ip.To4() == nil && overlayNet.Contains(ip) }
