package transport_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/relayproc"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/transport"
)

// Ends with different flow-control windows must not stall, and bytes must
// arrive intact and in order through the relay room.
func TestRelayMismatchedWindows(t *testing.T) {
	r, err := relayproc.Start(context.Background(), nil)
	if err != nil {
		t.Skip(err)
	}
	defer r.Stop()
	for _, w := range []struct{ phone, desk int }{{16 << 10, 4 << 20}, {4 << 20, 16 << 10}, {64 << 10, 64 << 10}} {
		route := fmt.Sprintf("testroute%013d", time.Now().UnixNano()%1e13)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		pc := make(chan net.Conn, 1)
		go func() {
			c, err := transport.DialRelay(ctx, transport.RelayConfig{BaseURL: r.URL, Window: w.phone}, route, "phone")
			if err != nil {
				t.Error(err)
			}
			pc <- c
		}()
		time.Sleep(200 * time.Millisecond)
		d, err := transport.DialRelay(ctx, transport.RelayConfig{BaseURL: r.URL, Window: w.desk, Token: transport.TokenSource(mustKey(t))}, route, "desktop")
		if err != nil {
			t.Fatal(err)
		}
		p := <-pc
		data := make([]byte, 3<<20)
		_, _ = rand.Read(data)
		// A small write first leaves a remainder in flight that is below
		// the receiver's acknowledgement threshold (regression).
		go func() { _, _ = p.Write(data[:100]); time.Sleep(50 * time.Millisecond); _, _ = p.Write(data[100:]) }()
		got := make([]byte, len(data))
		done := make(chan error, 1)
		go func() { _, err := io.ReadFull(d, got); done <- err }()
		select {
		case err := <-done:
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("windows %+v: err=%v equal=%v", w, err, bytes.Equal(got, data))
			}
		case <-ctx.Done():
			t.Fatalf("windows %+v: stalled", w)
		}
		p.Close()
		d.Close()
		cancel()
	}
}

func mustKey(t *testing.T) []byte {
	k, err := transport.ParseRelayKey(relayproc.TestRelayKey)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
