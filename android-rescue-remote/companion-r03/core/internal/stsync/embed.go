package stsync

// R0.12: Syncthing embedded in Companion. The same unmodified Syncthing
// (built from the pinned upstream source, see android/scripts/
// build-syncthing.sh) runs on the phone inside a visible window and only
// sends; the Mac only receives. These calls configure both ends from the
// paired, sealed channel so the owner never sees Syncthing itself.

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Identity creates the engine's keys on first use (with the private
// defaults of prepare) and returns its device ID without starting it.
func Identity(ctx context.Context, o Options) (string, error) {
	if o.Binary == "" {
		return "", errors.New("the synchronisation engine is missing from this build")
	}
	if err := os.MkdirAll(o.Home, 0o700); err != nil {
		return "", err
	}
	if err := prepare(ctx, o); err != nil {
		return "", err
	}
	c := exec.CommandContext(ctx, o.Binary, "device-id", "--home", o.Home)
	c.Env = append(os.Environ(), o.Env...)
	out, err := c.Output()
	if err != nil {
		return "", errors.New("the synchronisation engine could not read its identity")
	}
	return NormaliseID(strings.TrimSpace(string(out)))
}

// IgnoresMark is the first line of the .stignore file Syncthing keeps in
// each synchronised folder on the phone (the only file the engine writes
// there); Companion removes files starting with it when synchronisation
// is turned off.
const IgnoresMark = "// Android Rescue: left out of synchronisation. Removed when synchronisation is turned off."

// DefaultIgnores keep Companion's own state, Android Rescue's trash and
// Android's private app folders out of every synchronised folder.
var DefaultIgnores = []string{
	IgnoresMark,
	"(?d).Android Rescue trash",
	"(?d).arr-*",
	"(?d).stversions",
	"(?d).thumbnails",
	"(?d).trashed-*",
	"(?d).pending-*",
	"/Android/data",
	"/Android/obb",
}

// ShareSendOnly configures a folder on this device as send-only, shared
// with devices only: this device never applies anything they send. The
// folder is rescanned when the engine starts and every rescanS seconds.
func (c *Client) ShareSendOnly(ctx context.Context, id, label, path string, devices []string, rescanS int) error {
	if id == "" || strings.ContainsAny(id, "/\\\x00") || len(id) > 64 {
		return errors.New("invalid folder id")
	}
	var devs []map[string]string
	for _, d := range devices {
		devs = append(devs, map[string]string{"deviceID": d})
	}
	return c.do(ctx, "PUT", "/rest/config/folders/"+url.PathEscape(id), map[string]any{
		"id": id, "label": label, "path": path, "type": "sendonly", "devices": devs,
		"rescanIntervalS": rescanS, "fsWatcherEnabled": false, "ignorePerms": true,
		// Never create or touch .stfolder markers in the owner's folders.
		"markerName": ".", "autoNormalize": false, "maxConflicts": 0,
	}, nil)
}

// SetIgnores replaces a folder's ignore patterns.
func (c *Client) SetIgnores(ctx context.Context, folder string, lines []string) error {
	return c.do(ctx, "POST", "/rest/db/ignores?folder="+url.QueryEscape(folder), map[string]any{"ignore": lines}, nil)
}

// Devices lists configured remote device IDs.
func (c *Client) Devices(ctx context.Context) ([]string, error) {
	var ds []struct {
		DeviceID string `json:"deviceID"`
	}
	if err := c.do(ctx, "GET", "/rest/config/devices", nil, &ds); err != nil {
		return nil, err
	}
	var out []string
	for _, d := range ds {
		out = append(out, d.DeviceID)
	}
	return out, nil
}

// Completion is how much of a folder a remote device already has.
type Completion struct {
	Pct         float64 `json:"completion"`
	GlobalBytes int64   `json:"globalBytes"`
	NeedBytes   int64   `json:"needBytes"`
	GlobalItems int     `json:"globalItems"`
	NeedItems   int     `json:"needItems"`
	NeedDeletes int     `json:"needDeletes"`
	RemoteState string  `json:"remoteState"` // valid | notSharing | paused | unknown
}

// Completion reports device's completion of folder.
func (c *Client) Completion(ctx context.Context, folder, device string) (Completion, error) {
	var s Completion
	err := c.do(ctx, "GET", "/rest/db/completion?folder="+url.QueryEscape(folder)+"&device="+url.QueryEscape(device), nil, &s)
	return s, err
}

// Link is the connection to one device with its byte counters.
type Link struct {
	Connected bool
	Relayed   bool
	In, Out   int64
}

// Link reports the connection to device.
func (c *Client) Link(ctx context.Context, device string) (Link, error) {
	var s struct {
		Connections map[string]struct {
			Connected     bool   `json:"connected"`
			Type          string `json:"type"`
			InBytesTotal  int64  `json:"inBytesTotal"`
			OutBytesTotal int64  `json:"outBytesTotal"`
		} `json:"connections"`
	}
	if err := c.do(ctx, "GET", "/rest/system/connections", nil, &s); err != nil {
		return Link{}, err
	}
	cn := s.Connections[device]
	return Link{Connected: cn.Connected, Relayed: strings.Contains(cn.Type, "relay"), In: cn.InBytesTotal, Out: cn.OutBytesTotal}, nil
}

// FolderErrors returns the number of per-file errors of a folder.
func (c *Client) FolderErrors(ctx context.Context, folder string) (int, error) {
	var s struct {
		Errors []any `json:"errors"`
	}
	err := c.do(ctx, "GET", "/rest/folder/errors?folder="+url.QueryEscape(folder), nil, &s)
	return len(s.Errors), err
}

// LastScans reports when each folder last finished a scan (second
// resolution, from Syncthing's folder statistics).
func (c *Client) LastScans(ctx context.Context) (map[string]time.Time, error) {
	var raw map[string]struct {
		LastScan time.Time `json:"lastScan"`
	}
	if err := c.do(ctx, "GET", "/rest/stats/folder", nil, &raw); err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	for id, v := range raw {
		out[id] = v.LastScan
	}
	return out, nil
}

// Pid is the engine's process id.
func (p *Proc) Pid() int {
	if p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}
