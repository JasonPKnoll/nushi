package skillfile

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Words keeps each root's words once, in the roots' order; And lists them
// as a sentence; Yours names a folder of yours by words where it is
// usual, by its path where it was moved; NoneHere says why in your home
// folder.
func TestAboutWords(t *testing.T) {
	w := Words{}
	for _, r := range []struct{ source, words string }{{"user", "a"}, {"project", "x"}, {"user", "b"}, {"user", "a"}} {
		w.Add(r.source, r.words)
	}
	if !slices.Equal(w["user"], []string{"a", "b"}) || !slices.Equal(w["project"], []string{"x"}) {
		t.Errorf("words: %v", w)
	}
	for _, c := range []struct {
		names []string
		want  string
	}{{nil, ""}, {[]string{"a"}, "a"}, {[]string{"a", "b"}, "a and b"}, {[]string{"a", "b", "c"}, "a, b and c"}} {
		if got := And(c.names); got != c.want {
			t.Errorf("And(%q) = %q, want %q", c.names, got, c.want)
		}
	}
	if got := Yours("/h/.x/skills", "/h/.x/skills", "your X folder"); got != "your X folder" {
		t.Errorf("at its usual place: %q", got)
	}
	if got := Yours("/elsewhere/skills", "/h/.x/skills", "your X folder"); got != "/elsewhere/skills" {
		t.Errorf("moved: %q", got)
	}
	home := t.TempDir()
	testcheck.Home(t, home)
	if got := NoneHere(home); got != "None in your home folder: the skills there are yours." {
		t.Errorf("home: %q", got)
	}
	if got := NoneHere(filepath.Join(home, "project")); got != "None in this folder." {
		t.Errorf("a folder: %q", got)
	}
}
