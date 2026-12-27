package chats

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A worktree the chat's own agent makes with git in its shell (ADR 0081's
// amendment of 2026-11-30): its command claims it, last of every claim.

// ownCommand feeds a finished command of the chat's own agent, call id.
func ownCommand(t *testing.T, c *chat, id, command string) {
	t.Helper()
	feed(c, []acp.SessionNotification{ownUpdate(t, id, command)})
}

// ownUpdate is a finished command of the chat's own agent, call id.
func ownUpdate(t *testing.T, id, command string) acp.SessionNotification {
	t.Helper()
	return updateOf(t, `{"sessionUpdate":"tool_call","toolCallId":"`+id+`","title":"Bash","status":"completed",
		"_meta":{"claudeCode":{"toolName":"Bash"}},`+shell(t, command)+`}`)
}

// sentRelated has the chat keep what it publishes, and returns what of it
// told the app of its related worktrees.
func sentRelated(c *chat) func() [][]model.RelatedWorktree {
	var mu sync.Mutex
	var sent [][]model.RelatedWorktree
	c.mu.Lock()
	publish := c.publish
	c.publish = func(e model.Event) { // under the chat's lock
		if e.Related != nil {
			mu.Lock()
			sent = append(sent, slices.Clone(*e.Related))
			mu.Unlock()
		}
		publish(e)
	}
	c.mu.Unlock()
	return func() [][]model.RelatedWorktree {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(sent)
	}
}

// byPath is records by path.
func byPath(list []model.RelatedWorktree) map[string]model.RelatedWorktree {
	out := map[string]model.RelatedWorktree{}
	for _, k := range list {
		out[k.Path] = k
	}
	return out
}

func TestSaysWorktree(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{`{"command":"git worktree add ../report-export"}`, true},
		{`{"command":"git -C repo worktree add -b x .wt/x"}`, true},
		{"./scripts/new-worktree.sh x", true},
		{"worktree", true},
		{`{"command":"ls .claude/worktrees/x"}`, false},
		{"cd /r/.claude/worktrees/x && make", false},
		{"git worktrees", false},
		{"subworktree x", false},
		{"", false},
	} {
		if got := saysWorktree(tc.text); got != tc.want {
			t.Errorf("saysWorktree(%q) = %v", tc.text, got)
		}
	}
}

// The chat's own agent's git worktree add gives a record of that call, by
// a path relative to the chat's folder, an absolute one, or with -b.
func TestRelatedMadeByTheChatsOwnAgent(t *testing.T) {
	repo, f := fakeRepo(t)
	relative, head := f.addWorktree(repo, "relative")
	absolute, _ := f.addWorktree(repo, "absolute")
	branched, _ := f.addWorktree(repo, "report-export")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	ownCommand(t, c, "own1", "git worktree add .claude/worktrees/relative")
	ownCommand(t, c, "own2", "git worktree add "+absolute)
	ownCommand(t, c, "own3", "cd "+repo+" && git worktree add -b report-export .claude/worktrees/report-export main")
	got := related(t, svc, c)
	if len(got) != 3 {
		t.Fatalf("records: %+v; want three", got)
	}
	for path, call := range map[string]string{relative: "own1", absolute: "own2", branched: "own3"} {
		k := byPath(got)[path]
		if k.CallID != call || k.RunID != "" || k.State != model.RelatedPresent || k.LastHead != head || k.BaseCommit != head || k.Branch != filepath.Base(path) {
			t.Errorf("%s: %+v; want present, %s's", path, k, call)
		}
	}
}

// What else the chat's own agent does claims nothing: a command naming the
// path without the word worktree, a command that says it with the path
// only in its files, its edits under the path, and a worktree add of a
// path git doesn't list.
func TestRelatedNotFromTheChatsOwnOtherCalls(t *testing.T) {
	repo, f := fakeRepo(t)
	named, _ := f.addWorktree(repo, "named")
	located, _ := f.addWorktree(repo, "located")
	edited, _ := f.addWorktree(repo, "edited")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	ownCommand(t, c, "own1", "ls "+named+" && make -C .claude/worktrees/named test")
	feed(c, []acp.SessionNotification{updateOf(t, `{"sessionUpdate":"tool_call","toolCallId":"own2","title":"Bash","status":"completed",
		"_meta":{"claudeCode":{"toolName":"Bash"}},"kind":"execute","rawInput":{"command":"git worktree list"},"locations":[{"path":"`+filepath.Join(located, "go.mod")+`"}]}`)})
	feed(c, []acp.SessionNotification{updateOf(t, `{"sessionUpdate":"tool_call","toolCallId":"own3","title":"Edit","status":"completed",
		"_meta":{"claudeCode":{"toolName":"Edit"}},"kind":"edit","rawInput":{"file_path":"`+filepath.Join(edited, "f.txt")+`","note":"the worktree"},
		"locations":[{"path":"`+filepath.Join(edited, "f.txt")+`"}],"content":[{"type":"diff","path":"`+filepath.Join(edited, "f.txt")+`","newText":"x"}]}`)})
	ownCommand(t, c, "own4", "git worktree add "+filepath.Join(repo, ".claude", "worktrees", "unlisted"))
	if got := related(t, svc, c); len(got) != 0 {
		t.Errorf("records: %+v; want none", got)
	}
}

