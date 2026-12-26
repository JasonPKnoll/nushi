package chats

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/transcripts"
)

// restarted is the chats service again, as after a daemon restart: the
// chat as stored, the same copies, the same agent (its history replays).
func restarted(t *testing.T, agent *fakeAgent, c *chat, store *transcripts.Store) *Service {
	t.Helper()
	c.mu.Lock()
	sess := c.record
	c.mu.Unlock()
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}}, Options{Sessions: &memSessions{stored: []model.ChatRecord{sess}}, Scratch: t.TempDir(), Copies: store})
	return svc
}

// reopened is the chat after a restart, once its agent replayed it.
func reopened(t *testing.T, svc *Service, id string) *chat {
	t.Helper()
	_, err := svc.Get(id)
	testcheck.NoErr(t, err)
	c := svc.opened(id)
	eventually(t, c, func() bool { return !c.busyLocked() && c.agent != nil })
	return c
}

// shown is what the chat shows, from its copy while its items are let go.
func shown(c *chat) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inCopy {
		items, err := c.copyItemsLocked()
		if err != nil {
			return err.Error()
		}
		return describe(items)
	}
	return describe(c.items)
}

func summaryChunk() acp.SessionUpdate {
	return acp.SessionUpdate{SessionUpdate: "user_message_chunk", UserMessageChunk: &acp.ContentChunk{MessageID: "sum",
		Content: acp.ContentBlock{Text: &acp.TextContent{Text: "This session is being continued from a previous conversation that ran out of context. Summary: …"}}}}
}

func userChunk(id, text string) acp.SessionUpdate {
	return acp.SessionUpdate{SessionUpdate: "user_message_chunk", UserMessageChunk: &acp.ContentChunk{MessageID: acp.MessageID(id),
		Content: acp.ContentBlock{Text: &acp.TextContent{Text: text}}}}
}

// After a restart the chat shows its copy at once, and once the agent
// replayed the session, still each item once; the copy stays as it was.
func TestReopenShowsWhatBothHaveOnce(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	turn := func(text string, updates ...acp.SessionUpdate) {
		agent.updates = updates
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: text}, SendIdle))
		idle(t, c)
	}
	turn("one", chunk("m1", "a"), toolCall("t1", "completed"))
	turn("two", chunk("m2", "b"))
	want := "user:one agent:m1 tool:t1 user:two agent:m2"
	if got := copied(t, store, c.id); got != want {
		t.Fatalf("copy %s", got)
	}

	svc2 := restarted(t, agent, c, store)
	looked, err := svc2.lookup(c.id)
	testcheck.NoErr(t, err)
	if got := shown(looked); got != want {
		t.Fatalf("before the agent replays: %s", got)
	}
	c2 := reopened(t, svc2, c.id)
	if got := shown(c2); got != want {
		t.Errorf("after the replay: %s", got)
	}
	if got := copied(t, store, c.id); got != want {
		t.Errorf("copy after the replay: %s", got)
	}

	// Reloading merges the replay the same way.
	testcheck.NoErr(t, svc2.Reload(c.id))
	eventually(t, c2, func() bool { return !c2.busyLocked() && c2.agent != nil })
	if got := shown(c2); got != want {
		t.Errorf("after a reload: %s", got)
	}
}

