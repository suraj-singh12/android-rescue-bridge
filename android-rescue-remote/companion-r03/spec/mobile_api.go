// Package mobile is the gomobile-facing API of the Android Rescue Companion
// core (R0.3). Java sees it as com.androidrescue.core.mobile.* when bound with
//   gomobile bind -javapkg com.androidrescue.core ./mobile
//
// This file is the agreed contract between the Go core and the Android app.
// A stub implementation with these exact signatures is enough to build the app.
package mobile

// FileSource is implemented in Java over the Storage Access Framework (SAF).
// scope is one of the owner-selected folder names given in the config.
// path is a relative, slash-separated path inside the scope ("" = the scope root).
// Implementations must refuse "..", ".", empty segments, backslashes and NUL.
type FileSource interface {
	// ListJSON returns a JSON array: [{"name":"IMG_1.jpg","dir":false,"size":123,"mtime":1700000000000}]
	// mtime is milliseconds since the epoch.
	ListJSON(scope string, path string) (string, error)
	// StatJSON returns {"name":..,"dir":..,"size":..,"mtime":..} for one entry.
	StatJSON(scope string, path string) (string, error)
	// OpenFd opens the document read-only and returns a detached file
	// descriptor (ParcelFileDescriptor.detachFd()). Go takes ownership and closes it.
	OpenFd(scope string, path string) (int, error)
}

// Listener receives events for the UI. It must return quickly.
//
// OnApprovalRequest: the owner must be shown desktopName, desktopKey (short
// fingerprint, e.g. "87E7-1B18-CD99") and sas (6 digits "557 059") and answer
// with Session.Approve(requestID) or Session.Deny(requestID). Unanswered
// requests are denied after the approval timeout.
//
// OnEvent: JSON, one of
//   {"type":"state","state":"waiting|connected|transferring|ended","path":"p2p|relay|","reason":""}
//   {"type":"progress","bytes_served":123,"file":"DCIM/IMG_1.jpg"}
//   {"type":"log","msg":"..."}
//   {"type":"approval_closed","request_id":7,"reason":"timeout"}   (R0.4: the UI must
//    dismiss that request; "waiting"/"transferring" never dismiss a prompt)
// "ended" carries reason "revoked|expired|denied|error".
type Listener interface {
	OnApprovalRequest(requestID int, desktopName string, desktopKey string, sas string)
	OnEvent(json string)
}

// Session is one owner-started, time-limited sharing session.
type Session struct{ impl any }

// NewSession validates the config and creates the session (not yet reachable).
// configJSON:
//   {"scopes":["DCIM","Documents"],"ttl_seconds":1800,
//    "relay_url":"wss://relay.example.workers.dev","relay_token":"",
//    "stun":["stun:stun.cloudflare.com:3478"],"p2p":true}
func NewSession(configJSON string, fs FileSource, l Listener) (*Session, error) { return nil, nil }

// Invite returns the invite string ("ARR1-...") the owner shares with the helper.
func (s *Session) Invite() string { return "" }

// Start makes the phone reachable on the enabled paths. Non-blocking.
func (s *Session) Start() error { return nil }

// Approve / Deny answer an approval request.
func (s *Session) Approve(requestID int) {}
func (s *Session) Deny(requestID int)    {}

// Stop ends the session immediately (owner tapped Stop). Idempotent.
func (s *Session) Stop() {}

// NetworkChanged is called from ConnectivityManager callbacks so live
// connections are re-established at once instead of after a timeout.
func (s *Session) NetworkChanged() {}

// ExpiresAtUnixMs returns the session expiry time.
func (s *Session) ExpiresAtUnixMs() int64 { return 0 }

// State returns "active", "revoked", "expired" or "denied".
func (s *Session) State() string { return "" }

// Version identifies the core build.
func Version() string { return "r03-stub" }
