package chats

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A command longer than an item's Input keeps (issue #126): the related
// worktrees' rule reads it whole, up to shellCap, live, from the agent's
// replay and from Nushi's copy.

// manyPaths are n long worktree paths under repo, the last named first in
// git's list, so the cap's records go to those past Input's cut.
func manyPaths(repo string, f *fakeCheckouts, n int) []string {
	paths := make([]string, n)
	for i := n - 1; i >= 0; i-- {
		paths[i], _ = f.addWorktree(repo, longName(i))
	}
	return paths
}

// unlisted are manyPaths' paths before git lists them.
func unlisted(repo string, n int) []string {
	paths := make([]string, n)
	for i := range paths {
		paths[i] = filepath.Join(repo, ".claude", "worktrees", longName(i))
	}
	return paths
}

// longName is the i-th of manyPaths' worktrees' names: long enough that
// 70 of them pass Input's cut whatever the length of the test's temp
// folder, which differs by system and by run (a run on Linux came to
// 9200 bytes, 16 short).
func longName(i int) string {
	return fmt.Sprintf("quarterly-report-export-for-the-northern-warehouse-team-and-the-southern-depot-with-its-returns-ledger-number-%02d", i)
}

// longCommand names every path in one command, longer than rawCap.
func longCommand(t *testing.T, verb string, paths []string) string {
	t.Helper()
	command := "for p in " + strings.Join(paths, " ") + "; do " + verb + " \"$p\"; done"
	if len(command) <= rawCap+1024 {
		t.Fatalf("the command is %d bytes: not past Input's cut", len(command))
	}
	return command
}

// subagentsLongCommand are a subagent's call and its one command naming
// every path.
func subagentsLongCommand(t *testing.T, paths []string) []acp.SessionUpdate {
	t.Helper()
	return []acp.SessionUpdate{
		updateOf(t, `{"sessionUpdate":"tool_call","toolCallId":"a1","title":"Agent","kind":"think","status":"in_progress",
			"_meta":{"claudeCode":{"toolName":"Agent"}},"rawInput":{"subagent_type":"general-purpose","prompt":"go"}}`).Update,
		updateOf(t, `{"sessionUpdate":"tool_call","toolCallId":"s1","title":"step","status":"completed",
			"_meta":{"claudeCode":{"toolName":"Step","parentToolUseId":"a1"}},`+shell(t, longCommand(t, "git -C", paths))+`}`).Update,
	}
}

// wantCapped says the chat's records are the subagents' 64 (the cap
// stays), the last path named, past Input's cut, among them, all call's.
func wantCapped(t *testing.T, got []model.RelatedWorktree, paths []string, call string) {
	t.Helper()
	if len(got) != 64 {
		t.Fatalf("%d records; want the cap's 64", len(got))
	}
	if k, ok := byPath(got)[paths[len(paths)-1]]; !ok || k.CallID != call {
		t.Errorf("the last path named: %+v, %v; want %s's", k, ok, call)
	}
}

// Live: a subagent's command naming 70 long paths names every one.
func TestRelatedALongCommandLive(t *testing.T) {
	repo, f := fakeRepo(t)
	paths := manyPaths(repo, f, 70)
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	for _, u := range subagentsLongCommand(t, paths) {
		feed(c, []acp.SessionNotification{{SessionID: "s1", Update: u}})
	}
	c.mu.Lock()
	steps := relatedSteps(c.items)
	it := c.itemLocked("s1")
	input := it.Input
	c.mu.Unlock()
	if !strings.HasSuffix(input, "\n…") {
		t.Fatalf("Input wasn't cut: %d bytes", len(input))
	}
	i := slices.IndexFunc(steps, func(st relatedStep) bool { return st.id == "s1" })
	if i < 0 {
		t.Fatal("no step s1")
	}
	for _, p := range paths {
		if !mentions(steps[i].shell, p) {
			t.Errorf("the step doesn't name %s", filepath.Base(p))
		}
	}
	wantCapped(t, related(t, svc, c), paths, "a1")
}

// From the agent's replay: the worktrees appear after the turn, and a
// reload's replay of the command claims them as the live one would.
func TestRelatedALongCommandAfterAReload(t *testing.T) {
	repo, f := fakeRepo(t)
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Sessions: &memSessions{}, Worktrees: f})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, repo)
	paths := unlisted(repo, 70)
	agent.updates = subagentsLongCommand(t, paths)
	turn(t, svc, c, "go")
	eventually(t, c, func() bool { return !c.relating })
	if got := related(t, svc, c); len(got) != 0 {
		t.Fatalf("records %d before git lists them", len(got))
	}

	manyPaths(repo, f, 70)
	testcheck.NoErr(t, svc.Reload(c.id))
	idle(t, c)
	wantCapped(t, related(t, svc, c), paths, "a1")
}

