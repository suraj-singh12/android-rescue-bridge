package personal

// R0.8 phone side of the store-and-forward fallback. Runs inside a visible
// serving window only, when the owner allowed it on the phone and the
// computer's request asked for it. Reads go through the agent's scope
// checks; nothing is written on the phone.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

// FbBudget is persisted by the app between windows.
type FbBudget struct {
	WindowStart int64 `json:"window_start"` // unix ms
	WindowUsed  int64 `json:"window_used"`
	DayStart    int64 `json:"day_start"`
	DayUsed     int64 `json:"day_used"`
	DayMsgs     int   `json:"day_msgs"`
}

func (b *FbBudget) roll(now time.Time) {
	ms := now.UnixMilli()
	if ms-b.WindowStart >= rendezvous.FbPaceMs {
		b.WindowStart, b.WindowUsed = ms, 0
	}
	if ms-b.DayStart >= 24*3600*1000 {
		b.DayStart, b.DayUsed, b.DayMsgs = ms, 0, 0
	}
}

// Allow reports whether n more bytes fit, or when they will.
func (b *FbBudget) Allow(n int64, now time.Time) (bool, int64) {
	b.roll(now)
	if b.DayUsed+n > rendezvous.FbPerDay || b.DayMsgs >= rendezvous.FbMsgsPerDay {
		return false, b.DayStart + 24*3600*1000
	}
	if b.WindowUsed+n > rendezvous.FbPerWindow {
		return false, b.WindowStart + rendezvous.FbPaceMs
	}
	return true, 0
}

// FbGap spaces uploads to ntfy.sh's request refill rate (one request per
// 5 s after a 60-request burst), so the fallback never meets rate limits
// by design. Tests with an in-memory mailbox shorten it.
var FbGap = 5 * time.Second

// Fallback serves one job's mailbox fallback requests.
type Fallback struct {
	Agent  *phone.Agent
	Ch     *rendezvous.Channel
	Job    string
	Budget FbBudget
	// Event receives progress (budget) for the app to persist.
	Event func(map[string]any)

	mu    sync.Mutex
	queue chan rendezvous.Message
	last  time.Time
}

func (f *Fallback) pace(ctx context.Context) {
	if wait := FbGap - time.Since(f.last); wait > 0 && !f.last.IsZero() {
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
		}
	}
	f.last = time.Now()
}

// Start begins serving; Offer passes it the job's mailbox messages.
func (f *Fallback) Start(ctx context.Context) {
	f.queue = make(chan rendezvous.Message, 16)
	go f.run(ctx)
}

func (f *Fallback) event(m map[string]any) {
	if f.Event != nil {
		f.Event(m)
	}
}

// offer passes a message from the session's mailbox subscription.
func (f *Fallback) Offer(m rendezvous.Message) {
	select {
	case f.queue <- m:
	default:
	}
}

func (f *Fallback) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-f.queue:
			switch m.Type {
			case rendezvous.TFbList:
				f.list(ctx, m)
			case rendezvous.TFbGet:
				f.get(ctx, m)
			}
		}
	}
}

func (f *Fallback) send(ctx context.Context, typ string, body any) {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_ = f.Ch.Send(c, typ, f.Job, body, 3*time.Hour)
}

func (f *Fallback) list(ctx context.Context, m rendezvous.Message) {
	var req rendezvous.FbList
	if m.Decode(&req) != nil {
		return
	}
	ents, truncated, err := f.Agent.FallbackList(req.Scopes, req.Exts, req.Max)
	if err != nil {
		f.send(ctx, rendezvous.TFbError, rendezvous.FbError{Code: "listing"})
		return
	}
	// Smallest first: most files fit the budget soonest.
	sort.SliceStable(ents, func(a, b int) bool { return ents[a].Size < ents[b].Size })
	plain, _ := json.Marshal(ents)
	for len(plain) > rendezvous.MaxFile-1024 && len(ents) > 0 {
		ents, truncated = ents[:len(ents)*3/4], true
		plain, _ = json.Marshal(ents)
	}
	ct, sum, err := rendezvous.SealFile(f.Ch.Keys, f.Job, "listing", plain)
	if err != nil {
		return
	}
	c, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := f.Ch.SendFile(c, rendezvous.TFbListing, f.Job,
		rendezvous.FbListing{SHA256: sum, Count: len(ents), Truncated: truncated}, 3*time.Hour, "l", ct); err != nil {
		f.event(map[string]any{"type": "log", "msg": "fallback: listing upload failed"})
	}
}

