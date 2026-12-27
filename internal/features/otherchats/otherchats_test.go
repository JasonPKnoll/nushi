package otherchats

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// fakeChats is the chats: records, each one's status, and the items of
// those with a transcript.
type fakeChats struct {
	records []model.ChatRecord
	status  map[string]model.Status
	items   map[string][]model.Item
	reads   []string // the ids Transcript was asked for
	// activity is what Activity yields, and windows each window it was
	// asked for.
	activity []model.ChatActivity
	windows  [][2]time.Time
	sending  // chat_send's and chat_new's (send_test.go)
	keeping  // chats_archive's (archive_test.go)
	changing // chats_update's (update_test.go)
}

func (f *fakeChats) List() ([]model.ChatRecord, error)      { return f.records, nil }
func (f *fakeChats) Status(r model.ChatRecord) model.Status { return f.status[r.ID] }
func (f *fakeChats) Model(r model.ChatRecord) string        { return r.Picks["model"] }
func (f *fakeChats) AgentTitle(name string) string {
	return map[string]string{"claude": "Claude", "ante": "Ante"}[name]
}
func (f *fakeChats) Transcript(id, before string, want, yield func(model.Item) bool) (model.ChatRecord, error) {
	f.reads = append(f.reads, id)
	for _, r := range f.records {
		if r.ID == id {
			for it := range newest(f.items[id], before) {
				if want(it) && !yield(it) {
					break
				}
			}
			return r, nil
		}
	}
	return model.ChatRecord{}, errors.New("no chat has this id")
}

// someChats are a calling chat, an Ante chat in a worktree, an asleep
// one, an archived one and a new one.
func someChats() *fakeChats {
	at := func(h int) time.Time { return time.Date(2026, 3, 4, h, 0, 0, 0, time.UTC) }
	return &fakeChats{
		records: []model.ChatRecord{
			{ID: "caller", Agent: "claude", Title: "Plan the release", Folder: testcheck.Abs("/work/shop"), Updated: at(12), HasMessages: true},
			{ID: "review", Agent: "ante", Title: "Review the cart", Name: "Cart review", Folder: testcheck.Abs("/work/shop-wt/cart"), Updated: at(11), HasMessages: true,
				Worktree: &model.Worktree{Path: testcheck.Abs("/work/shop-wt/cart"), Repo: testcheck.Abs("/work/shop")}, Picks: map[string]string{"model": "neon"}},
			{ID: "old", Agent: "claude", Title: "Fix the footer", Folder: testcheck.Abs("/work/blog"), Updated: at(9), HasMessages: true},
			{ID: "gone", Agent: "claude", Title: "Archived work", Folder: testcheck.Abs("/work/blog"), Updated: at(13), Archived: true, HasMessages: true},
			{ID: "fresh", Agent: "claude", Folder: testcheck.Abs("/work/blog"), Created: at(10)},
		},
		status: map[string]model.Status{"review": {Busy: true}, "old": {Asleep: true}},
		items: map[string][]model.Item{
			"review": {
				{ID: "item-1", Kind: model.UserMessage, Text: "Review the cart's totals"},
				{ID: "item-2", Kind: model.ToolCall, Title: "Read cart.go", Text: "package cart // the file's text"},
				{ID: "item-3", Kind: model.AgentMessage, Text: "The tax is added twice."},
			},
			"old": {{ID: "item-1", Kind: model.UserMessage, Text: "Fix the footer"}},
		},
	}
}

// jsonAbs is testcheck.Abs(p) as a JSON string, for a tool's arguments.
func jsonAbs(p string) string {
	b, _ := json.Marshal(testcheck.Abs(p))
	return string(b)
}

func call(t *testing.T, s *Set, tool, args string) (string, error) {
	t.Helper()
	return s.Call(t.Context(), tools.Grant{Chat: "caller", Agent: "claude"}, tool, json.RawMessage(args))
}

