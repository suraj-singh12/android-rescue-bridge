package mobile

// R0.7 ongoing personal recovery. These functions are called from the
// Android check-in job on a background thread. They block for at most
// about 25 seconds and never start serving by themselves; the app starts
// a visible session only when the result says "serve".

import (
	"context"
	"encoding/json"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/personal"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/wakepush"
)

// checkInTimeout bounds one check-in, well inside a JobScheduler window.
var checkInTimeout = 25 * time.Second

// CheckIn runs one check-in. inputJSON is personal.Input; the result is
// personal.Result as JSON. Errors are reported inside the result.
func CheckIn(inputJSON string) string {
	var in personal.Input
	if err := json.Unmarshal([]byte(inputJSON), &in); err != nil {
		return mustJSON(personal.Result{Action: personal.ActNone, Error: "input"})
	}
	box, err := rendezvous.OpenServers(in.Enrolment.Servers)
	if err != nil {
		return mustJSON(personal.Result{State: in.State, Action: personal.ActNone, Error: "record"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkInTimeout)
	defer cancel()
	return mustJSON(personal.CheckIn(ctx, box, in, time.Now()))
}

// RecordServed updates persisted check-in state after a serving window.
func RecordServed(stateJSON, job, cause string) string {
	var st personal.State
	if json.Unmarshal([]byte(stateJSON), &st) != nil {
		return stateJSON
	}
	st.Served(job, cause, time.Now())
	return mustJSON(st)
}

// NewStopCode returns a fresh emergency stop code for the owner to keep.
func NewStopCode() string { return rendezvous.NewStopCode() }

// StopKeysJSON derives what the phone stores for a stop code.
func StopKeysJSON(code string) (string, error) {
	k, err := rendezvous.DeriveStopKeys(code)
	if err != nil {
		return "", err
	}
	return mustJSON(k), nil
}

// NotifyRemoved tells the trusted computer, best effort, that the phone
// removed it or turned ongoing recovery off. enrolmentJSON is
// personal.Enrolment. Returns "" or an error class.
func NotifyRemoved(enrolmentJSON, kind string) string {
	var e personal.Enrolment
	if json.Unmarshal([]byte(enrolmentJSON), &e) != nil || e.Validate() != nil {
		return "record"
	}
	box, err := rendezvous.OpenServers(e.Servers)
	if err != nil {
		return "record"
	}
	ch, err := e.Channel(box)
	if err != nil {
		return "record"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	typ := rendezvous.TRevoked
	if kind == "off" {
		if err := ch.Send(ctx, rendezvous.TPresence, "", rendezvous.Presence{State: "off", Battery: -1}, 7*24*time.Hour); err != nil {
			return "mailbox"
		}
		return ""
	}
	if err := ch.Send(ctx, typ, "", nil, 30*24*time.Hour); err != nil {
		return "mailbox"
	}
	return ""
}

// DefaultMailbox lists the default rendezvous servers as JSON.
func DefaultMailbox() string { return mustJSON(rendezvous.DefaultServers) }

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"action":"none","error":"encode"}`
	}
	return string(b)
}

// NewWakeKeys returns {"p256dh":…,"auth":…} for a UnifiedPush registration
// (R0.8). The phone never decrypts wake content, so no private key is kept.
func NewWakeKeys() string {
	p, a, err := wakepush.NewKeys()
	if err != nil {
		return "{}"
	}
	return mustJSON(map[string]string{"p256dh": p, "auth": a})
}

// DeclineRequest tells the trusted computer that the owner declined a
// file-management request (R0.10). Returns "" or an error class.
func DeclineRequest(enrolmentJSON, job string) string {
	var e personal.Enrolment
	if json.Unmarshal([]byte(enrolmentJSON), &e) != nil || e.Validate() != nil || job == "" || len(job) > 32 {
		return "record"
	}
	box, err := rendezvous.OpenServers(e.Servers)
	if err != nil {
		return "record"
	}
	ch, err := e.Channel(box)
	if err != nil {
		return "record"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := ch.Send(ctx, rendezvous.TEnded, job, rendezvous.Ended{Reason: "declined"}, 24*time.Hour); err != nil {
		return "mailbox"
	}
	return ""
}
