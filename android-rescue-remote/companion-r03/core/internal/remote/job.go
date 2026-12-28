package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/wakepush"
)

// Filters for Quick Rescue. "selected" uses Spec.Items only.
var filterExt = map[string][]string{
	"photos":    {".jpg", ".jpeg", ".png", ".heic", ".heif", ".webp", ".gif", ".dng", ".raw"},
	"videos":    {".mp4", ".mov", ".3gp", ".mkv", ".webm", ".avi", ".m4v"},
	"documents": {".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".odt", ".ods", ".rtf", ".csv", ".md", ".epub"},
	"audio":     {".mp3", ".m4a", ".aac", ".wav", ".ogg", ".opus", ".flac", ".amr"},
}

// Filters lists the accepted Quick Rescue filters.
func Filters() []string {
	return []string{"all", "photos", "videos", "documents", "audio", "selected", "browse", "live"}
}

// Matches reports whether a file name belongs to a Quick Rescue filter.
func Matches(filter, name string) bool { return matches(filter, path.Base(name)) }

func matches(filter, name string) bool {
	if filter == "" || filter == "all" || filter == "browse" || filter == "live" {
		return true
	}
	ext := strings.ToLower(path.Ext(name))
	for _, e := range filterExt[filter] {
		if e == ext {
			return true
		}
	}
	return false
}

// Spec describes one job chosen by the owner on the computer.
type Spec struct {
	ID         string         `json:"id"`
	Device     string         `json:"device"`
	Kind       string         `json:"kind"`   // recover | backup
	Filter     string         `json:"filter"` // all | photos | videos | documents | audio | selected
	Scopes     []string       `json:"scopes,omitempty"`
	Items      []desktop.Item `json:"items,omitempty"`
	Dest       string         `json:"dest"`
	Created    int64          `json:"created"`
	ValidS     int            `json:"valid_s"`               // request validity, default 3 days
	LimitBytes int64          `json:"limit_bytes,omitempty"` // backup storage limit
	// Fallback allows the slow encrypted mailbox path for small files when
	// no direct connection is possible (R0.8, the phone must also allow it).
	Fallback bool `json:"fallback,omitempty"`
	// R0.9 restores from saved copies (Kind "restore"): the snapshot and
	// where it is kept ("mac" or "offmac"). The phone is not involved.
	Snapshot string `json:"snapshot,omitempty"`
	Source   string `json:"source,omitempty"`
	SavedAt  int64  `json:"saved_at,omitempty"` // snapshot time, unix ms
}

// KindRestore restores files from saved copies on the computer (R0.9).
// It never reaches the phone, so it is not a rendezvous job kind.
const KindRestore = "restore"

// Item states.
const (
	ItemPending = "pending"
	ItemDone    = "done"
	ItemFailed  = "failed"
	ItemSkipped = "skipped" // unchanged since the last verified backup
)

// ItemState is the journal entry for one file.
type ItemState struct {
	Scope   string `json:"scope"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Mtime   int64  `json:"mtime"`
	State   string `json:"state"`
	SavedAs string `json:"saved_as,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Err     string `json:"error,omitempty"`
	Tries   int    `json:"tries,omitempty"`
	Via     string `json:"via,omitempty"` // direct | mailbox
}

// Job phases.
const (
	PhaseWaiting    = "waiting"    // request posted, phone not reachable yet
	PhaseConnecting = "connecting" // phone serving, establishing a path
	PhaseListing    = "listing"
	PhaseChoosing   = "choosing" // browse: the owner picks files on the computer
	PhaseFallback   = "fallback" // R0.8: slow encrypted mailbox path
	PhaseLive       = "live"     // R0.10: connected; the owner browses or manages files
	PhaseCopying    = "copying"
	PhaseComplete   = "complete"
	PhaseStopped    = "stopped" // owner pressed Stop on the phone
	PhaseRemoved    = "removed" // phone removed this computer
	PhasePaused     = "paused"  // paused or interrupted on the computer
	PhaseCancelled  = "cancelled"
	PhaseFailed     = "failed"
)

// Journal is the persistent record of a job. It contains file names and
// is private to the computer owner; it is never part of public evidence.
type Journal struct {
	Spec       Spec        `json:"spec"`
	Phase      string      `json:"phase"`
	Reason     string      `json:"reason,omitempty"`
	Listed     bool        `json:"listed"`
	Items      []ItemState `json:"items"`
	Connects   int         `json:"connects"`
	Windows    int         `json:"windows"`
	Paths      []string    `json:"paths,omitempty"`
	Started    int64       `json:"started"`
	Updated    int64       `json:"updated"`
	Finished   int64       `json:"finished,omitempty"`
	FirstByte  int64       `json:"first_connect,omitempty"`
	Chosen     bool        `json:"chosen,omitempty"`
	WentLive   bool        `json:"went_live,omitempty"` // R0.10: a live session was opened
	// LastError explains why the last window did not finish (R0.8).
	LastError string `json:"last_error,omitempty"`
	Wakes     int    `json:"wakes,omitempty"`
	LastWindow string      `json:"last_window_end,omitempty"`
	mu         sync.Mutex
}

// Totals summarises the journal for progress displays.
type Totals struct {
	Files        int   `json:"files"`
	Done         int   `json:"done"`
	Failed       int   `json:"failed"`
	Skipped      int   `json:"skipped"`
	Pending      int   `json:"pending"`
	Bytes        int64 `json:"bytes"`
	BytesDone    int64 `json:"bytes_done"`
	BytesSkipped int64 `json:"bytes_skipped"`
}

// Totals counts item states.
func (j *Journal) Totals() Totals {
	j.mu.Lock()
	defer j.mu.Unlock()
	var t Totals
	for _, it := range j.Items {
		t.Files++
		t.Bytes += it.Size
		switch it.State {
		case ItemDone:
			t.Done++
			t.BytesDone += it.Size
		case ItemFailed:
			t.Failed++
		case ItemSkipped:
			t.Skipped++
			t.BytesSkipped += it.Size
		default:
			t.Pending++
		}
	}
	return t
}

func journalPath(dest, id string) string { return filepath.Join(dest, ".arr-jobs", id+".json") }

// Save writes the journal atomically.
func (j *Journal) Save() error {
	j.mu.Lock()
	j.Updated = time.Now().UnixMilli()
	b, err := json.MarshalIndent(j, "", " ")
	j.mu.Unlock()
	if err != nil {
		return err
	}
	p := journalPath(j.Spec.Dest, j.Spec.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// LoadJournal reads a saved journal.
func LoadJournal(dest, id string) (*Journal, error) {
	b, err := os.ReadFile(journalPath(dest, id))
	if err != nil {
		return nil, err
	}
	j := &Journal{}
	if err := json.Unmarshal(b, j); err != nil {
		return nil, errors.New("job journal is damaged")
	}
	return j, nil
}

// NewJournal validates a spec and creates its journal.
func NewJournal(s Spec) (*Journal, error) {
	if s.ID == "" {
		s.ID = rendezvous.NewID()
	}
	if s.Kind != rendezvous.KindRecover && s.Kind != rendezvous.KindBackup && s.Kind != KindRestore && s.Kind != rendezvous.KindManage {
		return nil, errors.New("unknown job kind")
	}
	if s.Kind == rendezvous.KindManage {
		s.Filter = "live"
	}
	if s.Kind == KindRestore && s.Snapshot == "" {
		return nil, errors.New("choose a saved copy")
	}
	ok := false
	for _, f := range Filters() {
		ok = ok || f == s.Filter
	}
	if !ok {
		return nil, errors.New("unknown filter")
	}
	if s.Filter == "selected" && len(s.Items) == 0 {
		return nil, errors.New("select at least one file")
	}
	if s.Dest == "" || !filepath.IsAbs(s.Dest) {
		return nil, errors.New("destination must be an absolute folder")
	}
	if s.ValidS <= 0 || s.ValidS > 7*86400 {
		s.ValidS = 3 * 86400
	}
	s.Created = time.Now().UnixMilli()
	j := &Journal{Spec: s, Phase: PhaseWaiting, Started: s.Created}
	if s.Filter == "selected" {
		for _, it := range s.Items {
			j.Items = append(j.Items, ItemState{Scope: it.Scope, Path: it.Path, State: ItemPending})
		}
		j.Listed = true
	}
	return j, j.Save()
}

// Runner executes jobs for one tracked device.
type Runner struct {
	Tracker *Tracker
	Direct  transport.DirectConfig
	Lanes   int
	Logf    func(string, ...any)
	// OnUpdate is called after every journal change (UI refresh).
	OnUpdate func(*Journal)
	// RepostEvery re-publishes a waiting request so the mailbox cache
	// (12 h on ntfy.sh) always holds it.
	RepostEvery time.Duration
	// RetryFirst overrides the first retry delay after a failed post (tests).
	RetryFirst time.Duration
	// Batch is how many files are copied between journal saves.
	Batch int
	// FreeSpace reports available bytes at a path (overridable in tests).
	FreeSpace func(string) (int64, error)
	// Choose is called for browse jobs after listing, while connected. It
	// returns the owner's selection (nil = cancel the job).
	Choose func(ctx context.Context, j *Journal) ([]desktop.Item, error)
	// WakeClient sends instant-wake hints (nil: default client).
	WakeClient *http.Client
	// Mapper adds router port-mapping candidates (R0.8); nil disables.
	Mapper *Mapper
	// TCP opens a passive ICE-TCP listener per window (R0.8).
	TCP bool
	// Dial overrides the transport (tests); nil uses ICE via the mailbox.
	Dial func(ctx context.Context, job string) (net.Conn, desktop.PathInfo, error)
	// Live keeps an interactive session open after connecting (R0.10 live
	// browsing, filter "live", and file management, kind "manage").
	// Returning nil completes the job; the phone's window then ends.
	Live func(ctx context.Context, j *Journal, c *desktop.Client) error
	// DoneBody returns the body of the "done" message for a completed job
	// (R0.9: a rendezvous.SavedCopy for preventive copies); nil sends none.
	DoneBody func(j *Journal) any
}

// SavedCopyOf summarises a completed preventive copy for the phone.
func SavedCopyOf(j *Journal, versions, offMac bool) *rendezvous.SavedCopy {
	if j.Spec.Kind != rendezvous.KindBackup {
		return nil
	}
	t := j.Totals()
	return &rendezvous.SavedCopy{At: time.Now().UnixMilli(), Files: t.Done + t.Skipped, Bytes: t.BytesDone + t.BytesSkipped,
		Complete: t.Failed == 0 && t.Pending == 0, Versions: versions, OffMac: offMac}
}

func (r *Runner) logf(f string, a ...any) {
	if r.Logf != nil {
		r.Logf(f, a...)
	}
}

func (r *Runner) update(j *Journal) {
	_ = j.Save()
	if r.OnUpdate != nil {
		r.OnUpdate(j)
	}
}

func (j *Journal) setPhase(p, reason string) {
	j.mu.Lock()
	j.Phase, j.Reason = p, reason
	if p == PhaseComplete || p == PhaseStopped || p == PhaseRemoved || p == PhaseCancelled || p == PhaseFailed {
		j.Finished = time.Now().UnixMilli()
	}
	j.mu.Unlock()
}

// SetPhase sets the phase and reason. R0.9 saved-copy restores run
// outside the Runner and use it with Mutate.
func (j *Journal) SetPhase(p, reason string) { j.setPhase(p, reason) }

// Mutate runs f while holding the journal lock. f must not call other
// locking Journal methods.
func (j *Journal) Mutate(f func(j *Journal)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f(j)
}

// Terminal reports whether the job will not continue by itself.
func (j *Journal) Terminal() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	switch j.Phase {
	case PhaseComplete, PhaseStopped, PhaseRemoved, PhaseCancelled, PhaseFailed:
		return true
	}
	return false
}

func (r *Runner) request(ctx context.Context, j *Journal) error {
	ch := r.Tracker.Channel()
	ttl := time.Duration(j.Spec.ValidS)*time.Second - time.Since(time.UnixMilli(j.Spec.Created))
	if ttl <= time.Minute {
		return errors.New("request validity ended")
	}
	if err := ch.Send(ctx, rendezvous.TRequest, j.Spec.ID, rendezvous.Request{Kind: j.Spec.Kind, Scopes: j.Spec.Scopes, Created: j.Spec.Created, Fallback: j.Spec.Fallback}, ttl); err != nil {
		return err
	}
	r.wake(ctx, j)
	return nil
}

// wake sends the optional instant-wake hint after a request is posted.
func (r *Runner) wake(ctx context.Context, j *Journal) {
	st := r.Tracker.Status()
	if st.Wake == nil || st.Wake.Endpoint == "" {
		return
	}
	err := wakepush.Send(ctx, r.WakeClient, wakepush.Target{Endpoint: st.Wake.Endpoint, P256dh: st.Wake.P256dh, Auth: st.Wake.Auth}, 30*time.Minute)
	j.mu.Lock()
	if err == nil {
		j.Wakes++
	}
	j.mu.Unlock()
	if err != nil {
		r.logf("wake: %v", err)
	}
}

// ErrStopped and friends are terminal job outcomes.
var (
	ErrStoppedOnPhone = errors.New("stopped on the phone")
	ErrRemoved        = errors.New("the phone removed this computer")
	ErrDeclined       = errors.New("the phone's owner declined the request")
)

// Run drives a job until it completes, becomes terminal or ctx ends
// (paused). It can be called again later with the same journal.
func (r *Runner) Run(ctx context.Context, j *Journal) error {
	if j.Terminal() {
		return nil
	}
	if r.RepostEvery <= 0 {
		// Hourly while waiting: a lost or expired post costs at most an
		// hour, about 24 extra messages per waiting day.
		r.RepostEvery = time.Hour
	}
	if r.Batch <= 0 {
		r.Batch = 32
	}
	events := make(chan rendezvous.Message, 64)
	fbEvents := make(chan rendezvous.Message, 256)
	cancelSub := r.Tracker.Subscribe(func(m rendezvous.Message) {
		if m.Job == j.Spec.ID && len(m.Type) > 3 && m.Type[:3] == "fb_" {
			select {
			case fbEvents <- m:
			default:
			}
			return
		}
		if m.Job == j.Spec.ID || m.Type == rendezvous.TRevoked || m.Type == rendezvous.TPresence {
			select {
			case events <- m:
			default:
			}
		}
	})
	defer cancelSub()
	// Until the request is accepted by the mailbox, retry with bounded
	// backoff (15 s doubling to 10 min) instead of waiting for the repost.
	posted := false
	retry := 15 * time.Second
	if r.RetryFirst > 0 {
		retry = r.RetryFirst
	}
	retryT := time.NewTimer(0)
	defer retryT.Stop()
	j.setPhase(PhaseWaiting, "")
	r.update(j)
	repost := time.NewTicker(r.RepostEvery)
	defer repost.Stop()
	// A serving window may already be open (status from the cache).
	if st := r.Tracker.Status(); st.Serving == j.Spec.ID {
		select {
		case events <- rendezvous.Message{Header: rendezvous.Header{Type: rendezvous.TServing, Job: j.Spec.ID}}:
		default:
		}
	}
	for {
		select {
		case <-ctx.Done():
			j.setPhase(PhasePaused, "paused on this computer")
			r.update(j)
			return ctx.Err()
		case <-retryT.C:
			if posted {
				continue
			}
			if err := r.request(ctx, j); err != nil {
				if ctx.Err() != nil {
					continue
				}
				j.setPhase(PhaseWaiting, "mailbox "+classifyMailbox(err)+"; retrying in "+retry.String())
				r.update(j)
				retryT.Reset(retry)
				retry = min(retry*2, 10*time.Minute)
				continue
			}
			posted = true
			if p, reason := j.PhaseReason(); p == PhaseWaiting && reason != "" {
				j.setPhase(PhaseWaiting, "")
				r.update(j)
			}
		case <-repost.C:
			if err := r.request(ctx, j); err != nil && ctx.Err() == nil {
				posted = false
				retry = 15 * time.Second
				retryT.Reset(0)
			}
		case m := <-events:
			switch m.Type {
			case rendezvous.TRevoked:
				j.setPhase(PhaseRemoved, ErrRemoved.Error())
				r.update(j)
				return ErrRemoved
			case rendezvous.TStopped:
				j.setPhase(PhaseStopped, ErrStoppedOnPhone.Error())
				r.update(j)
				return ErrStoppedOnPhone
			case rendezvous.TEnded:
				var e rendezvous.Ended
				_ = m.Decode(&e)
				j.mu.Lock()
				j.LastWindow = e.Reason
				j.mu.Unlock()
				if e.Reason == "stopped" {
					j.setPhase(PhaseStopped, ErrStoppedOnPhone.Error())
					r.update(j)
					return ErrStoppedOnPhone
				}
				if e.Reason == "declined" {
					j.setPhase(PhaseStopped, ErrDeclined.Error())
					r.update(j)
					return ErrDeclined
				}
				r.update(j)
			case rendezvous.TServing:
				complete, err := r.window(ctx, j, events, fbEvents)
				if ctx.Err() != nil {
					j.setPhase(PhasePaused, "paused on this computer")
					r.update(j)
					return ctx.Err()
				}
				if errors.Is(err, ErrStoppedOnPhone) || errors.Is(err, ErrRemoved) {
					return err
				}
				if complete {
					var body any
					if r.DoneBody != nil {
						body = r.DoneBody(j)
					}
					_ = r.Tracker.Channel().Send(ctx, rendezvous.TDone, j.Spec.ID, body, 7*24*time.Hour)
					j.setPhase(PhaseComplete, "")
					r.update(j)
					return nil
				}
				if err != nil && j.Terminal() {
					return err
				}
				if j.Spec.Kind == rendezvous.KindManage {
					// The owner approved one window; never re-ask by itself.
					_ = r.Tracker.Channel().Send(ctx, rendezvous.TDone, j.Spec.ID, nil, 7*24*time.Hour)
					j.mu.Lock()
					live := j.WentLive
					j.mu.Unlock()
					if live {
						j.setPhase(PhaseComplete, "file-management session ended")
					} else {
						j.setPhase(PhaseFailed, "could not connect to the phone; ask again")
					}
					r.update(j)
					return err
				}
				reason := "waiting for the phone's next check-in"
				if err != nil {
					j.mu.Lock()
					j.LastError = reasonOf(err)
					j.mu.Unlock()
					reason = "connection ended (" + reasonOf(err) + "); waiting for the phone's next check-in"
				}
				j.setPhase(PhaseWaiting, reason)
				r.update(j)
			}
		}
	}
}

func classifyMailbox(err error) string {
	var rl *rendezvous.ErrRateLimited
	if errors.As(err, &rl) {
		return "rate limited"
	}
	return "unreachable"
}

func reasonOf(err error) string {
	var pe *proto.Error
	switch {
	case errors.As(err, &pe):
		return pe.Code
	case errors.Is(err, transport.ErrNoPath), errors.Is(err, transport.ErrICEFailed), strings.Contains(err.Error(), "ICE failed"):
		return "no direct path between these networks"
	case errors.Is(err, desktop.ErrGaveUp):
		return "connection lost"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case strings.Contains(err.Error(), "fallback"), strings.Contains(err.Error(), "mailbox"), strings.Contains(err.Error(), "direct connection"):
		return err.Error()
	}
	return "unavailable"
}

func (r *Runner) strategy(job string, tcp ice.TCPMux) *transport.Strategy {
	ch := r.Tracker.Channel()
	d := r.Direct
	d.MaxCandidates = 12
	if r.Mapper != nil && d.Augment == nil {
		d.Augment = r.Mapper.Augment
	}
	if tcp != nil {
		d.TCPMux = tcp
	}
	if d.ConnectTimeout <= 0 {
		d.ConnectTimeout = 25 * time.Second
	}
	return &transport.Strategy{P2P: &d, Phone: r.Tracker.Dev.Pin, P2PTimeout: 40 * time.Second,
		Signal: func(ctx context.Context) (transport.Signaler, error) { return transport.DialMailboxSignal(ctx, ch, job) }}
}

// window runs one serving window: connect, list if needed, copy.
func (r *Runner) window(ctx context.Context, j *Journal, events, fbEvents <-chan rendezvous.Message) (bool, error) {
	dev := r.Tracker.Dev
	j.mu.Lock()
	j.Windows++
	j.mu.Unlock()
	j.setPhase(PhaseConnecting, "")
	r.update(j)
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stopErr error
	var stopMu sync.Mutex
	var client *desktop.Client
	var strat *transport.Strategy
	dial := func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
		if r.Dial != nil {
			return r.Dial(ctx, j.Spec.ID)
		}
		c, res, err := strat.Dial(ctx)
		if err != nil {
			return nil, desktop.PathInfo{}, err
		}
		return c, desktop.PathInfo{Kind: res.Kind, Detail: res.Detail}, nil
	}
	var err error
	client, err = desktop.New(desktop.Config{Invite: dev.Invite(), PersonalSeed: dev.Seed, Name: "Rescue on Mac",
		ReconnectWindow: 90 * time.Second, Logf: r.Logf, Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
			c, info, err := dial(ctx)
			if err == nil {
				j.mu.Lock()
				j.Connects++
				if j.FirstByte == 0 {
					j.FirstByte = time.Now().UnixMilli()
				}
				j.Paths = append(j.Paths, info.Kind+":"+info.Detail)
				if len(j.Paths) > 32 {
					j.Paths = j.Paths[len(j.Paths)-32:]
				}
				j.mu.Unlock()
			}
			return c, info, err
		}})
	if err != nil {
		return false, err
	}
	if r.Dial == nil {
		var mux ice.TCPMux
		if r.TCP {
			if m, closeMux, err := TCPListener(); err == nil {
				mux = m
				defer closeMux()
			}
		}
		strat = r.strategy(j.Spec.ID, mux)
		strat.Me = client.Identity()
		if r.Mapper != nil {
			defer r.Mapper.Close() // remove router mappings when the window ends
		}
	}
	defer client.Close()
	// Follow phone notices while connected.
	go func() {
		for {
			select {
			case <-wctx.Done():
				return
			case m := <-events:
				switch m.Type {
				case rendezvous.TStopped, rendezvous.TRevoked:
					stopMu.Lock()
					if m.Type == rendezvous.TStopped {
						stopErr = ErrStoppedOnPhone
					} else {
						stopErr = ErrRemoved
					}
					stopMu.Unlock()
					cancel()
					return
				case rendezvous.TEnded:
					var e rendezvous.Ended
					_ = m.Decode(&e)
					if e.Reason == "stopped" {
						stopMu.Lock()
						stopErr = ErrStoppedOnPhone
						stopMu.Unlock()
					}
					cancel()
					return
				case rendezvous.TSignal:
					var sm transport.SigMsg
					if m.Decode(&sm) == nil && sm.T == "moved" && client != nil {
						client.Drop()
					}
				}
			}
		}
	}()
	connectFor := 2 * time.Minute
	if j.Spec.Fallback {
		connectFor = 45 * time.Second // one full ICE attempt, then the fallback
	}
	connectCtx, ccancel := context.WithTimeout(wctx, connectFor)
	err = retryConnect(connectCtx, client, func(err error) {
		j.setPhase(PhaseConnecting, "retrying: "+reasonOf(err))
		r.update(j)
	})
	ccancel()
	if err != nil && j.Spec.Fallback && wctx.Err() == nil {
		var pe *proto.Error
		if !(errors.As(err, &pe) && pe.Fatal()) {
			ferr := r.fallback(wctx, j, fbEvents)
			if ferr == nil && j.Totals().Pending == 0 {
				if j.Spec.Kind == rendezvous.KindBackup {
					_ = writeManifest(j)
				}
				return true, nil
			}
			if errors.Is(ferr, errFbPaused) {
				return false, nil
			}
			if ferr == nil {
				ferr = errors.New("some files wait for a direct connection")
			}
			return false, r.terminal(j, ferr, &stopMu, &stopErr)
		}
	}
	if err != nil {
		return false, r.terminal(j, err, &stopMu, &stopErr)
	}
	if j.Spec.Filter == "live" {
		if r.Live == nil {
			return false, errors.New("live sessions need the desktop app")
		}
		j.mu.Lock()
		j.WentLive = true
		j.mu.Unlock()
		j.setPhase(PhaseLive, "")
		r.update(j)
		if err := r.Live(wctx, j, client); err != nil {
			return false, r.terminal(j, err, &stopMu, &stopErr)
		}
		return true, nil
	}
	if !j.Listed {
		j.setPhase(PhaseListing, "")
		r.update(j)
		if err := r.list(wctx, client, j); err != nil {
			return false, r.terminal(j, err, &stopMu, &stopErr)
		}
	}
	if j.Spec.Filter == "browse" && !j.Chosen {
		if r.Choose == nil {
			return false, errors.New("browsing needs the desktop app")
		}
		j.setPhase(PhaseChoosing, "")
		r.update(j)
		picked, err := r.Choose(wctx, j)
		if err != nil {
			return false, r.terminal(j, err, &stopMu, &stopErr)
		}
		j.choose(picked)
		r.update(j)
	}
	if err := r.checkSpace(j); err != nil {
		j.setPhase(PhaseFailed, err.Error())
		r.update(j)
		return false, err
	}
	j.setPhase(PhaseCopying, "")
	r.update(j)
	lanes := r.Lanes
	if lanes <= 0 {
		lanes = 4
	}
	for {
		batch := j.pending(r.Batch)
		if len(batch) == 0 {
			break
		}
		results := client.DownloadMany(wctx, batch, j.Spec.Dest, lanes)
		progressed := j.apply(results)
		r.update(j)
		if wctx.Err() != nil || !progressed {
			break
		}
	}
	t := j.Totals()
	if t.Pending == 0 {
		if j.Spec.Kind == rendezvous.KindBackup {
			_ = writeManifest(j)
		}
		return true, nil
	}
	return false, r.terminal(j, errors.New("connection lost"), &stopMu, &stopErr)
}