// A subagent's claim comes before the chat's own agent's, whichever came
// first, and a subagent's record stays its own.
func TestRelatedASubagentBeforeTheChatsOwn(t *testing.T) {
	repo, f := fakeRepo(t)
	first, _ := f.addWorktree(repo, "first")
	later, _ := f.addWorktree(repo, "later")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	ownCommand(t, c, "own1", "git worktree add "+first)
	startSubagent(t, c, "a1")
	step(t, c, "a1", "s1", shell(t, "ls "+first))
	step(t, c, "a1", "s2", shell(t, "ls "+later))
	eventually(t, c, func() bool { return !c.relating })
	if got := byPath(related(t, svc, c)); got[first].CallID != "a1" || got[later].CallID != "a1" {
		t.Fatalf("records: %+v; want both a1's", got)
	}
	ownCommand(t, c, "own2", "git worktree lock "+later)
	if got := byPath(related(t, svc, c)); got[first].CallID != "a1" || got[later].CallID != "a1" {
		t.Errorf("records once the chat's agent names one: %+v; want both still a1's", got)
	}
}

// A record the chat's own agent's command holds goes to the subagent that
// names its worktree later, or to a workflow whose subagent Claude gave
// it, and the app is told; one a subagent holds never goes to the chat's
// own agent.
func TestRelatedHandedOverFromTheChatsOwn(t *testing.T) {
	repo, f := fakeRepo(t)
	toSubagent, _ := f.addWorktree(repo, "to-subagent")
	toRun, _ := f.addWorktree(repo, "to-run")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	sent := sentRelated(c)
	ownCommand(t, c, "own1", "git worktree add -b to-subagent "+toSubagent+" && git worktree add -b to-run "+toRun)
	if got := byPath(related(t, svc, c)); got[toSubagent].CallID != "own1" || got[toRun].CallID != "own1" {
		t.Fatalf("records: %+v; want both own1's", got)
	}
	startSubagent(t, c, "a1")
	step(t, c, "a1", "s1", shell(t, "cd "+toSubagent+" && go test ./..."))
	c.mu.Lock()
	c.addLocked(model.Item{ID: "wf1", Kind: model.ToolCall, Status: "completed", Title: "Workflow",
		Workflow: &model.Workflow{RunID: "wf_1a", Folder: repo, State: model.RunDone, Worktrees: []model.WorkflowWorktree{{Path: toRun, Since: time.Now()}}}})
	c.mu.Unlock()
	eventually(t, c, func() bool { return !c.relating })
	got := related(t, svc, c)
	if k := byPath(got)[toSubagent]; k.CallID != "a1" || k.RunID != "" {
		t.Errorf("the subagent's: %+v; want a1's", k)
	}
	if k := byPath(got)[toRun]; !isRun(k, toRun, "wf1", "wf_1a") {
		t.Errorf("the run's: %+v; want wf1's of run wf_1a", k)
	}
	if !slices.ContainsFunc(sent(), func(list []model.RelatedWorktree) bool { return slices.Equal(list, got) }) {
		t.Errorf("the app wasn't told: %+v", sent())
	}
	ownCommand(t, c, "own2", "git worktree add "+toSubagent)
	if k := byPath(related(t, svc, c))[toSubagent]; k.CallID != "a1" {
		t.Errorf("after the chat's agent names it again: %+v; want it still a1's", k)
	}
}

// The chat's own worktree and other chats' stay out, as for a subagent.
func TestRelatedNotTheChatsOwnInOtherChats(t *testing.T) {
	repo, f := fakeRepo(t)
	mine, _ := f.addWorktree(repo, "mine")
	theirs, _ := f.addWorktree(repo, "theirs")
	related1, _ := f.addWorktree(repo, "related")
	folder, _ := f.addWorktree(repo, "folder")
	stored := &memSessions{stored: []model.ChatRecord{
		{ID: "other", Folder: repo, Worktree: &model.Worktree{Path: theirs}},
		{ID: "another", Folder: folder},
		{ID: "third", Folder: repo, RelatedWorktrees: []model.RelatedWorktree{{Path: related1, CallID: "a9", State: model.RelatedPresent}}},
	}}
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, stored, f)
	stored.mu.Lock()
	stored.stored = append(stored.stored, model.ChatRecord{ID: c.id, Folder: repo, Worktree: &model.Worktree{Path: mine}})
	stored.mu.Unlock()
	for i, p := range []string{mine, theirs, related1, folder} {
		ownCommand(t, c, fmt.Sprint("own", i), "git worktree list && ls "+p)
	}
	if got := related(t, svc, c); len(got) != 0 {
		t.Errorf("records: %+v; want none", got)
	}
}

