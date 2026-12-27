package skills

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

type fakeReader struct {
	list   model.Skills
	listed int // List's calls
	calls  *[]string
	name   string
	// refused are the paths Refuse, and a linker's CanLink, refuse.
	refused []string
}

var _ Refuser = (*fakeReader)(nil)

func (f *fakeReader) List(context.Context, string) (model.Skills, error) {
	f.listed++
	return model.Skills{Skills: slices.Clone(f.list.Skills), Plugins: slices.Clone(f.list.Plugins), About: maps.Clone(f.list.About)}, nil
}
func (f *fakeReader) SetSkillOn(_ context.Context, _, source, name string, on bool) error {
	*f.calls = append(*f.calls, fmt.Sprintf("%s skill %s %s %v", f.name, source, name, on))
	return nil
}
func (f *fakeReader) Own(string) (project, yours []string) {
	return []string{filepath.Join(testcheck.Abs("/r"), "."+f.name, "skills")}, nil
}
func (f *fakeReader) Refuse(_, path string) error {
	if slices.Contains(f.refused, path) {
		return fmt.Errorf("%s refuses %s", f.name, path)
	}
	return nil
}

type fakeClaude struct {
	fakeReader
	shared []model.Skill
}

func (f *fakeClaude) Shared(context.Context, string) []model.Skill { return f.shared }
func (f *fakeClaude) SetBuiltInOn(_ context.Context, _ string, on bool) error {
	*f.calls = append(*f.calls, fmt.Sprintf("builtin %v", on))
	return nil
}
func (f *fakeClaude) CanLink(_ context.Context, folder, path string) error {
	return f.Refuse(folder, path)
}
func (f *fakeClaude) Link(ctx context.Context, folder, path string) error {
	if err := f.CanLink(ctx, folder, path); err != nil {
		return err
	}
	*f.calls = append(*f.calls, "link "+path)
	return nil
}

// Two agents: Codex reads /r/.agents/skills/a and /r/.agents/skills/b;
// Claude has b through its link /r/.claude/skills/b. A shared skill that
// is a file is no folder for the Trash.
func fakes() (*Service, *[]string) {
	svc, _, calls := fakesWithCodex()
	return svc, calls
}

func fakesWithCodex() (*Service, *fakeReader, *[]string) {
	calls := &[]string{}
	codex := &fakeReader{name: "codex", calls: calls,
		list: model.Skills{Skills: []model.Skill{{Name: "mine", Source: "user"},
			{Name: "a", Source: "shared", Path: testcheck.Abs("/r/.agents/skills/a"), State: "off"},
			{Name: "b", Source: "shared", Path: testcheck.Abs("/r/.agents/skills/b"), State: "on"}}}}
	claude := &fakeClaude{name: "claude", calls: calls,
		list: model.Skills{Skills: []model.Skill{{Name: "b", Source: "project", Path: testcheck.Abs("/r/.claude/skills/b"), Linked: "../../.agents/skills/b"},
			{Name: "own", Source: "project", Path: testcheck.Abs("/r/.claude/skills/own")}}},
		shared: []model.Skill{{Name: "b", Source: "shared", Path: testcheck.Abs("/r/.agents/skills/b"), State: "on", Agents: []model.SkillAgent{{Via: testcheck.Abs("/r/.claude/skills/b")}}}}}
	trash := func(_ context.Context, project, yours []string, path string) error {
		*calls = append(*calls, fmt.Sprintf("trash %s in %v %v", path, project, yours))
		return nil
	}
	canTrash := func(_, _ []string, path string) error {
		if strings.HasSuffix(path, ".md") {
			return fmt.Errorf("%s isn't a skill's folder", path)
		}
		return nil
	}
	return New([]string{"claude", "codex"}, map[string]Reader{"claude": claude, "codex": codex}, canTrash, trash), codex, calls
}

func show(skills []model.Skill) []string {
	var out []string
	for _, s := range skills {
		var line strings.Builder
		line.WriteString(s.Source + " " + s.Name)
		for _, a := range s.Agents {
			line.WriteString(" " + a.Agent + ":" + a.State)
			if a.Via != "" {
				line.WriteString("@" + a.Via)
			}
		}
		out = append(out, line.String())
	}
	return out
}

