// Package stsync runs an unmodified Syncthing on this Mac and talks to its
// documented REST API (R0.9, optional).
//
// Syncthing (MPL-2.0) is installed by the owner's choice; on the phone the
// owner uses the separately installed Syncthing-Fork app. This package
// only receives: folders the phone offers are added as receive-only
// folders with staggered versioning, so the phone's deletions and edits
// never destroy earlier versions on the Mac, and saved copies (package
// saved) snapshot them. Syncthing's own discovery and relays carry only
// Syncthing's own traffic; Android Rescue sends nothing through them.
package stsync

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Client calls one Syncthing instance's REST API.
type Client struct {
	Base   string // http://127.0.0.1:PORT
	APIKey string
	HTTP   *http.Client
}

var deviceIDRe = regexp.MustCompile(`^[A-Z2-7]{7}(-[A-Z2-7]{7}){7}$`)

// NormaliseID accepts a Syncthing device ID typed with spaces, lower case
// or without dashes and returns the canonical form.
func NormaliseID(s string) (string, error) {
	c := strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\n", "", "\t", "").Replace(strings.TrimSpace(s)))
	if len(c) != 56 {
		return "", errors.New("a Syncthing device ID has 56 letters and digits (8 groups of 7)")
	}
	var g []string
	for i := 0; i < 8; i++ {
		g = append(g, c[i*7:i*7+7])
	}
	id := strings.Join(g, "-")
	if !deviceIDRe.MatchString(id) {
		return "", errors.New("this is not a Syncthing device ID")
	}
	return id, nil
}

func (c *Client) do(ctx context.Context, method, p string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+p, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", c.APIKey)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return errors.New("Syncthing on this Mac is not answering")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("syncthing: %s %s: HTTP %d", method, strings.SplitN(p, "?", 2)[0], resp.StatusCode)
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// Ping checks that the instance answers.
func (c *Client) Ping(ctx context.Context) error {
	return c.do(ctx, "GET", "/rest/system/ping", nil, nil)
}

// MyID returns this instance's device ID.
func (c *Client) MyID(ctx context.Context) (string, error) {
	var s struct {
		MyID string `json:"myID"`
	}
	err := c.do(ctx, "GET", "/rest/system/status", nil, &s)
	return s.MyID, err
}

// Version returns the running Syncthing version.
func (c *Client) Version(ctx context.Context) (string, error) {
	var s struct {
		Version string `json:"version"`
	}
	err := c.do(ctx, "GET", "/rest/system/version", nil, &s)
	return s.Version, err
}

// SetOptions patches global options.
func (c *Client) SetOptions(ctx context.Context, opts map[string]any) error {
	return c.do(ctx, "PATCH", "/rest/config/options", opts, nil)
}

// AddDevice adds (or updates) a remote device that may connect. Folders it
// offers are never accepted automatically. addresses nil means dynamic.
func (c *Client) AddDevice(ctx context.Context, id, name string, addresses []string) error {
	id, err := NormaliseID(id)
	if err != nil {
		return err
	}
	if len(addresses) == 0 {
		addresses = []string{"dynamic"}
	}
	return c.do(ctx, "PUT", "/rest/config/devices/"+url.PathEscape(id), map[string]any{
		"deviceID": id, "name": name, "addresses": addresses, "autoAcceptFolders": false, "compression": "metadata",
	}, nil)
}

// RemoveDevice removes a device from the configuration.
func (c *Client) RemoveDevice(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/rest/config/devices/"+url.PathEscape(id), nil, nil)
}

// Pending is a folder a device offered that is not accepted yet.
type Pending struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// PendingFolders lists folders offered by device.
func (c *Client) PendingFolders(ctx context.Context, device string) ([]Pending, error) {
	var raw map[string]struct {
		OfferedBy map[string]struct {
			Label string `json:"label"`
		} `json:"offeredBy"`
	}
	if err := c.do(ctx, "GET", "/rest/cluster/pending/folders?device="+url.QueryEscape(device), nil, &raw); err != nil {
		return nil, err
	}
	var out []Pending
	for id, f := range raw {
		label := id
		if o, ok := f.OfferedBy[device]; ok && o.Label != "" {
			label = o.Label
		}
		out = append(out, Pending{ID: id, Label: label})
	}
	return out, nil
}

// Folder is the part of a folder configuration this package uses.
type Folder struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Path    string `json:"path"`
	Type    string `json:"type"`
	Devices []struct {
		DeviceID string `json:"deviceID"`
	} `json:"devices"`
}

// Folders lists configured folders.
func (c *Client) Folders(ctx context.Context) ([]Folder, error) {
	var fs []Folder
	err := c.do(ctx, "GET", "/rest/config/folders", nil, &fs)
	return fs, err
}

// VersionKeep is how long staggered versioning keeps replaced or deleted
// files on the Mac (one year).
const VersionKeep = 365 * 24 * 3600

