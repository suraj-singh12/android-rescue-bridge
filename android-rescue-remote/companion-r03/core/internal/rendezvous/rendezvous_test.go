package rendezvous

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

type ends struct {
	pair      Pair
	phoneKey  ed25519.PrivateKey
	macKey    ed25519.PrivateKey
	phone     *Channel
	mac       *Channel
	box       *Memory
	phoneFP   secure.Fingerprint
	macFP     secure.Fingerprint
	otherKeys Keys
}

func newEnds(t *testing.T) *ends {
	t.Helper()
	e := &ends{box: &Memory{}}
	_, e.phoneKey, _ = ed25519.GenerateKey(rand.Reader)
	_, e.macKey, _ = ed25519.GenerateKey(rand.Reader)
	e.phoneFP, _ = KeyFingerprint(e.phoneKey.Public().(ed25519.PublicKey))
	e.macFP, _ = KeyFingerprint(e.macKey.Public().(ed25519.PublicKey))
	rand.Read(e.pair.Secret[:])
	e.pair.Phone, e.pair.Mac = e.phoneFP, e.macFP
	k := PairKeys(e.pair)
	e.phone = &Channel{Box: e.box, Keys: k, Self: RolePhone, Signer: e.phoneKey, Peer: &e.macFP}
	e.mac = &Channel{Box: e.box, Keys: k, Self: RoleMac, Signer: e.macKey, Peer: &e.phoneFP}
	other := e.pair
	rand.Read(other.Secret[:])
	e.otherKeys = PairKeys(other)
	return e
}