// An agent's list has its own skills, then every shared skill with the
// agents that load it; its own link to a shared one shows as that one.
func TestListMergesShared(t *testing.T) {
	svc, codex, _ := fakesWithCodex()
	ctx := context.Background()
	got, err := svc.List(ctx, "claude", testcheck.Abs("/r"))
	if err != nil {
		t.Fatal(err)
	}
	via := testcheck.Abs("/r/.claude/skills/b")
	want := []string{"project own", "shared a codex:off", "shared b claude:on@" + via + " codex:on"}
	if !reflect.DeepEqual(show(got.Skills), want) {
		t.Errorf("claude's:\n%q\nwant\n%q", show(got.Skills), want)
	}
	codex.listed = 0
	got, _ = svc.List(ctx, "codex", testcheck.Abs("/r"))
	if want := []string{"user mine", "shared a codex:off", "shared b claude:on@" + via + " codex:on"}; !reflect.DeepEqual(show(got.Skills), want) {
		t.Errorf("codex's: %q", show(got.Skills))
	}
	if codex.listed != 1 {
		t.Errorf("codex's skills read %d times for its list, want once", codex.listed)
	}
	if got, err := svc.List(ctx, "gemini", testcheck.Abs("/r")); err != nil || got.NoSkills == "" {
		t.Errorf("an agent without a reader: %+v %v", got, err)
	}
	if _, err := svc.List(ctx, "claude", "rel"); err == nil {
		t.Error("a relative folder: not refused")
	}
}

// Agents name one shared skill differently. The row on each agent's page has
// that agent's words, so its switch sends the name it knows; an agent that
// doesn't list the skill sees the first one's.
func TestASharedRowHasThePagesAgentsWords(t *testing.T) {
	calls := &[]string{}
	reader := func(agent, skill string, tokens int) *fakeReader {
		return &fakeReader{name: agent, calls: calls, list: model.Skills{Skills: []model.Skill{
			{Name: skill, Description: skill + " for a recipe", Tokens: tokens, Source: "shared", Path: testcheck.Abs("/r/.agents/skills/page-proof"), State: "on"}}}}
	}
	claude := &fakeClaude{name: "claude", calls: calls}
	for i, link := range []string{"proof-link", "second-link"} {
		claude.shared = append(claude.shared, model.Skill{Name: link, Description: link + " for a recipe", Tokens: 5 + i, Source: "shared",
			Path: testcheck.Abs("/r/.agents/skills/page-proof"), State: "on", Agents: []model.SkillAgent{{Via: testcheck.Abs("/r/.claude/skills/") + link}}})
	}
	none := func([]string, []string, string) error { return nil }
	svc := New([]string{"codex", "claude", "ante", "pi"}, map[string]Reader{
		"codex": reader("codex", "Page Proof", 7), "claude": claude, "ante": reader("ante", "page-proof", 9), "pi": &fakeReader{name: "pi", calls: calls},
	}, none, nil)
	for _, tc := range []struct {
		agent, name string
		tokens      int
	}{{"codex", "Page Proof", 7}, {"claude", "proof-link", 5}, {"ante", "page-proof", 9}, {"pi", "Page Proof", 7}} {
		l, err := svc.List(t.Context(), tc.agent, testcheck.Abs("/r"))
		testcheck.NoErr(t, err)
		if len(l.Skills) != 1 {
			t.Fatalf("%s's page has %q", tc.agent, show(l.Skills))
		}
		row := l.Skills[0]
		if row.Name != tc.name || row.Description != tc.name+" for a recipe" || row.Tokens != tc.tokens {
			t.Errorf("%s's row is %q, %q, %d tokens; want %q, %d", tc.agent, row.Name, row.Description, row.Tokens, tc.name, tc.tokens)
		}
		var agents []string
		for _, a := range row.Agents {
			agents = append(agents, a.Agent)
		}
		if want := []string{"codex", "claude", "claude", "ante"}; !slices.Equal(agents, want) {
			t.Errorf("on %s's page %q load it, want %q", tc.agent, agents, want)
		}
	}
}

