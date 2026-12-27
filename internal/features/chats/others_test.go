package chats

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// messagesAndCalls is what chat_read wants of a transcript.
func messagesAndCalls(it model.Item) bool {
	return it.Parent == "" && (it.Kind == model.UserMessage || it.Kind == model.AgentMessage || it.Kind == model.ToolCall)
}

// transcript is all a chat's items Transcript gives, oldest first.
func transcript(svc *Service, id string) (model.ChatRecord, []model.Item, error) {
	var items []model.Item
	rec, err := svc.Transcript(id, "", messagesAndCalls, func(it model.Item) bool {
		items = append(items, it)
		return true
	})
	slices.Reverse(items)
	return rec, items, err
}

// An asleep chat whose items were let go is read from its copy, only the
// items wanted: it stays asleep and let go, no event goes and the copy
// isn't read whole.
func TestTranscriptOfAnAsleepChatReadsItsCopy(t *testing.T) {
	svc, agent, c, copies, f := lettingGo(t, nil)
	agent.updates = []acp.SessionUpdate{chunk("m1", "looking"), toolCall("t1", "in_progress"), toolDone("t1"), chunk("m2", "found it")}
	turn(t, svc, c, "find the bug")
	testcheck.NoErr(t, svc.Sleep(c.id))
	c.mu.Lock()
	seq, events := c.seq, len(f.events)
	c.mu.Unlock()
	launches, _, _ := agent.count()
	reads := copies.reads.Load()

	rec, items, err := transcript(svc, c.id)
	testcheck.NoErr(t, err)
	if got := describe(items); rec.ID != c.id || got != "user:find the bug agent:m1 tool:t1 agent:m2" {
		t.Fatalf("read %q of %q", got, rec.ID)
	}
	c.mu.Lock()
	still := c.inCopy && c.items == nil && c.asleep && c.agent == nil && !c.busyLocked() && c.seq == seq
	c.mu.Unlock()
	now, _, _ := agent.count()
	f.mu.Lock()
	sent := len(f.events) - events
	f.mu.Unlock()
	if !still || now != launches || sent != 0 || copies.reads.Load() != reads {
		t.Errorf("reading it changed it: let go and asleep %v, %d launches, %d events, %d whole reads", still, now-launches, sent, copies.reads.Load()-reads)
	}
	if st := svc.Status(rec); !st.Asleep {
		t.Errorf("status %+v", st)
	}
}

// A chat not looked up since the daemon started is read from its copy
// without reopening it, whether it would stay asleep when shown (used long
// before) or reopen (used within the hour).
func TestTranscriptOfAChatNotOpenedReopensNothing(t *testing.T) {
	for _, ago := range []time.Duration{2 * time.Hour, 10 * time.Minute} {
		svc, agent, id := oldChat(t, ago, nil)
		before, _, _ := agent.count()
		_, items, err := transcript(svc, id)
		testcheck.NoErr(t, err)
		c := svc.opened(id)
		c.mu.Lock()
		busy, running := c.busyLocked(), c.agent != nil
		c.mu.Unlock()
		if launches, _, _ := agent.count(); launches != before || busy || running || describe(items) != "user:one agent:m1" {
			t.Errorf("used %v before: %d launches, busy %v, read %s", ago, launches-before, busy, describe(items))
		}
	}
}

