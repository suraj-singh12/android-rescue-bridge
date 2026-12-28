// Package netutil holds small connection helpers shared by both endpoints.
package netutil

import (
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// WatchdogConn closes the wrapped connection when a Read or Write has been
// pending without any progress for longer than Timeout. This bounds how long
// a dead path (silent NAT rebinding, blackholed relay, suspended phone) can
// stall a session, independent of the transport's own keepalives.
type WatchdogConn struct {
	net.Conn
	timeout  time.Duration
	last     atomic.Int64 // unix nanos of last progress
	pending  atomic.Int32
	once     sync.Once
	stop     chan struct{}
	fired    atomic.Bool
	deciding atomic.Bool
}

// NewWatchdog wraps c. Timeout <= 0 disables the watchdog.
func NewWatchdog(c net.Conn, timeout time.Duration) *WatchdogConn {
	w := &WatchdogConn{Conn: c, timeout: timeout, stop: make(chan struct{})}
	w.last.Store(time.Now().UnixNano())
	if timeout > 0 {
		go w.run()
	}
	return w
}

// AwaitDecision switches the idle timer off only for the separately
// deadline-bound first Hello response. Restart from now on return.
func (w *WatchdogConn) AwaitDecision(on bool) {
	w.last.Store(time.Now().UnixNano())
	w.deciding.Store(on)
}

func (w *WatchdogConn) run() {
	tick := time.NewTicker(w.timeout / 4)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return
		case now := <-tick.C:
			if !w.deciding.Load() && w.pending.Load() > 0 && now.UnixNano()-w.last.Load() > int64(w.timeout) {
				w.fired.Store(true)
				_ = w.Close()
				return
			}
		}
	}
}

// Fired reports whether the watchdog closed the connection.
func (w *WatchdogConn) Fired() bool { return w.fired.Load() }

func (w *WatchdogConn) Read(b []byte) (int, error) {
	if w.pending.Add(1) == 1 {
		w.last.Store(time.Now().UnixNano())
	}
	n, err := w.Conn.Read(b)
	w.pending.Add(-1)
	if n > 0 {
		w.last.Store(time.Now().UnixNano())
	}
	return n, err
}

func (w *WatchdogConn) Write(b []byte) (int, error) {
	if w.pending.Add(1) == 1 {
		w.last.Store(time.Now().UnixNano())
	}
	n, err := w.Conn.Write(b)
	w.pending.Add(-1)
	if n > 0 {
		w.last.Store(time.Now().UnixNano())
	}
	return n, err
}

// Close closes the connection once.
func (w *WatchdogConn) Close() error {
	var err error
	w.once.Do(func() {
		close(w.stop)
		err = w.Conn.Close()
	})
	return err
}
