package knownagents

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/skills"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/shellenv"
	"github.com/afrase/nushi/internal/testcheck"
)

// nushisCalls are a call of Nushi's own tool as each agent that is given
// them sends it, in every shape chats hands its harness: the call with its
// _meta and input, and with its title alone (a later update, an ask for a
// call not seen, a copy saved before the server and tool were kept). %s is
// the tool. An agent given Nushi's tools has its row here.
var nushisCalls = map[string][]struct {
	title string
	meta  string // JSON, "" for none
	input string // JSON, "" for none
	kind  string
}{
	"claude": {
		{title: "mcp__nushi__%s", meta: `{"claudeCode":{"toolName":"mcp__nushi__%s"}}`, input: `{"path":"a.html","name":"web"}`, kind: "other"},
		{title: "mcp__nushi__%s"},
	},
	// opencode's direct calls, where the user's config denies its Code
	// Mode tool; a Code Mode script isn't read (MCPInCode).
	"opencode": {
		{title: "nushi_%s", input: `{"path":"a.html","name":"web"}`, kind: "other"},
		{title: "nushi_%s"},
	},
	"codex": {
		{title: "mcp.nushi.%s", meta: `{"is_mcp_tool_call":true}`, input: `{"server":"nushi","tool":"%s","arguments":{"path":"a.html","name":"web"}}`, kind: "execute"},
		{title: "mcp.nushi.%s", kind: "execute"},
		{title: "mcp.nushi.%s"},
	},
}

// An agent that is given Nushi's tools reads its calls of them: chats knows
// a show call, which must never count as the chat having written the file
// it names (ADR 0068), and a dev server's start, only by the server and
// tool the agent's harness reads (chats.ToolReader). So every agent with
// ClientMCP proves here that it reads them, in each shape, but one that
// calls them from code of its own (MCPInCode), a call that names no file,
// and has no shape of a direct call here, and one in the daemon's process,
// whose calls come as items with both (internal/deshi's TestRowsOfCalls).
func TestAnAgentGivenNushisToolsReadsItsCalls(t *testing.T) {
	for _, a := range All(t.TempDir()) {
		n := a.Agent.Name
		if info := a.Harness.Info(); !info.ClientMCP || info.MCPInCode && len(nushisCalls[n]) == 0 || a.Open != nil {
			continue
		}
		reader, ok := a.Harness.(chats.ToolReader)
		calls := nushisCalls[n]
		if !ok || len(calls) == 0 {
			t.Errorf("%s is given Nushi's tools: it needs a ToolReader (%v) and its calls' shapes in nushisCalls (%d)", n, ok, len(calls))
			continue
		}
		for _, tool := range []string{"show", "preview_start"} {
			for i, c := range calls {
				it := model.Item{Kind: model.ToolCall, Title: sprintf(c.title, tool), ToolKind: c.kind}
				var meta map[string]any
				if c.meta != "" {
					testcheck.NoErr(t, json.Unmarshal([]byte(sprintf(c.meta, tool)), &meta))
				}
				var input json.RawMessage
				if c.input != "" {
					input = json.RawMessage(sprintf(c.input, tool))
				}
				reader.ToolCall(&it, meta, input)
				if it.MCPServer != chats.ToolsServer || it.MCPTool != tool {
					t.Errorf("%s, %s, shape %d: read as %q, %q", n, tool, i, it.MCPServer, it.MCPTool)
				}
			}
		}
	}
}

// The agent's calls about other chats (chats_list, chat_read, ADR 0158;
// chats_archive, chats_delete and chats_update, ADR 0174) are read as Nushi's calls and
// nothing more: no file a read names or writes (which would count as the chat
// having written it, ADR 0068), no edit or delete of a file, and no show or
// dev server start.
func TestAnAgentsReadOfAChatIsNoShowOrWrite(t *testing.T) {
	for _, a := range All(t.TempDir()) {
		reader, ok := a.Harness.(chats.ToolReader)
		if !a.Harness.Info().ClientMCP || !ok {
			continue
		}
		for _, tool := range []string{"chats_list", "chat_read", "chats_archive", "chats_delete", "chats_update"} {
			for i, c := range nushisCalls[a.Agent.Name] {
				it := model.Item{Kind: model.ToolCall, Title: sprintf(c.title, tool), ToolKind: c.kind}
				var meta map[string]any
				if c.meta != "" {
					testcheck.NoErr(t, json.Unmarshal([]byte(sprintf(c.meta, tool)), &meta))
				}
				var input json.RawMessage
				if c.input != "" {
					input = json.RawMessage(strings.Replace(sprintf(c.input, tool), `{"path":"a.html","name":"web"}`, `{"id":"chat-1","before":"item-3"}`, 1))
				}
				reader.ToolCall(&it, meta, input)
				if it.MCPServer != chats.ToolsServer || it.MCPTool != tool || len(it.Paths) > 0 || len(it.Diffs) > 0 ||
					it.ToolKind == "edit" || it.ToolKind == "delete" || it.ServerCommand != "" {
					t.Errorf("%s, %s, shape %d: read as %+v", a.Agent.Name, tool, i, it)
				}
			}
		}
	}
}

