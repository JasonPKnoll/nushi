package chats

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/transcripts"
)

// actZone is the fixtures' zone: not the machine's, nor UTC.
var actZone = time.FixedZone("UTC+9", 9*60*60)

// actDay is the window the tests read: one day in actZone.
var actDay = time.Date(2026, 3, 10, 0, 0, 0, 0, actZone)

// at is a time h hours and m minutes after actDay's start (before it for
// a negative h).
func at(h, m int) time.Time {
	return actDay.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

// activityFixture is a service on stored chats whose copies are written
// as fixtures, with invented times, never by live turns.
type activityFixture struct {
	svc      *Service
	store    *transcripts.Store
	copies   *readCounter
	sessions *memSessions
	agent    *fakeAgent
}

func newActivityFixture(t *testing.T) *activityFixture {
	t.Helper()
	agent := &fakeAgent{}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	store := newCopies(t)
	f := &activityFixture{store: store, copies: &readCounter{Copies: store}, sessions: &memSessions{}, agent: agent}
	f.svc = newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}},
		Options{Scratch: t.TempDir(), Copies: &headsFailing{Copies: f.copies, chat: "unreadable"}, Sessions: f.sessions})
	t.Cleanup(f.svc.Close)
	return f
}

// chat stores rec, with items as its copy (none: no copy).
func (f *activityFixture) chat(t *testing.T, rec model.ChatRecord, items ...model.Item) {
	t.Helper()
	rec.Agent, rec.HasMessages = "claude", true
	if rec.Folder == "" {
		rec.Folder = "/work/" + rec.ID
	}
	f.sessions.mu.Lock()
	f.sessions.stored = append(f.sessions.stored, rec)
	f.sessions.mu.Unlock()
	if len(items) > 0 {
		after := make([]string, len(items))
		for i := 1; i < len(items); i++ {
			after[i] = items[i-1].ID
		}
		testcheck.NoErr(t, f.store.Append(rec.ID, items, after))
	}
}

func userAt(id, text string, sent time.Time) model.Item {
	return model.Item{ID: id, Kind: model.UserMessage, Text: text, Sent: sent}
}

func agentAt(id, text string, sent time.Time) model.Item {
	return model.Item{ID: id, Kind: model.AgentMessage, Text: text, Sent: sent}
}

func callAt(id string, started, ended time.Time) model.Item {
	return model.Item{ID: id, Kind: model.ToolCall, Title: "Read notes.md", Status: "completed", Started: started, Ended: ended}
}

func noticeOf(id, status, text string) model.Item {
	return model.Item{ID: id, Kind: model.Notice, Status: status, Text: text}
}

// activity is every chat Activity yields for actDay, skipping skip.
func activity(t *testing.T, svc *Service, skip string) []model.ChatActivity {
	t.Helper()
	var out []model.ChatActivity
	testcheck.NoErr(t, svc.Activity(actDay, actDay.AddDate(0, 0, 1), skip, func(a model.ChatActivity) bool {
		out = append(out, a)
		return true
	}))
	return out
}

// describeTurns is a chat's turns as "prompt>reply=end", reply "-" for none.
func describeTurns(a model.ChatActivity) string {
	var parts []string
	for _, tu := range a.Turns {
		reply := "-"
		if tu.Reply != nil {
			reply = tu.Reply.Text
		}
		parts = append(parts, tu.Prompt.Text+">"+reply+"="+tu.End)
	}
	return strings.Join(parts, " ")
}

