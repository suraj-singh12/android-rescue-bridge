// Package personal implements the phone side of R0.7 ongoing personal
// recovery: periodic check-ins with the sealed mailbox, job bookkeeping
// and the rules that decide whether the phone becomes reachable.
//
// It never grants anything by itself. The Android app decides whether the
// owner enabled ongoing recovery, whether folder grants still exist and
// whether notifications are visible; this package only reads requests
// from the one pinned computer and reports availability.
package personal

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// Enrolment is the phone's persisted, owner-approved trust record.
type Enrolment struct {
	Seed    []byte               `json:"seed"`    // phone device key seed (32 bytes)
	Secret  []byte               `json:"secret"`  // pairing secret (16 bytes)
	MacPin  []byte               `json:"pin"`     // trusted computer key fingerprint (32 bytes)
	Servers []string             `json:"servers"` // mailbox servers
	Stop    *rendezvous.StopKeys `json:"stop,omitempty"`
	Since   int64                `json:"since"` // consent time, unix seconds
	Until   int64                `json:"until"` // consent end, unix ms (0 = no end)
	Backup  *rendezvous.Backup   `json:"backup,omitempty"`
}

// Validate checks lengths and server URLs.
func (e Enrolment) Validate() error {
	if len(e.Seed) != ed25519.SeedSize || len(e.Secret) != 16 || len(e.MacPin) != 32 {
		return errors.New("invalid device record")
	}
	_, err := rendezvous.OpenServers(e.Servers)
	return err
}

// Signer returns the phone's pinned device key.
func (e Enrolment) Signer() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(e.Seed) }

// Pair returns the pairing material shared with the computer.
func (e Enrolment) Pair() (rendezvous.Pair, error) {
	var p rendezvous.Pair
	if len(e.Secret) != 16 || len(e.MacPin) != 32 {
		return p, errors.New("invalid device record")
	}
	copy(p.Secret[:], e.Secret)
	copy(p.Mac[:], e.MacPin)
	fp, err := rendezvous.KeyFingerprint(e.Signer().Public().(ed25519.PublicKey))
	if err != nil {
		return p, err
	}
	p.Phone = fp
	return p, nil
}

// Channel opens the phone's end of the sealed conversation.
func (e Enrolment) Channel(box rendezvous.Mailbox) (*rendezvous.Channel, error) {
	p, err := e.Pair()
	if err != nil {
		return nil, err
	}
	mac := secure.Fingerprint(p.Mac)
	return &rendezvous.Channel{Box: box, Keys: rendezvous.PairKeys(p), Self: rendezvous.RolePhone, Signer: e.Signer(), Peer: &mac}, nil
}

// Job statuses kept by the phone.
const (
	JobPending = "pending"
	JobDone    = "done"
	JobStopped = "stopped"
	JobExpired = "expired"
)

// Job is the phone's view of one recovery or backup request.
type Job struct {
	Kind     string   `json:"kind"`
	Fallback bool     `json:"fallback,omitempty"`
	Scopes   []string `json:"scopes,omitempty"`
	Until    int64    `json:"until"`  // request expiry, unix ms
	Status   string   `json:"status"` // pending | done | stopped | expired
	Serves   int      `json:"serves"`
	LastEnd  int64    `json:"last_end"` // unix ms of the last serving end
	EndCause string   `json:"end_cause,omitempty"`
	Received int64    `json:"received"`
	Asked    bool     `json:"asked,omitempty"` // R0.10: owner shown the change request
}

// State is persisted by the app between check-ins (not secret).
type State struct {
	Cursor       int64          `json:"cursor"`
	Jobs         map[string]Job `json:"jobs"`
	LastPresence int64          `json:"last_presence"` // unix ms
	LastState    string         `json:"last_state"`
	LastContact  int64          `json:"last_contact"`        // last successful mailbox exchange, unix ms
	WakeSent     string         `json:"wake_sent,omitempty"` // hash of the registration last sent
	// Saved is the newest saved copy the trusted computer reported (R0.9).
	Saved *rendezvous.SavedCopy `json:"saved,omitempty"`
	// R0.12 synchronisation: what was last offered (hash) and the
	// computer's engine as it answered.
	SyncSent string               `json:"sync_sent,omitempty"`
	SyncMac  *rendezvous.SyncLink `json:"sync_mac,omitempty"`
	SyncAt   int64                `json:"sync_at,omitempty"` // newest answer seen
}

