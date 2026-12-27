package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

var stage = "setup"
var started = time.Now()

func reason(err error) string {
	var pe *proto.Error
	if errors.As(err, &pe) {
		switch pe.Code {
		case proto.ErrDenied, proto.ErrRevoked, proto.ErrExpired, proto.ErrBusy, proto.ErrBadSecret, proto.ErrNotApproved, proto.ErrSourceChanged, proto.ErrScope, proto.ErrNotFound:
			return pe.Code
		}
	}
	switch {
	case errors.Is(err, secure.ErrPinMismatch):
		return "wrong_phone"
	case errors.Is(err, transport.ErrNoPath), errors.Is(err, transport.ErrICEFailed):
		return "no_path"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded), err.Error() == "response timeout":
		return "timeout"
	case err.Error() == "invite expired":
		return "expired"
	case strings.Contains(err.Error(), "bad certificate"), strings.Contains(err.Error(), "certificate rejected"):
		return "certificate_refused"
	case errors.Is(err, io.EOF):
		return "disconnected"
	}
	return "unavailable"
}
func must(err error) {
	if err == nil {
		return
	}
	code := reason(err)
	json.NewEncoder(os.Stdout).Encode(map[string]any{"event": "result", "stage": stage, "ok": false, "reason": code, "elapsed_ms": time.Since(started).Milliseconds()})
	fmt.Fprintf(os.Stderr, "Could not finish (%s, %s). Check that the session is open and try again.\n", stage, code)
	os.Exit(1)
}

// Only the local Keychain helper receives the record, via a pipe.
type device struct {
	Seed   []byte
	Pin    secure.Fingerprint
	Secret [16]byte
}

func loadDevice(helper string) (device, error) {
	var d device
	b, err := exec.Command(helper, "read").Output()
	if err != nil || json.Unmarshal(b, &d) != nil || len(d.Seed) != 32 || d.Pin == (secure.Fingerprint{}) {
		return device{}, errors.New("device unavailable")
	}
	return d, nil
}
func saveDevice(helper string, inv secure.Invite, seed []byte) error {
	b, err := json.Marshal(device{seed, inv.PhoneFP, inv.Secret})
	if err != nil {
		return err
	}
	c := exec.Command(helper, "add")
	c.Stdin = bytes.NewReader(b)
	return c.Run()
}

func pairing(s string) (secure.Invite, []byte, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "ARRP-") {
		return secure.Invite{}, nil, errors.New("need personal invitation")
	}
	inv, err := secure.ParseInvite("ARR1-" + s[5:])
	key := make([]byte, 32)
	rand.Read(key)
	return inv, key, err
}

func macExchange(ctx context.Context) func(string) (string, error) {
	return func(q string) (string, error) {
		c := exec.CommandContext(ctx, "/usr/bin/pbcopy")
		c.Stdin = strings.NewReader(q)
		if err := c.Run(); err != nil {
			return "", err
		}
		fmt.Fprintln(os.Stderr, "Request copied. Send it privately to the phone. Copy the reply here within five minutes, then press Return.")
		_, err := exec.CommandContext(ctx, "/bin/sh", "-c", "read -r answer < /dev/tty").Output()
		if err != nil {
			return "", err
		}
		b, err := exec.CommandContext(ctx, "/usr/bin/pbpaste").Output()
		return strings.TrimSpace(string(b)), err
	}
}

// Refuse incomplete coverage, ambiguous names and unbounded walks.
func collect(ctx context.Context, c *desktop.Client) ([]desktop.Item, error) {
	var out []desktop.Item
	remaining := 10000
	var walk func(string, string, int) error
	walk = func(scope, dir string, depth int) error {
		if depth > 32 || len(dir) > 4096 {
			return errors.New("directory depth limit")
		}
		ls, err := c.List(ctx, scope, dir)
		if err != nil {
			return err
		}
		remaining -= len(ls.Entries)
		if ls.Truncated || remaining < 0 {
			return errors.New("listing limit")
		}
		for _, e := range ls.Entries {
			if e.Name == "" || e.Name == "." || e.Name == ".." || strings.ContainsAny(e.Name, "/\\\x00") {
				return errors.New("unsafe name")
			}
			path := e.Name
			if dir != "" {
				path = dir + "/" + path
			}
			if e.Dir {
				if err := walk(scope, path, depth+1); err != nil {
					return err
				}
			} else {
				out = append(out, desktop.Item{Scope: scope, Path: path})
			}
		}
		return nil
	}
	if len(c.Scopes) > 128 {
		return nil, errors.New("too many scopes")
	}
	for _, scope := range c.Scopes {
		if err := walk(scope, "", 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}