// A skill that one agent can't use stays on the row with that agent's reason,
// and other pages have it only while some agent uses it. The row's own problem is
// that of the page's agent.
func TestASkillThatAnAgentCantUse(t *testing.T) {
	home := t.TempDir()
	testcheck.Home(t, home)
	calls := &[]string{}
	shared := func(name, state, problem string) model.Skill {
		return model.Skill{Name: name, Source: "shared", Path: testcheck.Abs("/r/.agents/skills/") + name, State: state, Problem: problem}
	}
	const noEnd = "Not used: its front matter has no closing ---."
	first := "Not used here: " + home + "/bakery/.agents/skills/tidy comes first."
	codex := &fakeReader{name: "codex", calls: calls, list: model.Skills{Skills: []model.Skill{shared("glaze", "on", "")}}}
	deshi := &fakeReader{name: "deshi", calls: calls, list: model.Skills{Skills: []model.Skill{
		shared("glaze", model.SkillUnusable, noEnd), shared("crumb", model.SkillUnusable, noEnd),
		{Name: "tidy", Source: "user", Path: testcheck.Abs("/r/.claude/skills/tidy"), State: model.SkillUnusable, Problem: first}}}}
	svc := New([]string{"codex", "deshi", "pi"}, map[string]Reader{"codex": codex, "deshi": deshi, "pi": &fakeReader{name: "pi", calls: calls}},
		func([]string, []string, string) error { return nil }, func(context.Context, []string, []string, string) error { return nil })
	for _, tc := range []struct {
		agent string
		want  []string
	}{
		{"deshi", []string{"user tidy |Not used here: ~/bakery/.agents/skills/tidy comes first.", "shared crumb deshi:unusable |" + noEnd, "shared glaze codex:on deshi:unusable |" + noEnd}},
		{"codex", []string{"shared glaze codex:on deshi:unusable |"}},
		{"pi", []string{"shared glaze codex:on deshi:unusable |"}},
	} {
		l, err := svc.List(t.Context(), tc.agent, testcheck.Abs("/r"))
		testcheck.NoErr(t, err)
		got := show(l.Skills)
		for i, sk := range l.Skills {
			got[i] += " |" + sk.Problem
			for _, a := range sk.Agents {
				if want := map[string]string{"deshi": noEnd}[a.Agent]; a.Problem != want {
					t.Errorf("on %s's page %s says of %s %q, want %q", tc.agent, a.Agent, sk.Name, a.Problem, want)
				}
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s's page has\n%q\nwant\n%q", tc.agent, got, tc.want)
		}
	}
	crumb := testcheck.Abs("/r/.agents/skills/crumb")
	if err := svc.Link(t.Context(), "codex", testcheck.Abs("/r"), crumb); err == nil {
		t.Error("codex was given a skill that its page doesn't show")
	}
	testcheck.NoErr(t, svc.Trash(t.Context(), "deshi", testcheck.Abs("/r"), crumb)) // it is that page's to delete
}

// A project's .agents/skills that is a link may lead anywhere, so what is there
// isn't deleted, unless another agent has it from its own place, which is yours.
func TestNothingIsDeletedThroughAProjectsLink(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	yours, repo := filepath.Join(dir, "home", ".agents", "skills"), filepath.Join(dir, "bakery")
	testcheck.Write(t, filepath.Join(yours, "proof", "SKILL.md"), "Weigh it.")
	testcheck.Link(t, yours, filepath.Join(repo, ".agents", "skills"))
	calls := &[]string{}
	reader := func(name string, sk model.Skill) *fakeReader {
		sk.Name, sk.Source, sk.State = "proof", "shared", "on"
		return &fakeReader{name: name, calls: calls, list: model.Skills{Skills: []model.Skill{sk}}}
	}
	through := reader("deshi", model.Skill{Path: filepath.Join(repo, ".agents", "skills", "proof")})
	direct := reader("codex", model.Skill{Path: filepath.Join(yours, "proof"), Everywhere: true})
	for _, tc := range []struct {
		name    string
		readers map[string]Reader
		order   []string
		kept    bool
	}{
		{"through the link alone", map[string]Reader{"deshi": through}, []string{"deshi"}, true},
		{"and from its place", map[string]Reader{"deshi": through, "codex": direct}, []string{"deshi", "codex"}, false},
		{"from its place first", map[string]Reader{"deshi": through, "codex": direct}, []string{"codex", "deshi"}, false},
	} {
		*calls = nil
		svc := New(tc.order, tc.readers, func([]string, []string, string) error { return nil }, func(_ context.Context, project, yours []string, _ string) error {
			*calls = append(*calls, fmt.Sprint(project, yours))
			return nil
		})
		l, err := svc.List(t.Context(), "deshi", repo)
		testcheck.NoErr(t, err)
		if len(l.Skills) != 1 || l.Skills[0].NoTrash != tc.kept || (l.Skills[0].TrashWhy != "") != tc.kept {
			t.Errorf("%s: %+v", tc.name, l.Skills)
		}
		err = svc.Trash(t.Context(), "deshi", repo, filepath.Join(yours, "proof"))
		if want := fmt.Sprint([]string(nil), []string{yours}); (err != nil) != tc.kept || !tc.kept && !slices.Equal(*calls, []string{want}) || tc.kept && len(*calls) > 0 {
			t.Errorf("%s: %v, moved %q", tc.name, err, *calls)
		}
	}
}

type fakePlugins struct{ fakeReader }

func (f *fakePlugins) ListFiles(ctx context.Context, folder string) (model.Skills, error) {
	l, err := f.List(ctx, folder)
	l.Plugins = nil
	return l, err
}
func (*fakePlugins) SetPluginOn(context.Context, string, string, bool) error { return nil }
func (*fakePlugins) Uninstall(context.Context, string, string) error         { return nil }
func (*fakePlugins) PluginScope(string, model.Plugin) string                 { return "user" }

// What an agent has comes from its reader, with nothing installed too.
func TestListSaysWhatTheAgentHas(t *testing.T) {
	svc, calls := fakes()
	svc.readers["omp"] = &fakePlugins{fakeReader{name: "omp", calls: calls}}
	for agent, want := range map[string][2]bool{"claude": {true, false}, "codex": {false, false}, "omp": {false, true}} {
		got, err := svc.List(context.Background(), agent, testcheck.Abs("/r"))
		if err != nil {
			t.Fatal(err)
		}
		if [2]bool{got.HasBuiltIn, got.HasPlugins} != want {
			t.Errorf("%s: built in %v, plugins %v, want %v", agent, got.HasBuiltIn, got.HasPlugins, want)
		}
	}
}

// From files alone, an agent with plugins says they're still to come; one
// with none is whole.
func TestListFiles(t *testing.T) {
	svc, calls := fakes()
	svc.readers["omp"] = &fakePlugins{fakeReader{name: "omp", calls: calls, list: model.Skills{
		Skills: []model.Skill{{Name: "knead", Source: "user"}}, Plugins: []model.Plugin{{ID: "oven"}}}}}
	ctx := context.Background()
	got, err := svc.ListFiles(ctx, "omp", testcheck.Abs("/r"))
	testcheck.NoErr(t, err)
	if len(got.Skills) == 0 || got.Skills[0].Name != "knead" || len(got.Plugins) != 0 || !got.HasPlugins || !got.PluginsPending {
		t.Errorf("omp's from files: %+v", got)
	}
	if got, err := svc.List(ctx, "omp", testcheck.Abs("/r")); err != nil || len(got.Plugins) != 1 || got.PluginsPending {
		t.Errorf("omp's whole: %+v, %v", got, err)
	}
	if got, err := svc.ListFiles(ctx, "codex", testcheck.Abs("/r")); err != nil || got.HasPlugins || got.PluginsPending {
		t.Errorf("codex's from files: %+v, %v", got, err)
	}
}

// The line under each group is the reader's, your home folder written
// as ~ as the app shows a path; a folder only named like it stays.
func TestListSaysWhereTheReaderReads(t *testing.T) {
	home := t.TempDir()
	testcheck.Home(t, home)
	svc, calls := fakes()
	svc.readers["omp"] = &fakeReader{name: "omp", calls: calls, list: model.Skills{About: map[string]string{
		"user":    "In every folder: skills in " + home + "/elsewhere/skills and " + home + "x/skills.",
		"project": "In this folder: .omp/skills.",
	}}}
	got, err := svc.List(context.Background(), "omp", testcheck.Abs("/r"))
	testcheck.NoErr(t, err)
	want := map[string]string{
		"user":    "In every folder: skills in ~/elsewhere/skills and " + home + "x/skills.",
		"project": "In this folder: .omp/skills.",
	}
	if !maps.Equal(got.About, want) {
		t.Errorf("about %q, want %q", got.About, want)
	}
}

// A switch goes to the agent's reader by source; a plugin's and an
// unknown source are refused; built in only for an agent that has them.
func TestSetSkillOnGoesBySource(t *testing.T) {
	svc, calls := fakes()
	ctx := context.Background()
	for _, c := range [][2]string{{"claude", "user"}, {"claude", "project"}, {"codex", "shared"}, {"claude", "builtin"}} {
		if err := svc.SetSkillOn(ctx, c[0], testcheck.Abs("/f"), c[1], "x", false); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][2]string{{"claude", "plugin"}, {"claude", "other"}, {"codex", "builtin"}} {
		if err := svc.SetSkillOn(ctx, c[0], testcheck.Abs("/f"), c[1], "x", false); err == nil {
			t.Errorf("%v: not refused", c)
		}
	}
	if err := svc.SetSkillOn(ctx, "claude", "f/../g", "user", "x", false); err == nil {
		t.Error("a relative folder: not refused")
	}
	if want := []string{"claude skill user x false", "claude skill project x false", "codex skill shared x false", "builtin false"}; !reflect.DeepEqual(*calls, want) {
		t.Errorf("calls = %q", *calls)
	}
}

// A switch lists nothing in the service: Claude's List starts claude for
// its plugins, which its switch never needs, and each other reader
// refuses by the list it reads for the switch (model.Skills.Switch).
func TestSetSkillOnListsNothing(t *testing.T) {
	svc, codex, calls := fakesWithCodex()
	claude := svc.readers["claude"].(*fakeClaude)
	ctx := context.Background()
	for _, source := range []string{"user", "project", "shared", "system"} {
		for _, agent := range []string{"claude", "codex"} {
			if err := svc.SetSkillOn(ctx, agent, testcheck.Abs("/f"), source, "x", false); err != nil {
				t.Fatal(err)
			}
		}
	}
	if claude.listed != 0 || codex.listed != 0 {
		t.Errorf("listed: claude %d, codex %d", claude.listed, codex.listed)
	}
	if len(*calls) != 8 {
		t.Errorf("calls = %q", *calls)
	}
}

// An empty agent is no agent: the API names the default before a
// request reaches the service, so it is refused, and List says it knows
// no skills, never another agent's.
func TestAnEmptyAgentIsNone(t *testing.T) {
	svc, calls := fakes()
	ctx := context.Background()
	if err := svc.SetSkillOn(ctx, "", testcheck.Abs("/f"), "user", "x", false); err == nil {
		t.Error("an empty agent: not refused")
	}
	if len(*calls) != 0 {
		t.Errorf("calls = %q", *calls)
	}
	if got, err := svc.List(ctx, "", testcheck.Abs("/f")); err != nil || got.NoSkills == "" {
		t.Errorf("List with an empty agent = %+v, %v", got, err)
	}
}

// Deleting a shared skill takes the links to it too, then its folder;
// an agent's own goes through its reader. Link only for a listed shared
// skill and an agent that links.
func TestTrashAndLink(t *testing.T) {
	svc, calls := fakes()
	ctx := context.Background()
	if err := svc.Trash(ctx, "codex", testcheck.Abs("/r"), testcheck.Abs("/r/.agents/skills/b")); err != nil {
		t.Fatal(err)
	}
	if err := svc.Trash(ctx, "claude", testcheck.Abs("/r"), testcheck.Abs("/r/.claude/skills/own")); err != nil {
		t.Fatal(err)
	}
	if err := svc.Link(ctx, "claude", testcheck.Abs("/r"), testcheck.Abs("/r/.agents/skills/a")); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"claude", testcheck.Abs("/r/.agents/skills/zz")}, {"codex", testcheck.Abs("/r/.agents/skills/a")}} {
		if err := svc.Link(ctx, c[0], testcheck.Abs("/r"), c[1]); err == nil {
			t.Errorf("linked %v", c)
		}
	}
	p := testcheck.Abs
	want := []string{"trash " + p("/r/.claude/skills/b") + " in [" + p("/r/.claude/skills") + "] []",
		"trash " + p("/r/.agents/skills/b") + " in [" + p("/r/.agents/skills") + "] []",
		"trash " + p("/r/.claude/skills/own") + " in [" + p("/r/.claude/skills") + "] []", "link " + p("/r/.agents/skills/a")}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("calls:\n%q\nwant\n%q", *calls, want)
	}
}