// A message Nushi never saw gets its time from the agent's own files, and
// the copy keeps it; one Nushi saw keeps its own.
func TestReopenDatesMessagesFromTheAgentsFiles(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	agent.updates = []acp.SessionUpdate{chunk("m1", "a")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)
	c.mu.Lock()
	c.items[slices.IndexFunc(c.items, func(it model.Item) bool { return it.Kind == model.UserMessage })].Sent = time.Time{} // as from before Nushi kept times
	c.unsaved[c.items[0].ID] = true
	c.copyLocked(true)
	c.mu.Unlock()

	at := time.Date(2026, 10, 25, 1, 2, 3, 0, time.UTC)
	agent.history = []acp.SessionUpdate{userChunk("u0", "before"), chunk("m0", "older"), userChunk("u1", "one"), chunk("m1", "a")}
	c.mu.Lock()
	sess := c.record
	own := c.items[slices.IndexFunc(c.items, func(it model.Item) bool { return it.ID == "m1" })].Sent
	c.mu.Unlock()
	asked := make(chan string, 1)
	times := func(sid, _ string) map[string]time.Time {
		asked <- sid
		return map[string]time.Time{"u0": at, "m0": at.Add(time.Minute), "u1": at.Add(2 * time.Minute), "m1": at}
	}
	again := newService(t, []Kind{{Harness: struct {
		testHarness
		messageTimes
	}{testHarness{Name: "claude", Title: "Claude"}, times}, Launch: agent.launch}},
		Options{Sessions: &memSessions{stored: []model.ChatRecord{sess}}, Scratch: t.TempDir(), Copies: store})
	t.Cleanup(again.Close)
	back := reopened(t, again, c.id)
	if got := <-asked; got != sess.SessionID {
		t.Errorf("asked of %s, want %s", got, sess.SessionID)
	}
	byID, byText := map[string]time.Time{}, map[string]time.Time{}
	back.mu.Lock()
	for _, it := range back.items {
		byID[it.ID], byText[it.Text] = it.Sent, it.Sent
	}
	back.mu.Unlock()
	if !byText["one"].Equal(at.Add(2 * time.Minute)) { // the copy has it by an id of Nushi's
		t.Errorf("a message with Nushi's id at %v", byText["one"])
	}
	if !byID["u0"].Equal(at) || !byID["m0"].Equal(at.Add(time.Minute)) {
		t.Errorf("replayed messages at %v, %v", byID["u0"], byID["m0"])
	}
	if !byID["m1"].Equal(own) {
		t.Errorf("a message Nushi saw is at %v, want its own %v", byID["m1"], own)
	}
	copied, err := store.Read(c.id)
	testcheck.NoErr(t, err)
	kept := 0
	for _, it := range copied {
		if it.ID == "m0" && it.Sent.Equal(at.Add(time.Minute)) {
			kept++
		}
	}
	if kept != 1 {
		t.Errorf("the copy has m0's time %d times, want 1", kept)
	}
}

// A replay's own time for a message (model.SentMeta) is kept.
func TestReplayTellsWhenAMessageWasSent(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	dated := chunk("m0", "older")
	dated.AgentMessageChunk.Meta = map[string]any{model.SentMeta: "2026-10-25T01:02:03Z"}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)

	agent.history = []acp.SessionUpdate{dated}
	back := reopened(t, restarted(t, agent, c, store), c.id)
	back.mu.Lock()
	defer back.mu.Unlock()
	i := back.indexLocked("m0")
	if i < 0 || !back.items[i].Sent.Equal(time.Date(2026, 10, 25, 1, 2, 3, 0, time.UTC)) {
		t.Errorf("replayed items %s, m0 at index %d", describe(back.items), i)
	}
}

func TestReopenAfterACompaction(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	turn := func(text string, updates ...acp.SessionUpdate) {
		agent.updates = updates
		testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: text}, SendIdle))
		idle(t, c)
	}
	turn("one", chunk("m1", "a"))
	turn("two", chunk("m2", "b"))
	turn("/compact", acp.SessionUpdate{SessionUpdate: "tool_call", ToolCall: &acp.ToolCall{ToolCallID: "c1", Title: "Compact conversation", Kind: "think", Status: "completed",
		Meta: map[string]any{"claudeCode": map[string]any{"toolName": "compact"}}}})
	turn("three", chunk("m3", "c"))
	agent.history = []acp.SessionUpdate{summaryChunk(), chunk("m2", "b"), userChunk("r3", "three"), chunk("m3", "c")}

	c2 := reopened(t, restarted(t, agent, c, store), c.id)
	if got := shown(c2); got != "user:one agent:m1 user:two notice:compacted agent:m2 user:/compact tool:c1 user:three agent:m3" {
		t.Fatalf("shown %s", got)
	}
	if got := copied(t, store, c.id); got != "user:one agent:m1 user:two agent:m2 user:/compact tool:c1 user:three agent:m3" {
		t.Errorf("copy %s", got)
	}
	c2.mu.Lock()
	mark := c2.items[3]
	c2.mu.Unlock()
	if mark.Title != "Compacted here" || mark.Text == "" {
		t.Errorf("the mark %+v", mark)
	}
}

