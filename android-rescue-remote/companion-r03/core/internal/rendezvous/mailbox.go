package rendezvous

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Raw is one stored mailbox item before authentication.
type Raw struct {
	ID    string // mailbox-assigned identifier
	Time  int64  // mailbox receive time, unix seconds
	Topic string
	Text  string
	// Attachment is the URL of a file stored with the item (R0.8 fallback).
	// It is untrusted; the signed message carries the expected hash.
	Attachment     string
	AttachmentSize int64
}

// FileBox is a mailbox that can also store small files with a message
// (ntfy attachments). Files are AEAD-encrypted before upload.
type FileBox interface {
	PostFile(ctx context.Context, topic, text, name string, data []byte) error
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// Mailbox is a store-and-forward topic service. Implementations carry
// opaque text only; they are untrusted for confidentiality, integrity,
// ordering and delivery.
type Mailbox interface {
	Post(ctx context.Context, topic, text string) error
	// Poll returns cached items on topics received at or after since
	// (unix seconds; 0 = everything cached).
	Poll(ctx context.Context, topics []string, since int64) ([]Raw, error)
	// Stream delivers items as they arrive until ctx ends or the
	// connection fails. It returns nil only when ctx ended.
	Stream(ctx context.Context, topics []string, since int64, deliver func(Raw)) error
	Name() string
}

// ErrRateLimited reports an HTTP 429 from the mailbox operator.
type ErrRateLimited struct{ RetryAfter time.Duration }

func (e *ErrRateLimited) Error() string {
	return fmt.Sprintf("mailbox rate limit (retry after %s)", e.RetryAfter)
}

// Ntfy speaks the public ntfy HTTP API (https://docs.ntfy.sh): POST to
// publish, GET /<topics>/json?poll=1 to poll and the JSON stream to
// subscribe. It works with ntfy.sh or any self-hosted ntfy server.
type Ntfy struct {
	Base   string // e.g. https://ntfy.sh
	Client *http.Client
	// UserAgent identifies the prototype without device details.
	UserAgent string
}

// NewNtfy validates the base URL. Only https is accepted, except loopback
// http for local tests.
func NewNtfy(base string) (*Ntfy, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("mailbox URL is not valid")
	}
	if u.Scheme != "https" {
		h := u.Hostname()
		if !(u.Scheme == "http" && (h == "127.0.0.1" || h == "localhost" || h == "::1")) {
			return nil, errors.New("mailbox URL must use https://")
		}
	}
	return &Ntfy{Base: u.String(), Client: &http.Client{Timeout: 0}, UserAgent: "android-rescue-r07"}, nil
}

func (n *Ntfy) Name() string { return n.Base }

func (n *Ntfy) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", n.UserAgent)
	resp, err := n.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		ra, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		resp.Body.Close()
		d := time.Duration(ra) * time.Second
		if d <= 0 {
			d = 30 * time.Second
		}
		return nil, &ErrRateLimited{RetryAfter: d}
	}
	if resp.StatusCode/100 == 5 {
		resp.Body.Close()
		return nil, errServer{resp.StatusCode}
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("mailbox returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func validTopics(topics []string) error {
	if len(topics) == 0 || len(topics) > 8 {
		return errors.New("mailbox: bad topic list")
	}
	for _, t := range topics {
		if !ValidTopic(t) {
			return errors.New("mailbox: bad topic")
		}
	}
	return nil
}

// errServer marks a 5xx answer, which is retried.
type errServer struct{ code int }

func (e errServer) Error() string { return fmt.Sprintf("mailbox returned HTTP %d", e.code) }

// Post publishes text, retrying transient failures (network errors and
// 5xx) up to three times. Rate limits are returned to the caller.
func (n *Ntfy) Post(ctx context.Context, topic, text string) error {
	if err := validTopics([]string{topic}); err != nil {
		return err
	}
	if len(text) > MaxWire {
		return ErrTooLarge
	}
	var err error
	delay := 300 * time.Millisecond
	for attempt := 0; attempt < 3; attempt++ {
		if err = n.post(ctx, topic, text); err == nil {
			return nil
		}
		var rl *ErrRateLimited
		var se errServer
		if errors.As(err, &rl) || ctx.Err() != nil || (!errors.As(err, &se) && !isNetErr(err)) {
			return err
		}
		sleepCtx(ctx, delay)
		delay *= 3
	}
	return err
}

func isNetErr(err error) bool {
	var ne interface{ Timeout() bool }
	return errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(err.Error(), "connection")
}

// post headers ask the server not to forward to its own push providers or
// e-mail and to keep the default cache.
func (n *Ntfy) post(ctx context.Context, topic, text string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.Base+"/"+topic, strings.NewReader(text))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("X-Firebase", "no")
	req.Header.Set("X-Cache", "yes")
	resp, err := n.do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.Body.Close()
}