func retryConnect(ctx context.Context, c *desktop.Client, onRetry func(error)) error {
	var last error
	delay := time.Second
	for ctx.Err() == nil {
		err := c.Connect(ctx)
		if err == nil {
			return nil
		}
		last = err
		var pe *proto.Error
		if errors.As(err, &pe) && pe.Fatal() {
			return err
		}
		if onRetry != nil && ctx.Err() == nil {
			onRetry(err)
		}
		t := time.NewTimer(delay)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
		}
		if delay < 8*time.Second {
			delay *= 2
		}
	}
	if last == nil {
		last = ctx.Err()
	}
	return last
}

func (r *Runner) terminal(j *Journal, err error, mu *sync.Mutex, stop *error) error {
	mu.Lock()
	s := *stop
	mu.Unlock()
	if s != nil {
		if errors.Is(s, ErrStoppedOnPhone) {
			j.setPhase(PhaseStopped, s.Error())
		} else {
			j.setPhase(PhaseRemoved, s.Error())
		}
		r.update(j)
		return s
	}
	var pe *proto.Error
	if errors.As(err, &pe) && pe.Code == proto.ErrRevoked {
		// Stop on the phone revokes the live session; the stopped notice
		// may still be in flight.
		j.setPhase(PhaseStopped, ErrStoppedOnPhone.Error())
		r.update(j)
		return ErrStoppedOnPhone
	}
	return err
}

