//go:build unix

package main

import (
	"os"
	"syscall"
)

// stopSignals model the owner tapping Stop sharing: revoke now and keep
// answering reconnects for --linger, as the Android app does for 5 s.
func stopSignals() []os.Signal { return []os.Signal{syscall.SIGUSR1} }
