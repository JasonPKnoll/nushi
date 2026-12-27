//go:build unix

package deshiskills

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/features/skills"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/skillfile"
	"github.com/afrase/nushi/internal/testcheck"
)

var (
	_ skills.Reader = Deshi{}
	_ skills.Reader = Deshi{Host: &deshi.Host{}}
)

func TestMain(m *testing.M) {
	fake.KeysInMemory(m)
	testcheck.RunInTempHome(m)
}

// bakery is a home folder and a repository in it, with skills by their files below
// the home folder.
type bakery struct {
	Deshi

	t            *testing.T
	home, folder string
}

func newBakery(t *testing.T) *bakery {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	testcheck.Home(t, home)
	t.Setenv("DESHI_HOME", filepath.Join(home, ".deshi"))
	b := &bakery{Host: &deshi.Host{}, t: t, home: home, folder: filepath.Join(home, "bakery")}
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(b.folder, ".git"), 0o700))
	return b
}

func (b *bakery) write(path, text string) {
	b.t.Helper()
	testcheck.Write(b.t, filepath.Join(b.home, path, "SKILL.md"), text)
}

func (b *bakery) skill(path string, more ...string) {
	b.t.Helper()
	name := filepath.Base(path)
	b.write(path, strings.Join(append([]string{"---", "name: " + name, "description: About " + name + "."}, more...), "\n")+"\n---\nDo it.\n")
}

func (b *bakery) list(folder string) model.Skills {
	b.t.Helper()
	l, err := b.List(b.t.Context(), folder)
	testcheck.NoErr(b.t, err)
	return l
}

// lines are the rows of folder's list, each in one line, with ~ for the home folder.
func (b *bakery) lines(folder string) []string {
	b.t.Helper()
	var out []string
	for _, s := range b.list(folder).Skills {
		line := fmt.Sprintf("%s %s in %s: %s", s.Source, s.Name, s.Path, s.State)
		if s.Everywhere {
			line += ", everywhere"
		}
		if s.Problem != "" {
			line += ". " + s.Problem
		}
		out = append(out, strings.ReplaceAll(line, b.home, "~"))
	}
	return out
}

