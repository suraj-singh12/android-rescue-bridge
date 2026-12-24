// Package relayproc runs the Cloudflare Worker + Durable Object relay
// locally under workerd (via `wrangler dev --local`). No Cloudflare
// account, login, network access or deployment is involved.
package relayproc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// TestRelayKey is the local-only RELAY_KEY (32 bytes 00..1f, base64url).
const TestRelayKey = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"

// Relay is a running local relay.
type Relay struct {
	URL     string // ws://127.0.0.1:port
	HTTPURL string
	Port    int
	cmd     *exec.Cmd
	logMu   sync.Mutex
	log     []string
	dir     string
	vars    map[string]string
}

// Dir locates relay-worker relative to the module root.
func Dir() (string, error) {
	if d := os.Getenv("ARR_RELAY_WORKER_DIR"); d != "" {
		return d, nil
	}
	wd, _ := os.Getwd()
	for d := wd; d != "/"; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "relay-worker", "wrangler.toml")); err == nil {
			return filepath.Join(d, "relay-worker"), nil
		}
	}
	return "", errors.New("relay-worker directory not found (set ARR_RELAY_WORKER_DIR)")
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// Start launches workerd with TEST_MODE=1 and optional variable overrides.
func Start(ctx context.Context, vars map[string]string) (*Relay, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	r := &Relay{Port: port, dir: dir, vars: vars}
	return r, r.start(ctx)
}

func (r *Relay) start(ctx context.Context) error {
	bin := filepath.Join(r.dir, "node_modules", ".bin", "wrangler")
	args := []string{"dev", "--local", "--port", strconv.Itoa(r.Port), "--ip", "127.0.0.1",
		"--inspector-port", "0", "--persist-to", filepath.Join(os.TempDir(), fmt.Sprintf("arr-relay-state-%d", r.Port)),
		"--var", "TEST_MODE:1", "--log-level", "warn",
		// A distinct name per instance keeps wrangler's local dev registry
		// from routing Durable Object calls to another running instance.
		"--name", fmt.Sprintf("arr-relay-r02-%d", r.Port)}
	vars := map[string]string{
		// Local qualification only: enable, test key, and limits high
		// enough that suites are not throttled unless a test sets them.
		"RELAY_ENABLED": "1", "RELAY_KEY": TestRelayKey,
		"RATE_LIMIT_PER_MIN": "1000000", "RATE_LIMIT_BURST": "100000",
		"DAILY_REQUEST_BUDGET": "1000000000", "DAILY_UPGRADE_BUDGET": "1000000000", "DAILY_ROWS_BUDGET": "1000000000",
	}
	for k, v := range r.vars {
		vars[k] = v
	}
	for k, v := range vars {
		args = append(args, "--var", k+":"+v)
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = r.dir
	home := filepath.Join(r.dir, ".wrangler-home")
	_ = os.MkdirAll(home, 0o700)
	cmd.Env = append(os.Environ(), "WRANGLER_SEND_METRICS=false", "DO_NOT_TRACK=1", "CI=1",
		"XDG_CONFIG_HOME="+home, "WRANGLER_LOG_PATH="+filepath.Join(home, "logs"), "NO_COLOR=1", "FORCE_COLOR=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	r.cmd = cmd
	go r.capture(out)
	r.HTTPURL = fmt.Sprintf("http://127.0.0.1:%d", r.Port)
	r.URL = fmt.Sprintf("ws://127.0.0.1:%d", r.Port)
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			r.Stop()
			return ctx.Err()
		}
		resp, err := http.Get(r.HTTPURL + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	r.Stop()
	return fmt.Errorf("relay did not start: %s", strings.Join(r.Log(), "\n"))
}

func (r *Relay) capture(rd io.Reader) {
	sc := bufio.NewScanner(rd)
	for sc.Scan() {
		r.logMu.Lock()
		if len(r.log) < 2000 {
			r.log = append(r.log, sc.Text())
		}
		r.logMu.Unlock()
	}
}

// Log returns captured relay output.
func (r *Relay) Log() []string {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	return append([]string(nil), r.log...)
}

// Stop kills the relay process group (simulates relay outage).
func (r *Relay) Stop() {
	if r.cmd != nil && r.cmd.Process != nil {
		_ = syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL)
		_, _ = r.cmd.Process.Wait()
		r.cmd = nil
	}
}

// Restart brings the relay back on the same port.
func (r *Relay) Restart(ctx context.Context) error {
	r.Stop()
	return r.start(ctx)
}

// Pids returns the process-group member PIDs (for RSS measurement).
func (r *Relay) Pids() []int {
	if r.cmd == nil || r.cmd.Process == nil {
		return nil
	}
	pgid := r.cmd.Process.Pid
	var pids []int
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		// field 5 is pgrp; comm may contain spaces, so split after ')'.
		s := string(b)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		f := strings.Fields(s[i+1:])
		if len(f) > 3 && f[2] == strconv.Itoa(pgid) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// SetQuota toggles the simulated account-wide daily quota.
func (r *Relay) SetQuota(exhausted bool) error {
	state := "ok"
	if exhausted {
		state = "exhausted"
	}
	resp, err := http.Get(r.HTTPURL + "/test/quota?state=" + state)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
