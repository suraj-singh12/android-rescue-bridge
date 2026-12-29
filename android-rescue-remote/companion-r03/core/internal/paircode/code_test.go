package paircode

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
)

func TestFormat(t *testing.T) {
	for range 1000 {
		s := New()
		if len(s) != 9 || s[4] != '-' {
			t.Fatal("format")
		}
		if n, ok := Normalize(strings.ToLower(s[:4] + s[5:])); !ok || n != s {
			t.Fatal("normalization")
		}
	}
	for _, s := range []string{"", "AAAAAAAA", "23456789", "ABC-DEF34", "ABCD--2345", "ABCD-1234", "abcd-23o5", "ABCD-2345x"} {
		if _, ok := Normalize(s); ok {
			t.Fatal("accepted malformed code")
		}
	}
}
func TestExchange(t *testing.T) {
	const code = "ABCD-2345"
	const invite = "ARRP-synthetic-secret"
	for _, input := range []string{"abcd2345", "ABCD-2346"} {
		box := &rendezvous.Memory{}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- Offer(ctx, box, code, invite) }()
		got, err := Resolve(ctx, box, input)
		if e := <-done; e != nil {
			t.Fatal(e)
		}
		if input == "abcd2345" {
			if got != invite || err != nil {
				t.Fatal("round trip", err)
			}
		} else if !errors.Is(err, ErrCode) || got != "" {
			t.Fatal("wrong code accepted")
		}
		msgs, _ := box.Poll(ctx, []string{route(code)}, 0)
		if len(msgs) != 1 {
			t.Fatal("request count")
		}
		a, _ := wire.DecodeString(msgs[0].Text)
		responses, _ := box.Poll(ctx, []string{reply(a)}, 0)
		if len(responses) != 1 {
			t.Fatal("reply count")
		}
		for _, m := range append(msgs, responses...) {
			b, _ := wire.DecodeString(m.Text)
			if strings.Contains(string(b), invite) || strings.Contains(string(b), code) {
				t.Fatal("plaintext")
			}
		}
		retry, stop := context.WithTimeout(ctx, 40*time.Millisecond)
		defer stop()
		if v, e := Resolve(retry, box, input); e == nil || v != "" {
			t.Fatal("reuse")
		}
	}
}
func TestStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	box := &rendezvous.Memory{}
	if Offer(ctx, box, New(), "synthetic") == nil {
		t.Fatal("stopped")
	}
	if _, e := Resolve(ctx, box, New()); e == nil || box.PostCount() != 0 {
		t.Fatal("posted after stop")
	}
}

func TestLoopbackNtfy(t *testing.T) {
	base := os.Getenv("ARR_R07_MAILBOX")
	if base == "" {
		t.Skip("requires local ntfy")
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("local test server required")
	}
	box, err := rendezvous.NewNtfy(base)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	code := New()
	done := make(chan error, 1)
	go func() { done <- Offer(ctx, box, code, "synthetic") }()
	result, err := Resolve(ctx, box, code)
	if err != nil || result != "synthetic" {
		t.Fatal("lookup failed", err)
	}
	if err := <-done; err != nil {
		t.Fatal("offer failed", err)
	}
}