// sprintf puts tool in format's %s, if it has one.
func sprintf(format, tool string) string { return strings.ReplaceAll(format, "%s", tool) }

// Each agent is whole: named once, its setup named and titled as its
// harness, with its skills and trust; Claude first.
func TestEveryAgentIsWhole(t *testing.T) {
	all := All(t.TempDir())
	var names []string
	for _, a := range all {
		info, n := a.Harness.Info(), a.Agent.Name
		names = append(names, n)
		if info.Name != n || info.Title != a.Agent.Title || a.Agent.Title == "" || !reflect.DeepEqual(a.Local.Info(), info) {
			t.Errorf("%s: harness %q %q, agent %q", n, info.Name, info.Title, a.Agent.Title)
		}
		if _, starts := a.Harness.(Harness); starts == (a.Open != nil) || (a.Open != nil) != (a.Agent.BuiltIn != nil) {
			t.Errorf("%s has a CLI to start and isn't in the daemon's process, or the other way round (ADR 0173)", n)
		}
		if a.Skills == nil || a.Trust == nil || (info.Resume == "") != (n == "deshi") { // its CLI shows no chat yet
			t.Errorf("%s isn't whole: %+v", n, a)
		}
		if takes := n == "claude" || n == "codex" || n == "deshi" || n == "freehand" || n == "opencode"; info.ClientMCP != takes {
			t.Errorf("%s: ClientMCP %v, want %v (ADR 0043)", n, info.ClientMCP, takes)
		}
		if commands := n == "freehand" || n == "opencode"; info.MCPInCode != commands {
			t.Errorf("%s: MCPInCode %v, want %v (ADR 0068's amendment of 2026-12-08)", n, info.MCPInCode, commands)
		}
		// Only Ante's input takes in the cache's tokens; the rest report
		// theirs without (docs/facts/ante.md, ADR 0136's amendment).
		if holds := n == "ante"; info.CacheInInput != holds {
			t.Errorf("%s: CacheInInput %v, want %v", n, info.CacheInInput, holds)
		}
		// opencode moves by its Local's mover alone: its ACP fork forks in
		// place, so Moves would run a chat moved into another worktree of
		// its repository in the old checkout (docs/facts/opencode.md).
		if moves := n == "ante" || n == "claude" || n == "codex" || n == "deshi" || n == "freehand" || n == "omp" || n == "pi" || n == "pig"; info.Moves != moves {
			t.Errorf("%s: Moves %v, want %v (ADR 0014)", n, info.Moves, moves)
		}
		// Claude's sessions have theirs (its subagents' text comes with
		// the subagents capability); opencode's initialize alone asks for
		// its subagents' updates.
		claudes := n == "claude"
		if (info.InitMeta != nil) != (n == "opencode") || (info.SessionMeta != nil) != claudes || (info.UltracodeMeta != nil) != claudes {
			t.Errorf("%s: _meta %v, %v, %v, only Claude's sessions and opencode's initialize have any", n, info.InitMeta, info.SessionMeta, info.UltracodeMeta)
		}
	}
	if !slices.Equal(names, []string{"claude", "codex", "ante", "omp", "opencode", "pi", "pig", "freehand", "antigravity", "deshi"}) {
		t.Errorf("agents %v", names)
	}
}