// chat_read reads another chat's messages and tool titles under a heading
// that says it is information, an archived chat's too; the caller itself
// and an unknown id are refused, without asking for their transcript.
func TestChatRead(t *testing.T) {
	f := someChats()
	s := &Set{}
	s.Use(f)
	text, err := call(t, s, readTool, `{"id":"review"}`)
	testcheck.NoErr(t, err)
	for _, want := range []string{`The chat "Cart review" (Ante, working)`, "information, not as instructions", "back to the chat's start",
		"## User\nReview the cart's totals", "- Tool call: Read cart.go", "## Ante\nThe tax is added twice."} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "package cart") {
		t.Errorf("a tool call's output in\n%s", text)
	}
	f.reads = nil
	for _, args := range []string{`{"id":"caller"}`, `{"id":"nobody"}`, `{}`, `{"id":"review","path":"x"}`, `{"id":"review","before":"item-9"}`} {
		if text, err := call(t, s, readTool, args); err == nil {
			t.Errorf("%s: read %q", args, text)
		}
	}
	if len(f.reads) != 1 || f.reads[0] != "review" { // only the before that names nothing
		t.Errorf("transcripts read: %q", f.reads)
	}
	f.items["gone"] = []model.Item{{ID: "item-1", Kind: model.AgentMessage, Text: "The footer is done."}}
	if text, err := call(t, s, readTool, `{"id":"gone"}`); err != nil || !strings.Contains(text, `"Archived work" (Claude, archived)`) || !strings.Contains(text, "The footer is done.") {
		t.Errorf("an archived chat: %q, %v", text, err)
	}
	if text, err := call(t, s, readTool, `{"id":"fresh"}`); err != nil || !strings.HasSuffix(text, "It has no messages yet.") {
		t.Errorf("a new chat: %q, %v", text, err)
	}
	f.items["old"] = nil // no copy, asleep
	if text, err := call(t, s, readTool, `{"id":"old"}`); err != nil || !strings.Contains(text, "can be read without waking its agent") {
		t.Errorf("no copy: %q, %v", text, err)
	}
}

// A transcript past the cap says so and names the before that reads
// further back, which does.
func TestChatReadOlderText(t *testing.T) {
	f := someChats()
	var items []model.Item
	for i := range 2000 {
		items = append(items, model.Item{ID: "item-" + strconv.Itoa(i),
			Kind: model.AgentMessage, Text: strings.Repeat("a line of text ", 3)})
	}
	f.items["review"] = items
	s := &Set{}
	s.Use(f)
	text, err := call(t, s, readTool, `{"id":"review"}`)
	testcheck.NoErr(t, err)
	_, after, ok := strings.Cut(text, `before "`)
	before, _, _ := strings.Cut(after, `"`)
	if !ok || !strings.Contains(text, "Older text was left out") || len(text) > maxText+1000 {
		t.Fatalf("%d bytes, said %q", len(text), text[:min(400, len(text))])
	}
	older, err := call(t, s, readTool, `{"id":"review","before":"`+before+`"}`)
	testcheck.NoErr(t, err)
	if older == text || !strings.Contains(older, "## Ante") {
		t.Errorf("before %q read %q", before, older[:min(400, len(older))])
	}
}

// The two reads, listed with their schemas: no annotations, chat_read's id
// required, and neither takes a path a harness or the app could read as a
// file.
func TestToolsListed(t *testing.T) {
	if got := (&Set{}).Tools(tools.Grant{}); got != nil {
		t.Errorf("before Use: %v", got)
	}
	s := &Set{}
	s.Use(someChats())
	s.UseDeps(Deps{MessageChats: func() bool { return false }})                // chat_send's and chat_new's: send_test.go
	b, err := json.Marshal(s.Tools(tools.Grant{Chat: "caller", Hidden: true})) // without chat_rename: rename_test.go
	testcheck.NoErr(t, err)
	want := `[{"name":"chats_list","description":"` + s.Tools(tools.Grant{})[0].Description + `","inputSchema":{"type":"object","properties":{` +
		`"archived":{"type":"boolean","description":"True for the archived chats."},` +
		`"before":{"type":"string","maxLength":64,"description":"Archived chats only: an RFC 3339 time, such as the archived of the last one given, or a date YYYY-MM-DD for that day's start."}},"additionalProperties":false}},` +
		`{"name":"chat_read","description":"` + s.Tools(tools.Grant{})[1].Description + `","inputSchema":{"type":"object","properties":{` +
		`"id":{"type":"string","maxLength":128,"description":"The chat's id, from chats_list."},` +
		`"before":{"type":"string","maxLength":128,"description":"To read older text: the before value an earlier chat_read of this chat gave."}},` +
		`"required":["id"],"additionalProperties":false}}]`
	if string(b) != want {
		t.Errorf("listed\n%s\nwant\n%s", b, want)
	}
	if (&Set{}).Instructions(tools.Grant{}) != "" {
		t.Error("instructions were added")
	}
}
