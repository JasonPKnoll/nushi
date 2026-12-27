package chats

import (
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// While the assistant is off, as at the start, no list has its chat: the
// chats (ListChats, its archived ones, otherchats' chats_list and
// chat_read all read List), Settings › Chat history (ListCopies) and the
// usage report (Hidden). Turned on, it is listed like any chat; off
// again, it goes again.
func TestTheAssistantsChatIsHiddenWhileOff(t *testing.T) {
	store := newCopies(t)
	svc, _, a := newAssistant(t, Options{Copies: store})
	other := startChat(t, svc, t.TempDir())
	for _, c := range []*chat{a, other} {
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
		idle(t, c)
	}
	lists := func() (chats, copies, hidden []string) {
		t.Helper()
		list, err := svc.List()
		testcheck.NoErr(t, err)
		for _, r := range list {
			chats = append(chats, r.ID)
		}
		entries, err := svc.ListCopies()
		testcheck.NoErr(t, err)
		for _, e := range entries {
			copies = append(copies, e.Chat)
		}
		h, err := svc.Hidden()
		testcheck.NoErr(t, err)
		for _, r := range h {
			hidden = append(hidden, r.ID)
		}
		return chats, copies, hidden
	}
	check := func(shown bool) {
		t.Helper()
		chats, copies, hidden := lists()
		if !slices.Contains(chats, other.id) || !slices.Contains(copies, other.id) || slices.Contains(hidden, other.id) {
			t.Errorf("the other chat: listed %v, copies %v, hidden %v", chats, copies, hidden)
		}
		if slices.Contains(chats, a.id) != shown || slices.Contains(copies, a.id) != shown || slices.Contains(hidden, a.id) == shown {
			t.Errorf("shown %v: the assistant's listed %v, copies %v, hidden %v", shown, chats, copies, hidden)
		}
	}
	check(false)
	svc.ShowAssistant(true)
	check(true)
	svc.ShowAssistant(false)
	check(false)
	// The chat itself is still there to the assistant.
	if _, err := svc.Get(a.id); err != nil {
		t.Errorf("Get: %v", err)
	}
}

// The agent's Find and its search never list the assistant's sessions:
// they are a chat's own, whether it is shown or not.
func TestTheAssistantsSessionsAreItsChats(t *testing.T) {
	svc, _, a := newAssistant(t, Options{})
	own, err := svc.ownSessions()
	testcheck.NoErr(t, err)
	if !own[a.sid] {
		t.Errorf("own sessions %v lack the assistant's %s", own, a.sid)
	}
}

// A side chat of the assistant's chat closed with its x is kept archived,
// with the assistant's conversation up to it: it is hidden with the
// assistant's chat while the assistant is off.
func TestTheAssistantsSideChatsGoWithIt(t *testing.T) {
	store := newCopies(t)
	svc, _, a := newAssistantOn(t, Options{Copies: store}, &fakeAgent{numberSessions: true})
	svc.ShowAssistant(true)
	testcheck.NoErr(t, svc.Prompt(t.Context(), a.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, a)
	side, err := svc.Fork(t.Context(), a.id)
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, svc.Prompt(t.Context(), side, model.Message{Text: "aside"}, SendIdle))
	idle(t, svc.opened(side))
	kept, err := svc.ArchiveSide(t.Context(), side)
	testcheck.NoErr(t, err)
	listed := func() bool {
		t.Helper()
		list, err := svc.List()
		testcheck.NoErr(t, err)
		return slices.ContainsFunc(list, func(r model.ChatRecord) bool { return r.ID == kept })
	}
	copied := func() bool {
		t.Helper()
		entries, err := svc.ListCopies()
		testcheck.NoErr(t, err)
		return slices.ContainsFunc(entries, func(e CopyEntry) bool { return e.Chat == kept })
	}
	hidden := func() bool {
		t.Helper()
		h, err := svc.Hidden()
		testcheck.NoErr(t, err)
		return slices.ContainsFunc(h, func(r model.ChatRecord) bool { return r.ID == kept })
	}
	if !listed() || hidden() {
		t.Error("the archived side chat isn't listed while the assistant is on")
	}
	svc.ShowAssistant(false)
	if listed() || copied() || !hidden() {
		t.Errorf("off: listed %v, copy listed %v, hidden %v", listed(), copied(), hidden())
	}
}

// While the assistant is off, as at the start, the events of its chat and
// of its side chats, open or kept, stay off the clients (Hides); another
// chat's go. A side chat that opens or is kept while it is off joins
// them before its first event.
func TestTheAssistantsEventsAreHiddenWhileOff(t *testing.T) {
	svc, _, a := newAssistantOn(t, Options{}, &fakeAgent{numberSessions: true})
	other := startChat(t, svc, t.TempDir())
	if !svc.Hides(a.id) || svc.Hides(other.id) {
		t.Errorf("at the start: the assistant's hidden %v, another's %v", svc.Hides(a.id), svc.Hides(other.id))
	}
	svc.ShowAssistant(true)
	testcheck.NoErr(t, svc.Prompt(t.Context(), a.id, model.Message{Text: "hello"}, SendIdle))
	idle(t, a)
	open, err := svc.Fork(t.Context(), a.id)
	testcheck.NoErr(t, err)
	if svc.Hides(a.id) || svc.Hides(open) {
		t.Error("hidden while on")
	}
	svc.ShowAssistant(false)
	if !svc.Hides(a.id) || !svc.Hides(open) || svc.Hides(other.id) {
		t.Errorf("off: the assistant's %v, its side chat's %v, another's %v", svc.Hides(a.id), svc.Hides(open), svc.Hides(other.id))
	}
	testcheck.NoErr(t, svc.Prompt(t.Context(), open, model.Message{Text: "aside"}, SendIdle))
	idle(t, svc.opened(open))
	kept, err := svc.ArchiveSide(t.Context(), open)
	testcheck.NoErr(t, err)
	opened, err := svc.Fork(t.Context(), a.id)
	testcheck.NoErr(t, err)
	if !svc.Hides(kept) || !svc.Hides(opened) {
		t.Errorf("made while off: kept %v, opened %v", svc.Hides(kept), svc.Hides(opened))
	}
	svc.ShowAssistant(true)
	if svc.Hides(a.id) || svc.Hides(kept) || svc.Hides(opened) {
		t.Error("hidden once on again")
	}
}
