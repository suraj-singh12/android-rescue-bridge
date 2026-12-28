package remote

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// Status is what My Devices shows for one phone.
type Status struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	State        string               `json:"state"` // online | offline | serving | paused | restricted | off | removed | unknown
	LastSeen     int64                `json:"last_seen"`     // unix ms of the newest phone message
	NextExpected int64                `json:"next_expected"` // unix ms, 0 unknown
	Presence     *rendezvous.Presence `json:"presence,omitempty"`
	PresenceAt   int64                `json:"presence_at,omitempty"` // unix ms of that report
	Serving      string               `json:"serving,omitempty"` // job currently served
	ServingUntil int64                `json:"serving_until,omitempty"`
	Explain      string               `json:"explain"`
	Mailbox      string               `json:"mailbox"` // ok | unreachable | rate_limited
	// Wake is the phone's instant-wake registration (R0.8). It is a
	// capability URL: kept in the 0600 state file, never shown.
	Wake *rendezvous.Wake `json:"wake,omitempty"`
}

// Tracker follows one device's mailbox and keeps the latest status. It
// also fans out job-related messages to running jobs.
type Tracker struct {
	Dev     Device
	Box     rendezvous.Mailbox
	Dir     string // where the last status is kept (no secrets)
	Now     func() time.Time
	ch      *rendezvous.Channel
	mu      sync.Mutex
	st      Status
	subs    map[int]func(rendezvous.Message)
	nextSub int
}

func (t *Tracker) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// NewTracker loads the previous status (last seen survives restarts).
func NewTracker(d Device, box rendezvous.Mailbox, dir string) *Tracker {
	t := &Tracker{Dev: d, Box: box, Dir: dir, subs: map[int]func(rendezvous.Message){}}
	t.ch = d.Channel(box)
	t.st = Status{ID: d.ID, Name: d.Name, State: "unknown", Mailbox: "ok"}
	if dir != "" {
		if b, err := os.ReadFile(t.path()); err == nil {
			var s Status
			if json.Unmarshal(b, &s) == nil && s.ID == d.ID {
				t.st = s
				t.st.Name = d.Name
			}
		}
	}
	return t
}

func (t *Tracker) path() string { return filepath.Join(t.Dir, "status-"+t.Dev.ID+".json") }

// Channel exposes the sealed channel (jobs post through it).
func (t *Tracker) Channel() *rendezvous.Channel { return t.ch }

// Status returns the current status with freshness applied.
func (t *Tracker) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.st
	s.State, s.Explain, s.NextExpected = classify(s, t.now())
	return s
}

func classify(s Status, now time.Time) (string, string, int64) {
	if s.State == "removed" {
		return "removed", "The phone removed this computer. Pair again on the phone to recover.", 0
	}
	if s.Serving != "" && s.ServingUntil > now.UnixMilli() {
		return "serving", "The phone is reachable for a recovery now.", 0
	}
	if s.Presence == nil {
		return "unknown", "No check-in received yet. Phones check in about every 15 minutes when Android allows.", 0
	}
	p := s.Presence
	interval := time.Duration(p.CheckinS) * time.Second
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	next := time.UnixMilli(s.LastSeen).Add(interval)
	switch p.State {
	case "off":
		return "off", "Ongoing recovery is turned off on the phone.", 0
	case "paused":
		return "paused", "Ongoing recovery is paused on the phone.", 0
	case "restricted":
		return "restricted", restrictionText(p.Restrictions), next.UnixMilli()
	}
	// Presence is reported at most hourly; check-ins in between are silent.
	if now.Sub(time.UnixMilli(s.LastSeen)) <= time.Hour+2*interval {
		switch {
		case s.Wake != nil:
			return "online", "Checking in. Instant wake is set up, so a request usually reaches the phone within a minute.", next.UnixMilli()
		case p.Fast:
			return "online", "Charging: the phone checks about every 5 minutes.", next.UnixMilli()
		}
		return "online", "Checking in. A request is answered at the next check-in, usually within 15–20 minutes.", next.UnixMilli()
	}
	return "offline", "No recent check-in. The phone may be off, without network, in deep battery saving or force-stopped. A request will wait.", next.UnixMilli()
}

func restrictionText(rs []string) string {
	m := map[string]string{
		"battery_saver": "Battery Saver is on, so Android may delay checks.",
		"notifications": "Notifications for Companion are off, so it cannot show that recovery is active.",
		"folders":       "A folder permission ended on the phone.",
		"battery":       "Battery optimisation may delay check-ins for hours.",
		"background":    "Background use is restricted for Companion.",
		"data_saver":    "Data Saver may block background network use.",
		"low_battery":   "The phone battery is low.",
	}
	for _, r := range rs {
		if t, ok := m[r]; ok {
			return t
		}
	}
	return "The phone reports a restriction."
}

// Subscribe registers fn for every verified phone message. It returns
// a cancel function.
func (t *Tracker) Subscribe(fn func(rendezvous.Message)) func() {
	t.mu.Lock()
	id := t.nextSub
	t.nextSub++
	t.subs[id] = fn
	t.mu.Unlock()
	return func() { t.mu.Lock(); delete(t.subs, id); t.mu.Unlock() }
}

func (t *Tracker) observe(m rendezvous.Message) {
	t.mu.Lock()
	if m.TS > t.st.LastSeen {
		t.st.LastSeen = m.TS
	}
	switch m.Type {
	case rendezvous.TPresence:
		var p rendezvous.Presence
		if m.Decode(&p) == nil && m.TS >= t.st.PresenceAt {
			t.st.Presence = &p
			t.st.PresenceAt = m.TS
			if p.State != "serving" {
				t.st.Serving = ""
			}
		}
	case rendezvous.TServing:
		var s rendezvous.Serving
		if m.Decode(&s) == nil {
			t.st.Serving, t.st.ServingUntil = m.Job, s.Until
		}
	case rendezvous.TEnded, rendezvous.TStopped:
		if t.st.Serving == m.Job {
			t.st.Serving = ""
		}
	case rendezvous.TRevoked:
		t.st.State = "removed"
	case rendezvous.TWake:
		var w rendezvous.Wake
		if m.Decode(&w) == nil {
			if w.Endpoint == "" {
				t.st.Wake = nil
			} else {
				t.st.Wake = &w
			}
		}
	}
	subs := make([]func(rendezvous.Message), 0, len(t.subs))
	for _, f := range t.subs {
		subs = append(subs, f)
	}
	t.save()
	t.mu.Unlock()
	for _, f := range subs {
		f(m)
	}
}

func (t *Tracker) save() {
	if t.Dir == "" {
		return
	}
	b, _ := json.Marshal(t.st)
	_ = os.MkdirAll(t.Dir, 0o700)
	tmp := t.path() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, t.path())
	}
}

// Run polls the cache once, then follows the stream until ctx ends.
func (t *Tracker) Run(ctx context.Context) {
	since := int64(0)
	msgs, next, err := t.ch.Poll(ctx, since)
	t.setMailbox(err)
	for _, m := range msgs {
		t.observe(m)
	}
	since = next
	t.ch.Subscribe(ctx, since, t.observe)
}

func (t *Tracker) setMailbox(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch err.(type) {
	case nil:
		t.st.Mailbox = "ok"
	case *rendezvous.ErrRateLimited:
		t.st.Mailbox = "rate_limited"
	default:
		t.st.Mailbox = "unreachable"
	}
}
