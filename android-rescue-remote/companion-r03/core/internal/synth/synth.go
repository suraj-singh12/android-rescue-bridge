// Package synth creates deterministic synthetic phone storage. No real
// personal data is ever used by the prototype or its tests.
package synth

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
)

// Marker is embedded at the start of every synthetic file so tests can
// prove the relay never observes plaintext.
const Marker = "ARR-SYNTHETIC-PLAINTEXT-MARKER-7f3c9e"

// WriteFile writes size deterministic bytes derived from seed.
func WriteFile(path string, size int64, seed uint64) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var key [32]byte
	for i := range key {
		key[i] = byte(seed >> (8 * (i % 8)))
	}
	src := rand.NewChaCha8(key)
	h := sha256.New()
	w := io.MultiWriter(f, h)
	buf := make([]byte, 1<<20)
	var written int64
	first := true
	for written < size {
		_, _ = src.Read(buf)
		if first {
			copy(buf, Marker)
			// repeat marker every 4 KiB in the first block too
			for off := 4096; off+len(Marker) < len(buf); off += 4096 {
				copy(buf[off:], Marker)
			}
			first = false
		}
		n := int64(len(buf))
		if size-written < n {
			n = size - written
		}
		if _, err := w.Write(buf[:n]); err != nil {
			return "", err
		}
		written += n
	}
	return hex.EncodeToString(h.Sum(nil)), f.Sync()
}

// SHA256File hashes a file.
func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Phone builds a small synthetic phone storage tree and returns
// scope -> directory.
func Phone(root string) (map[string]string, error) {
	dcim := filepath.Join(root, "DCIM")
	docs := filepath.Join(root, "Documents")
	private := filepath.Join(root, "Android-data-private")
	files := []struct {
		p    string
		size int64
	}{
		{filepath.Join(dcim, "Camera", "IMG_0001.jpg"), 3 << 20},
		{filepath.Join(dcim, "Camera", "IMG_0002.jpg"), 2<<20 + 12345},
		{filepath.Join(dcim, "Camera", "VID_0001.mp4"), 8 << 20},
		{filepath.Join(docs, "notes.txt"), 4321},
		{filepath.Join(docs, "empty.bin"), 0},
		{filepath.Join(private, "secret.db"), 65536},
	}
	for i := 1; i <= 8; i++ {
		files = append(files, struct {
			p    string
			size int64
		}{filepath.Join(dcim, "Burst", fmt.Sprintf("BURST_%04d.jpg", i)), 1 << 20})
	}
	for i, f := range files {
		if _, err := os.Stat(f.p); err == nil {
			continue
		}
		if _, err := WriteFile(f.p, f.size, uint64(i+1)); err != nil {
			return nil, err
		}
	}
	// A symlink inside an approved scope that points outside it.
	_ = os.Symlink(filepath.Join(private, "secret.db"), filepath.Join(docs, "escape-link.db"))
	return map[string]string{"DCIM": dcim, "Documents": docs}, nil
}