// A chat used before, in and after the window gives its turns in the
// window only, though its last change is after it; a chat started after
// the window, one last changed before it and one with no turn in it are
// left out; an archived chat is in; side chats, the hidden assistant and
// the caller are not. Newest change first.
func TestActivityTakesTheWindowsTurns(t *testing.T) {
	f := newActivityFixture(t)
	f.chat(t, model.ChatRecord{ID: "atlas", Title: "Atlas export", Created: at(-30, 0), Updated: at(32, 5)},
		userAt("u1", "plan the export", at(-14, 0)), agentAt("a1", "planned", at(-14, 1)),
		userAt("u2", "write the export", at(9, 0)), agentAt("a2", "writing it", at(9, 1)), callAt("c2", at(9, 2), at(9, 7)),
		agentAt("a3", "the export is written", at(9, 8)),
		userAt("u3", "test it", at(15, 0)), callAt("c3", at(15, 1), at(15, 40)),
		userAt("u4", "ship it", at(32, 0)), agentAt("a4", "shipped", at(32, 5)))
	f.chat(t, model.ChatRecord{ID: "later", Title: "Started after", Created: at(25, 0), Updated: at(26, 0)},
		userAt("l1", "hello", at(25, 0)))
	f.chat(t, model.ChatRecord{ID: "before", Title: "Done before", Created: at(-50, 0), Updated: at(-40, 0)},
		userAt("b1", "old", at(-41, 0)))
	f.chat(t, model.ChatRecord{ID: "around", Title: "Not that day", Created: at(-50, 0), Updated: at(30, 0)},
		userAt("r1", "day before", at(-5, 0)), userAt("r2", "day after", at(30, 0)))
	f.chat(t, model.ChatRecord{ID: "kept", Title: "Archived", Created: at(-2, 0), Updated: at(11, 0), Archived: true},
		userAt("k1", "tidy the notes", at(10, 0)), agentAt("k2", "tidied", at(10, 30)))
	f.chat(t, model.ChatRecord{ID: "aside", Title: "Side", Created: at(1, 0), Updated: at(2, 0), Archived: true, SideOf: &model.SideOf{Chat: "atlas"}},
		userAt("s1", "a side question", at(1, 0)))
	f.chat(t, model.ChatRecord{ID: "assistant", Title: "Assistant", Created: at(-90, 0), Updated: at(12, 0), Assistant: true},
		userAt("h1", "what is on today", at(8, 0)))
	f.chat(t, model.ChatRecord{ID: "caller", Title: "Asking", Created: at(-90, 0), Updated: at(13, 0)},
		userAt("q1", "what did I do", at(12, 0)))

	got := activity(t, f.svc, "caller")
	var ids []string
	for _, a := range got {
		ids = append(ids, a.Record.ID)
	}
	if !slices.Equal(ids, []string{"atlas", "kept"}) {
		t.Fatalf("chats %v", ids)
	}
	atlas := got[0]
	if d := describeTurns(atlas); d != "write the export>the export is written=done test it>-=done" || !atlas.Copy || atlas.Untimed != 0 {
		t.Errorf("atlas: %s, copy %v, untimed %d", d, atlas.Copy, atlas.Untimed)
	}
	if !atlas.Turns[0].Last.Equal(at(9, 8)) || !atlas.Turns[1].Last.Equal(at(15, 40)) {
		t.Errorf("last times %v %v", atlas.Turns[0].Last, atlas.Turns[1].Last)
	}
	if d := describeTurns(got[1]); d != "tidy the notes>tidied=done" || !got[1].Record.Archived {
		t.Errorf("archived: %s", d)
	}

	f.svc.ShowAssistant(true)
	ids = nil
	for _, a := range activity(t, f.svc, "caller") {
		ids = append(ids, a.Record.ID)
	}
	if !slices.Contains(ids, "assistant") {
		t.Errorf("with the assistant on: %v", ids)
	}
	if got := activity(t, f.svc, "assistant"); slices.ContainsFunc(got, func(a model.ChatActivity) bool { return a.Record.ID == "assistant" }) {
		t.Error("the assistant read itself")
	}
	for _, id := range []string{"atlas", "kept", "around"} {
		if f.svc.opened(id) != nil {
			t.Errorf("%s was found as a chat", id)
		}
	}
	if n := f.copies.reads.Load(); n != 0 {
		t.Errorf("%d whole reads of a copy", n)
	}
}

// Each turn says how it ended, a failed one why; a prompt with no time is
// counted, not placed.
func TestActivityTurnEnds(t *testing.T) {
	f := newActivityFixture(t)
	f.chat(t, model.ChatRecord{ID: "ends", Title: "Ends", Created: at(-1, 0), Updated: at(20, 0)},
		userAt("u0", "replayed", time.Time{}), agentAt("a0", "from the agent", time.Time{}),
		userAt("u1", "first", at(8, 0)), agentAt("a1", "partly", at(8, 1)), noticeOf("n1", model.NoticeCancelled, ""),
		userAt("u2", "second", at(9, 0)), noticeOf("n2", model.NoticeTurnFailed, "the model is overloaded"),
		userAt("u3", "third", at(10, 0)), noticeOf("n3", model.NoticeRefusal, ""),
		userAt("u4", "fourth", at(11, 0)), agentAt("a4", "long", at(11, 1)), noticeOf("n4", model.NoticeMaxTokens, ""),
		userAt("u5", "fifth", at(12, 0)), noticeOf("n5", model.NoticeMaxTurnRequests, ""),
		userAt("u6", "sixth", at(13, 0)), agentAt("a6", "fine", at(13, 1)), noticeOf("n6", model.NoticeAgent, "a note"))
	got := activity(t, f.svc, "")
	if len(got) != 1 {
		t.Fatalf("%d chats", len(got))
	}
	want := "first>partly=stopped second>-=failed: the model is overloaded third>-=refused fourth>long=limit fifth>-=limit sixth>fine=done"
	if d := describeTurns(got[0]); d != want || got[0].Untimed != 1 {
		t.Errorf("%s, untimed %d", d, got[0].Untimed)
	}
}

