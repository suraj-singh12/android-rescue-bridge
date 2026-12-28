package phone

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFreeNameKeepsExtensionsAndFolderNames(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "S", "2026-01-02 10.11.12"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"photo.jpg", "Trip.2024", ".profile"} {
		if err := os.WriteFile(filepath.Join(root, "S", n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src, err := NewDirSource(map[string]string{"S": filepath.Join(root, "S")})
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{src: src}
	cases := []struct {
		name   string
		folder bool
		want   string
	}{
		{"photo.jpg", false, "photo (1).jpg"},
		{".profile", false, ".profile (1)"},
		{"Trip.2024", true, "Trip.2024 (1)"},
		{"2026-01-02 10.11.12", true, "2026-01-02 10.11.12 (1)"},
		{"new.txt", false, "new.txt"},
	}
	for _, c := range cases {
		got, err := a.freeNameAs("S", "", c.name, c.folder)
		if err != nil || got != c.want {
			t.Fatalf("%q folder=%v: got %q %v, want %q", c.name, c.folder, got, err, c.want)
		}
	}
}

func TestTrashFoldersInTheSameSecondStayDated(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "S")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src, err := NewDirSource(map[string]string{"S": dir})
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{src: src, cfg: Config{Change: &Change{Writer: src, Scopes: []string{"S"}, Until: time.Now().Add(time.Minute)}}}
	seen := map[string]bool{}
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		p, err := a.toTrash("S", n)
		if err != nil {
			t.Fatal(err)
		}
		stamp := strings.Split(p, "/")[1]
		if seen[stamp] || !strings.HasPrefix(p, TrashName+"/") || !strings.HasSuffix(p, "/"+n) {
			t.Fatalf("trash path %q", p)
		}
		// The date and time stay readable: any number goes at the end.
		if len(stamp) < 19 || strings.Contains(stamp[:19], "(") {
			t.Fatalf("stamp %q", stamp)
		}
		seen[stamp] = true
		if b, err := os.ReadFile(filepath.Join(dir, p)); err != nil || string(b) != n {
			t.Fatalf("trashed content: %v", err)
		}
	}
}
