package transport

import (
	"context"
	"net"
	"sync"
	"time"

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

func (s *MailboxSignaler) Send(ctx context.Context, m SigMsg) error {
	return s.ch.Send(ctx, rendezvous.TSignal, s.job, m, SignalTTL)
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

// TrimOffer drops the lowest-priority candidates until the encoded offer
// fits the mailbox. ICE lists candidates in gathering order; server
// reflexive candidates are kept in preference to extra host addresses.
func TrimOffer(cands []string, max int) []string {
	if len(cands) <= max {
		return cands
	}
	var srflx, host []string
	for _, c := range cands {
		if containsWord(c, "srflx") || containsWord(c, "prflx") {
			srflx = append(srflx, c)
		} else {
			host = append(host, c)
		}
	}
	out := append([]string{}, srflx...)
	for _, c := range host {
		if len(out) >= max {
			break
		}
		out = append(out, c)
	}
	if len(out) > max {
		out = out[:max]
	}
	return out
}

func containsWord(s, w string) bool {
	for i := 0; i+len(w) <= len(s); i++ {
		if s[i:i+len(w)] == w {
			return true
		}
	}
	return false
}