// An archived chat shows its copy after a restart, its agent not started.
func TestArchivedChatShowsItsCopy(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	agent.updates = []acp.SessionUpdate{chunk("m1", "a")}
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "one"}, SendIdle))
	idle(t, c)
	c.mu.Lock()
	c.items[slices.IndexFunc(c.items, func(it model.Item) bool { return it.Kind == model.UserMessage })].Sent = time.Time{} // as from before Nushi kept times
	c.unsaved[c.items[0].ID] = true
	c.copyLocked(true)
	c.mu.Unlock()
	testcheck.NoErr(t, svc.Archive(c.id, true))
	launches, _, _ := agent.count()

	svc2 := restarted(t, agent, c, store)
	_, err := svc2.Get(c.id)
	testcheck.NoErr(t, err)
	if got := shown(svc2.opened(c.id)); got != "user:one agent:m1" {
		t.Errorf("archived: %s", got)
	}
	if now, _, _ := agent.count(); now != launches {
		t.Error("an archived chat started its agent")
	}
}

// slowCopies holds a read of chat until held is closed.
type slowCopies struct {
	Copies
	chat    string
	reading chan struct{}
	held    chan struct{}
}

func (s *slowCopies) Read(chat string) ([]model.Item, error) {
	if chat == s.chat {
		close(s.reading)
		<-s.held
	}
	return s.Copies.Read(chat)
}

// A stored chat's copy is read with only that chat locked: another chat
// is looked up meanwhile, and the chat itself, found again, is the one
// being read, its transcript there once its lock is had.
func TestLookupReadsTheCopyOutsideTheServiceLock(t *testing.T) {
	store := copiesAt(t, t.TempDir())
	testcheck.NoErr(t, store.Append("slow", []model.Item{{ID: "m1", Kind: model.AgentMessage, Text: "kept"}}, []string{""}))
	copies := &slowCopies{Copies: store, chat: "slow", reading: make(chan struct{}), held: make(chan struct{})}
	stored := []model.ChatRecord{{ID: "slow", Agent: "claude", Archived: true}, {ID: "fast", Agent: "claude", Archived: true}}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}}}, Options{Sessions: &memSessions{stored: stored}, Scratch: t.TempDir(), Copies: copies})
	first := make(chan *chat)
	go func() {
		c, _ := svc.lookup("slow")
		first <- c
	}()
	<-copies.reading
	fast := make(chan error)
	go func() {
		_, err := svc.lookup("fast")
		fast <- err
	}()
	select {
	case err := <-fast:
		testcheck.NoErr(t, err)
	case <-time.After(5 * time.Second):
		close(copies.held)
		t.Fatal("another chat's lookup waited for the copy")
	}
	again, err := svc.find("slow") // lookup would wait for the read
	testcheck.NoErr(t, err)
	close(copies.held)
	if c := <-first; c != again {
		t.Fatal("two chats for one id")
	}
	if got := shown(again); got != "agent:m1" {
		t.Errorf("shown: %s", got)
	}
}

// A chat's record and folder come from what's stored, as the chat would
// have them, without opening it (its copy isn't read); an open one's from
// the chat.
func TestRecordOpensNothing(t *testing.T) {
	folder := t.TempDir()
	wt := &model.Worktree{Repo: folder, Path: folder, Branch: "nushi/a"} // stored before Told
	stored := []model.ChatRecord{{ID: "c1", SessionID: "s1", Agent: "claude", Folder: folder, Worktree: wt}, {ID: "c2", Agent: "claude", Archived: true}}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude"}}}, Options{Sessions: &memSessions{stored: stored}, Scratch: t.TempDir()})
	sess, err := svc.Session("c1")
	testcheck.NoErr(t, err)
	if sess.Worktree.Told != "nushi/a" || sess.SessionID != "s1" {
		t.Errorf("record %+v", sess)
	}
	if got, err := svc.Folder("c1"); err != nil || got != folder {
		t.Errorf("folder %q, %v", got, err)
	}
	if _, err := svc.Folder("c2"); err == nil {
		t.Error("an archived chat's folder")
	}
	if _, err := svc.Session("c3"); err == nil {
		t.Error("a chat that isn't stored")
	}
	if len(svc.chats) != 0 {
		t.Errorf("opened %d chats", len(svc.chats))
	}
	c, err := svc.lookup("c1")
	testcheck.NoErr(t, err)
	c.mu.Lock()
	c.record.Title = "open"
	c.mu.Unlock()
	if sess, err := svc.Session("c1"); err != nil || sess.Title != "open" {
		t.Errorf("an open chat's record: %+v, %v", sess, err)
	}
}