func TestKeyFingerprintMatchesCertificatePin(t *testing.T) {
	seed := make([]byte, 32)
	rand.Read(seed)
	id, err := secure.FromSeed("x", time.Hour, seed)
	if err != nil {
		t.Fatal(err)
	}
	fp, err := KeyFingerprint(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	if err != nil || fp != id.Fingerprint {
		t.Fatal("pin derivation differs from TLS certificate pin")
	}
}

func TestRoundTripAndDirection(t *testing.T) {
	e := newEnds(t)
	ctx := context.Background()
	if err := e.mac.Send(ctx, TRequest, "job1", Request{Kind: KindRecover, Created: 1}, time.Hour); err != nil {
		t.Fatal(err)
	}
	ms, _, err := e.phone.Poll(ctx, 0)
	if err != nil || len(ms) != 1 || ms[0].Type != TRequest || ms[0].Job != "job1" {
		t.Fatalf("phone did not receive request: %v %v", ms, err)
	}
	var r Request
	if ms[0].Decode(&r) != nil || r.Kind != KindRecover {
		t.Fatal("body")
	}
	// The sender never accepts its own message (reflection).
	if ms, _, _ := e.mac.Poll(ctx, 0); len(ms) != 0 {
		t.Fatal("reflected message accepted")
	}
	// A second poll returns nothing new (duplicate filter).
	if ms, _, _ := e.phone.Poll(ctx, 0); len(ms) != 0 {
		t.Fatal("duplicate accepted")
	}
}

func TestRejections(t *testing.T) {
	e := newEnds(t)
	now := time.Now()
	topic := e.phone.Keys.Topic(Day(now))
	good := func(h Header) string {
		h.From = RoleMac
		if h.Type == "" {
			h.Type = TRequest
		}
		if h.TS == 0 {
			h.TS = now.UnixMilli()
		}
		if h.Exp == 0 {
			h.Exp = now.Add(time.Hour).UnixMilli()
		}
		w, err := Seal(e.phone.Keys, topic, e.macKey, h)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	want := Expect{From: RoleMac, Key: &e.macFP}
	if _, err := Open(e.phone.Keys, topic, good(Header{}), want, now); err != nil {
		t.Fatal("valid message rejected", err)
	}
	cases := map[string]func() error{
		"tampered": func() error {
			w := []byte(good(Header{}))
			w[len(w)/2] ^= 1
			_, err := Open(e.phone.Keys, topic, string(w), want, now)
			return err
		},
		"other pair key": func() error { _, err := Open(e.otherKeys, topic, good(Header{}), want, now); return err },
		"moved to another topic": func() error {
			_, err := Open(e.phone.Keys, e.phone.Keys.Topic(Day(now)+1), good(Header{}), want, now)
			return err
		},
		"unpinned sender": func() error {
			_, stranger, _ := ed25519.GenerateKey(rand.Reader)
			w, _ := Seal(e.phone.Keys, topic, stranger, Header{Type: TRequest, From: RoleMac, TS: now.UnixMilli(), Exp: now.Add(time.Hour).UnixMilli()})
			_, err := Open(e.phone.Keys, topic, w, want, now)
			return err
		},
		"phone key claiming mac role": func() error {
			w, _ := Seal(e.phone.Keys, topic, e.phoneKey, Header{Type: TRequest, From: RoleMac, TS: now.UnixMilli(), Exp: now.Add(time.Hour).UnixMilli()})
			_, err := Open(e.phone.Keys, topic, w, want, now)
			return err
		},
		"wrong role": func() error {
			w, _ := Seal(e.phone.Keys, topic, e.macKey, Header{Type: TRequest, From: RolePhone, TS: now.UnixMilli(), Exp: now.Add(time.Hour).UnixMilli()})
			_, err := Open(e.phone.Keys, topic, w, want, now)
			return err
		},
		"expired":     func() error { _, err := Open(e.phone.Keys, topic, good(Header{Exp: now.Add(-time.Second).UnixMilli()}), want, now); return err },
		"from future": func() error { _, err := Open(e.phone.Keys, topic, good(Header{TS: now.Add(time.Hour).UnixMilli(), Exp: now.Add(2 * time.Hour).UnixMilli()}), want, now); return err },
		"ttl too long": func() error {
			_, err := Open(e.phone.Keys, topic, good(Header{Type: TSignal, Exp: now.Add(time.Hour).UnixMilli()}), want, now)
			return err
		},
		"garbage":   func() error { _, err := Open(e.phone.Keys, topic, "A7!!!!", want, now); return err },
		"oversized": func() error { _, err := Open(e.phone.Keys, topic, "A7"+strings.Repeat("A", MaxWire), want, now); return err },
	}
	for name, f := range cases {
		if f() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Seal(e.phone.Keys, topic, e.macKey, Header{Type: TRequest, From: RoleMac, Body: []byte(`"` + strings.Repeat("x", 4000) + `"`)}); err != ErrTooLarge {
		t.Error("oversized body sealed", err)
	}
}

func TestPairingKeysIndependent(t *testing.T) {
	e := newEnds(t)
	pk := PairingKeys(e.pair.Secret, e.phoneFP)
	if pk.Topic(1) == e.phone.Keys.Topic(1) || !ValidTopic(pk.Topic(1)) || !ValidTopic(e.phone.Keys.Topic(1)) {
		t.Fatal("topics")
	}
	if e.phone.Keys.Topic(5) == e.phone.Keys.Topic(6) {
		t.Fatal("no daily rotation")
	}
}

func TestMultiSurvivesOneOutage(t *testing.T) {
	e := newEnds(t)
	a, b := &Memory{}, &Memory{}
	e.phone.Box, e.mac.Box = Multi{a, b}, Multi{a, b}
	a.SetDown(true)
	ctx := context.Background()
	if err := e.mac.Send(ctx, TRequest, "j", Request{Kind: KindBackup}, 0); err != nil {
		t.Fatal(err)
	}
	a.SetDown(false)
	if ms, _, err := e.phone.Poll(ctx, 0); err != nil || len(ms) != 1 {
		t.Fatal("multi", ms, err)
	}
	// Both up: the same signed message from two servers is delivered once.
	if err := e.mac.Send(ctx, TDone, "j", nil, 0); err != nil {
		t.Fatal(err)
	}
	if ms, _, _ := e.phone.Poll(ctx, 0); len(ms) != 1 {
		t.Fatal("duplicate across servers", len(ms))
	}
	a.SetDown(true)
	b.SetDown(true)
	if err := e.mac.Send(ctx, TDone, "j", nil, 0); err == nil {
		t.Fatal("all down must fail")
	}
}

func TestSubscribeDeliversAndReconnects(t *testing.T) {
	e := newEnds(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got := make(chan Message, 4)
	go e.mac.Subscribe(ctx, time.Now().Unix()-2, func(m Message) { got <- m })
	time.Sleep(100 * time.Millisecond)
	e.phone.Send(ctx, TPresence, "", Presence{State: "available"}, time.Hour)
	if m := <-got; m.Type != TPresence {
		t.Fatal(m.Type)
	}
	e.box.SetDown(true)
	time.Sleep(400 * time.Millisecond)
	e.box.SetDown(false)
	e.phone.Send(ctx, TServing, "j", Serving{Until: 1}, time.Minute)
	select {
	case m := <-got:
		if m.Type != TServing {
			t.Fatal(m.Type)
		}
	case <-ctx.Done():
		t.Fatal("no delivery after outage")
	}
}

func TestStopCode(t *testing.T) {
	code := NewStopCode()
	if len(code) != 24 {
		t.Fatal(code)
	}
	k, err := DeriveStopKeys(strings.ToLower(strings.ReplaceAll(code, "-", " ")))
	if err != nil || !ValidTopic(k.Topic) {
		t.Fatal(err)
	}
	box := &Memory{}
	start := time.Now().Unix()
	if err := PostStop(context.Background(), box, code, time.Now()); err != nil {
		t.Fatal(err)
	}
	raws, _ := box.Poll(context.Background(), []string{k.Topic}, 0)
	if !CheckStop(k, raws, start) {
		t.Fatal("valid stop rejected")
	}
	if CheckStop(k, raws, start+10) {
		t.Fatal("stop older than enrolment accepted")
	}
	other, _ := DeriveStopKeys(NewStopCode())
	other.Topic = k.Topic
	if CheckStop(other, raws, start) {
		t.Fatal("stop for another code accepted")
	}
	if _, err := DeriveStopKeys("short"); err == nil {
		t.Fatal("bad code accepted")
	}
}

// fakeNtfy implements the subset of the ntfy HTTP API used here, with the
// same 4 KiB body limit, 429 behaviour and JSON line format.
type fakeNtfy struct {
	mu    sync.Mutex
	msgs  []ntfyEvent
	limit int
	posts int
}

func (f *fakeNtfy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")
	if r.Method == http.MethodPost {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.limit > 0 && f.posts >= f.limit {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(429)
			return
		}
		b := make([]byte, 5000)
		n, _ := r.Body.Read(b)
		if n > 4096 || r.Header.Get("X-Firebase") != "no" {
			w.WriteHeader(400)
			return
		}
		f.posts++
		e := ntfyEvent{ID: fmt.Sprint(len(f.msgs)), Time: time.Now().Unix(), Event: "message", Topic: path, Message: string(b[:n])}
		f.msgs = append(f.msgs, e)
		fmt.Fprintf(w, `{"id":%q}`, e.ID)
		return
	}
	topics, _, _ := strings.Cut(path, "/")
	want := map[string]bool{}
	for _, t := range strings.Split(topics, ",") {
		want[t] = true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	fmt.Fprintln(w, `{"event":"open"}`)
	for _, m := range f.msgs {
		if want[m.Topic] {
			fmt.Fprintf(w, `{"id":%q,"time":%d,"event":"message","topic":%q,"message":%q}`+"\n", m.ID, m.Time, m.Topic, m.Message)
		}
	}
}

func TestNtfyClient(t *testing.T) {
	fake := &fakeNtfy{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	n, err := NewNtfy(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnds(t)
	e.phone.Box, e.mac.Box = n, n
	ctx := context.Background()
	if err := e.phone.Send(ctx, TPresence, "", Presence{State: "available", Battery: 50}, time.Hour); err != nil {
		t.Fatal(err)
	}
	ms, _, err := e.mac.Poll(ctx, 0)
	if err != nil || len(ms) != 1 {
		t.Fatal(ms, err)
	}
	fake.limit = 1
	err = e.phone.Send(ctx, TPresence, "", Presence{}, time.Hour)
	if rl, ok := err.(*ErrRateLimited); !ok || rl.RetryAfter != 7*time.Second {
		t.Fatal("429 not surfaced", err)
	}
	for _, bad := range []string{"http://example.com", "ftp://x", "https://u:p@x", ""} {
		if _, err := NewNtfy(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

// TestRealNtfy runs against a real ntfy server when ARR_NTFY_URL is set
// (for example the open-source server started by the qualification
// runner). It is skipped otherwise; it never contacts ntfy.sh by itself.
func TestRealNtfy(t *testing.T) {
	base := os.Getenv("ARR_NTFY_URL")
	if base == "" {
		t.Skip("ARR_NTFY_URL not set")
	}
	n, err := NewNtfy(base)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnds(t)
	e.phone.Box, e.mac.Box = n, n
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got := make(chan Message, 1)
	go e.phone.Subscribe(ctx, time.Now().Unix()-2, func(m Message) { got <- m })
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	if err := e.mac.Send(ctx, TRequest, "real", Request{Kind: KindRecover}, time.Hour); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-got:
		t.Logf("stream delivery %s", time.Since(start))
		if m.Job != "real" {
			t.Fatal(m.Job)
		}
	case <-ctx.Done():
		t.Fatal("no stream delivery")
	}
	if ms, _, err := (&Channel{Box: n, Keys: e.phone.Keys, Self: RolePhone, Signer: e.phoneKey, Peer: &e.macFP}).Poll(ctx, 0); err != nil || len(ms) != 1 {
		t.Fatal("poll", ms, err)
	}
}
