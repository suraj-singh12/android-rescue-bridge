package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/proto"
)

// SR-06: a phone that announces N bytes but ends after fewer, with an End
// frame that is self-consistent (size and SHA-256 of the short content),
// must not get a truncated file published as verified.
func TestTruncatedTransferIsNotPublished(t *testing.T) {
	dest := t.TempDir()
	part := filepath.Join(dest, ".arr-partial", "k.part")

	if err := os.MkdirAll(filepath.Dir(part), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(part)
	if err != nil {
		t.Fatal(err)
	}
	short := []byte("only the first part")
	sum := sha256.Sum256(short)
	end, _ := json.Marshal(proto.End{Size: int64(len(short)), SHA256: hex.EncodeToString(sum[:])})
	frames := make(chan frame, 2)
	frames <- frame{t: proto.TData, b: short}
	frames <- frame{t: proto.TEnd, b: end}
	c := &Client{cfg: Config{IdleTimeout: 1e9}, frames: frames}
	var res Result
	root, err := os.OpenRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ok, err := c.receive(context.Background(), root, out, sha256.New(), 0, proto.GetStart{Size: 1000},
		dest, "x.bin", ".arr-partial/k.part", ".arr-partial/k.json", "Docs", &res)
	if ok || !errors.Is(err, errIntegrity) {
		t.Fatalf("truncated transfer accepted: ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "Docs", "x.bin")); !os.IsNotExist(err) {
		t.Fatalf("truncated file published: %v", err)
	}
}