// A chat opened from the agent's sessions is the one found by its id while
// it replays: its title can list it by then, and a second chat would start
// a second agent.
func TestAnOpeningChatIsFoundWhileItReplays(t *testing.T) {
	agent := &fakeAgent{loadGate: make(chan struct{})}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}}, Options{Scratch: t.TempDir()})
	t.Cleanup(svc.Close)
	opened := make(chan string, 1)
	go func() {
		id, err := svc.Open(context.Background(), "claude", t.TempDir(), "s9", "Old")
		if err != nil {
			t.Error(err)
		}
		opened <- id
	}()
	if !testcheck.Eventually(func() bool {
		svc.mu.Lock()
		defer svc.mu.Unlock()
		return len(svc.chats) == 1
	}) {
		t.Error("not among the chats as it replays")
	}
	close(agent.loadGate)
	id := <-opened
	if c, err := svc.lookup(id); err != nil || c != svc.opened(id) {
		t.Errorf("found %v, %v", c, err)
	}
}

// A folder that's gone leaves nothing waiting for a replay: what the chat's
// next agent says shows.
func TestAGoneFolderLeavesNoReplayGoing(t *testing.T) {
	agent := &fakeAgent{}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}}, Options{Scratch: t.TempDir()})
	t.Cleanup(svc.Close)
	dir := t.TempDir()
	folder := filepath.Join(dir, "gone")
	testcheck.NoErr(t, os.Mkdir(folder, 0o700))
	c := startChat(t, svc, folder)
	testcheck.NoErr(t, os.Remove(folder))
	if _, err := svc.load(t.Context(), c); err == nil {
		t.Fatal("loaded a chat whose folder is gone")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.replaying {
		t.Error("still waiting for a replay")
	}
}

// A message sent to a chat opened from the agent's sessions while it
// replays waits, queued, and goes once the chat has settled on its mode,
// as for a new chat or a fork: it isn't left in the queue for good.
func TestAMessageQueuedWhileAChatOpensGoes(t *testing.T) {
	agent := &fakeAgent{loadGate: make(chan struct{}), entered: make(chan string, 1), updates: []acp.SessionUpdate{chunk("m1", "ok")}}
	svc := newService(t, []Kind{{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: agent.launch}}, Options{Scratch: t.TempDir()})
	t.Cleanup(svc.Close)
	opened := make(chan error, 1)
	go func() {
		_, err := svc.Open(context.Background(), "claude", t.TempDir(), "s9", "Old")
		opened <- err
	}()
	<-agent.entered // its replay waits
	svc.mu.Lock()
	var c *chat
	for _, opening := range svc.chats {
		c = opening
	}
	svc.mu.Unlock()
	testcheck.NoErr(t, svc.Prompt(t.Context(), c.id, model.Message{Text: "hi"}, SendIdle))
	close(agent.loadGate)
	testcheck.NoErr(t, <-opened)
	eventually(t, c, func() bool { return !c.busyLocked() && len(c.queue) == 0 && c.started.IsZero() })
	if got := texts(c); !slices.Contains(got, "agent:ok") {
		t.Errorf("items %q", got)
	}
}

