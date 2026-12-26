package piskills

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/pi"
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

// The line under each group names Pi's and PiG's roots: the agent folder
// (its path where a variable moves it) and the folder's own .pi/skills or
// .pig/skills, said to load once the folder is trusted only while it
// isn't.
func TestAboutNamesTheRoots(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	folder := filepath.Join(home, "project")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []pi.Flavor{pi.Pi, pi.PiG} {
		env := f.Env + "_CODING_AGENT_DIR"
		t.Setenv(env, "")
		t.Setenv(f.Env+"_HOME", "")
		k := Skills{f}
		untrusted := "In this folder only: " + f.Folder + "/skills, once " + f.Title + " trusts the folder."
		for _, c := range []struct {
			name, moved   string
			trusted       bool
			user, project string
		}{
			{"untrusted", "", false, "In every folder: skills in " + f.Title + "’s agent folder.", untrusted},
			{"trusted", "", true, "In every folder: skills in " + f.Title + "’s agent folder.",
				"In this folder only: " + f.Folder + "/skills."},
			{"a moved agent folder", filepath.Join(home, "elsewhere"), false,
				"In every folder: skills in " + filepath.Join(home, "elsewhere", "skills") + ".", untrusted},
		} {
			t.Run(f.Name+" "+c.name, func(t *testing.T) {
				t.Setenv(env, c.moved)
				trust := filepath.Join(k.AgentDir(), "trust.json")
				testcheck.Write(t, trust, map[bool]string{true: `{"` + testcheck.InJSON(folder) + `": true}`, false: `{}`}[c.trusted])
				got := k.about(folder, k.Trusts(folder))
				if got["user"] != c.user || got["project"] != c.project {
					t.Errorf("about:\n%q\n%q\nwant\n%q\n%q", got["user"], got["project"], c.user, c.project)
				}
				testcheck.NamesRoots(t, got, checked(k.places(folder)))
				if l, _ := k.List(context.Background(), folder); !maps.Equal(l.About, got) {
					t.Errorf("List's about %q", l.About)
				}
			})
		}
	}
}

// A project's linked .pi or .pig isn't listed (ADR 0052), but Pi reads
// it, so the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	for _, f := range []pi.Flavor{pi.Pi, pi.PiG} {
		t.Setenv(f.Env+"_CODING_AGENT_DIR", "")
		t.Setenv(f.Env+"_HOME", "")
		k := Skills{f}
		folder := filepath.Join(home, "linked-"+f.Name)
		testcheck.Link(t, t.TempDir(), filepath.Join(folder, f.Folder))
		if slices.ContainsFunc(k.roots(folder), func(r root) bool { return r.source == "project" }) {
			t.Fatalf("%s: a linked root listed", f.Name)
		}
		got := k.about(folder, true)
		if want := "In this folder only: " + f.Folder + "/skills."; got["project"] != want {
			t.Errorf("%s: project %q", f.Name, got["project"])
		}
		testcheck.NamesRoots(t, got, checked(k.places(folder)))
	}
}
