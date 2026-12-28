package transport

import (
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/icequic"
	"strings"
	"testing"
	"time"
)

func TestRejectUnsafeMessages(t *testing.T) {
	x := exchange{ID: newID(), Until: time.Now().Add(time.Minute).Unix(), ICE: icequic.Offer{SPKI: strings.Repeat("a", 64), Candidates: []string{"1 1 udp 123456 127.0.0.1 7777 typ host"}}}
	for _, s := range []string{x.encode(requestPrefix), strings.Repeat("a", 16385), x.encode(replyPrefix), "ARRQ-@@@"} {
		if _, err := decodeExchange(s, requestPrefix, false); err == nil {
			t.Fatal("accepted invalid message")
		}
	}
	x.Until = time.Now().Add(-time.Second).Unix()
	if _, err := decodeExchange(x.encode(requestPrefix), requestPrefix, true); err == nil {
		t.Fatal("expired message")
	}
}
