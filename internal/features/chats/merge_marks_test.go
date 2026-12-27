package chats

import (
	"slices"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// reopenedDiffering has c's agent hold a history its copy shares nothing
// with, reloads c (a replay merged with the copy, as after a restart), and
// returns its items once reopened.
func reopenedDiffering(t *testing.T, svc *Service, agent *fakeAgent, c *chat) []model.Item {
	t.Helper()
	agent.updates = []acp.SessionUpdate{chunk("a1", "Hello.")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)
	agent.mu.Lock()
	agent.history = []acp.SessionUpdate{chunk("z1", "A session from elsewhere.")}
	agent.mu.Unlock()
	testcheck.NoErr(t, svc.Reload(c.id))
	eventually(t, c, func() bool { return c.agent != nil && !c.busyLocked() })
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.items)
}

func hasMergeMark(items []model.Item) bool {
	return slices.ContainsFunc(items, func(it model.Item) bool {
		return it.Kind == model.Notice && (it.Status == model.NoticeHistoryDiffers || it.Status == model.NoticeCompacted)
	})
}

// The assistant's chat draws no merge marks: its copy and the replay of a
// fresh session are one conversation. Any other chat still draws them.
func TestNoMergeMarksInTheAssistantsChat(t *testing.T) {
	store := newCopies(t)
	svc, agent, c := newAssistant(t, Options{Copies: store})
	items := reopenedDiffering(t, svc, agent, c)
	if hasMergeMark(items) || !slices.ContainsFunc(items, func(it model.Item) bool { return it.ID == "z1" }) {
		t.Errorf("the assistant's chat: %s", describe(items))
	}

	svc, agent, other, _, _ := newCopyingChat(t)
	if items := reopenedDiffering(t, svc, agent, other); !hasMergeMark(items) {
		t.Errorf("another chat lost its mark: %s", describe(items))
	}
}