type ntfyEvent struct {
	ID         string `json:"id"`
	Time       int64  `json:"time"`
	Event      string `json:"event"`
	Topic      string `json:"topic"`
	Message    string `json:"message"`
	Attachment *struct {
		URL  string `json:"url"`
		Size int64  `json:"size"`
	} `json:"attachment,omitempty"`
}

func (n *Ntfy) url(topics []string, since int64, poll bool) string {
	q := url.Values{}
	if poll {
		q.Set("poll", "1")
	}
	if since > 0 {
		q.Set("since", strconv.FormatInt(since, 10))
	} else {
		q.Set("since", "all")
	}
	return n.Base + "/" + strings.Join(topics, ",") + "/json?" + q.Encode()
}

func readEvents(r io.Reader, deliver func(Raw)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 64*1024)
	for sc.Scan() {
		var e ntfyEvent
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Event != "message" || len(e.Message) > MaxWire {
			continue
		}
		r := Raw{ID: e.ID, Time: e.Time, Topic: e.Topic, Text: e.Message}
		if e.Attachment != nil {
			r.Attachment, r.AttachmentSize = e.Attachment.URL, e.Attachment.Size
		}
		deliver(r)
	}
	return sc.Err()
}

// Poll fetches cached messages once.
func (n *Ntfy) Poll(ctx context.Context, topics []string, since int64) ([]Raw, error) {
	if err := validTopics(topics); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.url(topics, since, true), nil)
	if err != nil {
		return nil, err
	}
	resp, err := n.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out []Raw
	err = readEvents(io.LimitReader(resp.Body, 4<<20), func(r Raw) {
		if len(out) < 512 {
			out = append(out, r)
		}
	})
	return out, err
}

