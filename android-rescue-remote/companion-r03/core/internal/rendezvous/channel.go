package rendezvous

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// Channel is one endpoint's view of the sealed mailbox conversation.
type Channel struct {
	Box    Mailbox
	Keys   Keys
	Self   string             // RolePhone or RoleMac
	Signer ed25519.PrivateKey // pinned device key of Self
	Peer   *secure.Fingerprint
	Now    func() time.Time
	// Rejected counts messages that failed authentication or freshness.
	Rejected int

	mu   sync.Mutex
	seen map[string]time.Time
}

func (c *Channel) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Channel) peerRole() string {
	if c.Self == RolePhone {
		return RoleMac
	}
	return RolePhone
}

// Send seals and posts one message on today's topic.
func (c *Channel) Send(ctx context.Context, typ, job string, body any, ttl time.Duration) error {
	w, topic, err := c.seal(typ, job, body, ttl)
	if err != nil {
		return err
	}
	return c.Box.Post(ctx, topic, w)
}

func (c *Channel) seal(typ, job string, body any, ttl time.Duration) (string, string, error) {
	var raw json.RawMessage
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return "", "", err
		}
		raw = b
	}
	if lim := maxTTL[typ]; ttl <= 0 || ttl > lim {
		ttl = lim
	}
	now := c.now()
	topic := c.Keys.Topic(Day(now))
	w, err := Seal(c.Keys, topic, c.Signer, Header{Type: typ, From: c.Self, Job: job,
		TS: now.UnixMilli(), Exp: now.Add(ttl).UnixMilli(), Body: raw})
	return w, topic, err
}

// accept opens a raw item and removes duplicates (the same signed message
// relayed by several servers or replayed by one). Each subscription keeps
// its own duplicate set, so two readers of one channel both see a message.
func (c *Channel) accept(r Raw, seen map[string]time.Time) (Message, bool) {
	now := c.now()
	m, err := Open(c.Keys, r.Topic, r.Text, Expect{From: c.peerRole(), Key: c.Peer}, now)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if !errors.Is(err, ErrDirection) {
			c.Rejected++
		}
		return m, false
	}
	if _, dup := seen[m.ID]; dup {
		return m, false
	}
	if len(seen) > 4096 {
		for id, exp := range seen {
			if exp.Before(now) {
				delete(seen, id)
			}
		}
	}
	seen[m.ID] = time.UnixMilli(m.Exp)
	m.Attachment = r.Attachment
	return m, true
}

// SendFile seals a message and uploads data with it as an attachment.
func (c *Channel) SendFile(ctx context.Context, typ, job string, body any, ttl time.Duration, name string, data []byte) error {
	fb, ok := c.Box.(FileBox)
	if !ok {
		return errors.New("mailbox does not support files")
	}
	w, topic, err := c.seal(typ, job, body, ttl)
	if err != nil {
		return err
	}
	return fb.PostFile(ctx, topic, w, name, data)
}

// Fetch downloads an attachment through the channel's mailbox.
func (c *Channel) Fetch(ctx context.Context, url string) ([]byte, error) {
	fb, ok := c.Box.(FileBox)
	if !ok {
		return nil, errors.New("mailbox does not support files")
	}
	return fb.Fetch(ctx, url)
}

// Poll returns verified messages from today's and yesterday's topics.
func (c *Channel) Poll(ctx context.Context, since int64) ([]Message, int64, error) {
	ms, _, next, err := c.PollWith(ctx, since, nil)
	return ms, next, err
}

// PollWith also fetches extra topics (for example the emergency stop
// topic) in the same mailbox request and returns their raw items.
func (c *Channel) PollWith(ctx context.Context, since int64, extra []string) ([]Message, []Raw, int64, error) {
	topics := append(c.Keys.Topics(c.now()), extra...)
	all, err := c.Box.Poll(ctx, topics, since)
	if err != nil {
		return nil, nil, since, err
	}
	isExtra := map[string]bool{}
	for _, t := range extra {
		isExtra[t] = true
	}
	var raws, others []Raw
	for _, r := range all {
		if isExtra[r.Topic] {
			others = append(others, r)
		} else {
			raws = append(raws, r)
		}
	}
	next := since
	var out []Message
	c.mu.Lock()
	if c.seen == nil {
		c.seen = map[string]time.Time{}
	}
	c.mu.Unlock()
	for _, r := range raws {
		if r.Time > next {
			next = r.Time
		}
		if m, ok := c.accept(r, c.seen); ok {
			out = append(out, m)
		}
	}
	return out, others, next, nil
}

// Subscribe streams verified messages to fn until ctx ends, reconnecting
// with bounded backoff. Topics are recomputed after each reconnect, so a
// subscription crossing midnight follows the rotation.
func (c *Channel) Subscribe(ctx context.Context, since int64, fn func(Message)) {
	delay := 500 * time.Millisecond
	seen := map[string]time.Time{}
	for ctx.Err() == nil {
		start := c.now()
		topics := c.Keys.Topics(start)
		day := Day(start)
		sctx, cancel := context.WithCancel(ctx)
		// Resubscribe at the next UTC midnight.
		next := time.Unix((day+1)*86400, 0)
		t := time.AfterFunc(time.Until(next)+time.Second, cancel)
		err := c.Box.Stream(sctx, topics, since, func(r Raw) {
			if r.Time > since {
				since = r.Time
			}
			if m, ok := c.accept(r, seen); ok {
				fn(m)
			}
		})
		t.Stop()
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			delay = 500 * time.Millisecond
			continue
		}
		var rl *ErrRateLimited
		d := delay
		if errors.As(err, &rl) {
			d = min(rl.RetryAfter, 5*time.Minute)
		}
		sleepCtx(ctx, d)
		if delay < 30*time.Second {
			delay *= 2
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// Decode unmarshals a message body.
func (m Message) Decode(v any) error {
	if len(m.Body) == 0 {
		return errors.New("rendezvous: empty body")
	}
	return json.Unmarshal(m.Body, v)
}
