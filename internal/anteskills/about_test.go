package anteskills

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// checked is rs as testcheck.NamesRoots takes them.
func checked(rs []root) []testcheck.Root {
	var out []testcheck.Root
	for _, r := range rs {
		out = append(out, testcheck.Root{Path: r.path, Source: r.source, Words: r.words})
	}
	return out
}

// The line under each group names Ante's roots: Ante's folder (its path
// where ANTE_HOME moves it) and Claude's, its own, and the folder's
// .ante/skills and .claude/skills; none in your home folder, where those
// are yours.
func TestAboutNamesTheRoots(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	folder := filepath.Join(home, "project")
	claude := "Claude’s " + filepath.Join(home, ".claude", "skills")
	project := "In this folder only: .ante/skills and Claude’s .claude/skills."
	for _, c := range []struct {
		name, folder, anteHome string
		user, project          string
	}{
		{"a folder", folder, "", "In every folder: skills in Ante’s folder, and " + claude + ".", project},
		{"a moved Ante folder", folder, filepath.Join(home, "elsewhere"),
			"In every folder: skills in " + filepath.Join(home, "elsewhere", "skills") + ", and " + claude + ".", project},
		{"your home folder", home, "", "In every folder: skills in Ante’s folder, and " + claude + ".",
			"None in your home folder: the skills there are yours."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ANTE_HOME", c.anteHome)
			got := about(c.folder)
			if got["user"] != c.user || got["project"] != c.project || got["system"] != "Bundled with Ante, which rewrites them on updates." {
				t.Errorf("about: %q", got)
			}
			testcheck.NamesRoots(t, got, checked(places(c.folder)))
			if l, _ := (Ante{}).List(context.Background(), c.folder); !maps.Equal(l.About, got) {
				t.Errorf("List's about %q", l.About)
			}
		})
	}
}

// A project's linked .ante/skills isn't listed (ADR 0052), but Ante
// reads it, so the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	folder := filepath.Join(home, "project")
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".ante", "skills"))
	if slices.ContainsFunc(roots(folder), func(r root) bool { return r.path == filepath.Join(folder, ".ante", "skills") }) {
		t.Fatal("a linked root listed")
	}
	got := about(folder)
	if got["project"] != "In this folder only: .ante/skills and Claude’s .claude/skills." {
		t.Errorf("project %q", got["project"])
	}
	testcheck.NamesRoots(t, got, checked(places(folder)))
}
