package filewatch

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestPlaceTakesAnyFile(t *testing.T) {
	home := t.TempDir()
	testcheck.Home(t, home)
	folder, wt := filepath.Join(home, "repo", "bakery"), filepath.Join(home, "wt")
	roots := []string{folder, wt}
	for path, want := range map[string]string{
		"docs/a.md":                      filepath.Join(folder, "docs", "a.md"),
		filepath.Join(folder, "b.md"):    filepath.Join(folder, "b.md"),
		filepath.Join(wt, "c.png"):       filepath.Join(wt, "c.png"),
		"docs/../d.md":                   filepath.Join(folder, "d.md"),
		"../x.md":                        filepath.Join(home, "repo", "x.md"),
		"docs/../../../notes/y.md":       filepath.Join(home, "notes", "y.md"),
		filepath.Join(home, "n", "z.md"): filepath.Join(home, "n", "z.md"),
		"~/repo/bakery/out/menu.html":    filepath.Join(folder, "out", "menu.html"),
		"~/garden/plan.html":             filepath.Join(home, "garden", "plan.html"),
		"~bread/a.md":                    filepath.Join(folder, "~bread", "a.md"), // no other user's home
	} {
		if got, err := Place(roots, path); err != nil || got != want {
			t.Errorf("Place(%q) = %q, %v; want %q", path, got, err, want)
		}
	}
	// Never the daemon's own working folder.
	for _, roots := range [][]string{nil, {""}} {
		if got, err := Place(roots, "x.md"); err == nil {
			t.Errorf("Place(%q) = %q; want refused", roots, got)
		}
	}
}

// Go's table and the app's (artifactKinds in app/lib/preview/preview.dart)
// are one list: app/test/show_tool_test.dart reads the same file.
func TestArtifactsAreTheAppsList(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "artifacts.json"))
	testcheck.NoErr(t, err)
	var list struct{ Artifacts, Others []string }
	testcheck.NoErr(t, json.Unmarshal(b, &list))
	for _, e := range list.Artifacts {
		if !Artifact("a/b."+e) || !Artifact("B."+strings.ToUpper(e)) {
			t.Errorf(".%s isn't an artifact", e)
		}
	}
	for _, e := range list.Others {
		if Artifact("a/b." + e) {
			t.Errorf(".%s is an artifact", e)
		}
	}
	if len(artifacts) != len(list.Artifacts) {
		t.Errorf("%d artifact types here, %d in the list", len(artifacts), len(list.Artifacts))
	}
	if Artifact("Makefile") || Artifact("a.md/b") {
		t.Error("a name without an artifact's extension passed")
	}
}

// A link is followed wherever it leads; what isn't a file there is
// missing.
func TestReadFollowsLinks(t *testing.T) {
	dir := t.TempDir()
	folder, outside := filepath.Join(dir, "folder"), filepath.Join(dir, "plan.md")
	testcheck.Write(t, outside, "# plan")
	testcheck.Write(t, filepath.Join(folder, "real.md"), "# plan")
	for name, target := range map[string]string{
		"out.md": outside, "rel.md": "../plan.md", "up": dir, "inside.md": filepath.Join(folder, "real.md"), "nowhere.md": "../gone.md",
	} {
		testcheck.NoErr(t, os.Symlink(target, filepath.Join(folder, name)))
	}
	for _, name := range []string{"out.md", "rel.md", "up/plan.md", "inside.md", "real.md"} {
		path := filepath.Join(folder, name)
		if f, err := Read(path); err != nil || string(f.Data) != "# plan" || f.Path != path || !Exists(path) {
			t.Errorf("Read(%q) = %+v, %v", name, f, err)
		}
	}
	for _, path := range []string{"folder/gone.md", "folder/nowhere.md", "folder", "removed/old.md"} {
		if f, err := Read(filepath.Join(dir, path)); err != nil || !f.Missing || Exists(filepath.Join(dir, path)) {
			t.Errorf("Read(%q) = %+v, %v; want missing", path, f, err)
		}
	}
}

func TestReadCapsSize(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "big.png"), string(bytes.Repeat([]byte{'x'}, MaxSize+1)))
	testcheck.Write(t, filepath.Join(dir, "ok.png"), string(bytes.Repeat([]byte{'x'}, MaxSize)))
	f, err := Read(filepath.Join(dir, "big.png"))
	if err != nil || !f.TooLarge || f.Data != nil || f.Size != MaxSize+1 {
		t.Errorf("big: TooLarge %v, %d bytes, size %d, %v", f.TooLarge, len(f.Data), f.Size, err)
	}
	f, err = Read(filepath.Join(dir, "ok.png"))
	if err != nil || f.TooLarge || len(f.Data) != MaxSize {
		t.Errorf("at the cap: TooLarge %v, %d bytes, %v", f.TooLarge, len(f.Data), err)
	}
}

func TestWatchSendsChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.md")
	got := make(chan File, 10)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, path, 10*time.Millisecond, func(f File) error {
			got <- f
			return nil
		})
	}()
	next := func() File {
		t.Helper()
		select {
		case f := <-got:
			return f
		case <-time.After(5 * time.Second):
			t.Fatal("nothing sent")
			return File{}
		}
	}
	if f := next(); !f.Missing || f.Path != path {
		t.Fatalf("first = %+v; want missing %s", f, path)
	}
	// put writes the file whole, as an agent's Write does (a new file
	// renamed over it): one written in place is empty for a moment, which
	// the watch would rightly send too.
	put := func(text string) {
		t.Helper()
		testcheck.Write(t, path+".tmp", text)
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
	}
	put("# one")
	if f := next(); string(f.Data) != "# one" {
		t.Fatalf("after writing: %q", f.Data)
	}
	put("# two, longer")
	if f := next(); string(f.Data) != "# two, longer" {
		t.Fatalf("after the rewrite: %q", f.Data)
	}
	// Removed, then turned into a link: its target is what's sent, and the
	// watch goes on.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if f := next(); !f.Missing {
		t.Fatalf("after the removal: %+v", f)
	}
	target := filepath.Join(t.TempDir(), "plan.md")
	testcheck.Write(t, target, "# plan")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if f := next(); string(f.Data) != "# plan" || f.Path != path {
		t.Fatalf("through the link: %+v", f)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A file read says how many hard links it has: one with others isn't
// edited in place (filesave).
func TestReadCountsLinks(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "one.txt"), "x")
	testcheck.Write(t, filepath.Join(dir, "a.txt"), "y")
	testcheck.NoErr(t, os.Link(filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")))
	for rel, want := range map[string]uint64{"one.txt": 1, "a.txt": 2} {
		if f, err := Read(filepath.Join(dir, rel)); err != nil || f.Links != want {
			t.Errorf("%s: %d links, %v; want %d", rel, f.Links, err, want)
		}
	}
}
