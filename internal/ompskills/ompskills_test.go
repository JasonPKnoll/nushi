package ompskills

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

func skill(t *testing.T, root, dir string) {
	t.Helper()
	testcheck.Write(t, filepath.Join(root, dir, "SKILL.md"), "---\ndescription: "+dir+"\n---\n")
}

func listed(skills []model.Skill) string {
	var out []string
	for _, s := range skills {
		out = append(out, fmt.Sprintf("%s %s %s", s.Source, s.Name, s.State))
	}
	return strings.Join(out, "|")
}

func setup(t *testing.T) (agent, top, deeper string) {
	t.Helper()
	agent, _ = filepath.EvalSymlinks(t.TempDir())
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", agent)
	testcheck.Home(t, home)
	above, _ := filepath.EvalSymlinks(t.TempDir())
	top = filepath.Join(above, "repo")
	deeper = filepath.Join(top, "sub", "deeper")
	for _, d := range []string{filepath.Join(top, ".git"), deeper} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	skill(t, filepath.Join(agent, "skills"), "mine")
	skill(t, filepath.Join(home, ".agents", "skills"), "everyday")
	skill(t, filepath.Join(home, ".claude", "skills"), "claudeuser") // not read since omp 19
	skill(t, filepath.Join(top, ".omp", "skills"), "ompproj")
	skill(t, filepath.Join(top, ".claude", "skills"), "claudeproj")
	skill(t, filepath.Join(top, "sub", ".agents", "skills"), "release")
	skill(t, filepath.Join(top, ".agents", "skills"), "release") // kept twice: omp renames one
	skill(t, filepath.Join(above, ".agents", "skills"), "above") // above the repository: not read
	testcheck.Write(t, filepath.Join(top, ".agents", "skills", "plain", "SKILL.md"), "no front matter\n")
	testcheck.Write(t, filepath.Join(top, ".omp", "skills", "nodesc", "SKILL.md"), "no front matter\n") // .omp's need one
	return agent, top, deeper
}

// omp's skills, from the folder up to the repository's root; linked
// roots left out; off by name in your config.yml or the project's.
func TestList(t *testing.T) {
	agent, top, deeper := setup(t)
	elsewhere := t.TempDir()
	skill(t, filepath.Join(elsewhere, "skills"), "victim")
	if err := os.Symlink(elsewhere, filepath.Join(deeper, ".agents")); err != nil {
		t.Fatal(err)
	}
	testcheck.Write(t, filepath.Join(agent, "config.yml"), "disabledExtensions:\n  - skill:mine\nskills:\n  ignoredSkills: [\"claude*\"]\n")
	testcheck.Write(t, filepath.Join(top, ".omp", "config.yml"), "disabledExtensions: [skill:plain]\n")
	ctx := context.Background()
	l, err := OMP{}.List(ctx, deeper)
	if err != nil {
		t.Fatal(err)
	}
	want := "project ompproj on|user mine off|project claudeproj off|shared release on|shared plain off|shared release on|shared everyday on"
	if g := listed(l.Skills); g != want {
		t.Errorf("skills:\n%s\nwant\n%s", g, want)
	}
	for _, s := range l.Skills {
		if s.Name == "plain" && s.SetIn != filepath.Join(top, ".omp", "config.yml") || s.Name == "mine" && s.SetIn != "" {
			t.Errorf("%s set in %q", s.Name, s.SetIn)
		}
	}
	if err := (OMP{}).SetSkillOn(ctx, deeper, "project", "claudeproj", true); err == nil || !strings.Contains(err.Error(), "change it there") {
		t.Errorf("a pattern decides: %v", err)
	}
}