// From Nushi's copy of a let-go chat: the chat's own agent's command that
// says worktree, read back from the copy, names every path, and only it
// is picked.
func TestRelatedALongCommandFromTheCopy(t *testing.T) {
	repo, f := fakeRepo(t)
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	store := newCopies(t)
	copies := &pickCounter{Copies: store}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}},
		Options{Scratch: t.TempDir(), Copies: copies, Worktrees: f})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, repo)
	paths := unlisted(repo, 70)
	// The word comes last, past Input's cut: only the kept command says it.
	agent.updates = []acp.SessionUpdate{ownUpdate(t, "own1", "make test").Update, ownUpdate(t, "own2", longCommand(t, "git worktree add", paths)).Update}
	turn(t, svc, c, "go")
	testcheck.NoErr(t, svc.Sleep(c.id))
	c.mu.Lock()
	let := c.inCopy && c.items == nil
	c.mu.Unlock()
	if !let {
		t.Fatal("not let go")
	}
	eventually(t, c, func() bool { return !c.relating })
	manyPaths(repo, f, 70)
	copies.mu.Lock()
	copies.picked = nil
	copies.mu.Unlock()
	wantCapped(t, related(t, svc, c), paths, "own2")
	copies.mu.Lock()
	defer copies.mu.Unlock()
	if !slices.Equal(copies.picked, []string{"own2"}) {
		t.Errorf("picked %v from the copy; want only own2", copies.picked)
	}
}

// What an item keeps for the rule is bounded however long the command
// (an agent writes it), and only a command the rule reads, past Input's
// cut, keeps any.
func TestLongInputKeptBounded(t *testing.T) {
	raw := func(command string) json.RawMessage {
		b, err := json.Marshal(map[string]string{"command": command})
		testcheck.NoErr(t, err)
		return b
	}
	sub := &model.Item{Kind: model.ToolCall, ToolKind: "execute", Parent: "a1"}
	// 5 MB, as masked, and through keepRaw, which masks only what it
	// keeps (MaskInputHead).
	huge := `{"command": "` + strings.Repeat("ls /r/.claude/worktrees/x ", 5<<20/26) + `"}`
	if got := shellText(sub, huge, false); len(got) > shellCap || len(got) < shellCap-64 || huge[len(got)] != ' ' {
		t.Errorf("a 5 MB command kept %d bytes, cut inside a word: %q", len(got), got[max(0, len(got)-20):])
	}
	for _, size := range []int{80 << 10, 5 << 20} {
		keepRaw(sub, raw(strings.Repeat("ls /r/.claude/worktrees/x ", size/26)), nil)
		if !strings.HasSuffix(sub.Input, "\n…") || len(sub.Input) > rawCap+len("\n…") || len(sub.LongInput) > shellCap || len(sub.LongInput) < shellCap-64 {
			t.Errorf("a %d byte command kept %d bytes of Input and %d of LongInput", size, len(sub.Input), len(sub.LongInput))
		}
	}
	long := strings.Repeat("make -C some/folder all ", rawCap/24+64)
	for name, tc := range map[string]struct {
		it    model.Item
		input string
	}{
		"an ordinary command":                  {model.Item{Kind: model.ToolCall, ToolKind: "execute", Parent: "a1"}, "git -C /r/.claude/worktrees/x status"},
		"a long read":                          {model.Item{Kind: model.ToolCall, ToolKind: "read", Parent: "a1"}, long},
		"the chat's own, without the word":     {model.Item{Kind: model.ToolCall, ToolKind: "execute"}, long},
		"an edit":                              {model.Item{Kind: model.ToolCall, ToolKind: "execute", Parent: "a1", Diffs: []model.FileChange{{Path: "f"}}}, long},
		"the chat's own, the word in a longer": {model.Item{Kind: model.ToolCall, ToolKind: "execute"}, long + " .claude/worktrees/x"},
	} {
		keepRaw(&tc.it, raw(tc.input), nil)
		if tc.it.LongInput != "" {
			t.Errorf("%s kept %d bytes of LongInput", name, len(tc.it.LongInput))
		}
	}
	own := &model.Item{Kind: model.ToolCall, ToolKind: "execute"}
	keepRaw(own, raw(long+" && git worktree list"), nil)
	if !strings.Contains(own.LongInput, "git worktree list") || !strings.HasSuffix(own.Input, "\n…") {
		t.Errorf("the chat's own long command that says worktree: LongInput %d bytes, Input %d", len(own.LongInput), len(own.Input))
	}
	keepRaw(own, nil, nil) // an update without the input leaves both
	if own.LongInput == "" {
		t.Error("an update without the input dropped LongInput")
	}
}
