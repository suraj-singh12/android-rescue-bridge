package transport

import (
	"testing"
	"time"
)

// Worked example from relay-worker/docs/RELAY_PROTOCOL.md (cross-checked by
// the worker's WebCrypto verifier, the Node minting script and Python).
func TestRelayTokenWorkedExample(t *testing.T) {
	key, err := ParseRelayKey("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8")
	if err != nil {
		t.Fatal(err)
	}
	got := MintRelayToken(key, "r03ExampleRoute_abc123XYZ", time.Unix(1798761600, 0))
	if want := "AAAAAGs27IDzG5LcdciY80_qcJhq6agNPqKV5EAKyUda1pbNMWBx8Q"; got != want {
		t.Fatalf("token %s, want %s", got, want)
	}
}
