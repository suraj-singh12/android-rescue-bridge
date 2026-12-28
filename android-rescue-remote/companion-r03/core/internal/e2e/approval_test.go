package e2e

import (
	"context"
	"fmt"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/phone"
	"os"
	"testing"
	"time"
)

func TestApprovalWindow(t *testing.T) {
	delays := []int{5, 10, 15, 30, 60, 90}
	for _, d := range delays {
		t.Run(fmt.Sprint(d), func(t *testing.T) {
			t.Parallel()
			unit := time.Millisecond * 10
			idle := unit * 10
			if os.Getenv("ARR_REAL_DELAYS") == "1" {
				unit = time.Second
				idle = 0
			}
			a, err := phone.New(phone.Config{Scopes: map[string]string{"Test": t.TempDir()}, TTL: 3 * time.Minute, Approver: func(ctx context.Context, r phone.ApprovalRequest) bool {
				select {
				case <-time.After(time.Duration(d) * unit):
					return true
				case <-ctx.Done():
					return false
				}
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer a.Revoke()
			e := &env{agent: a}
			c, err := desktop.New(desktop.Config{Invite: a.Invite(), Dial: e.dialer(nil), IdleTimeout: idle})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if err := c.Connect(t.Context()); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Ping(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPendingApprovalExclusive(t *testing.T) {
	entered, release := make(chan struct{}, 2), make(chan struct{})
	e := newEnvWith(t, func(ctx context.Context, r phone.ApprovalRequest) bool {
		entered <- struct{}{}
		select {
		case <-ctx.Done():
			return false
		case <-release:
			return true
		}
	})
	first := e.client(t, e.agent.Invite(), nil)
	second := e.client(t, e.agent.Invite(), nil)
	result := make(chan error, 1)
	go func() { result <- first.Connect(t.Context()) }()
	select {
	case <-entered:
	case <-time.After(time.Second * 3):
		t.Fatal("no prompt")
	}
	if err := second.Connect(t.Context()); protoCode(err) != "busy" {
		t.Fatalf("concurrent request: %v", err)
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if e.agent.Stats.Prompts.Load() != 1 {
		t.Fatal("two prompts")
	}
}

func TestDecisionFailure(t *testing.T) {
	for _, reason := range []string{"expiry", "interrupt", "reject", "timeout"} {
		t.Run(reason, func(t *testing.T) {
			ttl := time.Minute
			if reason == "expiry" {
				ttl = time.Second
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a, err := phone.New(phone.Config{Scopes: map[string]string{"Test": t.TempDir()}, TTL: ttl, ApprovalTimeout: 2 * time.Second, Approver: func(c context.Context, r phone.ApprovalRequest) bool {
				switch reason {
				case "interrupt":
					cancel()
					return false
				case "reject":
					return false
				default:
					<-c.Done()
					return true // late approval must never win
				}
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer a.Revoke()
			e := &env{agent: a}
			client := e.client(t, a.Invite(), nil)
			err = client.Connect(ctx)
			if err == nil || client.Connected() {
				t.Fatal("unexpected access")
			}
			if reason == "expiry" {
				select {
				case <-a.Done():
				case <-time.After(time.Second):
					t.Fatal("expiry timer")
				}
			}
			if reason == "expiry" && a.State() != phone.StateExpired {
				t.Fatal(a.State())
			}
			if reason == "reject" && protoCode(err) != "denied" {
				t.Fatal(err)
			}
		})
	}
}
