package chats

import (
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The assistant's chat keeps its copy with Keep transcripts off, and a
// clear, by hand or by age, skips it; another chat's goes as before.
func TestTheAssistantsCopyIsAlwaysKept(t *testing.T) {
	store := newCopies(t)
	off := func() bool { return false }
	svc, _, a := newAssistant(t, Options{Copies: store, CopiesOn: off})
	other := startChat(t, svc, t.TempDir())
	for _, c := range []*chat{a, other} {
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
		idle(t, c)
	}
	if got := copied(t, store, a.id); got != "user:hello" {
		t.Errorf("the assistant's copy with Keep transcripts off: %q", got)
	}
	if store.Has(other.id) {
		t.Error("another chat wrote its copy with Keep transcripts off")
	}

	// With copies on again, the other chat writes one too; Clear all and
	// the clean-up by age leave the assistant's.
	svc2, _, a2 := newAssistant(t, Options{Copies: store})
	other2 := startChat(t, svc2, t.TempDir())
	for _, c := range []*chat{a2, other2} {
		testcheck.NoErr(t, svc2.Prompt(t.Context(), c.id, model.Message{Text: "hello"}, SendIdle))
		idle(t, c)
	}
	svc2.ShowAssistant(true)
	n, _, err := svc2.ClearCopies(t.Context(), []string{a2.id, other2.id})
	testcheck.NoErr(t, err)
	if n != 1 || !store.Has(a2.id) || store.Has(other2.id) {
		t.Errorf("cleared %d: the assistant's there %v, the other's %v", n, store.Has(a2.id), store.Has(other2.id))
	}
	svc2.clearOlder(-time.Hour) // every copy is older than that
	if !store.Has(a2.id) {
		t.Error("the clean-up by age took the assistant's copy")
	}
}

// With Keep transcripts off, the assistant's chat last used long before
// the daemon started stays asleep when shown, on its copy, as any chat
// does with copies on: no agent starts until a message.
func TestTheAssistantsChatStaysAsleepWithoutCopies(t *testing.T) {
	store := newCopies(t)
	off := func() bool { return false }
	sessions := &memSessions{}
	agent := &fakeAgent{}
	o := Options{Sessions: sessions, Scratch: t.TempDir(), Copies: store, CopiesOn: off}
	kinds := []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}}
	svc := newService(t, kinds, o)
	id, err := svc.StartOn(t.Context(), "", t.TempDir(), StartOptions{Assistant: true})
	testcheck.NoErr(t, err)
	turn(t, svc, svc.opened(id), "one")
	svc.Close()

	svc = newService(t, kinds, o)
	t.Cleanup(svc.Close)
	svc.ShowAssistant(true)
	rec := sessions.saved[len(sessions.saved)-1]
	rec.Updated = svc.begun.Add(-2 * time.Hour)
	sessions.stored = []model.ChatRecord{rec}
	before, _, _ := agent.count()
	shows(t, svc, id)
	c := svc.opened(id)
	if launches, _, _ := agent.count(); launches != before || c.agent != nil {
		t.Fatalf("shown, %d launches", launches-before)
	}
	if st := statusOf(t, svc, id); !st.Asleep {
		t.Fatalf("status %+v", st)
	}
}
