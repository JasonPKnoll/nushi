package chats

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// newAssistant is a service of a Claude-shaped fake agent with the
// assistant's chat started in a home of the test's, as the assistant
// starts it; its records are kept as saved unless o says.
func newAssistant(t *testing.T, o Options) (*Service, *fakeAgent, *chat) {
	t.Helper()
	return newAssistantOn(t, o, &fakeAgent{})
}

// newAssistantOn is newAssistant on agent, set up as the test wants.
func newAssistantOn(t *testing.T, o Options, agent *fakeAgent) (*Service, *fakeAgent, *chat) {
	t.Helper()
	if o.Sessions == nil {
		o.Sessions = &liveSessions{}
	}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}, Launch: agent.launch}}, o)
	t.Cleanup(svc.Close)
	id, err := svc.StartOn(t.Context(), "", t.TempDir(), StartOptions{Assistant: true})
	testcheck.NoErr(t, err)
	c := svc.opened(id)
	return svc, agent, c
}

func TestTheAssistantsChatStaysInPlace(t *testing.T) {
	svc, agent, c := newAssistant(t, Options{})
	if !c.record.Assistant || c.record.Scratch || c.record.Name != "Assistant" {
		t.Fatalf("record = %+v", c.record)
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, c)
	c.mu.Lock()
	user := c.items[0].ID
	c.mu.Unlock()
	refused := map[string]error{
		"archive": svc.Archive(c.id, true),
		"move":    svc.Move(t.Context(), c.id, t.TempDir(), false),
		"delete":  svc.Delete(t.Context(), c.id, DeleteOptions{}),
	}
	_, refused["fork"] = svc.ForkAsChat(t.Context(), c.id, "")
	_, refused["rewind"] = svc.Rewind(t.Context(), c.id, user)
	_, refused["plan delete"] = svc.PlanDelete(t.Context(), c.id)
	for what, err := range refused {
		if !errors.Is(err, ErrAssistant) {
			t.Errorf("%s: %v, want ErrAssistant", what, err)
		}
	}
	sess, err := svc.Session(c.id)
	testcheck.NoErr(t, err)
	if sess.Archived || sess.Folder != c.record.Folder {
		t.Errorf("after the refusals: %+v", sess)
	}
	// A Stop works as in any chat.
	agent.gate = make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "again"}, SendIdle))
	if _, err := svc.Stop(t.Context(), c.id, false); err != nil {
		t.Errorf("Stop: %v", err)
	}
	idle(t, c)
}

// Another chat is still archived, forked and the rest: only the
// assistant's record refuses.
func TestOtherChatsAreNotTheAssistants(t *testing.T) {
	svc, _, c := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	if c.record.Assistant {
		t.Fatal("a plain chat is the assistant's")
	}
	testcheck.NoErr(t, svc.Archive(c.id, true))
	if _, err := svc.PlanDelete(t.Context(), c.id); errors.Is(err, ErrAssistant) {
		t.Errorf("PlanDelete: %v", err)
	}
}

// A notice from outside the chat goes after its last item, as an event,
// and into the chat's copy.
func TestANoticeFromOutsideTheChat(t *testing.T) {
	store := newCopies(t)
	svc, _, c := newAssistant(t, Options{Copies: store})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "Every weekday at nine, look at my calendar."}, SendIdle))
	idle(t, c)
	testcheck.NoErr(t, svc.AddNotice(c.id, model.NoticeSchedule, "Added the schedule Morning prep"))
	c.mu.Lock()
	last := c.items[len(c.items)-1]
	c.mu.Unlock()
	if last.Kind != model.Notice || last.Status != model.NoticeSchedule || last.Text != "Added the schedule Morning prep" {
		t.Errorf("last item = %+v", last)
	}
	if got := copied(t, store, c.id); !strings.HasSuffix(got, "notice:schedule") {
		t.Errorf("copy = %s", got)
	}
	if err := svc.AddNotice(c.id, "", "nothing"); err == nil {
		t.Error("a notice with no kind was added")
	}
	if err := svc.AddNotice("no-such-chat", model.NoticeSchedule, "Added"); err == nil {
		t.Error("a notice went to no chat")
	}
}

// A side chat of the assistant's chat isn't kept as a chat of its own: it
// would be a listed fork of the assistant's whole conversation, the fork
// ForkAsChat refuses. Its x still keeps it archived.
func TestTheAssistantsSideChatIsNotKept(t *testing.T) {
	svc, _, a := newAssistantOn(t, Options{}, &fakeAgent{numberSessions: true})
	testcheck.NoErr(t, svc.Prompt(t.Context(), a.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, a)
	side, err := svc.Fork(t.Context(), a.id)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, svc.Prompt(t.Context(), side, model.Message{Text: "aside"}, SendIdle))
	idle(t, svc.opened(side))
	if _, err := svc.KeepSide(t.Context(), side); !errors.Is(err, ErrAssistant) {
		t.Fatalf("KeepSide: %v, want ErrAssistant", err)
	}
	kept, err := svc.ArchiveSide(t.Context(), side)
	testcheck.NoErr(t, err)
	if r := record(t, svc, kept); !r.Archived || r.Assistant || r.SideOf == nil || r.SideOf.Chat != a.id {
		t.Errorf("the archived side chat: %+v", r)
	}
}