// Input is one check-in.
type Input struct {
	Enrolment Enrolment           `json:"enrolment"`
	State     State               `json:"state"`
	Presence  rendezvous.Presence `json:"presence"`
	// PresenceEvery bounds availability reports (default one hour) to stay
	// well inside free mailbox quotas.
	PresenceEveryS int  `json:"presence_every_s"`
	Paused         bool `json:"paused"`
	// Blocked is set by the app when it must not serve (for example
	// notifications are hidden or folder access ended); the reason is
	// reported to the computer as a restriction.
	Blocked bool `json:"blocked"`
	// Wake is the phone's UnifiedPush registration (R0.8); nil leaves the
	// computer's copy unchanged, an empty endpoint clears it.
	Wake *rendezvous.Wake `json:"wake,omitempty"`
	// Sync is the owner's synchronisation choice (R0.12); nil = off.
	Sync *SyncInput `json:"sync,omitempty"`
}

// SyncInput: whether synchronisation is on, its conditions, and the offer
// to (re)send when it changed (an offer with no folders turns it off).
type SyncInput struct {
	Enabled      bool                  `json:"enabled"`
	WifiOnly     bool                  `json:"wifi_only"`
	ChargingOnly bool                  `json:"charging_only"`
	Offer        *rendezvous.SyncOffer `json:"offer,omitempty"`
}

// Actions.
const (
	ActNone  = "none"
	ActServe = "serve"
	// ActAsk: the computer asked for a file-management window; the app
	// must show the owner a request to approve or decline (R0.10).
	ActAsk    = "ask"
	ActForget = "forget"         // the computer removed the pairing
	ActStop   = "emergency_stop" // the owner's emergency stop code was used
	ActExpire = "expired"        // the consent period ended
)

// Result is returned to the app.
type Result struct {
	State          State    `json:"state"`
	Action         string   `json:"action"`
	Job            string   `json:"job,omitempty"`
	Kind           string   `json:"kind,omitempty"`
	Scopes         []string `json:"scopes,omitempty"`
	JobUntil       int64    `json:"job_until,omitempty"`
	Fallback       bool     `json:"fallback,omitempty"`
	Ignored        int      `json:"ignored,omitempty"` // requests older than the current consent
	PostedPresence bool     `json:"posted_presence"`
	Received       int      `json:"received"`
	Rejected       int      `json:"rejected"`
	Error          string   `json:"error,omitempty"`
	ElapsedMs      int64    `json:"elapsed_ms"`
}

// Retry spacing after a serving window ended without the computer.
var (
	IdleRetry   = 30 * time.Minute
	WindowRetry = 0 * time.Minute
	MaxServes   = 48
)

