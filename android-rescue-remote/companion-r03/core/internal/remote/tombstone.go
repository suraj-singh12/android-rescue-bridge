package remote

// R0.8 (R7-1). ntfy.sh keeps messages for 12 hours, so a phone that is
// offline longer could miss "forget" or an emergency stop. The Mac keeps
// already-sealed copies (no keys) and reposts them every six hours while
// the app runs: forget for 30 days, emergency stop for 7 days.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// Notice is one pre-sealed message to repost on its topic.
type Notice struct {
	Servers []string `json:"servers"`
	Topic   string   `json:"topic"`
	Text    string   `json:"text"`
	From    int64    `json:"from"`  // unix s: first day it applies
	Until   int64    `json:"until"` // unix s
	Kind    string   `json:"kind"`  // forget | stop
}

// Tombstones is the on-disk list.
type Tombstones struct {
	Path string
	mu   sync.Mutex
}

func (t *Tombstones) load() []Notice {
	var ns []Notice
	if b, err := os.ReadFile(t.Path); err == nil {
		_ = json.Unmarshal(b, &ns)
	}
	return ns
}

func (t *Tombstones) save(ns []Notice) error {
	b, _ := json.Marshal(ns)
	if err := os.MkdirAll(filepath.Dir(t.Path), 0o700); err != nil {
		return err
	}
	tmp := t.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, t.Path)
}

// Add appends notices.
func (t *Tombstones) Add(ns ...Notice) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.save(append(t.load(), ns...))
}

// Due returns notices that apply now and drops expired ones.
func (t *Tombstones) Due(now time.Time) []Notice {
	t.mu.Lock()
	defer t.mu.Unlock()
	var keep, due []Notice
	for _, n := range t.load() {
		if now.Unix() >= n.Until {
			continue
		}
		keep = append(keep, n)
		if now.Unix() >= n.From {
			due = append(due, n)
		}
	}
	_ = t.save(keep)
	return due
}

// ForgetNotices pre-seals a forget message for each of the next days.
// Each copy is valid for the type's 30-day limit from now and is posted
// only on its own day's topic.
func ForgetNotices(d Device, days int, now time.Time) ([]Notice, error) {
	ch := d.Channel(nil)
	var out []Notice
	base := rendezvous.Day(now)
	for i := 0; i < days; i++ {
		day := base + int64(i)
		topic := ch.Keys.Topic(day)
		w, err := rendezvous.Seal(ch.Keys, topic, ch.Signer, rendezvous.Header{Type: rendezvous.TForget, From: rendezvous.RoleMac,
			ID: rendezvous.NewID(), TS: now.UnixMilli(), Exp: now.Add(30 * 24 * time.Hour).UnixMilli()})
		if err != nil {
			return nil, err
		}
		out = append(out, Notice{Servers: d.Servers, Topic: topic, Text: w, From: day * 86400, Until: (day + 1) * 86400, Kind: "forget"})
	}
	return out, nil
}

// StopNotice keeps an emergency stop reposted for seven days.
func StopNotice(servers []string, code string, now time.Time) (Notice, error) {
	k, err := rendezvous.DeriveStopKeys(code)
	if err != nil {
		return Notice{}, err
	}
	rec := &recordBox{}
	if err := rendezvous.PostStop(context.Background(), rec, code, now); err != nil {
		return Notice{}, err
	}
	return Notice{Servers: servers, Topic: k.Topic, Text: rec.text, From: now.Unix(), Until: now.Add(7 * 24 * time.Hour).Unix(), Kind: "stop"}, nil
}

type recordBox struct{ text string }

func (r *recordBox) Post(_ context.Context, _ string, text string) error { r.text = text; return nil }
func (r *recordBox) Poll(context.Context, []string, int64) ([]rendezvous.Raw, error) {
	return nil, nil
}
func (r *recordBox) Stream(context.Context, []string, int64, func(rendezvous.Raw)) error { return nil }
func (r *recordBox) Name() string                                                        { return "record" }

// Repost posts due notices now and then every interval until ctx ends.
func (t *Tombstones) Repost(ctx context.Context, every time.Duration, logf func(string, ...any)) {
	if every <= 0 {
		every = 6 * time.Hour
	}
	for {
		for _, n := range t.Due(time.Now()) {
			box, err := rendezvous.OpenServers(n.Servers)
			if err != nil {
				continue
			}
			pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			if err := box.Post(pctx, n.Topic, n.Text); err != nil && logf != nil {
				logf("repost %s: %v", n.Kind, err)
			}
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