func (b *bakery) want(folder string, want ...string) {
	b.t.Helper()
	if got := b.lines(folder); !slices.Equal(got, want) {
		b.t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Every place has its group and every state its word. Of two with one name, one
// comes first. A skill that can't be used says why.
func TestList(t *testing.T) {
	b := newBakery(t)
	b.skill("bakery/.agents/skills/proof")
	b.skill("bakery/.claude/skills/label", "disable-model-invocation: true")
	b.skill("bakery/.claude/skills/scale", "user-invocable: false")
	b.write("bakery/.agents/skills/glaze", "---\nname: glaze\nGlaze it.\n")
	b.skill(".agents/skills/proof")
	b.skill(".agents/skills/crumb")
	b.skill(".claude/skills/tidy")
	b.want(b.folder,
		"shared crumb in ~/.agents/skills/crumb: on, everywhere",
		"shared glaze in ~/bakery/.agents/skills/glaze: unusable. Not used: its front matter has no closing ---.",
		"project label in ~/bakery/.claude/skills/label: user-invocable-only",
		"shared proof in ~/bakery/.agents/skills/proof: on",
		"shared proof in ~/.agents/skills/proof: unusable, everywhere. Not used here: ~/bakery/.agents/skills/proof comes first.",
		"project scale in ~/bakery/.claude/skills/scale: model-only",
		"user tidy in ~/.claude/skills/tidy: on")
	l := b.list(b.folder)
	if !l.ReadsShared || l.NoSwitch != "" || l.NoSkills != "" || l.Skills[0].Description != "About crumb." || l.Skills[0].Tokens == 0 {
		t.Errorf("got %+v", l)
	}

	testcheck.NoErr(t, os.Symlink(filepath.Join(b.home, ".agents", "skills", "crumb"), filepath.Join(b.folder, ".claude", "skills", "crust")))
	i := slices.IndexFunc(b.list(b.folder).Skills, func(s model.Skill) bool { return s.Linked != "" })
	if i < 0 || b.list(b.folder).Skills[i].Name != "crumb" {
		t.Errorf("a linked folder doesn't say so: %q", b.lines(b.folder))
	}
}

// Text from a file can't reorder or hide what is around it on the page.
func TestAHostileSkill(t *testing.T) {
	b := newBakery(t)
	b.write("bakery/.agents/skills/proof", "---\nname: \"proof\u202e\"\ndescription: \"Checks\u200b a \\e[31mpage.\"\n---\nDo it.\n")
	s := b.list(b.folder).Skills
	if len(s) != 1 || s[0].Name != "proof" || s[0].Description != "Checks a [31mpage." {
		t.Fatalf("got %+v", s)
	}
	testcheck.NoErr(t, b.SetSkillOn(t.Context(), b.folder, "shared", s[0].Name, false))
	if got := b.list(b.folder).Skills[0].State; got != "off" {
		t.Errorf("turned off by the name on the page, it is %s", got)
	}
}

// A switch is by name, everywhere. One that can't be used has none.
func TestSetSkillOn(t *testing.T) {
	b := newBakery(t)
	b.skill("bakery/.agents/skills/proof")
	b.skill(".agents/skills/proof")
	b.skill(".claude/skills/proof")
	b.write("bakery/.agents/skills/glaze", "---\nname: glaze\n")
	set := func(source, name string, on bool) error { return b.SetSkillOn(t.Context(), b.folder, source, name, on) }
	testcheck.NoErr(t, set("shared", "proof", false))
	if got := b.list(b.folder).Skills[1]; got.State != "off" {
		t.Errorf("got %+v", got)
	}
	b.want(b.home, "shared proof in ~/.agents/skills/proof: off, everywhere",
		"user proof in ~/.claude/skills/proof: unusable. Not used here: ~/.agents/skills/proof comes first.")
	testcheck.NoErr(t, set("shared", "proof", true))
	if got := b.list(b.folder).Skills[1]; got.State != "on" {
		t.Errorf("got %+v", got)
	}
	for _, c := range []struct{ source, name, want string }{
		{"user", "proof", "Not used here: " + b.folder + "/.agents/skills/proof comes first."},
		{"shared", "glaze", "Not used: its front matter has no closing ---."},
		{"project", "scone", "Deshi has no skill scone here any more"},
	} {
		if err := set(c.source, c.name, false); err == nil || err.Error() != c.want {
			t.Errorf("%s %s: %v", c.source, c.name, err)
		}
	}

	switches := filepath.Join(b.home, ".deshi", "skills.json")
	testcheck.Write(t, switches, "{")
	l := b.list(b.folder)
	if !strings.Contains(l.NoSwitch, switches) || l.Skills[0].State != model.SkillUnusable {
		t.Errorf("with switches that can't be read: %q, %+v", l.NoSwitch, l.Skills)
	}
	if err := set("shared", "proof", false); err == nil {
		t.Error("they were changed")
	}
}

// A skill says how little chats hear of it when the list for the model is full.
func TestAFullList(t *testing.T) {
	b := newBakery(t)
	for i := range 700 {
		b.skill(fmt.Sprintf(".agents/skills/a-rather-long-name-for-a-skill-%03d", i))
	}
	counts := map[string]int{}
	for _, s := range b.list(b.folder).Skills {
		if s.State != "on" {
			t.Fatalf("got %+v", s)
		}
		counts[strings.ReplaceAll(s.Problem, s.Name, "NAME")]++
	}
	if len(counts) != 2 || counts["The list is full: chats get only its name."] == 0 || counts["The list is full: chats aren’t told of it. /NAME works."] == 0 {
		t.Errorf("got %v", counts)
	}
}

// Deshi's own reader and the one for the other agents give a skill the same name
// and description, where both can read the file.
func TestDeshiReadsASkillAsTheOthersDo(t *testing.T) {
	b := newBakery(t)
	files := map[string]string{
		"plain":  "---\nname: plain\ndescription: Checks a page.\n---\nDo it.\n",
		"quoted": "---\nname: 'quoted'\ndescription: \"Checks \\\"a page\\\": all of it.\"\n---\nDo it.\n",
		"single": "---\nname: single\ndescription: 'It''s for a page.'\n---\nDo it.\n",
		"folded": "---\nname: folded\ndescription: >\n  Checks a page\n  and its amounts.\n---\nDo it.\n",
		"more":   "---\nname: more\nlicense: MIT\nmetadata:\n  name: other\n  tags: [rye, oats]\ndescription: Checks a page. # a remark\n---\nDo it.\n",
		"kana":   "---\nname: パン\ndescription: ライむぎのページ。\n---\nDo it.\n",
		"bare":   "# Checks a page\n\nDo it.\n",
	}
	for folder, text := range files {
		b.write("bakery/.agents/skills/"+folder, text)
	}
	got := b.list(b.folder).Skills
	if len(got) != len(files) {
		t.Fatalf("got %q", b.lines(b.folder))
	}
	for _, s := range got {
		folder := filepath.Base(s.Path)
		f := skillfile.Parse([]byte(files[folder]))
		if name := f.Name; s.State != "on" || name != "" && s.Name != name || name == "" && s.Name != folder || s.Description != f.Description {
			t.Errorf("%s: deshi has %s, %q, the others %s, %q", folder, s.Name, s.Description, f.Name, f.Description)
		}
	}
}

// Deshi follows a project's folder of skills that is a link, so its page has them.
// None of them can be deleted there: the link may lead anywhere.
func TestAFolderOfSkillsThatIsALink(t *testing.T) {
	b := newBakery(t)
	b.skill("pantry/proof")
	b.skill("bakery/.agents/skills/label")
	testcheck.Link(t, filepath.Join(b.home, "pantry"), filepath.Join(b.folder, ".claude", "skills"))
	rye := filepath.Join(b.home, "rye")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(rye, ".git"), 0o700))
	testcheck.Link(t, filepath.Join(b.home, "pantry"), filepath.Join(rye, ".agents", "skills"))
	page := skills.New([]string{"deshi"}, map[string]skills.Reader{"deshi": b.Deshi}, skillfile.CanTrash, func(context.Context, []string, []string, string) error {
		t.Error("something was deleted")
		return nil
	})
	for folder, want := range map[string]map[string]bool{b.folder: {"label": false, "proof": true}, rye: {"proof": true}} {
		l, err := page.List(t.Context(), "deshi", folder)
		testcheck.NoErr(t, err)
		if len(l.Skills) != len(want) {
			t.Errorf("%s: got %+v", folder, l.Skills)
		}
		for _, s := range l.Skills {
			if s.NoTrash != want[s.Name] {
				t.Errorf("%s: %s can't be deleted: %v, %s", folder, s.Name, s.NoTrash, s.TrashWhy)
			}
			if want[s.Name] && page.Trash(t.Context(), "deshi", folder, s.Path) == nil {
				t.Errorf("%s: %s was deleted", folder, s.Name)
			}
		}
	}
}