// Stream subscribes until ctx ends or the connection drops.
func (n *Ntfy) Stream(ctx context.Context, topics []string, since int64, deliver func(Raw)) error {
	if err := validTopics(topics); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.url(topics, since, false), nil)
	if err != nil {
		return err
	}
	resp, err := n.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	err = readEvents(resp.Body, deliver)
	if ctx.Err() != nil {
		return nil
	}
	if err == nil {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// MaxFile is the largest file accepted for upload: below ntfy.sh's
// published 2 MB attachment limit (docs/config.md, December 2026).
const MaxFile = 1900 * 1024

// PostFile uploads data as an attachment with text as the message
// (PUT with X-Message), as documented for ntfy attachments.
func (n *Ntfy) PostFile(ctx context.Context, topic, text, name string, data []byte) error {
	if err := validTopics([]string{topic}); err != nil {
		return err
	}
	if len(text) > MaxWire || len(data) > MaxFile {
		return ErrTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, n.Base+"/"+topic, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("X-Message", text)
	req.Header.Set("X-Filename", name)
	req.Header.Set("X-Firebase", "no")
	resp, err := n.do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.Body.Close()
}

// Fetch downloads an attachment, retrying transient failures three times.
// Only URLs on this server are fetched.
func (n *Ntfy) Fetch(ctx context.Context, u string) ([]byte, error) {
	var err error
	var b []byte
	delay := 300 * time.Millisecond
	for attempt := 0; attempt < 3; attempt++ {
		if b, err = n.fetch(ctx, u); err == nil {
			return b, nil
		}
		var se errServer
		if ctx.Err() != nil || (!errors.As(err, &se) && !isNetErr(err)) {
			return nil, err
		}
		sleepCtx(ctx, delay)
		delay *= 3
	}
	return nil, err
}

func (n *Ntfy) fetch(ctx context.Context, u string) ([]byte, error) {
	pu, err := url.Parse(u)
	base, _ := url.Parse(n.Base)
	if err != nil || pu.Scheme != base.Scheme || pu.Host != base.Host || !strings.HasPrefix(pu.Path, "/file/") {
		return nil, errors.New("attachment URL is not on the mailbox server")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := n.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxFile+1))
	if err == nil && len(b) > MaxFile {
		err = ErrTooLarge
	}
	return b, err
}

// Memory is an in-process mailbox for tests and host simulations. It
// models a cache with expiry and optional delivery faults.
type Memory struct {
	mu    sync.Mutex
	items []Raw
	subs  map[int]memSub
	next  int
	seq   int
	// Cache is how long items stay (default 12 h, like ntfy.sh).
	Cache time.Duration
	// Down makes every call fail (outage simulation).
	Down bool
	// Drop silently discards posts (lossy operator simulation).
	Drop bool
	// Posts counts accepted posts for budget accounting.
	Posts int
	// Delay holds each post before it becomes visible (operator latency).
	Delay time.Duration
	files map[string][]byte
	// FileBytes counts uploaded attachment bytes.
	FileBytes int64
	Now   func() time.Time
}

type memSub struct {
	topics map[string]bool
	ch     chan Raw
}

func (m *Memory) Name() string { return "memory" }

func (m *Memory) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

var errDown = errors.New("mailbox unavailable")

func (m *Memory) SetDown(v bool) { m.mu.Lock(); m.Down = v; m.mu.Unlock() }

// PostCount returns accepted posts so far.
func (m *Memory) PostCount() int { m.mu.Lock(); defer m.mu.Unlock(); return m.Posts }

func (m *Memory) Post(ctx context.Context, topic, text string) error { return m.post(ctx, topic, text, nil) }

// PostFile stores data as an attachment of the message.
func (m *Memory) PostFile(ctx context.Context, topic, text, _ string, data []byte) error {
	if len(data) > MaxFile {
		return ErrTooLarge
	}
	return m.post(ctx, topic, text, data)
}

// Fetch returns a stored attachment.
func (m *Memory) Fetch(_ context.Context, u string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return nil, errDown
	}
	b, ok := m.files[u]
	if !ok {
		return nil, errors.New("attachment expired or unknown")
	}
	return append([]byte(nil), b...), nil
}

func (m *Memory) post(ctx context.Context, topic, text string, data []byte) error {
	if len(text) > MaxWire {
		return ErrTooLarge
	}
	m.mu.Lock()
	d := m.Delay
	m.mu.Unlock()
	if d > 0 {
		t := time.NewTimer(d)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return errDown
	}
	m.Posts++
	if m.Drop {
		return nil
	}
	m.seq++
	r := Raw{ID: fmt.Sprintf("m%08d", m.seq), Time: m.now().Unix(), Topic: topic, Text: text}
	if data != nil {
		if m.files == nil {
			m.files = map[string][]byte{}
		}
		r.Attachment, r.AttachmentSize = fmt.Sprintf("memory://att/%d", m.seq), int64(len(data))
		m.files[r.Attachment] = append([]byte(nil), data...)
		m.FileBytes += int64(len(data))
	}
	m.items = append(m.items, r)
	for _, s := range m.subs {
		if s.topics[topic] {
			select {
			case s.ch <- r:
			default:
			}
		}
	}
	return nil
}

func (m *Memory) expire() {
	cache := m.Cache
	if cache <= 0 {
		cache = 12 * time.Hour
	}
	cut := m.now().Add(-cache).Unix()
	keep := m.items[:0]
	for _, r := range m.items {
		if r.Time >= cut {
			keep = append(keep, r)
		}
	}
	m.items = keep
}

func (m *Memory) Poll(ctx context.Context, topics []string, since int64) ([]Raw, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return nil, errDown
	}
	m.expire()
	want := map[string]bool{}
	for _, t := range topics {
		want[t] = true
	}
	var out []Raw
	for _, r := range m.items {
		if want[r.Topic] && r.Time >= since {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *Memory) Stream(ctx context.Context, topics []string, since int64, deliver func(Raw)) error {
	want := map[string]bool{}
	for _, t := range topics {
		want[t] = true
	}
	ch := make(chan Raw, 1024)
	// Register and snapshot under one lock so no post falls in between.
	m.mu.Lock()
	if m.Down {
		m.mu.Unlock()
		return errDown
	}
	m.expire()
	var old []Raw
	for _, r := range m.items {
		if want[r.Topic] && r.Time >= since {
			old = append(old, r)
		}
	}
	if m.subs == nil {
		m.subs = map[int]memSub{}
	}
	id := m.next
	m.next++
	m.subs[id] = memSub{topics: want, ch: ch}
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.subs, id); m.mu.Unlock() }()
	for _, r := range old {
		deliver(r)
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case r := <-ch:
			deliver(r)
		case <-tick.C:
			m.mu.Lock()
			down := m.Down
			m.mu.Unlock()
			if down {
				return errDown
			}
		}
	}
}