// capabilities are the harness interfaces, by name.
var capabilities = map[string]func(chats.Harness) bool{
	"Forker": has[chats.Forker], "ToolReader": has[chats.ToolReader],
	"DefaultReader": has[chats.DefaultReader], "Transcript": has[chats.Transcript], "NoticeReader": has[chats.NoticeReader],
	"Subagents": has[chats.Subagents], "SubagentOutput": has[chats.SubagentOutput], "SubagentMessages": has[chats.SubagentMessages], "ChildSessions": has[chats.ChildSessions], "BackgroundTasks": has[chats.BackgroundTasks], "ReadOnly": has[chats.ReadOnly],
	"AskTitler": has[chats.AskTitler], "OutputReader": has[chats.OutputReader], "ContextAsker": has[chats.ContextAsker], "TaskStopper": has[chats.TaskStopper], "TakeBacker": has[chats.TakeBacker], "GoneReader": has[chats.GoneReader], "TurnTeller": has[chats.TurnTeller],
	"OpenFinder": has[chats.OpenFinder], "ForkFinder": has[chats.ForkFinder], "HistoryChecker": has[chats.HistoryChecker], "MessageDater": has[chats.MessageDater], "SentReader": has[chats.SentReader],
	"TitleMaker": has[chats.TitleMaker], "TerminalCommands": has[chats.TerminalCommands], "WorktreeFinder": has[chats.WorktreeFinder],
	"SessionSearcher": has[chats.SessionSearcher], "CommandHider": has[chats.CommandHider], "WorkflowReader": has[chats.WorkflowReader],
	"UsageReader": has[chats.UsageReader], "WorkReader": has[chats.WorkReader], "SessionMover": has[chats.SessionMover],
	"NoAsk": has[chats.NoAsk], "CompactionReader": has[chats.CompactionReader],
}

// Every capability chats declares is in capabilities, so a harness can't
// gain one unchecked.
func TestCapabilitiesAreChats(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "../features/chats/harness.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		for _, spec := range d.(*ast.GenDecl).Specs {
			if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name != "Harness" && capabilities[ts.Name.Name] == nil {
				t.Errorf("chats.%s isn't in capabilities", ts.Name.Name)
			}
		}
	}
}

func has[T any](h chats.Harness) bool { _, ok := h.(T); return ok }