// A copy written while Codex's agent replayed a message's picture as text
// has the message twice, the second with megabytes of base64: read back it
// shows once, in every view of a chat not awake, and the reopen writes the
// copy without it. A message of a session begun elsewhere, which the copy
// has only so, keeps its words and takes its picture from the replay; one
// that was a picture alone comes back with the replay.
func TestACopysPicturesAsTextAreLeftOut(t *testing.T) {
	svc, agent, c, store, _ := newCopyingChat(t)
	asText := func(id, text string) model.Item {
		return model.Item{ID: id, Kind: model.UserMessage, Text: text + "[@image](data:image/png;base64," + strings.Repeat("iVBO", 1000) + ")"}
	}
	said := func(id string) model.Item { return model.Item{ID: id, Kind: model.AgentMessage, Text: "ok " + id} }
	picture := []model.Image{pastedPNG}
	typed := "why does it say [@image](data:image/png;base64,iVBO) here?"
	doubled := []model.Item{
		{ID: "item-1", Kind: model.UserMessage, Text: "is this oven hot?", Images: picture}, asText("u1", "is this oven hot?"), said("m1"),
		{ID: "item-2", Kind: model.UserMessage, Images: picture}, asText("u2", ""), said("m2"),
		asText("u3", "and this loaf?"), said("m3"),
		asText("u4", ""), said("m4"),
		asText("u6", "is this oven hot?"), said("m6"), // sent again in a terminal
		{ID: "item-3", Kind: model.UserMessage, Text: typed}, said("m5"),
	}
	testcheck.NoErr(t, store.Replace(c.id, doubled))
	c.mu.Lock()
	c.record.HasMessages, c.record.Updated = true, time.Time{} // last used long ago: asleep
	c.mu.Unlock()
	want := "user:is this oven hot? agent:m1 user: agent:m2 user:and this loaf? agent:m3 agent:m4 user:is this oven hot? agent:m6 user:" + typed + " agent:m5"

	svc.Close()
	svc2 := restarted(t, agent, c, store)
	t.Cleanup(svc2.Close)
	s := look(t, svc2, c.id, 6)
	if got := describe(s.items()); got != want {
		t.Errorf("its pages show %s", got)
	}
	if got := describe(s.Whole.Items); got != want {
		t.Errorf("its snapshot shows %s", got)
	}

	image := func(id string) acp.SessionUpdate {
		return acp.SessionUpdate{SessionUpdate: "user_message_chunk", UserMessageChunk: &acp.ContentChunk{MessageID: acp.MessageID(id),
			Content: acp.ContentBlock{Image: &acp.ImageContent{MimeType: pastedPNG.MimeType, Data: base64.StdEncoding.EncodeToString(pastedPNG.Data)}}}}
	}
	agent.history = []acp.SessionUpdate{
		userChunk("u1", "is this oven hot?"), image("u1"), chunk("m1", "ok m1"), image("u2"), chunk("m2", "ok m2"),
		userChunk("u3", "and this loaf?"), image("u3"), chunk("m3", "ok m3"), image("u4"), chunk("m4", "ok m4"),
		userChunk("u6", "is this oven hot?"), image("u6"), chunk("m6", "ok m6"), userChunk("u5", typed), image("u5"), chunk("m5", "ok m5"),
	}
	c.mu.Lock()
	c.record.Updated = time.Now() // reopened when shown
	c.mu.Unlock()
	svc2.Close()
	svc3 := restarted(t, agent, c, store)
	t.Cleanup(svc3.Close)
	reopened(t, svc3, c.id)
	kept, err := store.Read(c.id)
	testcheck.NoErr(t, err)
	if got, want := describe(kept), strings.Replace(want, "agent:m3 agent:m4", "agent:m3 user: agent:m4", 1); got != want {
		t.Errorf("the copy after the replay: %s", got)
	}
	for _, it := range kept {
		want := 1
		if it.Text == typed {
			want = 0 // as it was sent
		}
		if it.Kind == model.UserMessage && len(it.Images) != want {
			t.Errorf("%s has %d pictures after the replay, want %d", it.ID, len(it.Images), want)
		}
	}
}

// A reopen whose replay has nothing the copy lacks still writes the copy
// without the picture as text, whether that takes a message out or only
// cuts one.
func TestAReopenDropsAPictureAsTextFromTheCopy(t *testing.T) {
	asked := model.Item{ID: "u1", Kind: model.UserMessage, Text: "is this oven hot?[@image](data:image/png;base64,iVBO)"}
	said := model.Item{ID: "m1", Kind: model.AgentMessage, Text: "ok"}
	for name, items := range map[string][]model.Item{
		"beside the one sent": {{ID: "item-1", Kind: model.UserMessage, Text: "is this oven hot?", Images: []model.Image{pastedPNG}}, asked, said},
		"alone":               {asked, said},
	} {
		t.Run(name, func(t *testing.T) {
			_, agent, c, store, _ := newCopyingChat(t)
			turn(t, c.svc, c, "one") // used just now, so shown it reopens
			testcheck.NoErr(t, store.Replace(c.id, items))
			agent.history = []acp.SessionUpdate{userChunk("u1", "is this oven hot?"), chunk("m1", "ok")}
			svc := restarted(t, agent, c, store)
			t.Cleanup(svc.Close)
			reopened(t, svc, c.id)
			if got := copied(t, store, c.id); got != "user:is this oven hot? agent:m1" {
				t.Errorf("the copy after the replay: %s", got)
			}
		})
	}
}
