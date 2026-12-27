package codexskills

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// basic is s inside a TOML basic string, as Codex and Nushi write a path
// there: a Windows path's backslashes escaped.
func basic(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A switch changes only the skill's [[skills.config]] entries in Codex's
// config.toml: comments, order and the rest kept; off adds an entry, on
// takes it away (or sets enabled where the entry has more in it).
func TestSetSkillOnKeepsTheRest(t *testing.T) {
	codexHome, _, top, deeper := setup(t)
	skill(t, filepath.Join(top, ".agents", "skills"), "release", "")
	skill(t, filepath.Join(top, ".agents", "skills"), "other", "")
	file := filepath.Join(top, ".agents", "skills", "release", "SKILL.md")
	cfg := filepath.Join(codexHome, "config.toml")
	start := "# My Codex\nmodel = \"x\" # the model\n\n[projects.\"/p\"]\ntrust_level = \"trusted\"\n\n# keep other off\n[[skills.config]]\npath = \"" +
		basic(filepath.Join(top, ".agents", "skills", "other", "SKILL.md")) + "\"\nenabled = false\n"
	testcheck.Write(t, cfg, start)
	if err := os.Chmod(cfg, 0o640); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", false); err != nil {
		t.Fatal(err)
	}
	want := start + "\n[[skills.config]]\npath = \"" + basic(file) + "\"\nenabled = false\n"
	if got := read(t, cfg); got != want {
		t.Errorf("off:\n%s\nwant\n%s", got, want)
	}
	if fi, _ := os.Stat(cfg); testcheck.ModeBits && fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode())
	}
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", true); err != nil {
		t.Fatal(err)
	}
	if got := read(t, cfg); got != start+"\n" {
		t.Errorf("on again:\n%q\nwant\n%q", got, start+"\n")
	}

	// An entry with a comment in it keeps it: enabled flips.
	testcheck.Write(t, cfg, "[[skills.config]]\n# why\npath = \""+basic(file)+"\"\nenabled = false # for now\n[x]\ny = 1\n")
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", true); err != nil {
		t.Fatal(err)
	}
	if got := read(t, cfg); got != "[[skills.config]]\n# why\npath = \""+basic(file)+"\"\nenabled = true # for now\n[x]\ny = 1\n" {
		t.Errorf("an entry with a comment:\n%s", got)
	}

	// A name entry keeps it off: on adds a path entry after it.
	testcheck.Write(t, cfg, "[[skills.config]]\nname = \"release\"\nenabled = false\n")
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", true); err != nil {
		t.Fatal(err)
	}
	if l, _ := (Codex{}).List(ctx, deeper); !strings.Contains(listed(l.Skills), "shared release on") {
		t.Errorf("still off by name: %s", read(t, cfg))
	}

	// No config.toml yet: one is made.
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", false); err != nil {
		t.Fatal(err)
	}
	if got := read(t, cfg); got != "[[skills.config]]\npath = \""+basic(file)+"\"\nenabled = false\n" {
		t.Errorf("a new file:\n%s", got)
	}
}

// What Nushi can't edit safely is refused, the file untouched.
func TestSetSkillOnRefusesWhatItCantEdit(t *testing.T) {
	codexHome, _, top, deeper := setup(t)
	skill(t, filepath.Join(top, ".agents", "skills"), "release", "")
	file := filepath.Join(top, ".agents", "skills", "release", "SKILL.md")
	cfg := filepath.Join(codexHome, "config.toml")
	const unsafe = "change it in config.toml"
	for _, c := range []struct {
		text string
		on   bool
		want string
	}{
		{"[skills]\nconfig = [{ name = \"x\", enabled = false }]\n", false, unsafe}, // an inline array: [[skills.config]] can't follow
		{"skills = { config = [] }\n", false, unsafe},
		{"[[skills.config]]\npath = '''\n" + file + "'''\nenabled = false\n", true, unsafe}, // a value Nushi doesn't read
		{"not toml = = \n", true, "Codex's config.toml doesn't read"},                       // the list's why: no switch
	} {
		text := c.text
		testcheck.Write(t, cfg, text)
		err := (Codex{}).SetSkillOn(context.Background(), deeper, "shared", "release", c.on)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v", text, err)
		}
		if got := read(t, cfg); got != text {
			t.Errorf("%q changed:\n%s", text, got)
		}
	}
	if err := (Codex{}).SetSkillOn(context.Background(), deeper, "shared", "nothere", false); err == nil {
		t.Error("a skill Codex doesn't list: not refused")
	}
}

// A config.toml you locked, or a link of yours to nothing, is refused in
// plain words and left as it is; turning on what is on writes nothing,
// not even to a locked file (jsonsettings.EditText).
func TestSetSkillOnLeavesWhatYouLocked(t *testing.T) {
	codexHome, _, top, deeper := setup(t)
	skill(t, filepath.Join(top, ".agents", "skills"), "release", "")
	cfg := filepath.Join(codexHome, "config.toml")
	const text = "# mine\nmodel = \"x\"\n"
	testcheck.Write(t, cfg, text)
	if err := os.Chmod(cfg, 0o444); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", false); err == nil || err.Error() != cfg+" is read-only: Nushi leaves it as it is" {
		t.Errorf("a read-only config.toml: %v", err)
	}
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", true); err != nil {
		t.Errorf("on, as it is already: %v", err)
	}
	if got := read(t, cfg); got != text {
		t.Errorf("the read-only file became:\n%s", got)
	}
	if fi, _ := os.Stat(cfg); fi.Mode().Perm() != 0o444 {
		t.Errorf("mode %v", fi.Mode())
	}

	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(codexHome, "dotfiles", "config.toml"), cfg)
	if err := (Codex{}).SetSkillOn(ctx, deeper, "shared", "release", false); err == nil || err.Error() != cfg+" is a link to a missing file: Nushi leaves it as it is" {
		t.Errorf("a link to nothing: %v", err)
	}
	if fi, err := os.Lstat(cfg); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link to nothing was replaced")
	}
}
