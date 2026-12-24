package udpem

import (
	"math"
	"net"
	"testing"
	"time"
)

// harness: desktop socket D, phone socket P, forwarder between them.
type harness struct {
	f    *Forwarder
	d, p *net.UDPConn
	f1   *net.UDPAddr
}

func newHarness(t *testing.T, d2p, p2d Impair) *harness {
	t.Helper()
	d, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	p, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	_ = p.SetReadBuffer(8 << 20)
	f, err := New(Config{DesktopListen: "127.0.0.1:0", PhoneListen: "127.0.0.1:0",
		Desktop: d.LocalAddr().String(), Phone: p.LocalAddr().String(), D2P: d2p, P2D: p2d, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	f.Start()
	f1, _ := net.ResolveUDPAddr("udp", f.F1())
	t.Cleanup(func() { f.Close(); d.Close(); p.Close() })
	return &harness{f: f, d: d, p: p, f1: f1}
}

func TestLossRate(t *testing.T) {
	h := newHarness(t, Impair{Loss: 0.05}, Impair{})
	const n = 20000
	buf := make([]byte, 200)
	for i := 0; i < n; i++ {
		if _, err := h.d.WriteToUDP(buf, h.f1); err != nil {
			t.Fatal(err)
		}
		if i%500 == 0 {
			time.Sleep(time.Millisecond) // avoid socket-buffer drops
		}
	}
	time.Sleep(200 * time.Millisecond)
	s := h.f.Stats().D2P
	if s.RxPkts != n {
		t.Fatalf("forwarder received %d of %d", s.RxPkts, n)
	}
	rate := float64(s.DropLoss) / n
	// 5% of 20000: sd = sqrt(n p (1-p)) ~ 31 pkts (0.15%); allow 4 sd.
	if math.Abs(rate-0.05) > 0.007 {
		t.Fatalf("loss rate %.4f, want 0.05±0.007", rate)
	}
	t.Logf("loss rate %.4f (dropped %d of %d)", rate, s.DropLoss, n)
}

func TestGilbertElliott(t *testing.T) {
	p, r := 0.0045, 0.222 // ~2% average, mean burst 4.5
	h := newHarness(t, Impair{GEP: p, GER: r}, Impair{})
	const n = 40000
	buf := make([]byte, 200)
	for i := 0; i < n; i++ {
		_, _ = h.d.WriteToUDP(buf, h.f1)
		if i%500 == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	time.Sleep(200 * time.Millisecond)
	s := h.f.Stats().D2P
	rate := float64(s.DropGE) / float64(s.RxPkts)
	want := p / (p + r)
	if math.Abs(rate-want) > 0.008 {
		t.Fatalf("GE loss %.4f, want %.4f±0.008", rate, want)
	}
	t.Logf("GE loss %.4f (want %.4f)", rate, want)
}

func TestDelay(t *testing.T) {
	h := newHarness(t, Impair{Delay: 40 * time.Millisecond}, Impair{})
	buf := make([]byte, 100)
	rb := make([]byte, 2000)
	var worst, sum time.Duration
	const n = 20
	for i := 0; i < n; i++ {
		t0 := time.Now()
		_, _ = h.d.WriteToUDP(buf, h.f1)
		_ = h.p.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, err := h.p.ReadFromUDP(rb); err != nil {
			t.Fatal(err)
		}
		el := time.Since(t0)
		sum += el
		if d := el - 40*time.Millisecond; d > worst {
			worst = d
		}
		if el < 40*time.Millisecond {
			t.Fatalf("delivered early: %v", el)
		}
	}
	mean := sum / n
	if worst > 3*time.Millisecond {
		t.Fatalf("delay overshoot %v (mean %v)", worst, mean)
	}
	t.Logf("mean one-way %v, worst overshoot %v", mean, worst)
}

func TestRateLimit(t *testing.T) {
	const rate = 20_000_000 // 20 Mbit/s
	h := newHarness(t, Impair{RateBps: rate, QueueMs: 100}, Impair{})
	payload := make([]byte, 1172) // 1200 bytes with overhead
	done := make(chan struct{})
	var got int
	var first, last time.Time
	go func() {
		defer close(done)
		rb := make([]byte, 2000)
		for {
			_ = h.p.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
			n, _, err := h.p.ReadFromUDP(rb)
			if err != nil {
				return
			}
			if first.IsZero() {
				first = time.Now()
			}
			last = time.Now()
			got += n + 28
		}
	}()
	// Offer ~2x the line rate for 1.5 s.
	end := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(end) {
		for i := 0; i < 10; i++ {
			_, _ = h.d.WriteToUDP(payload, h.f1)
		}
		time.Sleep(2 * time.Millisecond) // 10*1200*8/2ms = 48 Mbit/s offered
	}
	<-done
	measured := float64(got*8) / last.Sub(first).Seconds()
	if math.Abs(measured-rate)/rate > 0.05 {
		t.Fatalf("measured %.2f Mbit/s, want 20±5%%", measured/1e6)
	}
	s := h.f.Stats().D2P
	if s.DropQueue == 0 {
		t.Fatalf("expected drop-tail drops at 2x offered load")
	}
	t.Logf("measured %.2f Mbit/s, queue drops %d of %d", measured/1e6, s.DropQueue, s.RxPkts)
}

func TestBlackoutAndRebind(t *testing.T) {
	h := newHarness(t, Impair{}, Impair{})
	buf := []byte("x")
	rb := make([]byte, 100)
	h.f.Blackout(150 * time.Millisecond)
	_, _ = h.d.WriteToUDP(buf, h.f1)
	_ = h.p.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := h.p.ReadFromUDP(rb); err == nil {
		t.Fatal("packet passed during blackout")
	}
	time.Sleep(100 * time.Millisecond)
	_, _ = h.d.WriteToUDP(buf, h.f1)
	_ = h.p.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := h.p.ReadFromUDP(rb); err != nil {
		t.Fatal("packet lost after blackout")
	}
	nf1, err := h.f.Rebind()
	if err != nil {
		t.Fatal(err)
	}
	// phone -> desktop now arrives from the new port
	f2, _ := net.ResolveUDPAddr("udp", h.f.F2())
	_, _ = h.p.WriteToUDP(buf, f2)
	_ = h.d.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, from, err := h.d.ReadFromUDP(rb)
	if err != nil || from.String() != nf1 {
		t.Fatalf("after rebind got from=%v err=%v want %s", from, err, nf1)
	}
	// desktop -> old F1 is dropped, new F1 works
	_, _ = h.d.WriteToUDP(buf, h.f1)
	_ = h.p.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := h.p.ReadFromUDP(rb); err == nil {
		t.Fatal("old F1 still forwards after rebind")
	}
	_, _ = h.d.WriteToUDP(buf, from)
	_ = h.p.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, _, err := h.p.ReadFromUDP(rb); err != nil {
		t.Fatal("new F1 does not forward")
	}
}
