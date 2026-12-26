package otherchats

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// Activity yields the chats' activity but skip's, and keeps the window.
func (f *fakeChats) Activity(from, to time.Time, skip string, yield func(model.ChatActivity) bool) error {
	f.windows = append(f.windows, [2]time.Time{from, to})
	for _, a := range f.activity {
		if a.Record.ID != skip && !yield(a) {
			break
		}
	}
	return nil
}

// tokyo is the tests' zone: not the machine's, nor UTC.
var tokyo = time.FixedZone("JST", 9*60*60)

// day is a time on 2026-03-10 in tokyo.
func day(h, m int) time.Time { return time.Date(2026, 3, 10, h, m, 0, 0, tokyo) }

// activitySet is the set with chats_activity on, in tokyo, at 2026-03-11
// 08:00 there, over a chat of two turns, an archived chat, a chat with no
// copy and the caller.
func activitySet(on bool) (*Set, *fakeChats) {
	f := someChats()
	f.activity = []model.ChatActivity{
		{Record: model.ChatRecord{ID: "review", Agent: "ante", Title: "Review the cart", Folder: testcheck.Abs("/work/shop-wt/cart"), HasMessages: true,
			Worktree: &model.Worktree{Path: testcheck.Abs("/work/shop-wt/cart"), Repo: testcheck.Abs("/work/shop")}}, Status: model.Status{Busy: true}, Copy: true, Untimed: 2,
			Turns: []model.TurnActivity{
				{Prompt: &model.Item{Text: "Review the cart's totals", Sent: day(9, 0)}, Reply: &model.Item{Text: "The tax is added twice.", Sent: day(9, 4)}, End: "done"},
				{Prompt: &model.Item{Text: "Fix it", Sent: day(10, 0)}, End: "failed: the model is overloaded"},
			}},
		{Record: model.ChatRecord{ID: "gone", Agent: "claude", Title: "Archived work", Folder: testcheck.Abs("/work/blog"), Archived: true, HasMessages: true}, Copy: true,
			Turns: []model.TurnActivity{{Prompt: &model.Item{Text: "Tidy the notes", Sent: day(11, 30)}, End: "stopped"}}},
		{Record: model.ChatRecord{ID: "old", Agent: "claude", Title: "Fix the footer", Folder: testcheck.Abs("/work/blog"), HasMessages: true}, Status: model.Status{Asleep: true}},
		{Record: model.ChatRecord{ID: "caller", Agent: "claude", Title: "Plan the release"}, Copy: true},
	}
	s := &Set{now: func() time.Time { return time.Date(2026, 3, 11, 8, 0, 0, 0, tokyo) }}
	s.Use(f)
	s.UseDeps(Deps{Zone: func() *time.Location { return tokyo }, ActivityOn: func() bool { return on }})
	return s, f
}

// grantCall calls tool for the caller through the tools service, as an
// agent's call reaches it.
func grantCall(t *testing.T, s *Set, tool, args string) ([]string, string, error) {
	t.Helper()
	svc := tools.New(s)
	key := svc.Key(tools.Grant{Chat: "caller", Agent: "claude"})
	listed, _, err := svc.List(key)
	testcheck.NoErr(t, err)
	var names []string
	for _, tl := range listed {
		names = append(names, tl.Name)
	}
	text, err := svc.Call(t.Context(), key, tool, json.RawMessage(args))
	return names, text, err
}

