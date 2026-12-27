package otherchats

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// chats_list lists every chat but the caller and the archived, newest
// change first, each with its agent, model, folder, project and state in
// the app's words.
func TestChatsList(t *testing.T) {
	s := &Set{}
	s.Use(someChats())
	text, err := call(t, s, listTool, `{}`)
	testcheck.NoErr(t, err)
	var got struct{ Chats []listed }
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &got))
	want := []listed{
		{ID: "review", Title: "Cart review", Agent: "Ante", Model: "neon", Folder: testcheck.Abs("/work/shop-wt/cart"), Project: testcheck.Abs("/work/shop"), State: "working", Updated: "2026-03-04T11:00:00Z"},
		{ID: "fresh", Title: "", Agent: "Claude", Folder: testcheck.Abs("/work/blog"), State: "new", Updated: "2026-03-04T10:00:00Z"},
		{ID: "old", Title: "Fix the footer", Agent: "Claude", Folder: testcheck.Abs("/work/blog"), State: "asleep", Updated: "2026-03-04T09:00:00Z"},
	}
	if testcheck.JSON(t, got.Chats) != testcheck.JSON(t, want) {
		t.Errorf("listed\n%s\nwant\n%s", text, testcheck.JSON(t, want))
	}
	for _, args := range []string{`{"all":true}`, `{"before":"2026-03-04"}`, `{"archived":true,"before":"last week"}`} {
		if _, err := call(t, s, listTool, args); !errors.Is(err, errListArgs) {
			t.Errorf("%s: %v", args, err)
		}
	}
}

// What a chat has beyond the usual is listed where it has it, and the two
// states a tidy-up goes by are told apart from finished work: unread and
// failed, seen or not.
func TestChatsListSaysWhatAChatHas(t *testing.T) {
	f := someChats()
	f.records = []model.ChatRecord{
		{ID: "oven", Agent: "claude", Title: "Oven timer", Folder: testcheck.Abs("/work/shop-wt/oven"), HasMessages: true, Pin: 2, Color: "amber", StartedBy: "caller", Done: true,
			Worktree: &model.Worktree{Path: testcheck.Abs("/work/shop-wt/oven"), Repo: testcheck.Abs("/work/shop"), Branch: "nushi/oven-timer"},
			GitHub:   &model.ChatGitHub{Host: "github.com", Repo: "garden/bakery-site", Number: 12, Pull: true},
			Pulls:    []model.ChatGitHub{{Host: "github.com", Repo: "garden/bakery-site", Number: 14, Pull: true}}},
		{ID: "rye", Agent: "claude", HasMessages: true, Done: true, Failed: true, StartedBy: "other",
			GitHub: &model.ChatGitHub{Repo: "garden/bakery-site", Number: 9}}, // an issue
		{ID: "seen", Agent: "claude", HasMessages: true, Failed: true},
		{ID: "again", Agent: "claude", HasMessages: true, Failed: true},
	}
	f.status = map[string]model.Status{"seen": {Asleep: true}, "again": {Busy: true}}
	s := &Set{}
	s.Use(f)
	got := listOf(t, s, `{}`).Chats
	if want := (listed{ID: "oven", Title: "Oven timer", Agent: "Claude", Folder: testcheck.Abs("/work/shop-wt/oven"), Project: testcheck.Abs("/work/shop"), Branch: "nushi/oven-timer",
		Pulls: []string{"garden/bakery-site#12", "garden/bakery-site#14"}, State: "unread", Pinned: true, Color: "amber", Started: true, Updated: got[0].Updated}); testcheck.JSON(t, got[0]) != testcheck.JSON(t, want) {
		t.Errorf("listed %s, want %s", testcheck.JSON(t, got[0]), testcheck.JSON(t, want))
	}
	if got[1].State != "failed" || got[1].Started || got[1].Pulls != nil || got[2].State != "failed" || got[3].State != "working" {
		t.Errorf("listed %s", testcheck.JSON(t, got[1:]))
	}
}

func listOf(t *testing.T, s *Set, args string) listAnswer {
	t.Helper()
	text, err := call(t, s, listTool, args)
	testcheck.NoErr(t, err)
	var got listAnswer
	testcheck.NoErr(t, json.Unmarshal([]byte(text), &got))
	return got
}

// The archived chats come latest archived first, 50 at a time. The time of
// the last one gives the next page, though many were archived within one
// second and some at the very same time: none is skipped or given twice.
func TestChatsListPagesTheArchive(t *testing.T) {
	f := someChats()
	at := time.Date(2026, 3, 5, 10, 0, 0, 0, time.UTC)
	var want []string
	for i := range 120 {
		id := fmt.Sprintf("a%03d", i)
		archived := at.Add(-time.Duration(i) * time.Millisecond)
		if i >= 48 && i < 53 { // over the page's end
			archived = at.Add(-48 * time.Millisecond)
		}
		f.records = append(f.records, model.ChatRecord{ID: id, Agent: "claude", Archived: true, ArchivedAt: archived, Updated: at.Add(-time.Hour)})
		want = append(want, id)
	}
	want = append(want, "gone") // archived before the time was kept: by its last change, the day before
	s := &Set{}
	s.Use(f)
	var got []string
	args := `{"archived":true}`
	for pages := 1; ; pages++ {
		page := listOf(t, s, args)
		for _, c := range page.Chats {
			got = append(got, c.ID)
			if c.State != "archived" {
				t.Errorf("%s is %s", c.ID, c.State)
			}
		}
		if !page.More {
			if pages != 3 {
				t.Errorf("%d pages", pages)
			}
			break
		}
		args = `{"archived":true,"before":"` + page.Chats[len(page.Chats)-1].Archived + `"}`
	}
	if !slices.Equal(got, want) {
		t.Errorf("paged %v", got)
	}
	s.UseDeps(Deps{Zone: func() *time.Location { return time.UTC }})
	if page := listOf(t, s, `{"archived":true,"before":"2026-03-05"}`); len(page.Chats) != 1 || page.Chats[0].ID != "gone" || page.Chats[0].Archived != "2026-03-04T13:00:00Z" {
		t.Errorf("before a date: %+v", page)
	}
}
