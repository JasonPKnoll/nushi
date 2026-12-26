package chats

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// deletedFrom are the sessions the agent deleted from its history.
func deletedFrom(f *fakeAgent) []acp.SessionID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.deleted)
}

func isGoneFrom(svc *Service, id string) bool {
	_, err := svc.stored(id)
	return err != nil
}

// The guard of an archive holds a chat from an agent's delete as well, before
// an agent starts to be asked about its history. With stop the chat goes, past
// a message of the user's that waits, and a chat that waited to hear of the
// turn is told that it failed.
func TestAnAgentsDeleteLeavesABusyChat(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.deletes = true
	p.b.gate = make(chan struct{})
	_, err := p.svc.PromptFrom(t.Context(), p.cb.id, p.from(true), "Update the seed list.")
	testcheck.NoErr(t, err)
	launched, _, _ := p.b.count()
	_, err = p.svc.DeleteBy(t.Context(), p.cb.id, tidy(false))
	wantHeld(t, err, "it is working")
	if now, _, _ := p.b.count(); now != launched || isGoneFrom(p.svc, p.cb.id) {
		t.Errorf("%d agents started for a chat that stays, gone %v", now-launched, isGoneFrom(p.svc, p.cb.id))
	}
	testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "And the beans"}, SendQueue))

	got, err := p.svc.DeleteBy(t.Context(), p.cb.id, tidy(true))
	testcheck.NoErr(t, err)
	if got.Files != 0 || got.Note != "" || len(got.Worktrees) > 0 || !isGoneFrom(p.svc, p.cb.id) || !slices.Contains(deletedFrom(p.b), "s1") {
		t.Errorf("answered %+v; gone %v, the agent deleted %v", got, isGoneFrom(p.svc, p.cb.id), deletedFrom(p.b))
	}
	want := []model.FromChat{{ID: p.cb.id, Title: "Price labels", Ended: model.ChatEndedFailed}}
	eventually(t, p.ca, func() bool { return slices.Equal(endedLabels(p.ca), want) })
}

// leftWorktrees has worktrees outside Nushi has removed: a folder, and only a
// branch.
type leftWorktrees struct{ stuckWorktrees }

func (leftWorktrees) Inspect(_ context.Context, w model.Worktree) (model.WorktreeState, error) {
	return model.WorktreeState{Gone: w.Branch == "nushi/gone", BranchGone: w.Branch == "nushi/merged", Changed: 2}, nil
}

// An archived chat goes with its side chat and its scratch folder, and the
// answer has how many files that took. Its worktrees stay and are named, but
// for one that is gone already.
func TestWhatStaysOfAChatAnAgentDeletes(t *testing.T) {
	svc, agent, sessions := scratchService(t, t.TempDir())
	svc.worktrees = leftWorktrees{}
	agent.deletes = true
	c := startChat(t, svc, "")
	turn(t, svc, c, "Draft the menu")
	stores(sessions, c)
	testcheck.Write(t, filepath.Join(c.record.Folder, "menu.md"), "Rye")
	testcheck.Write(t, filepath.Join(c.record.Folder, "photos", "loaf.txt"), "A loaf")
	c.mu.Lock()
	c.record.Worktree = &model.Worktree{Path: "/garden/wt/draft", Branch: "nushi/menu-draft"}
	c.record.EarlierWorktrees = []model.Worktree{{Path: "/garden/wt/gone", Branch: "nushi/gone"}, {Path: "/garden/wt/merged", Branch: "nushi/merged"}}
	c.mu.Unlock()
	testcheck.NoErr(t, svc.ArchiveBy(c.id, tidy(false)))
	got, err := svc.DeleteBy(t.Context(), c.id, tidy(false))
	testcheck.NoErr(t, err)
	if got.Files != 2 || got.Note != "" || !slices.EqualFunc(got.Worktrees, []string{"/garden/wt/draft nushi/menu-draft", "/garden/wt/merged "},
		func(w model.Worktree, want string) bool { return w.Path+" "+w.Branch == want }) {
		t.Errorf("answered %+v", got)
	}
	if exists(c.record.Folder) || !isGoneFrom(svc, c.id) {
		t.Errorf("its folder is there %v, the chat gone %v", exists(c.record.Folder), isGoneFrom(svc, c.id))
	}
}

// stuckCopies has a copy that won't go.
type stuckCopies struct{ Copies }

