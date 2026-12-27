package opencodeskills

import (
	"context"
	"maps"
	"os"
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

// The line under each group names opencode's roots: your config folder
// (its path where OPENCODE_CONFIG_DIR moves it) and Claude's, and the
// project's .opencode and .claude places up to /; none in the config
// folder itself.
func TestAboutNamesTheRoots(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG_DIR", "")
	folder := filepath.Join(home, "code", "repo")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	claude := "Claude’s " + filepath.Join(home, ".claude", "skills")
	project := "In this folder: .opencode/skills, .opencode/skill and Claude’s .claude/skills, here and in every folder above it."
	for _, c := range []struct {
		name, folder, moved string
		user, project       string
	}{
		{"a folder", folder, "", "In every folder: skills in your OpenCode config folder, and " + claude + ".", project},
		{"a moved config folder", folder, filepath.Join(home, "elsewhere"),
			"In every folder: skills in " + filepath.Join(home, "elsewhere") + ", and " + claude + ".", project},
		{"the config folder", config, "", "In every folder: skills in your OpenCode config folder, and " + claude + ".",
			"None in this folder."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("OPENCODE_CONFIG_DIR", c.moved)
			got := about(c.folder)
			if got["user"] != c.user || got["project"] != c.project {
				t.Errorf("about:\n%q\n%q\nwant\n%q\n%q", got["user"], got["project"], c.user, c.project)
			}
			testcheck.NamesRoots(t, got, checked(places(c.folder)))
			if l, _ := (OpenCode{}).List(context.Background(), c.folder); !maps.Equal(l.About, got) {
				t.Errorf("List's about %q", l.About)
			}
		})
	}
}

// A project's linked .opencode isn't listed (ADR 0052), but opencode
// reads it, so the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG_DIR", "")
	folder := filepath.Join(home, "code", "repo")
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".opencode"))
	if slices.ContainsFunc(roots(folder), func(r root) bool { return filepath.Dir(r.path) == filepath.Join(folder, ".opencode") }) {
		t.Fatal("a linked root listed")
	}
	got := about(folder)
	if want := "In this folder: .opencode/skills, .opencode/skill and Claude’s .claude/skills, here and in every folder above it."; got["project"] != want {
		t.Errorf("project %q", got["project"])
	}
	testcheck.NamesRoots(t, got, checked(places(folder)))
}
