package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/harness"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/netem"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/netsim"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/phone"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/synth"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/transport"
)

func suiteRelayFail(ctx context.Context, q *Q) {
	dead := "ws://127.0.0.1:9" // discard port: connection refused
	trials := q.trials
	if q.quick {
		trials = 1
	}
	for t := 0; t < trials; t++ {
		// 1. Relay unreachable at session start: P2P cannot even signal.
		for _, nat := range []netsim.NAT{netsim.PortRestricted, netsim.Symmetric} {
			r := q.trial(ctx, trialOpts{Case: "relay-down-at-start|" + string(nat), Phone: nat, Desk: nat, Mode: harness.ModeProduct,
				RelayURL: dead, Timeout: 20 * time.Second, P2PTimeout: 8 * time.Second, Extra: Rec{"trial": t, "expected_ok": false}})
			r["err_class"] = errClass(fmt.Sprint(r["err"]))
			q.ev.Write("relayfail", r)
			// 1b. Zero-dependency fallback: offer/answer exchanged manually.
			r = q.trial(ctx, trialOpts{Case: "relay-down-manual-signal|" + string(nat), Phone: nat, Desk: nat, Mode: harness.ModeManualP2P,
				RelayURL: dead, Timeout: 30 * time.Second, P2PTimeout: 10 * time.Second, Extra: Rec{"trial": t, "expected_ok": nat != netsim.Symmetric}})
			q.ev.Write("relayfail", r)
		}

		// 2. Daily quota already exhausted (simulated platform behaviour).
		_ = q.relay.SetQuota(true)
		r := q.trial(ctx, trialOpts{Case: "quota-exhausted-at-start", Phone: netsim.Symmetric, Desk: netsim.Symmetric, Mode: harness.ModeProduct,
			Timeout: 20 * time.Second, P2PTimeout: 6 * time.Second, Extra: Rec{"trial": t, "expected_ok": false}})
		r["err_class"] = errClass(fmt.Sprint(r["err"]))
		q.ev.Write("relayfail", r)
		_ = q.relay.SetQuota(false)

		// 3. Quota exhausted mid-transfer, then reset (00:00 UTC in production).
		pp, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", q.relay.Port))
		pp.SetRate(16_000_000)
		r = q.trial(ctx, trialOpts{Case: "quota-exhausted-mid-transfer-then-reset", Phone: netsim.Symmetric, Desk: netsim.Symmetric,
			Mode: harness.ModeProduct, Path: "Camera/VID_0001.mp4", PhoneRelayURL: "ws://" + pp.Addr, Timeout: 90 * time.Second,
			Idle: 6 * time.Second, Window: 60 * time.Second, Extra: Rec{"trial": t, "quota_pause_s": 8},
			During: func(ctx context.Context, p *harness.Pair, _ *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 3<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					_ = q.relay.SetQuota(true)
					time.Sleep(8 * time.Second)
					_ = q.relay.SetQuota(false)
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
				}
			}})
		q.ev.Write("relayfail", r)
		pp.Close()
		_ = q.relay.SetQuota(false)

		// 4. Relay process killed mid-transfer and restarted.
		r = q.trial(ctx, trialOpts{Case: "relay-process-killed-mid-transfer", Phone: netsim.Symmetric, Desk: netsim.Symmetric,
			Mode: harness.ModeProduct, Path: "Camera/VID_0001.mp4", Imp: netsim.Impair{}, Timeout: 120 * time.Second,
			Idle: 6 * time.Second, Window: 90 * time.Second, Extra: Rec{"trial": t},
			During: func(ctx context.Context, p *harness.Pair, _ *netsim.Sim, ev Rec) {
				if waitServed(ctx, p, 1<<20) {
					ev["fault_start_unix_ms"] = time.Now().UnixMilli()
					t0 := time.Now()
					q.relay.Stop()
					time.Sleep(3 * time.Second)
					err := q.relay.Restart(context.Background())
					ev["relay_restart_ms"] = time.Since(t0).Milliseconds()
					ev["fault_end_unix_ms"] = time.Now().UnixMilli()
					if err != nil {
						ev["relay_restart_err"] = err.Error()
					}
				}
			}})
		q.ev.Write("relayfail", r)
	}

	// 5. Per-room byte budget (bounded relay): 4 MiB budget, 8 MiB file.
	small, err := relayproc.Start(ctx, map[string]string{"MAX_ROOM_BYTES": fmt.Sprint(4 << 20)})
	if err == nil {
		r := q.trial(ctx, trialOpts{Case: "room-byte-budget-exceeded", Phone: netsim.Symmetric, Desk: netsim.Symmetric, Mode: harness.ModeProduct,
			Path: "Camera/VID_0001.mp4", RelayURL: small.URL, Timeout: 40 * time.Second, Window: 8 * time.Second, Idle: 4 * time.Second,
			Extra: Rec{"expected_ok": false, "room_budget_bytes": 4 << 20}})
		r["err_class"] = errClass(fmt.Sprint(r["err"]))
		q.ev.Write("relayfail", r)
		small.Stop()
	}

	// 6. Relay observes ciphertext only.
	tap, _ := netem.New(fmt.Sprintf("127.0.0.1:%d", q.relay.Port))
	r := q.trial(ctx, trialOpts{Case: "relay-sees-only-ciphertext", Phone: netsim.Symmetric, Desk: netsim.Symmetric, Mode: harness.ModeRelayOnly,
		PhoneRelayURL: "ws://" + tap.Addr, Timeout: 40 * time.Second})
	r["tap_bytes"] = tap.TapLen()
	r["plaintext_marker_seen"] = tap.TapContains(synth.Marker)
	r["file_path_seen"] = tap.TapContains("IMG_0001.jpg")
	r["scope_name_seen"] = tap.TapContains("\"DCIM\"")
	r["ok"] = r["ok"] == true && r["plaintext_marker_seen"] == false && r["file_path_seen"] == false && r["scope_name_seen"] == false && tap.TapLen() > 3<<20
	q.ev.Write("relayfail", r)
	tap.Close()

	// 7. Impostor phone joins the relay room (attacker who learned the route).
	q.ev.Write("relayfail", impostor(ctx, q))
}