// AcceptFolder adds an offered folder as receive-only on this Mac, shared
// with device only, with staggered versioning: files the phone changes or
// deletes are moved to .stversions instead of being lost.
func (c *Client) AcceptFolder(ctx context.Context, id, label, path, device string) error {
	if id == "" || strings.ContainsAny(id, "/\\\x00") || len(id) > 64 {
		return errors.New("invalid folder id")
	}
	return c.do(ctx, "PUT", "/rest/config/folders/"+url.PathEscape(id), map[string]any{
		"id": id, "label": label, "path": path, "type": "receiveonly",
		"devices":          []map[string]string{{"deviceID": device}},
		"rescanIntervalS":  3600,
		"fsWatcherEnabled": false,
		"ignorePerms":      true,
		"versioning": map[string]any{"type": "staggered", "cleanupIntervalS": 3600,
			"params": map[string]string{"maxAge": fmt.Sprint(VersionKeep)}},
	}, nil)
}

// RemoveFolder removes a folder from the configuration; files stay.
func (c *Client) RemoveFolder(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/rest/config/folders/"+url.PathEscape(id), nil, nil)
}

// Status is the sync state of one folder.
type Status struct {
	State        string    `json:"state"` // idle | scanning | syncing | error | …
	GlobalFiles  int       `json:"globalFiles"`
	GlobalBytes  int64     `json:"globalBytes"`
	NeedFiles    int       `json:"needFiles"`
	NeedBytes    int64     `json:"needBytes"`
	InSyncFiles  int       `json:"inSyncFiles"`
	StateChanged time.Time `json:"stateChanged"`
	Error        string    `json:"error"`
}

// FolderStatus reports one folder's state.
func (c *Client) FolderStatus(ctx context.Context, folder string) (Status, error) {
	var s Status
	err := c.do(ctx, "GET", "/rest/db/status?folder="+url.QueryEscape(folder), nil, &s)
	return s, err
}

// Connected reports whether device is connected and whether through a
// relay (shown to the owner only as "slower connection").
func (c *Client) Connected(ctx context.Context, device string) (connected, relayed bool, err error) {
	var s struct {
		Connections map[string]struct {
			Connected bool   `json:"connected"`
			Type      string `json:"type"`
		} `json:"connections"`
	}
	if err := c.do(ctx, "GET", "/rest/system/connections", nil, &s); err != nil {
		return false, false, err
	}
	cn := s.Connections[device]
	return cn.Connected, strings.Contains(cn.Type, "relay"), nil
}

// QR returns Syncthing's PNG QR code for text (the Mac's device ID).
func (c *Client) QR(ctx context.Context, text string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.Base+"/qr/?text="+url.QueryEscape(text), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", c.APIKey)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return nil, fmt.Errorf("syncthing qr: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// Proc is a Syncthing process started by this app.
type Proc struct {
	*Client
	cmd  *exec.Cmd
	done chan struct{}
}

// Options for Start.
type Options struct {
	Binary string
	Home   string // configuration, keys and database (owner-only)
	// Listen replaces the sync protocol listen addresses (tests use
	// tcp://127.0.0.1:N or a private relay://…); nil keeps "default".
	Listen []string
	// Offline turns off global discovery, local discovery and relays
	// (tests on loopback only).
	Offline bool
	// Relays keeps relaying on with Offline (private relay tests).
	Relays bool
	// Env adds environment variables (R0.12 on Android: HOME and TMPDIR
	// inside the app's private storage).
	Env []string
	// Socket serves the engine's control interface on a Unix socket inside
	// Home (owner-only) instead of a loopback port, so no other program
	// or app can reach it (R0.12; falls back to loopback when the path is
	// too long for a socket).
	Socket bool
	Logf   func(string, ...any)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// Start runs Syncthing with its web interface on loopback only and a
// random API key, waits until it answers and applies privacy options:
// no usage reporting, no crash reporting, no automatic upgrade.
func Start(ctx context.Context, o Options) (*Proc, error) {
	// The loopback port is probed before Syncthing binds it; another
	// program can take it in between, so an early exit is retried.
	var err error
	for i := 0; i < 3; i++ {
		var p *Proc
		if p, err = startOnce(ctx, o); err == nil || !errors.Is(err, errEarlyExit) {
			return p, err
		}
	}
	return nil, err
}

var errEarlyExit = errors.New("Syncthing exited during start")

func startOnce(ctx context.Context, o Options) (*Proc, error) {
	if o.Binary == "" {
		return nil, errors.New("Syncthing is not installed for Android Rescue")
	}
	if err := os.MkdirAll(o.Home, 0o700); err != nil {
		return nil, err
	}
	if err := prepare(ctx, o); err != nil {
		return nil, err
	}
	k := make([]byte, 24)
	_, _ = rand.Read(k)
	key := hex.EncodeToString(k)
	var base, gui string
	var hc *http.Client
	if sock := filepath.Join(o.Home, "gui.sock"); o.Socket && len(sock) < 100 {
		_ = os.Remove(sock)
		gui, base = "unix://"+sock, "http://syncthing"
		hc = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sock)
			}}}
	} else {
		port, err := freePort()
		if err != nil {
			return nil, err
		}
		base = fmt.Sprintf("http://127.0.0.1:%d", port)
		gui = base
	}
	cmd := exec.CommandContext(ctx, o.Binary, "serve", "--home", o.Home, "--no-browser", "--no-restart", "--no-upgrade",
		"--gui-address", gui, "--gui-apikey", key, "--log-level", logLevel())
	// STMONITORED: one process, no monitor parent. Stop then ends the
	// engine itself, the pid is the engine's, and nothing restarts it
	// behind this app's back (R0.12; the monitor's restarts are not used).
	cmd.Env = append(append(os.Environ(), o.Env...), "STNODEFAULTFOLDER=1", "STNOUPGRADE=1", "STMONITORED=1")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if lf := os.Getenv("ARR_SYNCTHING_LOGDIR"); lf != "" {
		if f, err := os.Create(filepath.Join(lf, filepath.Base(o.Home)+".log")); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New("Syncthing could not start")
	}
	p := &Proc{Client: &Client{Base: base, APIKey: key, HTTP: hc}, cmd: cmd, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(p.done) }()
	deadline := time.Now().Add(45 * time.Second)
	for {
		if err := p.Ping(ctx); err == nil {
			break
		}
		select {
		case <-p.done:
			return nil, errEarlyExit
		case <-time.After(300 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			p.Stop()
			return nil, errors.New("Syncthing did not start in time")
		}
	}
	opts := map[string]any{"urAccepted": -1, "crashReportingEnabled": false, "autoUpgradeIntervalH": 0, "startBrowser": false}
	if o.Listen != nil {
		opts["listenAddresses"] = o.Listen
	}
	if o.Offline {
		opts["globalAnnounceEnabled"], opts["localAnnounceEnabled"], opts["relaysEnabled"], opts["natEnabled"] = false, false, o.Relays, false
	}
	if err := p.SetOptions(ctx, opts); err != nil {
		p.Stop()
		return nil, err
	}
	return p, nil
}