// While the assistant is on, chats_activity is listed and answers each
// chat's turns in the window, its times in the user's zone; the caller is
// skipped. A date is that day's start in the zone, and to is now when
// left out.
func TestChatsActivity(t *testing.T) {
	s, f := activitySet(true)
	names, text, err := grantCall(t, s, activityTool, `{"from":"2026-03-10","to":"2026-03-11"}`)
	testcheck.NoErr(t, err)
	if !slices.Equal(names, []string{listTool, readTool, activityTool, renameTool, archiveTool, deleteTool, updateTool, sendTool, newTool}) {
		t.Errorf("listed %v", names)
	}
	want := activityAnswer{From: "2026-03-10T00:00:00+09:00", To: "2026-03-11T00:00:00+09:00", Chats: []activityChat{
		{ID: "review", Title: "Review the cart", Agent: "Ante", Folder: testcheck.Abs("/work/shop-wt/cart"), Project: testcheck.Abs("/work/shop"), State: "working", Untimed: 2,
			Turns: []activityTurn{
				{Asked: "2026-03-10T09:00:00+09:00", Prompt: "Review the cart's totals", Replied: "2026-03-10T09:04:00+09:00", Reply: "The tax is added twice.", Ended: "done"},
				{Asked: "2026-03-10T10:00:00+09:00", Prompt: "Fix it", Ended: "failed: the model is overloaded"},
			}},
		{ID: "gone", Title: "Archived work", Agent: "Claude", Folder: testcheck.Abs("/work/blog"), Archived: true, State: "archived",
			Turns: []activityTurn{{Asked: "2026-03-10T11:30:00+09:00", Prompt: "Tidy the notes", Ended: "stopped"}}},
		{ID: "old", Title: "Fix the footer", Agent: "Claude", Folder: testcheck.Abs("/work/blog"), State: "asleep", NoCopy: true},
	}}
	if text != marshal(want) {
		t.Errorf("answered\n%s\nwant\n%s", text, marshal(want))
	}
	if w := f.windows[0]; !w[0].Equal(day(0, 0)) || !w[1].Equal(day(24, 0)) {
		t.Errorf("window %v", w)
	}
	_, _, err = grantCall(t, s, activityTool, `{"from":"2026-03-10T09:30:00Z"}`)
	testcheck.NoErr(t, err)
	if w := f.windows[len(f.windows)-1]; !w[0].Equal(time.Date(2026, 3, 10, 9, 30, 0, 0, time.UTC)) || !w[1].Equal(day(32, 0)) {
		t.Errorf("window %v", w)
	}
}

// While the assistant is off, chats_activity is neither listed nor
// called, as a tool that isn't there.
func TestChatsActivityOff(t *testing.T) {
	s, f := activitySet(false)
	names, _, err := grantCall(t, s, activityTool, `{"from":"2026-03-10"}`)
	if err == nil || slices.Contains(names, activityTool) || len(f.windows) != 0 {
		t.Errorf("listed %v, called: %v, %d windows read", names, err, len(f.windows))
	}
	if _, err := call(t, s, activityTool, `{"from":"2026-03-10"}`); err != errTool { //nolint:errorlint // the very value
		t.Errorf("called directly: %v", err)
	}
	if got := (&Set{}).Tools(tools.Grant{}); got != nil {
		t.Errorf("before Use: %v", got)
	}
}

// Arguments that can't be read, or a to not after from, are refused in
// fixed words, without reading the chats.
func TestChatsActivityRefuses(t *testing.T) {
	s, f := activitySet(true)
	for _, args := range []string{`{}`, `{"from":""}`, `{"from":"yesterday"}`, `{"from":"2026-03-10","until":"2026-03-11"}`,
		`{"from":"2026-03-10","to":"tomorrow"}`, `{"from":"2026-13-01"}`, `{"from":"` + strings.Repeat("9", 65) + `"}`, `{"from":1}`} {
		if _, err := call(t, s, activityTool, args); err != errActivityArgs { //nolint:errorlint // the very value
			t.Errorf("%s: %v", args, err)
		}
	}
	for _, args := range []string{`{"from":"2026-03-10","to":"2026-03-10"}`, `{"from":"2026-03-12"}`} {
		if _, err := call(t, s, activityTool, args); err != errActivityLate { //nolint:errorlint // the very value
			t.Errorf("%s: %v", args, err)
		}
	}
	if len(f.windows) != 0 {
		t.Errorf("read the chats %d times", len(f.windows))
	}
}