// impostor runs a second "phone" with its own key on the real route.
func impostor(ctx context.Context, q *Q) Rec {
	rec := Rec{"case": "impostor-phone-on-route"}
	dir, _ := os.MkdirTemp(q.work, "imp-")
	defer os.RemoveAll(dir)
	scopes, _ := synth.Phone(filepath.Join(dir, "p"))
	real, _ := phone.New(phone.Config{Scopes: scopes, Approver: func(context.Context, phone.ApprovalRequest) bool { return true }})
	fake, _ := phone.New(phone.Config{Scopes: scopes, Approver: func(context.Context, phone.ApprovalRequest) bool { return true }})
	defer real.Revoke()
	defer fake.Revoke()
	inv := real.Invite()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rc := &transport.RelayConfig{BaseURL: q.relay.URL}
	serve := func(a *phone.Agent) func(context.Context, net.Conn, string, string) {
		return func(ctx context.Context, c net.Conn, _, _ string) { _ = a.ServeConn(ctx, c) }
	}
	// Only the impostor is online at first.
	go (&transport.PhoneListener{Route: inv.Route(), Relay: rc, Serve: serve(fake)}).Run(cctx)
	time.Sleep(500 * time.Millisecond)
	strat := &transport.Strategy{Route: inv.Route(), Relay: rc}
	pinFail := 0
	c, _ := desktop.New(desktop.Config{Invite: inv, Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
		conn, r, err := strat.Dial(ctx)
		return conn, desktop.PathInfo{Kind: r.Kind}, err
	}, IdleTimeout: 4 * time.Second})
	for i := 0; i < 3; i++ {
		if err := c.Connect(cctx); err != nil && containsPin(err) {
			pinFail++
		}
	}
	rec["pin_rejections"] = pinFail
	rec["impostor_prompts"] = fake.Stats.Prompts.Load()
	rec["impostor_bytes_served"] = fake.Stats.BytesServed.Load()
	// Real phone comes online; the desktop should reach it.
	go (&transport.PhoneListener{Route: inv.Route(), Relay: rc, Serve: serve(real)}).Run(cctx)
	var err error
	for i := 0; i < 10; i++ {
		if err = c.Connect(cctx); err == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	rec["reached_real_phone_after_impostor"] = err == nil
	c.Close()
	rec["ok"] = pinFail == 3 && fake.Stats.Prompts.Load() == 0 && fake.Stats.BytesServed.Load() == 0
	rec["note"] = "an attacker who knows the route can disrupt (replace sockets) but cannot authenticate or read; availability, not confidentiality"
	return rec
}

func containsPin(err error) bool {
	return err != nil && strings.Contains(err.Error(), secure.ErrPinMismatch.Error())
}