// A side or focus chat of the assistant's chat its x kept stays archived:
// unarchived, it would be the chat of its own KeepSide refuses, cut off
// from its To do item.
func TestTheAssistantsArchivedSideChatsStayArchived(t *testing.T) {
	svc, agent, a := newFocusAssistant(t, nil)
	ctx := t.Context()
	side, err := svc.Fork(ctx, a.id)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, svc.Prompt(ctx, side, model.Message{Text: "aside"}, SendIdle))
	idle(t, svc.opened(side))
	plain, err := svc.ArchiveSide(ctx, side)
	testcheck.NoErr(t, err)
	focus, err := svc.OpenFocus(ctx, a.id, sendRosa, sendRosaText)
	testcheck.NoErr(t, err)
	agent.updates = []acp.SessionUpdate{chunk("f1", "found them")}
	turn(t, svc, svc.opened(focus), "find the numbers")
	kept, err := svc.ArchiveSide(ctx, focus)
	testcheck.NoErr(t, err)
	for _, id := range []string{plain, kept} {
		if err := svc.Archive(id, false); !errors.Is(err, ErrAssistant) {
			t.Errorf("unarchive %s: %v, want ErrAssistant", id, err)
		}
		if r := record(t, svc, id); !r.Archived || r.SideOf == nil || r.SideOf.Chat != a.id {
			t.Errorf("after the unarchive %s: %+v", id, r)
		}
	}
	if got := svc.ArchivedFocus(a.id); got[sendRosa] != kept {
		t.Errorf("ArchivedFocus = %v", got)
	}
}

// Stop's take-back in the assistant's chat never falls back to a rewind
// by fork, which would be a seam in its one chat: with no take-back in
// place, the message comes back to the box and stays in the agent's
// history, with a notice.
func TestStopInTheAssistantsChatNeverRewinds(t *testing.T) {
	agent := &fakeAgent{numberSessions: true}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc, agent, c := newAssistantOn(t, Options{}, agent)
	c.mu.Lock()
	c.kind.takeBacker = nil // as an agent without one, or one whose take-back failed
	c.mu.Unlock()
	agent.updates = []acp.SessionUpdate{chunk("m1", "ok")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)
	agent.updates, agent.gate = nil, make(chan struct{})
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "two"}, SendIdle))
	m, err := svc.Stop(t.Context(), c.id, true)
	if err != nil || m == nil || m.Text != "two" {
		t.Fatalf("Stop = %+v, %v", m, err)
	}
	idle(t, c)
	r := record(t, svc, c.id)
	if r.SessionID != "s1" || len(r.Earlier) != 0 {
		t.Errorf("the chat was rewound: session %s, earlier %+v", r.SessionID, r.Earlier)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.ContainsFunc(c.items, func(it model.Item) bool { return it.Kind == model.Notice && it.Status == model.NoticeTakenBack }) {
		t.Errorf("no notice: %s", describe(c.items))
	}
}

// The assistant's chat says it can't rewind, as the daemon refuses it,
// awake or asleep; it still says it can fork, for its side chats.
func TestTheAssistantsChatSaysItCannotRewind(t *testing.T) {
	agent := &fakeAgent{numberSessions: true}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &agent.session))
	svc, _, c := newAssistantOn(t, Options{}, agent)
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)
	c.mu.Lock()
	st := c.statusLocked()
	c.mu.Unlock()
	if st.CanRewind || !st.CanFork {
		t.Errorf("awake: can rewind %v, can fork %v", st.CanRewind, st.CanFork)
	}
	testcheck.NoErr(t, svc.Sleep(c.id))
	if st := svc.Status(record(t, svc, c.id)); st.CanRewind {
		t.Error("asleep: it says it can rewind")
	}
}

// AssistantChat finds the assistant's chat among the stored ones, and
// none where there is none.
func TestAssistantChatIsFound(t *testing.T) {
	svc, _, a := newAssistant(t, Options{})
	startChat(t, svc, t.TempDir())
	if id, agent, ok := svc.AssistantChat(); !ok || id != a.id || agent != a.record.Agent {
		t.Errorf("found %q on %q, %v; want %q", id, agent, ok, a.id)
	}
	plain, _, _ := newChat(t, `{"sessionId":"s1"}`, &memModes{})
	if id, _, ok := plain.AssistantChat(); ok {
		t.Errorf("found %q with none made", id)
	}
}

// A record that lost the assistant's mark (a downgrade saved it without)
// is marked again: refused what the assistant's chat refuses, found as
// the assistant's, and hidden while the assistant is off.
func TestMarkAssistantMarksALostRecordAgain(t *testing.T) {
	svc, _, c := newAssistant(t, Options{})
	c.mu.Lock()
	c.saveLocked(func(r *model.ChatRecord) { r.Assistant = false })
	c.mu.Unlock()
	if svc.Hides(c.id) {
		t.Fatal("an unmarked chat is hidden")
	}
	testcheck.NoErr(t, svc.MarkAssistant(c.id))
	if rec := record(t, svc, c.id); !rec.Assistant {
		t.Errorf("record after the mark: %+v", rec)
	}
	if id, _, ok := svc.AssistantChat(); !ok || id != c.id {
		t.Errorf("AssistantChat = %q, %v", id, ok)
	}
	if err := svc.Archive(c.id, true); !errors.Is(err, ErrAssistant) {
		t.Errorf("archive after the mark: %v", err)
	}
	if !svc.Hides(c.id) {
		t.Error("the marked chat isn't hidden while the assistant is off")
	}
	testcheck.NoErr(t, svc.MarkAssistant(c.id)) // marked already: nothing changes
}