// A long chat whose items were let go is read from the end a batch at a
// time: a reader that stops after a few items picks one batch from the
// copy, and one that starts before an item picks only items before it.
func TestTranscriptOfALongCopyPicksWhatIsRead(t *testing.T) {
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	store := newCopies(t)
	copies := &pickCounter{Copies: store}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, Options{Scratch: t.TempDir(), Copies: copies})
	t.Cleanup(svc.Close)
	c := startChat(t, svc, t.TempDir())
	for i := range 200 {
		id := "t" + strconv.Itoa(i)
		agent.updates = append(agent.updates, toolCall(id, "in_progress"), toolDone(id))
	}
	agent.updates = append(agent.updates, chunk("m1", "done"))
	turn(t, svc, c, "go")
	testcheck.NoErr(t, svc.Sleep(c.id))
	c.mu.Lock()
	let := c.inCopy && c.items == nil
	c.mu.Unlock()
	if !let {
		t.Fatal("not let go")
	}
	read := func(before string, n int) []string {
		copies.mu.Lock()
		copies.picked = nil
		copies.mu.Unlock()
		var got []string
		_, err := svc.Transcript(c.id, before, messagesAndCalls, func(it model.Item) bool {
			got = append(got, it.ID)
			return len(got) < n
		})
		testcheck.NoErr(t, err)
		copies.mu.Lock()
		defer copies.mu.Unlock()
		if len(copies.picked) >= 100 { // of 201 items, 151 before t150
			t.Errorf("before %q: picked %d items for %d read", before, len(copies.picked), n)
		}
		return got
	}
	if got := read("", 3); !slices.Equal(got, []string{"m1", "t199", "t198"}) {
		t.Errorf("the end: %v", got)
	}
	if got := read("t150", 2); !slices.Equal(got, []string{"t149", "t148"}) {
		t.Errorf("before t150: %v", got)
	}
	if got := read("no-such-item", 2); got != nil {
		t.Errorf("before an id the chat hasn't: %v", got)
	}
}

// A side chat and an id no chat has can't be read.
func TestTranscriptRefuses(t *testing.T) {
	svc, agent, c, _, _ := lettingGo(t, nil)
	agent.updates = []acp.SessionUpdate{chunk("m1", "ok")}
	turn(t, svc, c, "one")
	side, err := svc.Fork(t.Context(), c.id)
	testcheck.NoErr(t, err)
	for _, id := range []string{"no-such-chat", side} {
		if _, _, err := transcript(svc, id); !errors.Is(err, ErrNotReadable) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// An archived chat is read from its copy, also by a later daemon, and
// starts no agent.
func TestTranscriptOfAnArchivedChat(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	agent.updates = []acp.SessionUpdate{chunk("m1", "found it")}
	turn(t, svc, c, "find the bug")
	testcheck.NoErr(t, svc.Archive(c.id, true))
	launches, _, _ := agent.count()
	read := func(svc *Service) {
		t.Helper()
		rec, items, err := transcript(svc, c.id)
		testcheck.NoErr(t, err)
		if got := describe(items); !rec.Archived || got != "user:find the bug agent:m1" {
			t.Errorf("read %q, archived %v", got, rec.Archived)
		}
		if now, _, _ := agent.count(); now != launches {
			t.Errorf("the read started %d agents", now-launches)
		}
	}
	read(svc)
	svc.Close()
	read(restartedFromSaved(t, agent, svc, c.id, store))
}

// Model is the open chat's model option, else the model its record was
// last put on, neither read from a copy; AgentTitle the agent as people
// read it.
func TestModelAndAgentTitle(t *testing.T) {
	svc, _, c, copies, _ := lettingGo(t, nil)
	c.mu.Lock()
	c.config = []model.ConfigOption{{ID: "model", Category: "model", Current: "sonnet"}}
	rec := c.record
	c.mu.Unlock()
	if got := svc.Model(rec); got != "sonnet" {
		t.Errorf("open: %q", got)
	}
	if got := svc.Model(model.ChatRecord{ID: "stored", Picks: map[string]string{"model": "local\x1fneon"}}); got != "local/neon" {
		t.Errorf("stored: %q", got)
	}
	if n := copies.reads.Load(); n != 0 {
		t.Errorf("%d reads of a copy for the model", n)
	}
	if svc.AgentTitle("claude") != "Claude" || svc.AgentTitle("unknown") != "unknown" {
		t.Errorf("titles %q %q", svc.AgentTitle("claude"), svc.AgentTitle("unknown"))
	}
}