// CheckIn polls the mailbox, updates job state and decides one action.
func CheckIn(ctx context.Context, box rendezvous.Mailbox, in Input, now time.Time) Result {
	start := time.Now()
	res := Result{State: in.State, Action: ActNone}
	if res.State.Jobs == nil {
		res.State.Jobs = map[string]Job{}
	}
	done := func() Result { res.ElapsedMs = time.Since(start).Milliseconds(); return res }
	if err := in.Enrolment.Validate(); err != nil {
		res.Error = "record"
		return done()
	}
	if in.Enrolment.Until > 0 && now.UnixMilli() >= in.Enrolment.Until {
		res.Action = ActExpire
		return done()
	}
	ch, err := in.Enrolment.Channel(box)
	if err != nil {
		res.Error = "record"
		return done()
	}
	ch.Now = func() time.Time { return now }
	since := in.State.Cursor - 120 // tolerate mailbox time ordering
	if since < 0 {
		since = 0
	}
	// One mailbox request per check-in, including the emergency stop topic
	// (polled from consent time so a stop sent while offline is seen).
	var extra []string
	if k := in.Enrolment.Stop; k != nil {
		extra = []string{k.Topic}
		if in.Enrolment.Since > 0 && in.Enrolment.Since < since {
			since = in.Enrolment.Since
		}
	}
	msgs, stops, cursor, err := ch.PollWith(ctx, since, extra)
	if err != nil {
		res.Error = "mailbox"
		var rl *rendezvous.ErrRateLimited
		if errors.As(err, &rl) {
			res.Error = "mailbox_rate_limited"
		}
		return done()
	}
	res.State.Cursor = cursor
	res.State.LastContact = now.UnixMilli()
	res.Received, res.Rejected = len(msgs), ch.Rejected
	if k := in.Enrolment.Stop; k != nil && rendezvous.CheckStop(*k, stops, in.Enrolment.Since) {
		res.Action = ActStop
		return done()
	}
	sort.Slice(msgs, func(i, j int) bool { return msgs[i].TS < msgs[j].TS })
	for _, m := range msgs {
		switch m.Type {
		case rendezvous.TForget:
			res.Action = ActForget
			return done()
		case rendezvous.TRequest:
			if m.Job == "" {
				continue
			}
			if _, known := res.State.Jobs[m.Job]; known {
				continue // re-posted or replayed request: never revives a job
			}
			// A request made before the current consent (for example
			// before the owner turned ongoing recovery off and on again)
			// never survives that revocation.
			if in.Enrolment.Since > 0 && m.TS < in.Enrolment.Since*1000 {
				res.Ignored++
				continue
			}
			var r rendezvous.Request
			if m.Decode(&r) != nil || r.Validate() != nil {
				continue
			}
			res.State.Jobs[m.Job] = Job{Kind: r.Kind, Scopes: r.Scopes, Fallback: r.Fallback, Until: m.Exp, Status: JobPending, Received: now.UnixMilli()}
		case rendezvous.TSyncLink:
			var l rendezvous.SyncLink
			// An empty device means the computer stopped receiving: no
			// synchronisation window is served until the owner turns it on
			// again (which sends a new offer).
			if m.Decode(&l) != nil || len(l.Device) > 80 || (l.Device != "" && len(l.Device) < 50) || len(l.Addresses) > 8 ||
				l.At < res.State.SyncAt {
				continue
			}
			res.State.SyncAt = l.At
			res.State.SyncMac = nil
			if l.Device != "" {
				res.State.SyncMac = &l
			}
		case rendezvous.TDone:
			if j, ok := res.State.Jobs[m.Job]; ok && j.Status == JobPending {
				j.Status = JobDone
				res.State.Jobs[m.Job] = j
			}
			var sc rendezvous.SavedCopy
			if len(m.Body) > 0 && m.Decode(&sc) == nil && sc.At > 0 && sc.At <= now.Add(rendezvous.ClockSkew).UnixMilli() &&
				sc.Files >= 0 && sc.Bytes >= 0 && (res.State.Saved == nil || sc.At > res.State.Saved.At) {
				res.State.Saved = &sc
			}
		}
	}
	// Expire and bound job bookkeeping.
	for id, j := range res.State.Jobs {
		if j.Status == JobPending && (now.UnixMilli() >= j.Until || j.Serves >= MaxServes) {
			j.Status = JobExpired
			res.State.Jobs[id] = j
		}
		if j.Status != JobPending && now.UnixMilli()-j.Until > int64(8*24*time.Hour/time.Millisecond) {
			delete(res.State.Jobs, id)
		}
	}
	in.State.SyncMac = res.State.SyncMac // the computer's newest answer gates sync windows
	presenceState := "available"
	if in.Paused {
		presenceState = "paused"
	} else if in.Blocked {
		presenceState = "restricted"
	} else if id, j, ok := askFor(res.State.Jobs, now); ok {
		// Changes always need the owner: ask once, never serve unattended.
		j.Asked = true
		res.State.Jobs[id] = j
		res.Action, res.Job, res.Kind, res.JobUntil = ActAsk, id, j.Kind, j.Until
	} else if id, j, ok := pick(res.State.Jobs, in, now); ok {
		res.Action, res.Job, res.Kind, res.Scopes, res.JobUntil, res.Fallback = ActServe, id, j.Kind, j.Scopes, j.Until, j.Fallback
		presenceState = "serving"
	}
	if in.Sync != nil && in.Sync.Offer != nil {
		b, _ := json.Marshal(in.Sync.Offer.Folders)
		h := sha256.Sum256([]byte(in.Sync.Offer.Device + "|" + string(b) + "|" + strings.Join(in.Sync.Offer.Addresses, ",")))
		if hs := hex.EncodeToString(h[:8]); hs != res.State.SyncSent && in.Sync.Offer.Validate() == nil {
			o := *in.Sync.Offer
			o.At = now.UnixMilli()
			if err := ch.Send(ctx, rendezvous.TSyncOffer, "", o, 30*24*time.Hour); err == nil {
				res.State.SyncSent = hs
				if len(o.Folders) == 0 {
					res.State.SyncMac = nil // off: the computer stops receiving
				}
			}
		}
	}
	if in.Wake != nil {
		h := sha256.Sum256([]byte(in.Wake.Endpoint + "|" + in.Wake.P256dh + "|" + in.Wake.Auth))
		if hs := hex.EncodeToString(h[:8]); hs != res.State.WakeSent {
			if err := ch.Send(ctx, rendezvous.TWake, "", in.Wake, 30*24*time.Hour); err == nil {
				res.State.WakeSent = hs
			}
		}
	}
	every := time.Duration(in.PresenceEveryS) * time.Second
	if every <= 0 {
		every = time.Hour
	}
	due := now.UnixMilli()-in.State.LastPresence >= every.Milliseconds() || presenceState != in.State.LastState
	if due && presenceState != "serving" { // serving is announced by the session itself
		p := in.Presence
		p.State = presenceState
		if in.Enrolment.Until > 0 {
			p.Until = in.Enrolment.Until
		}
		if err := ch.Send(ctx, rendezvous.TPresence, "", p, 7*24*time.Hour); err == nil {
			res.PostedPresence = true
			res.State.LastPresence = now.UnixMilli()
			res.State.LastState = presenceState
		} else if res.Error == "" {
			res.Error = "mailbox_post"
		}
	}
	if presenceState == "serving" {
		res.State.LastState = presenceState
	}
	return done()
}

