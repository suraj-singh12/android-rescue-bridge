package mobile

import (
	"io"
	"os"
	"syscall"
	"testing"
	"time"
)

// SR-10: a descriptor the provider hands over after the timeout is closed,
// not leaked. The reader of a pipe sees EOF only once every copy of the
// write end is closed, which proves the late descriptor was closed.
func TestLateSAFDescriptorIsClosed(t *testing.T) {
	old := fsTimeout
	fsTimeout = 50 * time.Millisecond
	t.Cleanup(func() { fsTimeout = old })
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	late, err := syscall.Dup(int(w.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	_, err = openFdBounded(func() (int, error) { time.Sleep(200 * time.Millisecond); return late, nil })
	if err == nil {
		t.Fatal("slow provider did not time out")
	}
	done := make(chan error, 1)
	go func() { _, err := io.ReadAll(r); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		syscall.Close(late)
		t.Fatal("late descriptor leaked (still open)")
	}
}
