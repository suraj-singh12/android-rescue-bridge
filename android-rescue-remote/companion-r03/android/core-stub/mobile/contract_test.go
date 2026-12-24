package mobile

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// exportedAPI returns "decl -> signature" for every exported func, method,
// type and interface method in a Go file.
func exportedAPI(t *testing.T, path string) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	pr := func(n any) string {
		var b bytes.Buffer
		_ = printer.Fprint(&b, fset, n)
		return strings.Join(strings.Fields(b.String()), " ")
	}
	out := map[string]string{}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			key := d.Name.Name
			if d.Recv != nil {
				key = pr(d.Recv.List[0].Type) + "." + key
			}
			out["func "+key] = pr(d.Type)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				ts, ok := s.(*ast.TypeSpec)
				if !ok || !ts.Name.IsExported() {
					continue
				}
				if it, ok := ts.Type.(*ast.InterfaceType); ok {
					for _, m := range it.Methods.List {
						out["iface "+ts.Name.Name+"."+m.Names[0].Name] = pr(m.Type)
					}
				} else {
					out["type "+ts.Name.Name] = pr(ts.Type)
				}
			}
		}
	}
	return out
}

// TestMatchesSpec fails if the stub's exported API drifts from the contract.
// SPEC_FILE defaults to ../../../spec/mobile_api.go (r03/spec).
func TestMatchesSpec(t *testing.T) {
	spec := os.Getenv("SPEC_FILE")
	if spec == "" {
		spec = "../../../spec/mobile_api.go"
	}
	if _, err := os.Stat(spec); err != nil {
		t.Skipf("spec not found: %v", err)
	}
	want := exportedAPI(t, spec)
	got := exportedAPI(t, "mobile.go")
	var keys []string
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if got[k] != want[k] {
			t.Errorf("%s: stub %q, spec %q", k, got[k], want[k])
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("stub exports %s which is not in the spec", k)
		}
	}
}

type fakeFS struct{}

func (fakeFS) ListJSON(scope, path string) (string, error) {
	return `[{"name":"a.txt","dir":false,"size":5,"mtime":1700000000000}]`, nil
}
func (fakeFS) StatJSON(scope, path string) (string, error) {
	return `{"name":"a.txt","dir":false,"size":5,"mtime":1700000000000}`, nil
}
func (fakeFS) OpenFd(scope, path string) (int, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return -1, err
	}
	w.WriteString("hello")
	w.Close()
	// Hand a dup'd raw fd to the stub, like detachFd() would.
	fd, err := syscall.Dup(int(r.Fd()))
	r.Close()
	return fd, err
}

type rec struct {
	mu     sync.Mutex
	events []map[string]any
	req    chan int
}

func (r *rec) OnApprovalRequest(id int, name, key, sas string) { r.req <- id }
func (r *rec) OnEvent(js string) {
	var m map[string]any
	_ = json.Unmarshal([]byte(js), &m)
	r.mu.Lock()
	r.events = append(r.events, m)
	r.mu.Unlock()
}
func (r *rec) has(typ, state string, extra func(map[string]any) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e["type"] == typ && (state == "" || e["state"] == state) && (extra == nil || extra(e)) {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("condition not reached")
}

func TestDemoFlow(t *testing.T) {
	r := &rec{req: make(chan int, 1)}
	s, err := NewSession(`{"scopes":["DCIM"],"ttl_seconds":60,"demo":true}`, fakeFS{}, r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.Invite(), "ARR1-") {
		t.Fatal(s.Invite())
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	id := <-r.req
	s.Approve(id)
	waitFor(t, func() bool {
		return r.has("progress", "", func(e map[string]any) bool { return e["bytes_served"] == float64(5) })
	})
	s.Stop()
	s.Stop()
	waitFor(t, func() bool {
		return r.has("state", "ended", func(e map[string]any) bool { return e["reason"] == "revoked" })
	})
	if s.State() != "revoked" {
		t.Fatal(s.State())
	}
}

func TestBadConfig(t *testing.T) {
	for _, c := range []string{`{}`, `{"scopes":["a/b"],"ttl_seconds":5}`, `{"scopes":["a"],"ttl_seconds":0}`,
		`{"scopes":["a"],"ttl_seconds":5,"relay_url":"ws://evil.example"}`} {
		if _, err := NewSession(c, fakeFS{}, &rec{}); err == nil {
			t.Errorf("accepted %s", c)
		}
	}
}