// A chat whose agent ran only ordinary commands, with no subagent, runs
// no git at a look, though a command works in a worktree's folder.
func TestRelatedOrdinaryCommandsRunNoGit(t *testing.T) {
	repo, f := fakeRepo(t)
	wt, _ := f.addWorktree(repo, "w")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	ownCommand(t, c, "own1", "make test")
	ownCommand(t, c, "own2", "cd "+wt+" && go vet ./...")
	if got := related(t, svc, c); len(got) != 0 {
		t.Errorf("records: %+v; want none", got)
	}
	f.with(func() {
		if f.runs != 0 {
			t.Errorf("%d runs of git; want none", f.runs)
		}
	})
}

// pickCounter keeps the ids a chat picks from its copy.
type pickCounter struct {
	Copies
	mu     sync.Mutex
	picked []string
}

func (p *pickCounter) Pick(chat string, ids []string) ([]model.Item, error) {
	p.mu.Lock()
	p.picked = append(p.picked, ids...)
	p.mu.Unlock()
	return p.Copies.Pick(chat, ids)
}

// A chat whose items were let go finds its own agent's worktree in its
// copy: of the agent's commands, only the one that says worktree is read.
func TestRelatedTheChatsOwnFromTheCopy(t *testing.T) {
	repo, f := fakeRepo(t)
	wt, _ := f.addWorktree(repo, "report-export")
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	store := newCopies(t)
	copies := &pickCounter{Copies: store}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}},
		Options{Scratch: t.TempDir(), Copies: copies, Worktrees: f})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, repo)
	agent.updates = []acp.SessionUpdate{ownUpdate(t, "own1", "make test").Update, ownUpdate(t, "own2", "git worktree add -b report-export "+wt).Update}
	turn(t, svc, c, "go")
	testcheck.NoErr(t, svc.Sleep(c.id))
	c.mu.Lock()
	let := c.inCopy && c.items == nil
	c.mu.Unlock()
	if !let {
		t.Fatal("not let go")
	}
	// The turn's own looks (its command said worktree, and its end) are
	// over: one still running would read the copy too.
	eventually(t, c, func() bool { return !c.relating })
	copies.mu.Lock()
	copies.picked = nil
	copies.mu.Unlock()
	if got := related(t, svc, c); len(got) != 1 || got[0].Path != wt || got[0].CallID != "own2" {
		t.Errorf("records: %+v; want own2's", got)
	}
	copies.mu.Lock()
	defer copies.mu.Unlock()
	if !slices.Equal(copies.picked, []string{"own2"}) {
		t.Errorf("picked %v from the copy; want only own2", copies.picked)
	}
}

// The chat's own agent's record goes removed, merged and asked of GitHub
// as a subagent's does.
func TestRelatedTheChatsOwnRemovedAndMerged(t *testing.T) {
	repo, f := fakeRepo(t)
	merged, _ := f.addWorktree(repo, "merged")
	squashed, _ := f.addWorktree(repo, "squashed")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, repo, &memSessions{}, f)
	gh := &fakeGitHub{merged: map[string]bool{"squashed": true}}
	svc.UseGitHub(gh)
	ownCommand(t, c, "own1", "git worktree add -b merged "+merged+" && git worktree add -b squashed "+squashed)
	related(t, svc, c)
	work := f.commit(t, merged, "merged work")
	f.commit(t, squashed, "squashed work")
	f.with(func() { f.merged = []string{work} })
	if k := byPath(related(t, svc, c))[merged]; !k.Merged || k.CallID != "own1" {
		t.Errorf("merged: %+v; want merged, own1's", k)
	}
	f.remove(merged)
	f.remove(squashed)
	got := byPath(related(t, svc, c))
	if k := got[merged]; k.State != model.RelatedRemoved || !k.Merged || k.CallID != "own1" {
		t.Errorf("merged and removed: %+v", k)
	}
	if k := got[squashed]; k.State != model.RelatedRemoved || !k.PullMerged || k.CallID != "own1" {
		t.Errorf("squash merged and removed: %+v; want its pull request merged", k)
	}
}