var xmlTag = func(tag string) *regexp.Regexp { return regexp.MustCompile(`<` + tag + `>[^<]*</` + tag + `>`) }

// prepare generates the configuration on first use and sets the options
// before Syncthing ever starts, so a first start sends no usage report,
// no crash report and, with Offline, contacts no public service.
func prepare(ctx context.Context, o Options) error {
	cfgPath := filepath.Join(o.Home, "config.xml")
	if _, err := os.Stat(cfgPath); err == nil {
		return nil
	}
	// A random interface password nobody knows: only the per-start API key
	// (kept in memory) can use the control interface.
	pw := make([]byte, 24)
	_, _ = rand.Read(pw)
	gen := exec.CommandContext(ctx, o.Binary, "generate", "--home", o.Home, "--no-port-probing", "--gui-user", "arr", "--gui-password", "-")
	gen.Stdin = strings.NewReader(hex.EncodeToString(pw) + "\n")
	gen.Env = append(append(os.Environ(), o.Env...), "STNODEFAULTFOLDER=1")
	if out, err := gen.CombinedOutput(); err != nil {
		_ = out
		return errors.New("Syncthing could not create its settings")
	}
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	s := string(b)
	set := func(tag, val string) { s = xmlTag(tag).ReplaceAllString(s, "<"+tag+">"+val+"</"+tag+">") }
	set("urAccepted", "-1")
	set("crashReportingEnabled", "false")
	set("autoUpgradeIntervalH", "0")
	set("startBrowser", "false")
	if o.Offline {
		set("globalAnnounceEnabled", "false")
		set("localAnnounceEnabled", "false")
		set("natEnabled", "false")
		set("relaysEnabled", fmt.Sprint(o.Relays))
	}
	if o.Listen != nil {
		var la []string
		for _, l := range o.Listen {
			la = append(la, "<listenAddress>"+strings.NewReplacer("&", "&amp;", "<", "", ">", "").Replace(l)+"</listenAddress>")
		}
		re := regexp.MustCompile(`(?s)(\s*<listenAddress>[^<]*</listenAddress>)+`)
		s = re.ReplaceAllString(s, "\n        "+strings.Join(la, "\n        "))
	}
	return os.WriteFile(cfgPath, []byte(s), 0o600)
}

func logLevel() string {
	if os.Getenv("ARR_SYNCTHING_LOGDIR") != "" {
		return "INFO"
	}
	return "WARN"
}

// Done is closed when the process exits.
func (p *Proc) Done() <-chan struct{} { return p.done }

// Stop ends the process.
func (p *Proc) Stop() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(os.Interrupt)
		select {
		case <-p.done:
		case <-time.After(10 * time.Second):
			_ = p.cmd.Process.Kill()
			<-p.done
		}
	}
}
