package transport

import (
	"strings"
	"testing"
)

// R0.9: Tailscale/Headscale IPv6 addresses survive a short offer; the
// shared 100.64.0.0/10 range is not promoted (carrier NAT uses it too).
func TestTrimOfferKeepsOverlay(t *testing.T) {
	c := []string{
		"candidate:1 1 udp 2130706431 192.168.1.20 50000 typ host",
		"candidate:2 1 udp 2130706431 10.0.0.5 50001 typ host",
		"candidate:3 1 udp 2130706431 100.80.1.2 50002 typ host",
		"candidate:4 1 udp 2130706431 fd00::1 50003 typ host",
		"candidate:5 1 udp 2130706431 fd7a:115c:a1e0::1234 50004 typ host",
		"candidate:6 1 udp 1694498815 203.0.113.9 40000 typ srflx raddr 0.0.0.0 rport 0",
	}
	got := TrimOffer(c, 2)
	if len(got) != 2 || !strings.Contains(got[0], "srflx") || !strings.Contains(got[1], "fd7a:115c:a1e0::1234") {
		t.Fatalf("offer: %v", got)
	}
	if all := TrimOffer(c, 0); !strings.Contains(all[len(all)-1], "fd00::1") {
		t.Fatalf("other ULA should stay last: %v", all)
	}
}
