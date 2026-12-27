package otherchats

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// forgetting is a fakeChats whose deleted chats leave the list.
type forgetting struct{ *fakeChats }

func (f *forgetting) DeleteBy(ctx context.Context, id string, by model.ByAgent) (model.DeletedChat, error) {
	d, err := f.fakeChats.DeleteBy(ctx, id, by)
	if err == nil {
		f.records = slices.DeleteFunc(slices.Clone(f.records), func(r model.ChatRecord) bool { return r.ID == id })
	}
	return d, err
}

// chats_delete deletes the chats it names, archived ones too, but never the
// calling one, and says what went and what stays: a worktree with the chats
// that work there, archived ones too and none that went in the same call.
func TestChatsDelete(t *testing.T) {
	s, f := sendSet()
	s.Use(&forgetting{f})
	f.holds = map[string]error{"old": errWorking}
	f.stays = map[string]model.DeletedChat{
		"gone":   {Files: 3},
		"review": {Note: "its agent keeps its own history of it", Worktrees: []model.Worktree{{Path: testcheck.Abs("/work/shop-wt/cart"), Branch: "nushi/cart"}, {Path: testcheck.Abs("/work/shop-wt/till")}}},
	}
	f.records = append(f.records,
		model.ChatRecord{ID: "photos", Agent: "claude", Title: "Cart photos", Folder: testcheck.Abs("/work/shop-wt/cart/photos"), Archived: true},
		model.ChatRecord{ID: "till", Agent: "claude", Title: "Till", Folder: testcheck.Abs("/work/shop-wt/cart"), Done: true})
	text, err := callAs(t, s, caller, deleteTool, `{"ids":["review","gone","till","old","caller","helper","nobody"]}`)
	testcheck.NoErr(t, err)
	want := `{"deleted":[{"id":"review","title":"Cart review","note":"its agent keeps its own history of it","worktrees":[{"path":` + jsonAbs("/work/shop-wt/cart") + `,"branch":"nushi/cart","used_by":["Cart photos"]},{"path":` + jsonAbs("/work/shop-wt/till") + `}]},` +
		`{"id":"gone","title":"Archived work","files":3},{"id":"till","title":"Till","unread":true}],` +
		`"left":[{"id":"old","title":"Fix the footer","why":"it is working"},{"id":"caller","title":"Plan the release","why":"that is this chat"},` +
		`{"id":"helper","title":"Assistant","why":"the assistant's chat stays as it is"},{"id":"nobody","why":"no chat has this id: chats_list lists them"}]}`
	if text != want {
		t.Errorf("answered\n%s\nwant\n%s", text, want)
	}
	if !slices.Equal(f.kept, []string{"delete review", "delete gone", "delete till"}) {
		t.Errorf("did %q", f.kept)
	}
	if want := (model.ByAgent{From: model.FromChat{ID: "caller", Title: "Plan the release"}}); f.by != want {
		t.Errorf("asked by %+v", f.by)
	}
	if !slices.Equal(f.said, []string{"caller: Deleted 3 chats: Cart review, Archived work, Till."}) {
		t.Errorf("said %q", f.said)
	}
	if text, err := callAs(t, s, caller, deleteTool, `{"ids":["old"],"stop":true}`); err != nil || !f.by.Stop || !strings.Contains(text, `"deleted":[{"id":"old"`) {
		t.Errorf("with stop: %s, %v", text, err)
	}
}

// When nothing went the call fails with why, a delete's own failure in the
// words the app has for it, and the log has none of them.
func TestChatsDeleteDeletesNothing(t *testing.T) {
	s, f := sendSet()
	f.holds = map[string]error{"old": &model.ChatHeldError{Why: "Nushi couldn't delete it: the history is locked"}}
	_, err := callAs(t, s, caller, deleteTool, `{"ids":["old"]}`)
	logged, ok := err.(tools.Logged) //nolint:errorlint // as tools.Service takes it, unwrapped
	if !ok || err.Error() != "Nothing was deleted. “Fix the footer”: Nushi couldn't delete it: the history is locked." || logged.Logged() != "nothing was deleted" {
		t.Errorf("failed with %v", err)
	}
	side := tools.Grant{Chat: "caller", Side: true}
	if _, err := callAs(t, s, side, deleteTool, `{"ids":["caller"],"stop":true}`); err == nil || err.Error() != "Nothing was deleted. “Plan the release”: that is this chat." {
		t.Errorf("the chat beside a side chat: %v", err)
	}
	for _, args := range []string{``, `{}`, `{"ids":[]}`, `{"ids":["old"],"archived":true}`, `{"ids":["` + strings.Repeat("x", maxID+1) + `"]}`} {
		if _, err := callAs(t, s, caller, deleteTool, args); !errors.Is(err, errDeleteArgs) {
			t.Errorf("%.80s: %v", args, err)
		}
	}
	if len(f.kept) > 0 || len(f.said) > 0 {
		t.Errorf("did %q, said %q", f.kept, f.said)
	}
}