// A list says what Delete and Link would refuse, by the checks they
// refuse by: an agent's own skill by its reader's, a shared one by its
// place's and by the reader of each link to it, a link by the agent's
// (an agent Nushi doesn't link for has none). What is refused moves
// nothing, a link to it neither.
func TestListSaysWhatTrashAndLinkRefuse(t *testing.T) {
	svc, codex, calls := fakesWithCodex()
	claude, _ := svc.readers["claude"].(*fakeClaude)
	file := testcheck.Abs("/r/.agents/skills/lone.md")
	codex.list.Skills = append(codex.list.Skills, model.Skill{Name: "lone", Source: "shared", Path: file},
		model.Skill{Name: "c", Source: "shared", Path: testcheck.Abs("/r/.agents/skills/c")})
	codex.refused = []string{""} // mine is nowhere Codex's Trash takes from
	claude.refused = []string{testcheck.Abs("/r/.claude/skills/b"), testcheck.Abs("/r/.agents/skills/c")}
	ctx := context.Background()
	can := func(agent string) []string {
		l, err := svc.List(ctx, agent, testcheck.Abs("/r"))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range l.Skills {
			out = append(out, fmt.Sprintf("%s trash:%v link:%v", s.Name, !s.NoTrash, !s.NoLink))
		}
		return out
	}
	// b's link is refused by Claude's Trash, c's link by its Link.
	shared := []string{"a trash:true", "b trash:false", "c trash:true", "lone trash:false"}
	want := []string{"own trash:true link:true", shared[0] + " link:true", shared[1] + " link:true", shared[2] + " link:false", shared[3] + " link:true"}
	if got := can("claude"); !reflect.DeepEqual(got, want) {
		t.Errorf("claude's:\n%q\nwant\n%q", got, want)
	}
	want = []string{"mine trash:false link:true", shared[0] + " link:false", shared[1] + " link:false", shared[2] + " link:false", shared[3] + " link:false"}
	if got := can("codex"); !reflect.DeepEqual(got, want) {
		t.Errorf("codex's:\n%q\nwant\n%q", got, want)
	}
	for _, p := range []string{testcheck.Abs("/r/.agents/skills/b"), file} {
		if err := svc.Trash(ctx, "codex", testcheck.Abs("/r"), p); err == nil {
			t.Errorf("%s went to the Trash", p)
		}
	}
	if err := svc.Link(ctx, "claude", testcheck.Abs("/r"), testcheck.Abs("/r/.agents/skills/c")); err == nil {
		t.Error("linked what Claude refuses")
	}
	if len(*calls) != 0 {
		t.Errorf("calls = %q", *calls)
	}
}