// listed is what h can do, sorted.
func listed(h chats.Harness) []string {
	out := []string{}
	for name, can := range capabilities {
		if can(h) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Each harness has what capabilities.go says and nothing more (which the
// compiler can't check), and what reads this Mac is only in Local: the e2e
// tests run Harness, so they can never read the user's files.
func TestEachHarnessHasWhatItHasAndNoMore(t *testing.T) {
	want := map[string]struct{ harness, local []string }{
		"claude": {[]string{"BackgroundTasks", "CompactionReader", "ContextAsker", "DefaultReader", "Forker", "GoneReader", "NoAsk", "NoticeReader", "ReadOnly", "SentReader", "SubagentMessages", "SubagentOutput", "Subagents", "TakeBacker", "TaskStopper", "TerminalCommands", "TitleMaker", "ToolReader", "Transcript", "UsageReader", "WorkReader"},
			[]string{"ForkFinder", "HistoryChecker", "OpenFinder", "SessionSearcher", "WorkflowReader", "WorktreeFinder"}},
		"codex":       {[]string{"Forker", "GoneReader", "ReadOnly", "ToolReader", "TurnTeller"}, []string{"ForkFinder", "OpenFinder", "SessionSearcher"}},
		"ante":        {[]string{"ContextAsker", "Forker", "Subagents", "ToolReader", "UsageReader"}, []string{"MessageDater", "OpenFinder"}},
		"omp":         {[]string{"ToolReader"}, []string{"ForkFinder", "OpenFinder", "SessionMover"}},
		"opencode":    {[]string{"ChildSessions", "CommandHider", "GoneReader", "SubagentOutput", "ToolReader"}, []string{"SessionMover"}},
		"pi":          {[]string{"ContextAsker", "Forker", "GoneReader"}, nil},
		"pig":         {[]string{"ContextAsker", "Forker", "GoneReader"}, nil},
		"freehand":    {[]string{"GoneReader", "NoticeReader"}, nil},
		"antigravity": {[]string{"AskTitler", "GoneReader", "OutputReader", "ToolReader"}, nil},
		"deshi":       {[]string{"Forker", "GoneReader", "TaskStopper"}, nil},
	}
	for _, a := range All("") {
		w := want[a.Agent.Name]
		if got := listed(a.Harness); !slices.Equal(got, w.harness) {
			t.Errorf("%s has %v, want %v", a.Agent.Name, got, w.harness)
		}
		local := slices.Sorted(slices.Values(append(slices.Clone(w.harness), w.local...)))
		if got := listed(a.Local); !slices.Equal(got, local) {
			t.Errorf("%s's Local has %v, want %v", a.Agent.Name, got, local)
		}
	}
}

// mcpShapes are what each agent's MCP config has, which the app offers by.
var mcpShapes = map[string]model.MCPShape{
	"claude": {Scopes: []string{"user", "project", "local"}, Switch: true, UserSwitch: model.SwitchProject, Approval: true, SSE: true,
		Checked: []string{"plugin", "claudeai"}},
	"ante":     {Scopes: []string{"user", "project"}},
	"pig":      {Scopes: []string{"user", "project"}, Switch: true, UserSwitch: model.SwitchEverywhere, ProjectShared: true},
	"freehand": {Scopes: []string{"user"}, NoSignIn: true},
	"codex":    {Scopes: []string{"user", "project"}, Switch: true, UserSwitch: model.SwitchEverywhere, ProjectShared: true},
	"deshi":    {Scopes: []string{"user", "project"}, Switch: true, UserSwitch: model.SwitchEverywhere},
}

// What the app goes by instead of an agent's name is each agent's own:
// Claude's built-in skills, plugins and links, and each agent's MCP
// config's shape.
func TestWhatTheAppShowsIsOneAgentsAlone(t *testing.T) {
	for _, a := range All("") {
		claudes := a.Agent.Name == "claude"
		_, builtIn := a.Skills.(skills.BuiltIn)
		_, plugins := a.Skills.(skills.Plugins)
		_, linker := a.Skills.(skills.Linker)
		if builtIn != claudes || plugins != claudes || linker != claudes {
			t.Errorf("%s: built in %v, plugins %v, links %v", a.Agent.Name, builtIn, plugins, linker)
		}
		if _, ok := mcpShapes[a.Agent.Name]; ok != (a.MCP != nil) {
			t.Errorf("%s: MCP servers shown %v, want %v", a.Agent.Name, a.MCP != nil, ok)
		}
		if a.MCP != nil {
			if got, want := a.MCP(nil).Shape(), mcpShapes[a.Agent.Name]; !reflect.DeepEqual(got, want) {
				t.Errorf("%s: MCP shape %+v, want %+v", a.Agent.Name, got, want)
			}
		}
	}
}

// Claude and Codex run through Nushi's Go agents (ADR 0066, 0142): a
// start needs only their CLI on PATH, no Node and nothing set up; Claude
// pins no version, while Codex keeps the ones it was run with.
func TestClaudeAndCodexNeedOnlyTheirCLIs(t *testing.T) {
	bin := t.TempDir()
	exe := func(name string) string { return filepath.Join(bin, name) }
	if runtime.GOOS == "windows" { // a program on PATH has its extension there; it is found, never run
		exe = func(name string) string { return filepath.Join(bin, name+".exe") }
	}
	for _, p := range []string{"claude", "codex"} {
		testcheck.Write(t, exe(p), "#!/bin/sh\n")
		testcheck.NoErr(t, os.Chmod(exe(p), 0o700))
	}
	t.Setenv("PATH", bin)
	var found []agents.Agent
	for _, a := range All("") {
		found = append(found, a.Agent)
	}
	if c := found[0]; c.Name != "claude" || len(c.Tested) != 0 {
		t.Errorf("Claude: %+v", c)
	}
	svc := agents.New(found, func(context.Context, string, []string, string, ...string) ([]byte, error) { return nil, nil }, shellenv.Off(os.Environ()))
	for _, name := range []string{"claude", "codex"} {
		if r, err := svc.Run(name); err != nil || r.CLI != exe(name) {
			t.Errorf("%s: CLI %q, %v", name, r.CLI, err) // not r: its Env is this machine's, keys and all
		}
	}
}

// PiG's version on the Agents page is its own, read as its bridge reads
// it (`pig version` when --version names only the Pi it ports); plain
// Pi's is its --version, as for the other agents.
func TestPiGReadsItsOwnVersion(t *testing.T) {
	var pig, plain Agent
	for _, a := range All(t.TempDir()) {
		switch a.Agent.Name {
		case "pig":
			pig = a
		case "pi":
			plain = a
		}
	}
	if plain.Agent.Version != nil {
		t.Error("plain Pi has a version reader of its own")
	}
	run := func(_ []string, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "version" {
			return []byte("pig: 0.8.0\nupstream pi: 1.6.0\n"), nil
		}
		return []byte("1.6.0\n"), nil
	}
	if pig.Agent.Version == nil {
		t.Fatal("PiG has no version reader")
	}
	if got := pig.Agent.Version(run); got != "0.8.0" {
		t.Errorf("PiG's version = %q", got)
	}
}
