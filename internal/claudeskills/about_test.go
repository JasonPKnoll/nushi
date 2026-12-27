package claudeskills

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/skillfile"
	"github.com/afrase/nushi/internal/testcheck"
)

// The line under each group names the folders Claude's roots are: your
// Claude folder (its path where CLAUDE_CONFIG_DIR moves it), and the
// project's .claude/skills up to the repository's top (the folder's own
// at the top), or to / outside git; in your home folder, only the folders above it, its own being
// yours.
func TestAboutNamesTheRoots(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	top, deeper := repo(t)
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	moved := t.TempDir()
	for _, c := range []struct {
		name, folder, config string
		user, project        string
	}{
		{"in git", deeper, "", "In every folder: skills in your Claude folder.",
			"In this folder: .claude/skills here and in the folders above it, up to the repository’s root."},
		{"at the repository's root", top, "", "In every folder: skills in your Claude folder.",
			"In this folder only: .claude/skills."},
		{"outside git", outside, "", "In every folder: skills in your Claude folder.",
			"In this folder: .claude/skills here and in the folders above it."},
		{"your home folder outside git", home, "", "In every folder: skills in your Claude folder.",
			"In this folder: .claude/skills in the folders above it."},
		{"a moved Claude folder", deeper, moved, "In every folder: skills in " + filepath.Join(moved, "skills") + ".",
			"In this folder: .claude/skills here and in the folders above it, up to the repository’s root."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLAUDE_CONFIG_DIR", c.config)
			got := about(c.folder)
			if got["user"] != c.user || got["project"] != c.project {
				t.Errorf("about:\n%q\n%q\nwant\n%q\n%q", got["user"], got["project"], c.user, c.project)
			}
			// Claude's roots: userRoot, named in yours, and projectRoots'
			// .claude/skills, in the project's; no other group.
			if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, []string{"project", "user"}) {
				t.Errorf("groups %v", keys)
			}
			usual := filepath.Join(home, ".claude", "skills")
			if !strings.Contains(got["user"], skillfile.Yours(userRoot(), usual, "your Claude folder")) {
				t.Errorf("yours doesn't name %s: %q", userRoot(), got["user"])
			}
			for _, p := range projectPlaces(c.folder) {
				if !strings.HasSuffix(p.Path, filepath.FromSlash(".claude/skills")) || !strings.Contains(got["project"], ".claude/skills") {
					t.Errorf("the project's doesn't name %s: %q", p.Path, got["project"])
				}
			}
		})
	}
}

// A project's linked .claude/skills isn't listed (ADR 0052), but Claude
// reads it, so the line still names it.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	top, _ := repo(t)
	testcheck.Write(t, filepath.Join(top, ".agents", "skills", "s", "SKILL.md"), "x")
	if err := os.MkdirAll(filepath.Join(top, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", ".agents", "skills"), filepath.Join(top, ".claude", "skills")); err != nil {
		t.Fatal(err)
	}
	if len(projectRoots(top)) != 0 {
		t.Fatalf("a linked root listed: %q", projectRoots(top))
	}
	if got := about(top)["project"]; !strings.Contains(got, ".claude/skills") {
		t.Errorf("project %q", got)
	}
}