// A list says why Delete and Link would refuse, your home folder as ~,
// so the app can show it; an agent Nushi doesn't link for has no Link to
// explain.
func TestListSaysWhyTrashAndLinkRefuse(t *testing.T) {
	testcheck.Home(t, testcheck.Abs("/r"))
	svc, codex, _ := fakesWithCodex()
	claude, _ := svc.readers["claude"].(*fakeClaude)
	codex.list.Skills = append(codex.list.Skills, model.Skill{Name: "c", Source: "shared", Path: testcheck.Abs("/r/.agents/skills/c")})
	claude.refused = []string{testcheck.Abs("/r/.claude/skills/b"), testcheck.Abs("/r/.agents/skills/c")}
	why := func(agent string) map[string]string {
		l, err := svc.List(context.Background(), agent, testcheck.Abs("/r"))
		testcheck.NoErr(t, err)
		out := map[string]string{}
		for _, s := range l.Skills {
			out[s.Name] = fmt.Sprintf("trash %q link %q", s.TrashWhy, s.LinkWhy)
		}
		return out
	}
	want := map[string]string{
		"own": `trash "" link ""`, "a": `trash "" link ""`,
		"b": fmt.Sprintf(`trash %q link ""`, "claude refuses "+filepath.FromSlash("~/.claude/skills/b")),
		"c": fmt.Sprintf(`trash "" link %q`, "claude refuses "+filepath.FromSlash("~/.agents/skills/c")),
	}
	if got := why("claude"); !reflect.DeepEqual(got, want) {
		t.Errorf("claude's:\n%q\nwant\n%q", got, want)
	}
	want["mine"], want["c"] = `trash "" link ""`, `trash "" link ""`
	delete(want, "own")
	if got := why("codex"); !reflect.DeepEqual(got, want) {
		t.Errorf("codex's:\n%q\nwant\n%q", got, want)
	}
}
