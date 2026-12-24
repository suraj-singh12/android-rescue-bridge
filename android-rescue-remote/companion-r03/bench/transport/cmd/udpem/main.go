// Command udpem runs the udpem impairment forwarder.
//
// Per-direction flags: every impairment flag exists unprefixed (both
// directions) and with a d2p- or p2d- prefix (overrides one direction).
// d2p = desktop -> phone (arrives on F1), p2d = phone -> desktop (arrives on F2).
//
// Control:
//   - schedule flags (--blackout-at/--blackout-for, --rebind-at), clocked from
//     start, or from the moment --sched-after-bytes bytes have been forwarded;
//   - HTTP on --control: GET /stats, POST /blackout?for=5s, POST /rebind.
//
// On SIGINT/SIGTERM (or after --duration) it writes the JSON stats dump to
// --stats (and stdout).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"arr/r03/bench/transport/udpem"
)

type dirFlags struct {
	delay, jitter  *time.Duration
	loss, geP, geR *float64
	geLossBad      *float64
	rate           *string
	queueMs        *float64
	set            map[string]bool
}

func regDir(prefix string) *dirFlags {
	return &dirFlags{
		delay:     flag.Duration(prefix+"delay", 0, "one-way delay"),
		jitter:    flag.Duration(prefix+"jitter", 0, "extra uniform jitter [0,j), no reordering"),
		loss:      flag.Float64(prefix+"loss", 0, "Bernoulli loss probability"),
		geP:       flag.Float64(prefix+"ge-p", 0, "Gilbert-Elliott P(good->bad)"),
		geR:       flag.Float64(prefix+"ge-r", 0, "Gilbert-Elliott P(bad->good)"),
		geLossBad: flag.Float64(prefix+"ge-loss-bad", 1, "loss probability in GE bad state"),
		rate:      flag.String(prefix+"rate", "0", "rate limit in bits/s (suffix k/M/G allowed)"),
		queueMs:   flag.Float64(prefix+"queue-ms", 100, "drop-tail queue bound in ms of line rate"),
	}
}

func parseRate(s string) int64 {
	mult := 1.0
	if n := len(s); n > 0 {
		switch s[n-1] {
		case 'k', 'K':
			mult, s = 1e3, s[:n-1]
		case 'm', 'M':
			mult, s = 1e6, s[:n-1]
		case 'g', 'G':
			mult, s = 1e9, s[:n-1]
		}
	}
	var v float64
	if _, err := fmt.Sscan(s, &v); err != nil {
		log.Fatalf("bad rate %q", s)
	}
	return int64(v * mult)
}

func (d *dirFlags) impair(prefix string, base *udpem.Impair) udpem.Impair {
	var im udpem.Impair
	if base != nil {
		im = *base
	}
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case prefix + "delay":
			im.Delay = *d.delay
		case prefix + "jitter":
			im.Jitter = *d.jitter
		case prefix + "loss":
			im.Loss = *d.loss
		case prefix + "ge-p":
			im.GEP = *d.geP
		case prefix + "ge-r":
			im.GER = *d.geR
		case prefix + "ge-loss-bad":
			im.GELossB = *d.geLossBad
		case prefix + "rate":
			im.RateBps = parseRate(*d.rate)
		case prefix + "queue-ms":
			im.QueueMs = *d.queueMs
		}
	})
	return im
}

func main() {
	f1 := flag.String("f1", "127.0.0.1:41011", "Sd bind address (desktop-facing)")
	f2 := flag.String("f2", "127.0.0.1:41012", "Sp bind address (phone-facing)")
	desk := flag.String("desktop", "127.0.0.1:41001", "desktop address")
	phone := flag.String("phone", "127.0.0.1:41002", "phone address")
	rebindAddr := flag.String("rebind-listen", "127.0.0.1:41013", "bind address for the new Sd on REBIND")
	seed := flag.Uint64("seed", 1, "PRNG seed")
	both := regDir("")
	d2p := regDir("d2p-")
	p2d := regDir("p2d-")
	boAt := flag.Duration("blackout-at", 0, "start a blackout at this schedule time (0 = never)")
	boFor := flag.Duration("blackout-for", 0, "blackout duration")
	rbAt := flag.Duration("rebind-at", 0, "REBIND at this schedule time (0 = never)")
	schedBytes := flag.Uint64("sched-after-bytes", 0, "start the schedule clock once this many bytes were forwarded")
	control := flag.String("control", "", "HTTP control listen address (e.g. 127.0.0.1:41020)")
	statsPath := flag.String("stats", "", "write JSON stats here at exit")
	duration := flag.Duration("duration", 0, "exit after this long (0 = until signal)")
	readyFile := flag.String("ready-file", "", "touch this file once sockets are bound")
	flag.Parse()

	b := both.impair("", nil)
	cfg := udpem.Config{DesktopListen: *f1, PhoneListen: *f2, Desktop: *desk, Phone: *phone,
		RebindListen: *rebindAddr, Seed: *seed, D2P: d2p.impair("d2p-", &b), P2D: p2d.impair("p2d-", &b)}
	fw, err := udpem.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	fw.Start()
	if *readyFile != "" {
		_ = os.WriteFile(*readyFile, []byte(fw.F1()+" "+fw.F2()+"\n"), 0o644)
	}

	if *boAt > 0 || *rbAt > 0 {
		go func() {
			for fw.ForwardedBytes() < *schedBytes {
				time.Sleep(time.Millisecond)
			}
			t0 := time.Now()
			type act struct {
				at time.Duration
				fn func()
			}
			var acts []act
			if *boAt > 0 && *boFor > 0 {
				acts = append(acts, act{*boAt, func() { fw.Blackout(*boFor) }})
			}
			if *rbAt > 0 {
				acts = append(acts, act{*rbAt, func() { _, _ = fw.Rebind() }})
			}
			for _, a := range acts {
				a := a
				time.AfterFunc(a.at-time.Since(t0), a.fn)
			}
		}()
	}

	if *control != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(fw.Stats())
		})
		mux.HandleFunc("/blackout", func(w http.ResponseWriter, r *http.Request) {
			d, err := time.ParseDuration(r.URL.Query().Get("for"))
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			fw.Blackout(d)
			fmt.Fprintln(w, "ok")
		})
		mux.HandleFunc("/rebind", func(w http.ResponseWriter, r *http.Request) {
			a, err := fw.Rebind()
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			fmt.Fprintln(w, a)
		})
		go func() { log.Println(http.ListenAndServe(*control, mux)) }()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	if *duration > 0 {
		select {
		case <-sig:
		case <-time.After(*duration):
		}
	} else {
		<-sig
	}
	fw.Close()
	out, _ := json.Marshal(fw.Stats())
	if *statsPath != "" {
		_ = os.WriteFile(*statsPath, append(out, '\n'), 0o644)
	}
	fmt.Println(string(out))
}
