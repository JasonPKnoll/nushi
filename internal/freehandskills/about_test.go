package freehandskills

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/freehand"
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

// The line under each group names Freehand's roots: your Freehand folder
// (its path where FREEHAND_HOME moves it), and .freehand/skills in the
// folder and its repository's root, or the folder's own at the root and
// outside git, said to load once the folder is trusted only while it
// isn't.
func TestAboutNamesTheRoots(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("FREEHAND_HOME", "")
	top := filepath.Join(home, "code", "repo")
	deeper := filepath.Join(top, "sub")
	loose := filepath.Join(home, "notes")
	for _, d := range []string{filepath.Join(top, ".git"), deeper, loose} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	user := "In every folder: skills in your Freehand folder."
	for _, c := range []struct {
		name, folder, moved string
		trusted             bool
		user, project       string
	}{
		{"in git", deeper, "", false, user,
			"In this folder: .freehand/skills here and in the repository’s root, once Freehand trusts the folder."},
		{"trusted", deeper, "", true, user, "In this folder: .freehand/skills here and in the repository’s root."},
		{"at the repository's root", top, "", false, user, "In this folder only: .freehand/skills, once Freehand trusts the folder."},
		{"outside git", loose, "", false, user, "In this folder only: .freehand/skills, once Freehand trusts the folder."},
		{"a moved Freehand folder", deeper, filepath.Join(home, "elsewhere"), false,
			"In every folder: skills in " + filepath.Join(home, "elsewhere", "skills") + ".",
			"In this folder: .freehand/skills here and in the repository’s root, once Freehand trusts the folder."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("FREEHAND_HOME", c.moved)
			projects := `{"projects": {}}`
			if c.trusted {
				projects = `{"projects": {"` + testcheck.InJSON(top) + `": "trusted"}}`
			}
			testcheck.Write(t, filepath.Join(freehand.Home(), "config.json"), projects)
			got := about(c.folder, freehand.Trusts(c.folder))
			if got["user"] != c.user || got["project"] != c.project {
				t.Errorf("about:\n%q\n%q\nwant\n%q\n%q", got["user"], got["project"], c.user, c.project)
			}
			testcheck.NamesRoots(t, got, checked(places(c.folder)))
			if l, _ := (Freehand{}).List(context.Background(), c.folder); !maps.Equal(l.About, got) {
				t.Errorf("List's about %q", l.About)
			}
		})
	}
}

// A project's linked .freehand/skills isn't listed (ADR 0052), but
// Freehand reads it, so the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("FREEHAND_HOME", "")
	folder := filepath.Join(home, "notes")
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".freehand", "skills"))
	if slices.ContainsFunc(roots(folder), func(r root) bool { return r.source == "project" }) {
		t.Fatal("a linked root listed")
	}
	got := about(folder, true)
	if got["project"] != "In this folder only: .freehand/skills." {
		t.Errorf("project %q", got["project"])
	}
	testcheck.NamesRoots(t, got, checked(places(folder)))
}
