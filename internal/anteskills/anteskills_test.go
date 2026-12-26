package anteskills

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func skill(t *testing.T, root, dir, name string) {
	t.Helper()
	text := "---\ndescription: " + dir + "\n"
	if name != "" {
		text += "name: " + name + "\n"
	}
	testcheck.Write(t, filepath.Join(root, dir, "SKILL.md"), text+"---\n")
}

func listed(skills []model.Skill) string {
	var out []string
	for _, s := range skills {
		out = append(out, fmt.Sprintf("%s %s %s", s.Source, s.Name, s.State))
	}
	return strings.Join(out, "|")
}

// sharedOf is a list's shared skills, as the skills feature takes them.
func sharedOf(l model.Skills) []model.Skill {
	return slices.DeleteFunc(l.Skills, func(s model.Skill) bool { return s.Source != "shared" })
}

// Ante's skills: the folder's own (no walk up), .ante over .agents over
// .claude, the project's over yours; exclude_skills by name, a project's
// adding to yours; linked project roots left out.
func TestListAndSwitch(t *testing.T) {
	anteHome, _ := filepath.EvalSymlinks(t.TempDir())
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("ANTE_HOME", anteHome)
	testcheck.Home(t, home)
	top, _ := filepath.EvalSymlinks(t.TempDir())
	folder := filepath.Join(top, "sub")
	skill(t, filepath.Join(anteHome, "skills"), "mine", "")
	skill(t, filepath.Join(anteHome, ".system", "skills"), "resume-claude", "")
	skill(t, filepath.Join(home, ".agents", "skills"), "everyday", "")
	skill(t, filepath.Join(home, ".claude", "skills"), "claudes", "")
	skill(t, filepath.Join(folder, ".ante", "skills"), "dir-a", "dup")
	skill(t, filepath.Join(folder, ".agents", "skills"), "dup", "")
	skill(t, filepath.Join(folder, ".agents", "skills"), "release", "")
	skill(t, filepath.Join(folder, ".claude", "skills"), "proj", "")
	skill(t, filepath.Join(top, ".agents", "skills"), "above", "") // not read: no walk up
	elsewhere := t.TempDir()
	skill(t, filepath.Join(elsewhere, "skills"), "victim", "")
	if err := os.MkdirAll(filepath.Join(folder, ".ante"), 0o700); err != nil {
		t.Fatal(err)
	}
	testcheck.Write(t, filepath.Join(top, ".ante", "settings.json"), `{"exclude_skills": ["proj"]}`)
	ctx := context.Background()
	l, err := Ante{}.List(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	want := "project dup on|shared release on|project proj off|user mine on|shared everyday on|user claudes on|system resume-claude on"
	if g := listed(l.Skills); g != want {
		t.Errorf("skills:\n%s\nwant\n%s", g, want)
	}
	if err := (Ante{}).SetSkillOn(ctx, folder, "project", "proj", true); err == nil || !strings.Contains(err.Error(), "change it there") {
		t.Errorf("set in the project's settings: %v", err)
	}
	testcheck.Write(t, filepath.Join(anteHome, "settings.json"), `{"model": "x"}`)
	if err := (Ante{}).SetSkillOn(ctx, folder, "shared", "release", false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(anteHome, "settings.json"))
	if string(b) != `{"model": "x", "exclude_skills": ["release"]}` {
		t.Errorf("settings: %s", b)
	}
	if l, _ := (Ante{}).List(ctx, folder); listed(sharedOf(l)) != "shared release off|shared everyday on" {
		t.Errorf("shared: %s", listed(sharedOf(l)))
	}
	if err := (Ante{}).SetSkillOn(ctx, folder, "shared", "release", true); err != nil {
		t.Fatal(err)
	}
	// A project settings file that doesn't read: the list says why, and
	// yours isn't written.
	const broken = `{"exclude_skills": [`
	testcheck.Write(t, filepath.Join(top, ".ante", "settings.json"), broken)
	before, _ := os.ReadFile(filepath.Join(anteHome, "settings.json"))
	l, _ = Ante{}.List(ctx, folder)
	if err := (Ante{}).SetSkillOn(ctx, folder, "shared", "release", false); l.NoSwitch == "" || err == nil || err.Error() != l.NoSwitch {
		t.Errorf("a broken project file: no switch %q, %v", l.NoSwitch, err)
	}
	if b, _ := os.ReadFile(filepath.Join(anteHome, "settings.json")); !bytes.Equal(b, before) {
		t.Errorf("settings written past a broken project file: %s", b)
	}
	testcheck.Write(t, filepath.Join(top, ".ante", "settings.json"), `{"exclude_skills": ["proj"]}`)
	// A linked .agents is left out.
	if err := os.RemoveAll(filepath.Join(folder, ".agents")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(folder, ".agents")); err != nil {
		t.Fatal(err)
	}
	if l, _ := (Ante{}).List(ctx, folder); strings.Contains(listed(l.Skills), "victim") {
		t.Errorf("listed through a link: %s", listed(l.Skills))
	}
}

// With ANTE_HOME elsewhere, ~/.ante is no project's .ante: a folder under
// the home folder takes nothing from ~/.ante/settings.json, as the trust
// card shows nothing of it (ante.ProjectSettings, which both read by).
func TestYourOtherAnteFolderIsNoProjects(t *testing.T) {
	anteHome, _ := filepath.EvalSymlinks(t.TempDir())
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("ANTE_HOME", anteHome)
	testcheck.Home(t, home)
	folder := filepath.Join(home, "code", "app")
	skill(t, filepath.Join(folder, ".agents", "skills"), "release", "")
	testcheck.Write(t, filepath.Join(home, ".ante", "settings.json"), `{"exclude_skills": ["release"]}`)
	l, err := Ante{}.List(context.Background(), folder)
	testcheck.NoErr(t, err)
	if g := listed(l.Skills); g != "shared release on" {
		t.Errorf("skills: %s, want shared release on", g)
	}
}
