package main

import (
	"errors"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
	"testing"
	"time"
)

func TestPairRequiresSeparateInvitation(t *testing.T) {
	inv := secure.Invite{Expires: time.Now().Add(time.Minute)}
	if _, _, err := pairing(inv.Encode()); err == nil {
		t.Fatal("assisted invite treated as personal")
	}
	if _, seed, err := pairing("ARRP-" + inv.Encode()[5:]); err != nil || len(seed) != 32 {
		t.Fatal("pair failed")
	}
	if reason(errors.New("path /private/sensitive")) != "unavailable" {
		t.Fatal("unsafe diagnostics")
	}
}
