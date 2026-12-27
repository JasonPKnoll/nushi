package antigravityskills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func skill(t *testing.T, root, dir, front string) {
	t.Helper()
	testcheck.Write(t, filepath.Join(root, dir, "SKILL.md"), "---\n"+front+"---\nbody\n")
}

// setup gives agy a throwaway HOME and a repository (real paths) with a
// folder below its root.
func setup(t *testing.T) (home, top, sub string) {
	t.Helper()
	home, _ = filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	above, _ := filepath.EvalSymlinks(t.TempDir())
	top = filepath.Join(above, "repo")
	sub = filepath.Join(top, "pkg")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(top, ".git"), 0o700))
	testcheck.NoErr(t, os.MkdirAll(sub, 0o700))
	return home, top, sub
}

// agy's places, the project's first: a nearer skill of a name hides one
// further on, and one without a name or a description isn't listed.
func TestList(t *testing.T) {
	home, top, sub := setup(t)
	gemini := filepath.Join(home, ".gemini")
	skill(t, filepath.Join(sub, ".agents", "skills"), "tidy", "name: tidy\ndescription: Tidies up\n")
	skill(t, filepath.Join(top, ".agent", "skills"), "lint", "name: lint\ndescription: Lints\n")
	skill(t, filepath.Join(gemini, "config", "skills"), "tidy", "name: tidy\ndescription: Your own tidy\n")
	skill(t, filepath.Join(gemini, "skills"), "notes", "name: notes\ndescription: Takes notes\n")
	skill(t, filepath.Join(gemini, "skills"), "nameless", "description: No name\n")
	skill(t, filepath.Join(gemini, "skills"), "plain", "name: plain\n")
	skill(t, filepath.Join(gemini, "antigravity-cli", "builtin", "skills"), "guide_dir", "name: guide\ndescription: The guide\n")
	l, err := Antigravity{}.List(t.Context(), sub)
	testcheck.NoErr(t, err)
	var got []string
	for _, s := range l.Skills {
		got = append(got, s.Source+":"+s.Name+":"+strings.TrimPrefix(s.Path, filepath.Dir(top))+":"+s.State)
	}
	in := filepath.FromSlash // the repository's, below the folder above it
	want := []string{"shared:tidy:" + in("/repo/pkg/.agents/skills/tidy") + ":on", "project:lint:" + in("/repo/.agent/skills/lint") + ":on", "user:notes:" + filepath.Join(gemini, "skills", "notes") + ":on",
		"system:guide:" + filepath.Join(gemini, "antigravity-cli", "builtin", "skills", "guide_dir") + ":on"}
	if !slices.Equal(got, want) {
		t.Errorf("listed\n%v\nwant\n%v", got, want)
	}
	if !l.ReadsShared || l.NoSwitch != "Antigravity has no switch for one skill: only exclude patterns in a skills.json" { // the agent's name, not its command
		t.Errorf("reads shared %v, no switch %q", l.ReadsShared, l.NoSwitch)
	}
	if err := (Antigravity{}).SetSkillOn(t.Context(), sub, "shared", "tidy", false); err == nil {
		t.Error("a skill was switched")
	}
}

// A project's linked place isn't listed.
func TestALinkedPlace(t *testing.T) {
	_, top, sub := setup(t)
	elsewhere, _ := filepath.EvalSymlinks(t.TempDir())
	skill(t, elsewhere, "far", "name: far\ndescription: Far away\n")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(top, ".agents"), 0o700))
	testcheck.NoErr(t, os.Symlink(elsewhere, filepath.Join(top, ".agents", "skills")))
	l, _ := Antigravity{}.List(t.Context(), sub)
	if len(l.Skills) != 0 {
		t.Errorf("listed %v", l.Skills)
	}
}

// Its own places: the project's not shared, and yours; never the
// built-ins.
func TestOwn(t *testing.T) {
	home, top, sub := setup(t)
	project, yours := Antigravity{}.Own(sub)
	if len(project) != 6 || project[0] != filepath.Join(sub, ".agent", "skills") || project[1] != filepath.Join(top, ".agent", "skills") {
		t.Errorf("project %v", project)
	}
	if len(yours) != 4 || yours[0] != filepath.Join(home, ".gemini", "config", "skills") {
		t.Errorf("yours %v", yours)
	}
}