// The page says where a skill is deleted that it doesn't delete itself: Claude's, and
// the main checkout's in a worktree that has none.
func TestWhereASkillIsDeleted(t *testing.T) {
	b := newBakery(t)
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(b.folder, ".git")))
	testcheck.Git(t, b.folder, "init", "-q")
	testcheck.Git(t, b.folder, "commit", "-q", "--allow-empty", "-m", "Start")
	tree := filepath.Join(b.folder, ".claude", "worktrees", "rye")
	testcheck.Git(t, b.folder, "worktree", "add", "-q", tree)
	b.skill("bakery/.agents/skills/proof")
	b.skill("bakery/.claude/skills/label")
	b.skill(".claude/skills/tidy")
	page := skills.New([]string{"deshi"}, map[string]skills.Reader{"deshi": b.Deshi}, skillfile.CanTrash, nil)
	const claudes = " to the Trash only on Claude's page, as it is in Claude's folder"
	for folder, proof := range map[string]string{b.folder: "", tree: "Nushi doesn't move ~/bakery/.agents/skills/proof to the Trash: it is in the main checkout. Delete it there"} {
		l, err := page.List(t.Context(), "deshi", folder)
		testcheck.NoErr(t, err)
		got := map[string]string{}
		for _, s := range l.Skills {
			got[s.Name] = s.TrashWhy
		}
		if want := map[string]string{"proof": proof, "label": "Nushi moves ~/bakery/.claude/skills/label" + claudes, "tidy": "Nushi moves ~/.claude/skills/tidy" + claudes}; !maps.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", folder, got, want)
		}
	}
}

// Without a folder that can be read, the skills of the user's own are there, and
// they have their switch.
func TestAFolderThatIsGone(t *testing.T) {
	b := newBakery(t)
	b.skill(".claude/skills/tidy")
	gone := filepath.Join(b.home, "gone")
	b.want(gone, "user tidy in ~/.claude/skills/tidy: on")
	if line := b.list(gone).About["project"]; !strings.HasPrefix(line, "Can’t read this folder: ") {
		t.Errorf("the project's line is %q", line)
	}
	testcheck.NoErr(t, b.SetSkillOn(t.Context(), gone, "user", "tidy", false))
	b.want(gone, "user tidy in ~/.claude/skills/tidy: off")
}