// choose keeps the selected files pending and skips the rest.
func (j *Journal) choose(picked []desktop.Item) {
	want := map[string]bool{}
	for _, it := range picked {
		want[it.Scope+"\x00"+it.Path] = true
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for i := range j.Items {
		if j.Items[i].State == ItemPending && !want[j.Items[i].Scope+"\x00"+j.Items[i].Path] {
			j.Items[i].State = ItemSkipped
		}
	}
	j.Chosen = true
}

// ViaMailbox counts files received through the fallback.
func (j *Journal) ViaMailbox() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := 0
	for _, it := range j.Items {
		if it.Via == "mailbox" {
			n++
		}
	}
	return n
}

// Snapshot returns a copy of the items for display.
func (j *Journal) Snapshot() []ItemState {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]ItemState(nil), j.Items...)
}

// RetryFailed returns failed files to pending.
func (j *Journal) RetryFailed() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := 0
	for i := range j.Items {
		if j.Items[i].State == ItemFailed {
			j.Items[i].State, j.Items[i].Tries, j.Items[i].Err = ItemPending, 0, ""
			n++
		}
	}
	if n > 0 || j.Phase == PhaseFailed || j.Phase == PhaseComplete {
		j.Phase, j.Reason, j.Finished = PhaseWaiting, "", 0
	}
	return n
}