// Each root omp 19 reads, from the repository's root and from a folder
// in it, with each skills.enable* setting; ~/.claude, ~/.codex and
// .github skills it no longer reads (omp 18 did), and .codex/skills only
// in the folder itself (both versions, docs/facts/omp.md).
func TestRoots(t *testing.T) {
	agent, _ := filepath.EvalSymlinks(t.TempDir())
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", agent)
	testcheck.Home(t, home)
	top := filepath.Join(home, "work", "lantern")
	testcheck.Write(t, filepath.Join(top, ".git", "HEAD"), "ref: refs/heads/main\n")
	testcheck.Write(t, filepath.Join(top, "bare", "notes.txt"), "a folder with no skills\n")
	for _, d := range []string{"omp", "claude", "agents", "agent", "codex", "github"} {
		skill(t, filepath.Join(top, "."+d, "skills"), "r-"+d)
		skill(t, filepath.Join(top, "deck", "."+d, "skills"), "s-"+d)
		skill(t, filepath.Join(home, "."+d, "skills"), "u-"+d)
	}
	skill(t, filepath.Join(agent, "skills"), "u-omp")
	const fromTop = "r-omp u-omp r-claude r-agents r-agent u-agents u-agent r-codex"
	for _, c := range []struct{ name, from, config, want string }{
		{"top", "", "", fromTop},
		{"a folder with its own", "deck", "", "s-omp r-omp u-omp s-claude r-claude s-agents s-agent r-agents r-agent u-agents u-agent s-codex"},
		{"a folder without", "bare", "", "r-omp u-omp r-claude r-agents r-agent u-agents u-agent"},
		{"enableClaudeUser", "", "enableClaudeUser: true", fromTop},
		{"enableCodexUser", "", "enableCodexUser: true", fromTop},
		{"enableClaudeProject", "", "enableClaudeProject: false", "r-omp u-omp r-agents r-agent u-agents u-agent r-codex"},
		{"enableAgentsProject", "", "enableAgentsProject: false", "r-omp u-omp r-claude u-agents u-agent r-codex"},
		{"enableAgentsUser", "", "enableAgentsUser: false", "r-omp u-omp r-claude r-agents r-agent r-codex"},
		{"enablePiProject", "", "enablePiProject: false", "u-omp r-claude r-agents r-agent u-agents u-agent r-codex"},
		{"enablePiUser", "", "enablePiUser: false", "r-omp r-claude r-agents r-agent u-agents u-agent r-codex"},
	} {
		t.Run(c.name, func(t *testing.T) {
			testcheck.Write(t, filepath.Join(agent, "config.yml"), "skills:\n  "+c.config+"\n")
			l, err := OMP{}.List(context.Background(), filepath.Join(top, c.from))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range l.Skills {
				got = append(got, s.Name)
			}
			if g := strings.Join(got, " "); g != c.want {
				t.Errorf("got  %s\nwant %s", g, c.want)
			}
		})
	}
}

// The switch edits your disabledExtensions only, comments kept; a file
// the yaml package wouldn't write back unchanged is refused.
func TestSetSkillOn(t *testing.T) {
	agent, _, deeper := setup(t)
	cfg := filepath.Join(agent, "config.yml")
	start := "# my omp\nmodelRoles:\n  default: fireworks/x # cheap\n"
	testcheck.Write(t, cfg, start)
	ctx := context.Background()
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(cfg)
	if want := start + "disabledExtensions:\n  - skill:everyday\n"; string(b) != want {
		t.Errorf("off:\n%s\nwant\n%s", b, want)
	}
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(cfg); string(b) != start {
		t.Errorf("on again:\n%s", b)
	}
	odd := "modelRoles:\n    default: x\n"
	testcheck.Write(t, cfg, odd)
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", false); err == nil || !strings.Contains(err.Error(), "change it in config.yml") {
		t.Errorf("four spaces: %v", err)
	}
	if b, _ := os.ReadFile(cfg); string(b) != odd {
		t.Errorf("changed: %s", b)
	}
	// A config.yml that doesn't read: the list says why, and nothing is
	// written.
	broken := "disabledExtensions: [\n"
	testcheck.Write(t, cfg, broken)
	l, _ := OMP{}.List(ctx, deeper)
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", false); l.NoSwitch == "" || err == nil || err.Error() != l.NoSwitch {
		t.Errorf("a broken config.yml: no switch %q, %v", l.NoSwitch, err)
	}
	if b, _ := os.ReadFile(cfg); string(b) != broken {
		t.Errorf("a broken config.yml was written: %s", b)
	}
}

// A config.yml you locked, or a link of yours to nothing, is refused in
// plain words and left as it is; turning on what is on writes nothing,
// not even a new file (jsonsettings.EditText).
func TestSetSkillOnLeavesWhatYouLocked(t *testing.T) {
	agent, _, deeper := setup(t)
	cfg := filepath.Join(agent, "config.yml")
	ctx := context.Background()
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", true); err != nil {
		t.Errorf("on, as it is already: %v", err)
	}
	if _, err := os.Lstat(cfg); err == nil {
		t.Error("turning on what is on made a config.yml")
	}
	const text = "# my omp\nmodelRoles:\n  default: x\n"
	testcheck.Write(t, cfg, text)
	if err := os.Chmod(cfg, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", false); err == nil || err.Error() != cfg+" is read-only: Nushi leaves it as it is" {
		t.Errorf("a read-only config.yml: %v", err)
	}
	if b, _ := os.ReadFile(cfg); string(b) != text {
		t.Errorf("the read-only file became:\n%s", b)
	}
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(agent, "dotfiles", "config.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	if err := (OMP{}).SetSkillOn(ctx, deeper, "shared", "everyday", false); err == nil || err.Error() != cfg+" is a link to a missing file: Nushi leaves it as it is" {
		t.Errorf("a link to nothing: %v", err)
	}
	if fi, err := os.Lstat(cfg); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link to nothing was replaced")
	}
}
