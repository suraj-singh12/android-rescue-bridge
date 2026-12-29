package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/desktop"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/paircode"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/rendezvous"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// ParsePairing validates an R0.7 My Devices invitation ("ARRP-" with a
// mailbox rendezvous).
func ParsePairing(text string) (secure.Invite, error) {
	s := strings.TrimSpace(text)
	if !strings.HasPrefix(s, "ARRP-") {
		return secure.Invite{}, errors.New("this is not a My Devices invitation")
	}
	inv, err := secure.ParseInvite("ARR1-" + s[5:])
	if err != nil {
		return inv, err
	}
	if inv.Mailbox() == "" {
		return inv, errors.New("this invitation is for the R0.6 local listener; use an R0.7 invitation")
	}
	return inv, nil
}

// Pair completes first pairing through the mailbox. The phone owner must
// compare onSAS's code with the phone and tap Trust; nothing is saved
// unless that approval arrives within the invitation's lifetime.
func Pair(ctx context.Context, text, name string, direct transport.DirectConfig, onSAS func(string)) (Device, error) {
	if code, ok := paircode.Normalize(text); ok {
		box, err := rendezvous.OpenServers([]string{paircode.Server})
		if err != nil {
			return Device{}, paircode.ErrMailbox
		}
		text, err = paircode.Resolve(ctx, box, code)
		if err != nil {
			return Device{}, err
		}
		if inv, e := ParsePairing(text); e != nil || inv.Mailbox() != paircode.Server {
			return Device{}, paircode.ErrCode
		}
	}
	inv, err := ParsePairing(text)
	if err != nil {
		return Device{}, err
	}
	base := inv.Mailbox()
	box, err := rendezvous.OpenServers([]string{base})
	if err != nil {
		return Device{}, err
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return Device{}, err
	}
	pin := inv.PhoneFP
	ch := &rendezvous.Channel{Box: box, Keys: rendezvous.PairingKeys(inv.Secret, inv.PhoneFP),
		Self: rendezvous.RoleMac, Signer: ed25519.NewKeyFromSeed(seed), Peer: &pin}
	direct.MaxCandidates = 12
	if direct.ConnectTimeout <= 0 {
		direct.ConnectTimeout = 25 * time.Second
	}
	strat := &transport.Strategy{P2P: &direct, Phone: inv.PhoneFP, P2PTimeout: 40 * time.Second,
		Signal: func(ctx context.Context) (transport.Signaler, error) {
			return transport.DialMailboxSignal(ctx, ch, "pair")
		}}
	if name == "" {
		name = "My phone"
	}
	c, err := desktop.New(desktop.Config{Invite: inv, PersonalSeed: seed, Name: "Rescue on Mac", OnSAS: onSAS,
		Dial: func(ctx context.Context) (net.Conn, desktop.PathInfo, error) {
			conn, r, err := strat.Dial(ctx)
			return conn, desktop.PathInfo{Kind: r.Kind, Detail: r.Detail}, err
		}})
	if err != nil {
		return Device{}, err
	}
	strat.Me = c.Identity()
	defer c.Close()
	if err := c.Connect(ctx); err != nil {
		return Device{}, err
	}
	d := Device{Seed: seed, Pin: inv.PhoneFP, Secret: inv.Secret, ID: DeviceID(inv.PhoneFP), Name: name,
		Servers: []string{base}, Paired: time.Now().Unix(), Source: "r07"}
	return d, d.Validate()
}

// Forget tells the phone, best effort, that this computer removed the
// pairing, then deletes it from the store. Removal on the phone remains
// the authoritative way to end access.
func Forget(ctx context.Context, s Store, id string) error { return ForgetWith(ctx, s, id, nil) }

// ForgetWith also keeps pre-sealed forget notices in ts for reposting, so a
// phone offline for longer than the mailbox cache still receives one.
func ForgetWith(ctx context.Context, s Store, id string, ts *Tombstones) error {
	d, err := Find(s, id)
	if err != nil {
		return err
	}
	var notice error
	if box, err := rendezvous.OpenServers(d.Servers); err == nil {
		notice = d.Channel(box).Send(ctx, rendezvous.TForget, "", nil, 30*24*time.Hour)
	}
	if ts != nil {
		if ns, err := ForgetNotices(d, 30, time.Now()); err == nil {
			_ = ts.Add(ns...)
		}
	}
	if err := s.Remove(id); err != nil {
		return err
	}
	return notice
}
