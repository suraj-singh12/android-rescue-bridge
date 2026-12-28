package rendezvous

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

// TestFileAttachmentRejections checks the R0.8 fallback chunk encryption:
// a chunk opens only for its own pairing, job, label and signed hash.
func TestFileAttachmentRejections(t *testing.T) {
	k := PairingKeys([16]byte{1}, secure.Fingerprint{2})
	other := PairingKeys([16]byte{3}, secure.Fingerprint{2})
	plain := bytes.Repeat([]byte("synthetic "), 300)
	label := FileLabel("Photos", "IMG_0001.jpg", 0)
	ct, sum, err := SealFile(k, "job-1", label, plain)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenFile(k, "job-1", label, sum, ct); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("round trip: %v", err)
	}
	flipped := append([]byte{}, ct...)
	flipped[len(flipped)-1] ^= 1
	fs := sha256.Sum256(flipped)
	cases := map[string]func() error{
		"other job": func() error { _, err := OpenFile(k, "job-2", label, sum, ct); return err },
		"other file": func() error {
			_, err := OpenFile(k, "job-1", FileLabel("Photos", "IMG_0002.jpg", 0), sum, ct)
			return err
		},
		"other offset": func() error {
			_, err := OpenFile(k, "job-1", FileLabel("Photos", "IMG_0001.jpg", FbChunkSize), sum, ct)
			return err
		},
		"other pairing":      func() error { _, err := OpenFile(other, "job-1", label, sum, ct); return err },
		"hash mismatch":      func() error { _, err := OpenFile(k, "job-1", label, sum, flipped); return err },
		"tampered, new hash": func() error { _, err := OpenFile(k, "job-1", label, hex.EncodeToString(fs[:]), flipped); return err },
		"truncated": func() error {
			s := sha256.Sum256(ct[:8])
			_, err := OpenFile(k, "job-1", label, hex.EncodeToString(s[:]), ct[:8])
			return err
		},
	}
	for name, f := range cases {
		if err := f(); !errors.Is(err, ErrFileAuth) {
			t.Errorf("%s: got %v, want ErrFileAuth", name, err)
		}
	}
}
