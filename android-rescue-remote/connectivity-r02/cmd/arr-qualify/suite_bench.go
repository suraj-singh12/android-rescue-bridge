package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"io"
	"net"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/transport"
)

// suiteBench isolates raw path throughput on loopback, without the
// recovery protocol, inner TLS, hashing or disk writes, so the Pion and
// relay numbers are comparable with the iroh and libdatachannel benches.
func suiteBench(ctx context.Context, q *Q) {
	size := int64(256 << 20)
	if q.quick {
		size = 32 << 20
	}
	for rep := 0; rep < 3; rep++ {
		q.ev.Write("bench", benchPion(ctx, size, rep))
		q.ev.Write("bench", benchRelay(ctx, q, size, rep))
	}
}

func pump(a, b net.Conn, size int64) (time.Duration, bool) {
	buf := make([]byte, 64<<10)
	_, _ = rand.Read(buf)
	hs := sha256.New()
	done := make(chan []byte, 1)
	go func() {
		hr := sha256.New()
		_, _ = io.CopyN(hr, b, size)
		done <- hr.Sum(nil)
	}()
	t0 := time.Now()
	var sent int64
	for sent < size {
		n := int64(len(buf))
		if size-sent < n {
			n = size - sent
		}
		if _, err := a.Write(buf[:n]); err != nil {
			return 0, false
		}
		hs.Write(buf[:n])
		sent += n
	}
	got := <-done
	return time.Since(t0), string(got) == string(hs.Sum(nil))
}

func benchPion(ctx context.Context, size int64, rep int) Rec {
	r := Rec{"case": "pion-datachannel-raw-loopback", "rep": rep, "bytes": size}
	a, b := transport.NewPipeSignalers()
	cfg := transport.WebRTCConfig{IncludeLoopback: true, Interfaces: []string{"lo"}}
	type res struct {
		c   net.Conn
		err error
	}
	ans := make(chan res, 1)
	go func() {
		m, err := b.Recv(ctx)
		if err != nil {
			ans <- res{nil, err}
			return
		}
		c, _, err := transport.AnswerWebRTC(ctx, cfg, m, b)
		ans <- res{c, err}
	}()
	t0 := time.Now()
	ca, detail, err := transport.DialWebRTC(ctx, cfg, a, "bench")
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	rb := <-ans
	if rb.err != nil {
		r["ok"], r["err"] = false, rb.err.Error()
		return r
	}
	r["connect_ms"], r["detail"] = time.Since(t0).Milliseconds(), detail
	el, ok := pump(ca, rb.c, size)
	r["ok"], r["mib_s"] = ok, round(float64(size)/(1<<20)/el.Seconds(), 1)
	_ = ca.Close()
	_ = rb.c.Close()
	return r
}

func benchRelay(ctx context.Context, q *Q, size int64, rep int) Rec {
	r := Rec{"case": "wss-relay-raw-workerd-loopback", "rep": rep, "bytes": size}
	route := newRoute()
	cfg := transport.RelayConfig{BaseURL: q.relay.URL}
	pc := make(chan net.Conn, 1)
	go func() {
		c, err := transport.DialRelay(ctx, cfg, route, "phone")
		if err != nil {
			pc <- nil
			return
		}
		pc <- c
	}()
	time.Sleep(100 * time.Millisecond)
	t0 := time.Now()
	d, err := transport.DialRelay(ctx, cfg, route, "desktop")
	if err != nil {
		r["ok"], r["err"] = false, err.Error()
		return r
	}
	p := <-pc
	if p == nil {
		r["ok"], r["err"] = false, "phone dial failed"
		return r
	}
	r["connect_ms"] = time.Since(t0).Milliseconds()
	el, ok := pump(p, d, size)
	r["ok"], r["mib_s"] = ok, round(float64(size)/(1<<20)/el.Seconds(), 1)
	_ = p.Close()
	_ = d.Close()
	return r
}

func newRoute() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	const al = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	out := make([]byte, 22)
	for i := range out {
		out[i] = al[int(b[i%16]^byte(i*7))%64]
	}
	return string(out)
}
