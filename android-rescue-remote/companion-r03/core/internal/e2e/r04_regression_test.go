// R0.4 security-review regression tests (consent and desktop confinement).
// Findings are numbered as in docs/SECURITY_REVIEW_R04.md.
package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/synth"
)

// newEnvWith is newEnv with a custom owner approver.
func newEnvWith(t *testing.T, approver phone.Approver) *env {
	t.Helper()
	root := t.TempDir()
	scopes, err := synth.Phone(filepath.Join(root, "phone"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := phone.New(phone.Config{Scopes: scopes, TTL: time.Minute, Approver: approver})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Revoke)
	return &env{agent: a, scopes: scopes, dest: filepath.Join(root, "desktop"), root: root}
}

// SR-01: the helper must be able to read the code while the owner decides.
// The owner here only allows when the desktop already showed the same code.
func TestSASShownToHelperBeforeOwnerDecides(t *testing.T) {
	shown := make(chan string, 4)
	e := newEnvWith(t, func(ctx context.Context, r phone.ApprovalRequest) bool {
		select {
		case s := <-shown:
			return s == r.SAS
		case <-time.After(5 * time.Second):
			return false // helper had nothing to read: the owner must deny
		}
	})
	c, err := desktop.New(desktop.Config{Invite: e.agent.Invite(), Name: "helper", Dial: e.dialer(nil),
		IdleTimeout: 3 * time.Second, ReconnectWindow: 5 * time.Second,
		OnSAS: func(s string) { shown <- s }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if err := c.Connect(context.Background()); err != nil {
		t.Fatalf("connect with SAS comparison: %v", err)
	}
	// Reconnecting with the approved key shows no new code (no new prompt).
	c.Drop()
	if _, err := c.Download(context.Background(), "DCIM", "Camera/IMG_0001.jpg", e.dest); err != nil {
		t.Fatal(err)
	}
	if n := len(shown); n != 0 {
		t.Fatalf("code shown again after approval (%d times)", n)
	}
	if p := e.agent.Stats.Prompts.Load(); p != 1 {
		t.Fatalf("prompts = %d, want 1", p)
	}
}

// SR-04: the helper-controlled name cannot inject control, bidi or
// zero-width characters into the approval prompt, and stays short.
func TestDesktopNameSanitizedForPrompt(t *testing.T) {
	var got string
	e := newEnvWith(t, func(ctx context.Context, r phone.ApprovalRequest) bool { got = r.DesktopName; return false })
	evil := "Mom\u2019s Mac\u202Egnp.exe\n\nCODE 000 000\u200B\x1b[2J" + strings.Repeat("é", 60) + "\xff"
	c, err := desktop.New(desktop.Config{Invite: e.agent.Invite(), Name: evil, Dial: e.dialer(nil),
		IdleTimeout: 3 * time.Second, ReconnectWindow: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	_ = c.Connect(context.Background()) // denied
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) > phone.MaxNameRunes {
		t.Fatalf("name not bounded/valid: %q", got)
	}
	for _, r := range got {
		if unicode.In(r, unicode.Cc, unicode.Cf) || r == '\n' {
			t.Fatalf("control/format rune %U in %q", r, got)
		}
	}
	if !strings.HasPrefix(got, "Mom\u2019s Mac") {
		t.Fatalf("legitimate text lost: %q", got)
	}
	for _, blank := range []string{"\u202E\u200B\t", "\u3164\u115F\u2800"} {
		if phone.DisplayName(blank) != "unnamed computer" {
			t.Fatalf("blank-looking name %q not replaced", blank)
		}
	}
	if n := phone.DisplayName(strings.Repeat("a", 39) + " b"); strings.HasSuffix(n, " ") || utf8.RuneCountInString(n) > phone.MaxNameRunes {
		t.Fatalf("name ends in a space or is too long: %q", n)
	}
}

// SR-05: a scope name can never place files outside the destination, even
// when a malicious phone announces and serves a scope called "..".
func TestDesktopRejectsEscapingScopeNames(t *testing.T) {
	root := t.TempDir()
	scopes, err := synth.Phone(filepath.Join(root, "phone"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := phone.New(phone.Config{Scopes: map[string]string{"..": scopes["DCIM"], "DCIM": scopes["DCIM"]}, TTL: time.Minute,
		Approver: func(context.Context, phone.ApprovalRequest) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Revoke)
	e := &env{agent: a, dest: filepath.Join(root, "desktop"), root: root}
	c := e.client(t, a.Invite(), nil)
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	for _, sc := range []string{"..", "../outside", ".", "a/b", `a\b`, "", ".arr-partial", ".ARR-Partial", "DCIM\x00"} {
		if _, err := c.Download(ctx, sc, "Camera/IMG_0001.jpg", e.dest); err == nil {
			t.Fatalf("scope %q accepted", sc)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Camera")); !os.IsNotExist(err) {
		t.Fatalf("file written outside the destination: %v", err)
	}
	if _, err := c.Download(ctx, "DCIM", "Camera/IMG_0001.jpg", e.dest); err != nil {
		t.Fatalf("valid scope refused: %v", err)
	}
}