// PhaseReason returns the phase and reason under the lock.
// Counters returns start and end times, serving windows and wakes under
// the journal lock (R0.12: the page reads them while a job runs).
func (j *Journal) Counters() (started, finished int64, windows, wakes int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Started, j.Finished, j.Windows, j.Wakes
}

func (j *Journal) PhaseReason() (string, string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Phase, j.Reason
}

// Cancel marks the job cancelled on this computer.
func (j *Journal) Cancel() { j.setPhase(PhaseCancelled, "cancelled on this computer") }

func (j *Journal) pending(n int) []desktop.Item {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []desktop.Item
	for _, it := range j.Items {
		if it.State == ItemPending {
			out = append(out, desktop.Item{Scope: it.Scope, Path: it.Path})
			if len(out) >= n {
				break
			}
		}
	}
	return out
}

// permanent per-file errors: the file cannot be copied in this job.
func permanent(code string) bool {
	switch code {
	case proto.ErrNotFound, proto.ErrScope, proto.ErrSourceChanged:
		return true
	}
	return false
}

func (j *Journal) apply(rs []desktop.ItemResult) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	idx := map[string]int{}
	for i, it := range j.Items {
		idx[it.Scope+"\x00"+it.Path] = i
	}
	progressed := false
	for _, r := range rs {
		i, ok := idx[r.Item.Scope+"\x00"+r.Item.Path]
		if !ok {
			continue
		}
		it := &j.Items[i]
		it.Tries++
		if r.Err == "" && r.Result.Verified {
			it.State, it.SavedAs, it.SHA256, it.Size, it.Err, it.Via = ItemDone, r.Result.SavedAs, r.Result.SHA256, r.Result.Size, "", "direct"
			progressed = true
			continue
		}
		code, _, _ := strings.Cut(r.Err, ":")
		switch {
		case permanent(code):
			it.State, it.Err = ItemFailed, code
			progressed = true
		case strings.Contains(r.Err, "SHA-256 mismatch"):
			it.Err = "integrity"
			if it.Tries >= 3 {
				it.State = ItemFailed
			}
			progressed = true
		case strings.Contains(r.Err, "no space") || strings.Contains(r.Err, "publish"):
			it.State, it.Err = ItemFailed, "destination"
			progressed = true
		default:
			it.Err = "interrupted"
			if it.Tries >= 16 {
				it.State = ItemFailed
			}
		}
	}
	return progressed
}

