package ompskills

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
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

// The line under each group names the roots omp reads as its
// skills.enable* settings have them, each on and off; its agent folder's
// path where PI_CODING_AGENT_DIR moves it; how far up the walk goes in
// git (the folder alone at the repository's root), outside it below your
// home folder and outside your home folder;
// none in your home folder itself.
func TestAboutNamesTheRoots(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	config := filepath.Join(home, ".omp", "agent", "config.yml")
	top := filepath.Join(home, "code", "repo")
	deeper := filepath.Join(top, "sub")
	loose := filepath.Join(home, "notes", "today")
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	for _, d := range []string{filepath.Join(top, ".git"), deeper, loose} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	agent := filepath.Join(home, ".agent", "skills")
	user := "In every folder: skills in oh-my-pi’s agent folder and " + agent + "."
	upTo := " here and above it, up to the repository’s root; .codex/skills here only."
	for _, c := range []struct {
		name, folder  string
		off           []string // the skills.enable* settings set false
		moved         string   // PI_CODING_AGENT_DIR
		user, project string
	}{
		{"all on", deeper, nil, "", user, "In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills" + upTo},
		{"enablePiProject off", deeper, []string{"enablePiProject"}, "", user, "In this folder: Claude’s .claude/skills and .agent/skills" + upTo},
		{"enablePiUser off", deeper, []string{"enablePiUser"}, "", "In every folder: skills in " + agent + ".",
			"In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills" + upTo},
		{"enableClaudeProject off", deeper, []string{"enableClaudeProject"}, "", user, "In this folder: .omp/skills and .agent/skills" + upTo},
		{"enableAgentsProject off", deeper, []string{"enableAgentsProject"}, "", user, "In this folder: .omp/skills and Claude’s .claude/skills" + upTo},
		{"enableAgentsUser off", deeper, []string{"enableAgentsUser"}, "", "In every folder: skills in oh-my-pi’s agent folder.",
			"In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills" + upTo},
		{"every walk off", deeper, []string{"enablePiProject", "enableClaudeProject", "enableAgentsProject"}, "", user,
			"In this folder only: .codex/skills."},
		{"a moved agent folder", deeper, nil, filepath.Join(home, "elsewhere"),
			"In every folder: skills in " + filepath.Join(home, "elsewhere", "skills") + " and " + agent + ".",
			"In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills" + upTo},
		{"outside git", loose, nil, "", user, "In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills here and above it, up to " +
			filepath.Join(home, "notes") + "; .codex/skills here only."},
		{"outside your home folder", outside, nil, "", user,
			"In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills here and above it; .codex/skills here only."},
		{"at the repository's root", top, nil, "", user,
			"In this folder only: .omp/skills, Claude’s .claude/skills, .agent/skills and .codex/skills."},
		{"right below your home folder", filepath.Join(home, "notes"), nil, "", user,
			"In this folder only: .omp/skills, Claude’s .claude/skills, .agent/skills and .codex/skills."},
		{"your home folder", home, nil, "", user, "None in your home folder: the skills there are yours."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("PI_CODING_AGENT_DIR", c.moved)
			yml := filepath.Join(home, ".omp", "agent", "config.yml")
			if c.moved != "" {
				yml = filepath.Join(c.moved, "config.yml")
			}
			lines := []string{"skills:"}
			for _, key := range c.off {
				lines = append(lines, "  "+key+": false")
			}
			testcheck.Write(t, yml, strings.Join(lines, "\n")+"\n")
			defer os.Remove(yml) //nolint:errcheck // the next case writes its own
			cfg, err := readConfig(c.folder)
			testcheck.NoErr(t, err)
			got := about(c.folder, cfg)
			if got["user"] != c.user || got["project"] != c.project {
				t.Errorf("about:\n%q\n%q\nwant\n%q\n%q", got["user"], got["project"], c.user, c.project)
			}
			testcheck.NamesRoots(t, got, checked(places(c.folder, cfg)))
			if l, _ := (OMP{}).List(context.Background(), c.folder); !maps.Equal(l.About, got) {
				t.Errorf("List's about %q", l.About)
			}
		})
	}
	// Every switch of yours off: no line for a group omp reads none of.
	testcheck.Write(t, config, "skills:\n  enablePiUser: false\n  enableAgentsUser: false\n")
	cfg, err := readConfig(deeper)
	testcheck.NoErr(t, err)
	if got := about(deeper, cfg); got["user"] != "" {
		t.Errorf("yours with both off: %q", got["user"])
	}
}

// A project's linked .codex and .omp/skills aren't listed (ADR 0052), but
// omp reads them, so the line still names them.
func TestAboutNamesALinkedRoot(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	folder, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".codex"))
	testcheck.Link(t, t.TempDir(), filepath.Join(folder, ".omp", "skills"))
	cfg, err := readConfig(folder)
	testcheck.NoErr(t, err)
	for _, r := range roots(folder, cfg) {
		if strings.HasPrefix(r.path, folder+string(filepath.Separator)) && (r.words == ".codex/skills" || r.words == ".omp/skills") {
			t.Errorf("a linked root listed: %s", r.path)
		}
	}
	got := about(folder, cfg)
	if want := "In this folder: .omp/skills, Claude’s .claude/skills and .agent/skills here and above it; .codex/skills here only."; got["project"] != want {
		t.Errorf("project %q", got["project"])
	}
	testcheck.NamesRoots(t, got, checked(places(folder, cfg)))
}