func (f *Fallback) get(ctx context.Context, m rendezvous.Message) {
	var req rendezvous.FbGet
	if m.Decode(&req) != nil || len(req.Items) > 512 {
		return
	}
	for _, it := range req.Items {
		if ctx.Err() != nil || f.Agent.State() != phone.StateActive {
			return
		}
		if it.Size > rendezvous.FbMaxFile {
			f.send(ctx, rendezvous.TFbError, rendezvous.FbError{Scope: it.Scope, Path: it.Path, Code: "too_large"})
			continue
		}
		for off := it.Offset; off < it.Size || (it.Size == 0 && off == 0); {
			n := int64(rendezvous.FbChunkSize)
			if rest := it.Size - off; rest < n {
				n = rest
			}
			f.mu.Lock()
			ok, after := f.Budget.Allow(n, time.Now())
			f.mu.Unlock()
			if !ok {
				reason := "pacing"
				if after-time.Now().UnixMilli() > rendezvous.FbPaceMs {
					reason = "budget"
				}
				f.send(ctx, rendezvous.TFbPause, rendezvous.FbPause{Reason: reason, After: after})
				return
			}
			data, err := f.Agent.FallbackRead(it.Scope, it.Path, off, int(n), it.Size, it.Mtime)
			if err != nil {
				code := "unavailable"
				var pe *proto.Error
				if errors.As(err, &pe) {
					code = pe.Code
				}
				f.send(ctx, rendezvous.TFbError, rendezvous.FbError{Scope: it.Scope, Path: it.Path, Code: code})
				break
			}
			ch := rendezvous.FbChunk{FbItem: rendezvous.FbItem{Scope: it.Scope, Path: it.Path, Offset: off, Size: it.Size, Mtime: it.Mtime}, Len: len(data)}
			if off+n >= it.Size {
				if ch.FileSHA, err = f.Agent.FallbackHash(it.Scope, it.Path, it.Size, it.Mtime); err != nil {
					f.send(ctx, rendezvous.TFbError, rendezvous.FbError{Scope: it.Scope, Path: it.Path, Code: proto.ErrSourceChanged})
					break
				}
			}
			ct, sum, err := rendezvous.SealFile(f.Ch.Keys, f.Job, rendezvous.FileLabel(it.Scope, it.Path, off), data)
			if err != nil {
				return
			}
			ch.SHA256 = sum
			f.pace(ctx)
			c, cancel := context.WithTimeout(ctx, 2*time.Minute)
			err = f.Ch.SendFile(c, rendezvous.TFbChunk, f.Job, ch, 3*time.Hour, "c", ct)
			cancel()
			if err != nil {
				var rl *rendezvous.ErrRateLimited
				if errors.As(err, &rl) {
					f.send(ctx, rendezvous.TFbPause, rendezvous.FbPause{Reason: "budget", After: time.Now().Add(rl.RetryAfter).UnixMilli()})
				}
				return
			}
			f.mu.Lock()
			f.Budget.WindowUsed += int64(len(ct))
			f.Budget.DayUsed += int64(len(ct))
			f.Budget.DayMsgs++
			b := f.Budget
			f.mu.Unlock()
			f.event(map[string]any{"type": "fallback", "budget": b})
			off += n
			if it.Size == 0 {
				break
			}
		}
	}
}