// A path made again by the chat's own agent on another branch is a new
// record, the command's that made it again: the old record stays removed,
// and the command that removed it, before the point it went at, has no
// part in the new one.
func TestRelatedMadeAgainByTheChatsOwnCommand(t *testing.T) {
	x := removedRepo(t)
	testcheck.Git(t, x.repo, "worktree", "add", "-q", "-b", "feature-y", x.wt)
	if got := related(t, x.svc, x.c); len(got) != 1 || got[0].State != model.RelatedRemoved {
		t.Fatalf("records: %+v; want only the old one: the remover doesn't take it", got)
	}
	ownCommand(t, x.c, "own2", "git worktree add -b feature-y "+x.wt)
	got := lookSettled(t, x.svc, x.c)
	if len(got) != 2 || got[0].CallID != "a1" || got[0].State != model.RelatedRemoved {
		t.Fatalf("records: %+v; want the old one removed, a1's, and a new one", got)
	}
	if made := got[1]; made.State != model.RelatedPresent || made.Branch != "feature-y" || made.CallID != "own2" {
		t.Errorf("the new record: %+v; want present on feature-y, own2's", made)
	}
}

// A chat rewound past the command that removed its own agent's worktree:
// the point the record went at moves back to the command that made it,
// which the rewind kept, so that command doesn't take the path made
// again; the command after the rewind that makes it again does.
func TestRelatedTheChatsOwnAfterARewind(t *testing.T) {
	repo, wt, _ := goneRepo(t)
	testcheck.Git(t, repo, "worktree", "remove", wt)
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}},
		Options{Sessions: &memSessions{}, Worktrees: git.Worktrees{}})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, repo)
	testcheck.Git(t, repo, "worktree", "add", "-q", wt, "feature-x")
	agent.updates = []acp.SessionUpdate{ownUpdate(t, "own1", "git worktree add "+wt+" feature-x").Update, chunk("m1", "made")}
	turn(t, svc, c, "one")
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].CallID != "own1" || got[0].State != model.RelatedPresent {
		t.Fatalf("first look: %+v; want own1's", got)
	}
	testcheck.Git(t, repo, "worktree", "remove", wt)
	agent.updates = []acp.SessionUpdate{ownUpdate(t, "own2", "git worktree remove "+wt).Update}
	turn(t, svc, c, "two")
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].State != model.RelatedRemoved || got[0].RemovedAfter != "own2" {
		t.Fatalf("removed: %+v; want it removed after own2", got)
	}
	two := ""
	c.mu.Lock()
	for _, it := range c.items {
		if it.Kind == model.UserMessage && it.Text == "two" {
			two = it.ID
		}
	}
	c.mu.Unlock()
	if _, err := svc.Rewind(t.Context(), c.id, two); err != nil {
		t.Fatal(err)
	}
	testcheck.Git(t, repo, "worktree", "add", "-q", "-b", "feature-y", wt)
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].RemovedAfter != "own1" {
		t.Fatalf("after the rewind: %+v; want only the old one, its point moved back to own1", got)
	}
	agent.updates = []acp.SessionUpdate{ownUpdate(t, "own3", "git worktree add -b feature-y "+wt).Update}
	turn(t, svc, c, "three")
	got := lookSettled(t, svc, c)
	if len(got) != 2 || got[1].CallID != "own3" || got[1].Branch != "feature-y" || got[1].State != model.RelatedPresent {
		t.Errorf("records: %+v; want the old one and a new one, own3's on feature-y", got)
	}
}

// A rewind that cuts the command that made a worktree leaves its record,
// as files aren't rewound and git still lists it: present, the command's,
// and still handed to the subagent that names it after the rewind.
func TestRelatedARewindCutsTheChatsOwnCommand(t *testing.T) {
	repo, wt, _ := goneRepo(t)
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}},
		Options{Sessions: &memSessions{}, Worktrees: git.Worktrees{}})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, repo)
	agent.updates = []acp.SessionUpdate{chunk("m1", "ok")}
	turn(t, svc, c, "one")
	agent.updates = []acp.SessionUpdate{ownUpdate(t, "own1", "git worktree add "+wt+" feature-x").Update, chunk("m2", "made")}
	turn(t, svc, c, "two")
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].CallID != "own1" {
		t.Fatalf("first look: %+v; want own1's", got)
	}
	two := ""
	c.mu.Lock()
	for _, it := range c.items {
		if it.Kind == model.UserMessage && it.Text == "two" {
			two = it.ID
		}
	}
	c.mu.Unlock()
	if _, err := svc.Rewind(t.Context(), c.id, two); err != nil {
		t.Fatal(err)
	}
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].CallID != "own1" || got[0].State != model.RelatedPresent {
		t.Fatalf("after the rewind: %+v; want it present, own1's", got)
	}
	b1Names(t, c, wt)
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].CallID != "b1" || got[0].Own {
		t.Errorf("once b1 names it: %+v; want it b1's", got)
	}
}
