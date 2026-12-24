package transport

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// SR-08: dial failures quote the request URL; the admission token must not
// appear in the error (which reaches logs and JSON reports).
func TestRelayDialErrorDoesNotLeakAdmissionToken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close() // nothing listens: connection refused
	const tok = "SECRET-ADMISSION-TOKEN-0123456789abcdefghijklmnopqrstuv"
	cfg := RelayConfig{BaseURL: "ws://" + addr, Token: func(string) string { return tok }, PairWait: time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = DialRelay(ctx, cfg, "AAAAAAAAAAAAAAAAAAAAAA", "desktop")
	if err == nil {
		t.Fatal("dial unexpectedly succeeded")
	}
	if strings.Contains(err.Error(), tok) {
		t.Fatalf("token leaked: %v", err)
	}
	if !strings.Contains(err.Error(), "REDACTED") {
		t.Fatalf("expected the URL with a redacted token, got: %v", err)
	}
}