func (r *Runner) list(ctx context.Context, c *desktop.Client, j *Journal) error {
	scopes := c.Scopes
	if len(j.Spec.Scopes) > 0 {
		allowed := map[string]bool{}
		for _, s := range c.Scopes {
			allowed[s] = true
		}
		scopes = nil
		for _, s := range j.Spec.Scopes {
			if allowed[s] {
				scopes = append(scopes, s)
			}
		}
	}
	var man map[string]ManifestEntry
	if j.Spec.Kind == rendezvous.KindBackup {
		man, _ = readManifest(j.Spec.Dest)
	}
	var items []ItemState
	remaining := 10000
	var walk func(scope, dir string, depth int) error
	walk = func(scope, dir string, depth int) error {
		if depth > 32 {
			return errors.New("folder depth limit")
		}
		ls, err := c.List(ctx, scope, dir)
		if err != nil {
			return err
		}
		remaining -= len(ls.Entries)
		if ls.Truncated || remaining < 0 {
			return errors.New("listing limit (10,000 entries)")
		}
		for _, e := range ls.Entries {
			if e.Name == "" || e.Name == "." || e.Name == ".." || strings.ContainsAny(e.Name, "/\\\x00") {
				return errors.New("unsafe name from phone")
			}
			p := e.Name
			if dir != "" {
				p = dir + "/" + e.Name
			}
			if e.Dir {
				if err := walk(scope, p, depth+1); err != nil {
					return err
				}
				continue
			}
			if !matches(j.Spec.Filter, e.Name) {
				continue
			}
			st := ItemPending
			if m, ok := man[scope+"/"+p]; ok && m.Size == e.Size && m.Mtime == e.Mtime {
				st = ItemSkipped
			}
			items = append(items, ItemState{Scope: scope, Path: p, Size: e.Size, Mtime: e.Mtime, State: st})
		}
		return nil
	}
	for _, s := range scopes {
		if err := walk(s, "", 0); err != nil {
			return err
		}
	}
	sort.SliceStable(items, func(a, b int) bool { return items[a].Size < items[b].Size }) // small files first
	j.mu.Lock()
	j.Items, j.Listed = items, true
	j.mu.Unlock()
	return nil
}