// A long prompt and reply are cut, never inside a character, each ending
// with where the rest is.
func TestChatsActivityCutsText(t *testing.T) {
	s, f := activitySet(true)
	prompt, reply := strings.Repeat("\u898b", 700), strings.Repeat("é", 1499)+"😀😀"
	f.activity = []model.ChatActivity{{Record: model.ChatRecord{ID: "long", Agent: "claude", Title: "Long"}, Copy: true,
		Turns: []model.TurnActivity{{Prompt: &model.Item{Text: prompt, Sent: day(9, 0)}, Reply: &model.Item{Text: reply, Sent: day(9, 1)}, End: "done"}}}}
	text, err := call(t, s, activityTool, `{"from":"2026-03-10"}`)
	testcheck.NoErr(t, err)
	var got activityAnswer
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &got))
	turn := got.Chats[0].Turns[0]
	if turn.Prompt != strings.Repeat("\u898b", maxPrompt)+cutMark || turn.Reply != strings.Repeat("é", 1499)+"😀"+cutMark {
		t.Errorf("prompt %d, reply %q", utf8.RuneCountInString(turn.Prompt), turn.Reply[len(turn.Reply)-60:])
	}
	if !utf8.ValidString(text) {
		t.Error("a character was split")
	}
}

// The answer stops at maxActivity characters, a turn at a time, and more
// says to narrow the window.
func TestChatsActivityStopsAtItsSize(t *testing.T) {
	s, f := activitySet(true)
	f.activity = nil
	for i := range 40 {
		var turns []model.TurnActivity
		for range 20 {
			turns = append(turns, model.TurnActivity{Prompt: &model.Item{Text: "Check the build", Sent: day(9, i)},
				Reply: &model.Item{Text: strings.Repeat("The build passed. ", 10), Sent: day(9, i)}, End: "done"})
		}
		f.activity = append(f.activity, model.ChatActivity{Record: model.ChatRecord{ID: "c" + string(rune('A'+i)), Agent: "claude", Title: "Build"}, Copy: true, Turns: turns})
	}
	text, err := call(t, s, activityTool, `{"from":"2026-03-10"}`)
	testcheck.NoErr(t, err)
	var got activityAnswer
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &got))
	if n := utf8.RuneCountInString(text); n > maxActivity || n < maxActivity-1000 || !strings.Contains(got.More, "narrower window") || len(got.Chats) >= 40 {
		t.Errorf("%d characters, %d chats, more %q", n, len(got.Chats), got.More)
	}
	f.activity = f.activity[:2]
	f.activity = append(f.activity, model.ChatActivity{Record: model.ChatRecord{ID: "late", Agent: "claude", Title: "Late"}, Unread: true})
	text, err = call(t, s, activityTool, `{"from":"2026-03-10"}`)
	testcheck.NoErr(t, err)
	got = activityAnswer{}
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &got))
	if last := got.Chats[len(got.Chats)-1]; !last.Skipped || last.NoCopy || !strings.Contains(got.More, "marked skipped are listed without their turns") {
		t.Errorf("skipped %+v, more %q", last, got.More)
	}
}

// A turn another chat's message started says so, with that chat, and
// the note that a turn there ended says how it ended (ADR 0170).
func TestChatsActivityFromAChat(t *testing.T) {
	s, f := activitySet(true)
	f.activity = []model.ChatActivity{{Record: model.ChatRecord{ID: "seeds", Agent: "claude", Title: "Seed list", Folder: testcheck.Abs("/work/garden"), HasMessages: true}, Copy: true,
		Turns: []model.TurnActivity{
			{Prompt: &model.Item{Text: "Update the seed list.", Sent: day(3, 0), FromChat: &model.FromChat{ID: "asst", Title: "Assistant"}}, End: "done"},
			{Prompt: &model.Item{Sent: day(3, 9), FromChat: &model.FromChat{ID: "prices", Title: "Price labels", Ended: model.ChatEndedDone}}, End: "done"},
		}}}
	_, text, err := grantCall(t, s, activityTool, `{"from":"2026-03-10","to":"2026-03-11"}`)
	testcheck.NoErr(t, err)
	if !strings.Contains(text, `"from_chat":{"id":"asst","title":"Assistant"},"prompt":"Update the seed list."`) ||
		!strings.Contains(text, `"from_chat":{"id":"prices","title":"Price labels","turn_ended":"done"},"prompt":""`) {
		t.Errorf("got %s", text)
	}
}