// pick chooses the oldest pending job allowed now.
// askFor returns the oldest pending change request not yet shown.
func askFor(jobs map[string]Job, now time.Time) (string, Job, bool) {
	best, found := "", false
	for id, j := range jobs {
		if j.Kind == rendezvous.KindManage && j.Status == JobPending && !j.Asked && now.UnixMilli() < j.Until &&
			(!found || j.Received < jobs[best].Received) {
			best, found = id, true
		}
	}
	return best, jobs[best], found
}

func pick(jobs map[string]Job, in Input, now time.Time) (string, Job, bool) {
	ids := make([]string, 0, len(jobs))
	for id := range jobs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return jobs[ids[a]].Received < jobs[ids[b]].Received })
	for _, id := range ids {
		j := jobs[id]
		if j.Status != JobPending || j.Kind == rendezvous.KindManage {
			continue // change requests are served only after the owner approves
		}
		if j.Kind == rendezvous.KindBackup && !backupAllowed(in) {
			continue
		}
		if j.Kind == rendezvous.KindSync && !syncAllowed(in) {
			continue
		}
		wait := WindowRetry
		if j.EndCause == "idle" || j.EndCause == "error" {
			wait = IdleRetry
		}
		if j.LastEnd > 0 && now.UnixMilli()-j.LastEnd < wait.Milliseconds() {
			continue
		}
		return id, j, true
	}
	return "", Job{}, false
}

// syncAllowed: the owner keeps synchronisation on, the computer answered,
// and the owner's Wi-Fi and charging choices hold (R0.12).
func syncAllowed(in Input) bool {
	y := in.Sync
	if y == nil || !y.Enabled || in.State.SyncMac == nil {
		return false
	}
	if y.WifiOnly && !in.Presence.Unmetered {
		return false
	}
	if y.ChargingOnly && !in.Presence.Charging {
		return false
	}
	return in.Presence.Charging || in.Presence.Battery < 0 || in.Presence.Battery >= 20
}

func backupAllowed(in Input) bool {
	b := in.Enrolment.Backup
	if b == nil || !b.Enabled {
		return false
	}
	if b.WifiOnly && !in.Presence.Unmetered {
		return false
	}
	if b.ChargingOnly && !in.Presence.Charging {
		return false
	}
	if !in.Presence.Charging && in.Presence.Battery >= 0 && in.Presence.Battery < 30 {
		return false // preventive copies never drain a low battery
	}
	return true
}

// Served records the end of a serving window for job.
func (s *State) Served(job, cause string, now time.Time) {
	if s.Jobs == nil {
		return
	}
	j, ok := s.Jobs[job]
	if !ok {
		return
	}
	j.Serves++
	j.LastEnd = now.UnixMilli()
	j.EndCause = cause
	switch cause {
	case "stopped":
		j.Status = JobStopped
	case "done", "denied":
		j.Status = JobDone
	}
	s.Jobs[job] = j
	s.LastState = ""
}