// checkSpace refuses to start when the destination cannot hold the
// remaining files plus a margin, or a backup would exceed its limit.
func (r *Runner) checkSpace(j *Journal) error {
	t := j.Totals()
	need := t.Bytes - t.BytesDone
	if j.Spec.Kind == rendezvous.KindBackup {
		for _, it := range j.Items {
			if it.State == ItemSkipped {
				need -= it.Size
			}
		}
	}
	if j.Spec.LimitBytes > 0 {
		used := dirSize(j.Spec.Dest)
		if used+need > j.Spec.LimitBytes {
			return fmt.Errorf("storage limit: needs %d bytes, limit leaves %d", need, j.Spec.LimitBytes-used)
		}
	}
	free := r.FreeSpace
	if free == nil {
		free = freeBytes
	}
	if err := os.MkdirAll(j.Spec.Dest, 0o700); err != nil {
		return err
	}
	avail, err := free(j.Spec.Dest)
	if err == nil && avail < need+256<<20 {
		return fmt.Errorf("insufficient space: needs %d bytes plus 256 MiB margin, %d available", need, avail)
	}
	return nil
}

// DirSize sums the regular files under root.
func DirSize(root string) int64 { return dirSize(root) }

func dirSize(root string) int64 {
	var n int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
		return nil
	})
	return n
}
