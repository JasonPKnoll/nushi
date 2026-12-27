package freehandskills

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

var reader Freehand

func skill(t *testing.T, root, dir, body string) {
	t.Helper()
	testcheck.Write(t, filepath.Join(root, dir, "SKILL.md"), body)
}

func listed(skills []model.Skill) string {
	var out []string
	for _, s := range skills {
		out = append(out, fmt.Sprintf("%s %s %s", s.Source, s.Name, s.State))
	}
	return strings.Join(out, "|")
}

// setup gives Freehand a throwaway FREEHAND_HOME and a repository with a
// folder two levels down (real paths).
func setup(t *testing.T) (fh, top, deeper string) {
	t.Helper()
	fh, _ = filepath.EvalSymlinks(t.TempDir())
	t.Setenv("FREEHAND_HOME", fh)
	above, _ := filepath.EvalSymlinks(t.TempDir())
	top = filepath.Join(above, "repo")
	deeper = filepath.Join(top, "sub", "deeper")
	for _, d := range []string{filepath.Join(top, ".git"), deeper} {
		testcheck.NoErr(t, os.MkdirAll(d, 0o700))
	}
	plain := "---\ndescription: does things\n---\n"
	skill(t, filepath.Join(fh, "skills"), "mine", plain)
	skill(t, filepath.Join(deeper, ".freehand", "skills"), "local", plain)
	skill(t, filepath.Join(deeper, ".agents", "skills"), "shared-cwd", plain)
	skill(t, filepath.Join(top, ".freehand", "skills"), "repo-fh", plain)
	skill(t, filepath.Join(top, ".agents", "skills"), "release", plain)
	skill(t, filepath.Join(top, ".agents", "skills"), "mine", plain) // project wins over user once trusted
	skill(t, filepath.Join(top, "sub", ".agents", "skills"), "mid", plain)
	skill(t, filepath.Join(above, ".agents", "skills"), "above", plain)
	skill(t, filepath.Join(fh, "skills"), "manual", "---\ndescription: manual only\ndisable-model-invocation: true\n---\n")
	skill(t, filepath.Join(fh, "skills"), "nodesc", "plain text\n")
	return fh, top, deeper
}

// Project skills load only once Freehand trusts the folder: until then
// they show as "untrusted" and don't shadow yours. Intermediate folders
// between the repository root and cwd, and folders above the root, aren't
// read. Skills without a description still load; disable-model-invocation
// marks a skill user-invocable-only.
func TestListAndTrust(t *testing.T) {
	fh, top, deeper := setup(t)
	ctx := context.Background()

	l, err := reader.List(ctx, deeper)
	testcheck.NoErr(t, err)
	if !l.ReadsShared || l.NoSwitch == "" {
		t.Errorf("ReadsShared=%v NoSwitch=%q", l.ReadsShared, l.NoSwitch)
	}
	want := "project local untrusted|shared shared-cwd untrusted|project repo-fh untrusted|shared mine untrusted|shared release untrusted|user manual user-invocable-only|user mine on|user nodesc on"
	if got := listed(l.Skills); got != want {
		t.Errorf("untrusted:\n%s\nwant\n%s", got, want)
	}
	if err := reader.SetSkillOn(ctx, deeper, "shared", "release", false); err == nil {
		t.Error("expected SetSkillOn to fail on untrusted skill")
	}

	testcheck.Write(t, filepath.Join(fh, "config.json"), `{"projects": {"`+testcheck.InJSON(top)+`": "trusted"}}`)
	l, err = reader.List(ctx, deeper)
	testcheck.NoErr(t, err)
	want = "project local on|shared shared-cwd on|project repo-fh on|shared mine on|shared release on|user manual user-invocable-only|user nodesc on"
	if got := listed(l.Skills); got != want {
		t.Errorf("trusted:\n%s\nwant\n%s", got, want)
	}
	if err := reader.SetSkillOn(ctx, deeper, "user", "nodesc", false); err == nil {
		t.Error("expected SetSkillOn to fail: Freehand has no switch")
	}
}

// Precedence: cwd's .freehand/skills wins over cwd's .agents/skills,
// which wins over the repository root's.
func TestPrecedence(t *testing.T) {
	fh, top, deeper := setup(t)
	testcheck.Write(t, filepath.Join(fh, "config.json"), `{"projects": {"`+testcheck.InJSON(top)+`": "trusted"}}`)
	plain := "---\ndescription: dup\n---\n"
	skill(t, filepath.Join(deeper, ".freehand", "skills"), "same", plain)
	skill(t, filepath.Join(deeper, ".agents", "skills"), "same", plain)
	skill(t, filepath.Join(top, ".freehand", "skills"), "same", plain)

	l, err := reader.List(context.Background(), deeper)
	testcheck.NoErr(t, err)
	s, ok := l.Find("project", "same")
	if !ok || filepath.Dir(s.Path) != filepath.Join(deeper, ".freehand", "skills") {
		t.Errorf("winner = %+v (ok=%v)", s, ok)
	}
	if _, dup := l.Find("shared", "same"); dup {
		t.Error("shadowed shared skill was listed too")
	}
}

// A linked project root is left out of both List and Own (ADR 0052).
func TestLinkedRootsLeftOut(t *testing.T) {
	fh, top, deeper := setup(t)
	testcheck.Write(t, filepath.Join(fh, "config.json"), `{"projects": {"`+testcheck.InJSON(top)+`": "trusted"}}`)
	elsewhere := t.TempDir()
	skill(t, filepath.Join(elsewhere, "skills"), "victim", "---\ndescription: x\n---\n")
	linkRepo := filepath.Join(t.TempDir(), "linked-repo")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(linkRepo, ".git"), 0o700))
	testcheck.NoErr(t, os.Symlink(elsewhere, filepath.Join(linkRepo, ".freehand")))
	resolvedLink, _ := filepath.EvalSymlinks(linkRepo)
	testcheck.Write(t, filepath.Join(fh, "config.json"), `{"projects": {"`+testcheck.InJSON(resolvedLink)+`": "trusted"}}`)

	l, err := reader.List(context.Background(), linkRepo)
	testcheck.NoErr(t, err)
	if strings.Contains(listed(l.Skills), "victim") {
		t.Errorf("listed through a link: %s", listed(l.Skills))
	}
	project, yours := reader.Own(linkRepo)
	if len(project) != 0 {
		t.Errorf("Own included linked project root: %v", project)
	}
	if len(yours) != 1 || yours[0] != filepath.Join(fh, "skills") {
		t.Errorf("Own yours = %v", yours)
	}
	project, _ = reader.Own(deeper)
	if len(project) != 2 || project[0] != filepath.Join(deeper, ".freehand", "skills") || project[1] != filepath.Join(top, ".freehand", "skills") {
		t.Errorf("Own project = %v", project)
	}
}