func (stuckCopies) Delete(string) error { return errors.New("read-only disk") }

// What a delete couldn't take is said: the history of an agent that can't
// delete it, or only archives it, and the copy, once the chat itself is gone.
func TestAnAgentsDeleteSaysWhatElseStays(t *testing.T) {
	for name, tc := range map[string]struct {
		deletes, archives, stuck bool
		note                     string
	}{
		"nothing":              {true, false, false, ""},
		"the history":          {false, false, false, historyStays},
		"the history archived": {true, true, false, historyArchived},
		"the copy":             {true, false, true, copyStays},
	} {
		t.Run(name, func(t *testing.T) {
			store := newCopies(t)
			var copies Copies = store
			if tc.stuck {
				copies = stuckCopies{store}
			}
			agent := &fakeAgent{deletes: tc.deletes, session: acp.NewSessionResponse{SessionID: "s1"}}
			svc := newService(t, []Kind{{Harness: archivingHarness{testHarness{Name: "claude"}, tc.archives}, Launch: agent.launch}},
				Options{Copies: copies, CopiesOn: func() bool { return true }})
			c := startChat(t, svc, t.TempDir())
			turn(t, svc, c, "Bake")
			got, err := svc.DeleteBy(t.Context(), c.id, tidy(false))
			if err != nil || got.Note != tc.note || !isGoneFrom(svc, c.id) {
				t.Errorf("answered %+v, %v; gone %v", got, err, isGoneFrom(svc, c.id))
			}
		})
	}
}

// A delete that fails says why and leaves the chat, which goes on.
func TestAnAgentsDeleteThatFails(t *testing.T) {
	svc, agent, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	agent.deletes = true
	turn(t, svc, c, "Bake")
	agent.mu.Lock()
	agent.deleteErr = errors.New("the history is locked")
	agent.mu.Unlock()
	_, err := svc.DeleteBy(t.Context(), c.id, tidy(false))
	if h, ok := errors.AsType[*model.ChatHeldError](err); !ok || !strings.HasPrefix(h.Why, "Nushi couldn't delete it: ") || !strings.Contains(h.Why, "the history is locked") {
		t.Errorf("failed with %v", err)
	}
	if isGoneFrom(svc, c.id) {
		t.Fatal("the chat went")
	}
	turn(t, svc, c, "again")
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.halting || c.endedBy != "" {
		t.Errorf("left halting %v, ended by %q", c.halting, c.endedBy)
	}
}

// A step on the chat's session holds it whatever is asked, and so does a
// delete under way.
func TestAnAgentsDeleteWaitsForAStep(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	c.mu.Lock()
	c.beginOpLocked(opReopen)
	c.mu.Unlock()
	_, err := svc.DeleteBy(t.Context(), c.id, tidy(true))
	wantHeld(t, err, "it is still reopening; try again in a moment")
	c.mu.Lock()
	c.endOpLocked()
	c.halting = true
	c.mu.Unlock()
	_, err = svc.DeleteBy(t.Context(), c.id, tidy(true))
	wantHeld(t, err, "it is being deleted")
	c.mu.Lock()
	c.halting = false
	c.mu.Unlock()
}

// A message sent while a delete is being prepared, after the first look, still
// holds the chat: it is never taken and lost.
func TestAMessageAsAnAgentDeletes(t *testing.T) {
	p := newChatPair(t, Options{})
	p.b.gate = make(chan struct{})
	terms, asked := &fakeTerminals{}, 0
	terms.during = func() {
		if asked++; asked == 2 {
			testcheck.NoErr(t, p.svc.Prompt(t.Context(), p.cb.id, model.Message{Text: "Bake"}, SendIdle))
		}
	}
	p.svc.UseTerminals(terms)
	_, err := p.svc.DeleteBy(t.Context(), p.cb.id, tidy(false))
	wantHeld(t, err, "it is working")
	p.b.release()
	idle(t, p.cb)
	if got := texts(p.cb); isGoneFrom(p.svc, p.cb.id) || !slices.Contains(got, "user:Bake") {
		t.Errorf("gone %v, it shows %q", isGoneFrom(p.svc, p.cb.id), got)
	}
}

// archivingHarness archives its history when asked to delete it, as Codex does.
type archivingHarness struct {
	testHarness
	archives bool
}

func (h archivingHarness) Info() model.HarnessInfo {
	info := h.testHarness.Info()
	info.DeleteArchives = h.archives
	return info
}