// The chat's last turn runs while it is busy, and waits while a
// permission prompt has no answer; an earlier turn is done either way.
func TestActivityRunningAndWaiting(t *testing.T) {
	f := newActivityFixture(t)
	f.chat(t, model.ChatRecord{ID: "busy", Title: "Busy", Created: at(-1, 0), Updated: at(10, 0)},
		userAt("u1", "one", at(9, 0)), agentAt("a1", "done", at(9, 1)), userAt("u2", "two", at(10, 0)))
	c, err := f.svc.find("busy")
	testcheck.NoErr(t, err)
	c.mu.Lock()
	c.itemsBackLocked()
	c.op = opTurn
	c.mu.Unlock()
	t.Cleanup(func() {
		c.mu.Lock()
		c.op = opNone
		c.mu.Unlock()
	})
	if d := describeTurns(activity(t, f.svc, "")[0]); d != "one>done=done two>-=running" {
		t.Errorf("busy: %s", d)
	}
	c.mu.Lock()
	c.items = append(c.items, model.Item{ID: "p2", Kind: model.Permission, Status: "pending", Title: "Run make"})
	c.mu.Unlock()
	if d := describeTurns(activity(t, f.svc, "")[0]); d != "one>done=done two>-=waiting" {
		t.Errorf("waiting: %s", d)
	}
}

// A chat with no copy is listed with its record only; one with no
// messages and no copy did nothing and isn't.
func TestActivityChatWithNoCopy(t *testing.T) {
	f := newActivityFixture(t)
	f.chat(t, model.ChatRecord{ID: "nocopy", Title: "No copy", Created: at(-1, 0), Updated: at(9, 0)})
	got := activity(t, f.svc, "")
	if len(got) != 1 || got[0].Copy || got[0].Turns != nil || got[0].Record.Title != "No copy" {
		t.Fatalf("%+v", got)
	}
	f.sessions.mu.Lock()
	f.sessions.stored[0].HasMessages = false
	f.sessions.mu.Unlock()
	if got := activity(t, f.svc, ""); len(got) != 0 {
		t.Errorf("empty chat listed: %+v", got)
	}
}

// headsFailing is copies whose heads of chat can't be read.
type headsFailing struct {
	Copies
	chat string
}

func (h *headsFailing) Heads(chat string) ([]model.Item, error) {
	if chat == h.chat {
		return nil, errors.New("input/output error")
	}
	return h.Copies.Heads(chat)
}

// A copy that can't be read gives its chat's record only, and the other
// chats still come.
func TestActivityCopyNotRead(t *testing.T) {
	f := newActivityFixture(t)
	f.chat(t, model.ChatRecord{ID: "unreadable", Title: "Broken disk", Created: at(-1, 0), Updated: at(10, 0)}, userAt("u1", "one", at(9, 0)))
	f.chat(t, model.ChatRecord{ID: "fine", Title: "Fine", Created: at(-1, 0), Updated: at(9, 0)}, userAt("u1", "two", at(8, 0)))
	got := activity(t, f.svc, "")
	if len(got) != 2 || got[0].Copy || got[0].Turns != nil || describeTurns(got[1]) != "two>-=done" {
		t.Errorf("%+v", got)
	}
}

// Past maxActivityChats, chats come as records only, newest change first.
func TestActivityReadsAtMostFiftyChats(t *testing.T) {
	f := newActivityFixture(t)
	for i := range maxActivityChats + 2 {
		id := fmt.Sprintf("chat%02d", i)
		f.chat(t, model.ChatRecord{ID: id, Title: id, Created: at(0, 0), Updated: at(1, i)}, userAt(id+"u", "hi", at(1, i)))
	}
	got := activity(t, f.svc, "")
	if len(got) != maxActivityChats+2 {
		t.Fatalf("%d chats", len(got))
	}
	for i, a := range got {
		if unread := i >= maxActivityChats; a.Unread != unread || unread == (len(a.Turns) == 1) {
			t.Errorf("%d %s: unread %v, %d turns", i, a.Record.ID, a.Unread, len(a.Turns))
		}
	}
	if got[0].Record.ID != "chat51" {
		t.Errorf("first %s", got[0].Record.ID)
	}
}