// Multi posts to every configured mailbox and reads from all of them, so
// one operator's outage or loss does not stop rendezvous. Duplicates are
// removed by the channel layer using the signed message ID.
type Multi []Mailbox

func (ms Multi) Name() string {
	var n []string
	for _, m := range ms {
		n = append(n, m.Name())
	}
	return strings.Join(n, ",")
}

func (ms Multi) Post(ctx context.Context, topic, text string) error {
	var errs []error
	ok := 0
	for _, m := range ms {
		if err := m.Post(ctx, topic, text); err != nil {
			errs = append(errs, err)
		} else {
			ok++
		}
	}
	if ok > 0 {
		return nil
	}
	return errors.Join(errs...)
}

func (ms Multi) PostFile(ctx context.Context, topic, text, name string, data []byte) error {
	var errs []error
	for _, m := range ms {
		if fb, ok := m.(FileBox); ok {
			if err := fb.PostFile(ctx, topic, text, name, data); err == nil {
				return nil // one copy is enough: files are large
			} else {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) == 0 {
		return errors.New("no mailbox server supports files")
	}
	return errors.Join(errs...)
}

func (ms Multi) Fetch(ctx context.Context, u string) ([]byte, error) {
	var errs []error
	for _, m := range ms {
		if fb, ok := m.(FileBox); ok {
			b, err := fb.Fetch(ctx, u)
			if err == nil {
				return b, nil
			}
			errs = append(errs, err)
		}
	}
	return nil, errors.Join(errs...)
}

func (ms Multi) Poll(ctx context.Context, topics []string, since int64) ([]Raw, error) {
	var out []Raw
	var errs []error
	ok := 0
	for _, m := range ms {
		r, err := m.Poll(ctx, topics, since)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		ok++
		out = append(out, r...)
	}
	if ok == 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

func (ms Multi) Stream(ctx context.Context, topics []string, since int64, deliver func(Raw)) error {
	var mu sync.Mutex
	safe := func(r Raw) { mu.Lock(); deliver(r); mu.Unlock() }
	errc := make(chan error, len(ms))
	for _, m := range ms {
		m := m
		go func() { errc <- m.Stream(ctx, topics, since, safe) }()
	}
	var errs []error
	for range ms {
		if err := <-errc; err != nil {
			errs = append(errs, err)
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return errors.Join(errs...)
}

var memoryBoxes sync.Map

// RegisterMemory makes "memory://<name>" resolve to box. Only tests and
// host simulations call it; unregistered names fail to open.
func RegisterMemory(name string, box Mailbox) string {
	memoryBoxes.Store(name, box)
	return "memory://" + name
}

// OpenServers returns a Mailbox for the configured server list.
func OpenServers(bases []string) (Mailbox, error) {
	if len(bases) == 0 || len(bases) > 3 {
		return nil, errors.New("configure one to three mailbox servers")
	}
	var ms Multi
	seen := map[string]bool{}
	for _, b := range bases {
		if name, ok := strings.CutPrefix(b, "memory://"); ok {
			m, found := memoryBoxes.Load(name)
			if !found {
				return nil, errors.New("mailbox URL is not valid")
			}
			ms = append(ms, m.(Mailbox))
			continue
		}
		n, err := NewNtfy(b)
		if err != nil {
			return nil, err
		}
		if seen[n.Base] {
			continue
		}
		seen[n.Base] = true
		ms = append(ms, n)
	}
	if len(ms) == 1 {
		return ms[0], nil
	}
	return ms, nil
}

// DefaultServers is the public ntfy instance whose terms permit anonymous
// use within published limits (docs/terms.md, reviewed 27 December 2026).
var DefaultServers = []string{"https://ntfy.sh"}
