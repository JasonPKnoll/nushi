package chats

import (
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/chattext"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// A missed run's offer is a notice of its own after the last item, kept
// in the copy, with Run now naming the schedule's file. A schedule has
// one: its next offer replaces it, another schedule's stays. The asleep
// chat stays asleep and unmarked, and no offer is a day file's line.
func TestARunOfferPerSchedule(t *testing.T) {
	store := newCopies(t)
	svc, agent, c := newAssistant(t, Options{Copies: store})
	turn(t, svc, c, "hello")
	testcheck.NoErr(t, svc.Sleep(c.id))
	agent.mu.Lock()
	launches := agent.launches
	agent.mu.Unlock()

	testcheck.NoErr(t, svc.AddRunOffer(c.id, "morning-prep.md", "Morning prep", "Morning prep did not run at 08:47. Run it now?"))
	testcheck.NoErr(t, svc.AddRunOffer(c.id, "weekly-review.md", "Weekly review", "Weekly review did not run at 17:00. Run it now?"))
	testcheck.NoErr(t, svc.AddRunOffer(c.id, "morning-prep.md", "Morning prep", "Morning prep did not run at 08:50. Run it now?"))

	c.mu.Lock()
	items, asleep := slices.Clone(c.items), c.asleep
	c.mu.Unlock()
	offers := slices.DeleteFunc(slices.Clone(items), func(it model.Item) bool { return it.Status != model.NoticeMissedRun })
	if len(offers) != 2 || items[len(items)-1].ID != offers[1].ID {
		t.Fatalf("items %s", describe(items))
	}
	want := []model.Item{
		{Kind: model.Notice, Status: model.NoticeMissedRun, Scheduled: "Weekly review", Text: "Weekly review did not run at 17:00. Run it now?",
			Options: []model.Option{{ID: "weekly-review.md", Name: "Run now"}}},
		{Kind: model.Notice, Status: model.NoticeMissedRun, Scheduled: "Morning prep", Text: "Morning prep did not run at 08:50. Run it now?",
			Options: []model.Option{{ID: "morning-prep.md", Name: "Run now"}}},
	}
	for i, it := range offers {
		if it.Kind != want[i].Kind || it.Status != want[i].Status || it.Scheduled != want[i].Scheduled || it.Text != want[i].Text || !slices.Equal(it.Options, want[i].Options) {
			t.Errorf("offer %d = %+v", i, it)
		}
		if chattext.Readable(it) {
			t.Errorf("offer %d would be in a day file", i)
		}
	}
	kept, err := store.Read(c.id)
	testcheck.NoErr(t, err)
	keptOffers := slices.DeleteFunc(kept, func(it model.Item) bool { return it.Status != model.NoticeMissedRun })
	if len(keptOffers) != 2 || keptOffers[0].Scheduled != "Weekly review" || keptOffers[1].Text != want[1].Text {
		t.Errorf("copy %s", describe(kept))
	}
	agent.mu.Lock()
	relaunched := agent.launches != launches
	agent.mu.Unlock()
	if !asleep || relaunched || record(t, svc, c.id).Done {
		t.Errorf("asleep %v, relaunched %v, done %v", asleep, relaunched, record(t, svc, c.id).Done)
	}
	for _, bad := range [][3]string{{"", "Morning prep", "x"}, {"m.md", "", "x"}, {"m.md", "Morning prep", ""}} {
		if err := svc.AddRunOffer(c.id, bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("an offer with %q was added", bad)
		}
	}
	if err := svc.AddRunOffer("no-such-chat", "m.md", "Morning prep", "x"); err == nil {
		t.Error("an offer went to no chat")
	}
}