// Chats changed after the window with no turn in it don't count toward
// maxActivityChats: a chat with turns in the window, changed before them
// all, still comes with its turns.
func TestActivityCountsOnlyChatsWithTurns(t *testing.T) {
	f := newActivityFixture(t)
	f.chat(t, model.ChatRecord{ID: "old", Title: "Old", Created: at(0, 0), Updated: at(2, 0)},
		userAt("o1", "bake the rye", at(1, 0)))
	for i := range maxActivityChats {
		id := fmt.Sprintf("chat%02d", i)
		f.chat(t, model.ChatRecord{ID: id, Title: id, Created: at(-20, 0), Updated: at(30, i)},
			userAt(id+"a", "the day before", at(-5, 0)), userAt(id+"b", "the day after", at(30, i)))
	}
	got := activity(t, f.svc, "")
	if len(got) != 1 || got[0].Record.ID != "old" || got[0].Unread || len(got[0].Turns) != 1 {
		t.Errorf("%+v", got)
	}
}

// A quiet scheduled run, which the clients draw as nothing, is no turn of
// Activity's, marked in the copy or not; a scheduled run that said
// something is.
func TestActivityLeavesQuietRunsOut(t *testing.T) {
	f := newActivityFixture(t)
	scheduled := func(id string, sent time.Time) model.Item {
		it := userAt(id, "Check the mail for anything urgent.", sent)
		it.Scheduled = "Mail check"
		return it
	}
	marked := scheduled("s1", at(8, 0))
	marked.Quiet = true
	reply := agentAt("q1", "<nushi-quiet/>", at(8, 1))
	reply.Quiet = true
	f.chat(t, model.ChatRecord{ID: "helper", Title: "Assistant", Created: at(-2, 0), Updated: at(12, 0)},
		marked, reply,
		scheduled("s2", at(10, 0)), agentAt("q2", " <nushi-quiet/>\n", at(10, 1)),
		scheduled("s3", at(12, 0)), agentAt("q3", "Mika wrote about the rye order.", at(12, 1)))
	got := activity(t, f.svc, "")
	if len(got) != 1 || describeTurns(got[0]) != "Check the mail for anything urgent.>Mika wrote about the rye order.=done" {
		t.Errorf("%d chats, turns %q", len(got), describeTurns(got[0]))
	}
}

// An open chat whose items were let go is read from its copy, picking
// only what it shows: it stays asleep and let go, and nothing is sent.
func TestActivityOfALetGoChat(t *testing.T) {
	svc, agent, c, copies, fol := lettingGo(t, nil)
	agent.updates = []acp.SessionUpdate{chunk("m1", "looking"), toolCall("t1", "in_progress"), toolDone("t1"), chunk("m2", "found it")}
	turn(t, svc, c, "find the bug")
	testcheck.NoErr(t, svc.Sleep(c.id))
	c.mu.Lock()
	rec, seq := c.record.Clone(), c.seq
	c.mu.Unlock()
	sessions, ok := svc.sessions.(*memSessions)
	if !ok {
		t.Fatal("not memSessions")
	}
	sessions.mu.Lock()
	sessions.stored = []model.ChatRecord{rec}
	sessions.mu.Unlock()
	fol.mu.Lock()
	events := len(fol.events)
	fol.mu.Unlock()
	now := time.Now()
	var got []model.ChatActivity
	testcheck.NoErr(t, svc.Activity(now.Add(-time.Hour), now.Add(time.Hour), "", func(a model.ChatActivity) bool {
		got = append(got, a)
		return true
	}))
	if len(got) != 1 || describeTurns(got[0]) != "find the bug>found it=done" {
		t.Fatalf("%+v", got)
	}
	c.mu.Lock()
	still := c.inCopy && c.items == nil && c.asleep && c.agent == nil && c.seq == seq
	c.mu.Unlock()
	fol.mu.Lock()
	sent := len(fol.events) - events
	fol.mu.Unlock()
	if !still || sent != 0 || copies.reads.Load() != 0 {
		t.Errorf("reading it changed it: let go and asleep %v, %d events, %d whole reads", still, sent, copies.reads.Load())
	}
}
