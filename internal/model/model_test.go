package model

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// Fields renamed to the glossary's words keep their JSON names: chats'
// files and Nushi's transcript copies written before still read, and what
// is written now reads in an older daemon.
func TestRenamedFieldsKeepTheirJSONNames(t *testing.T) {
	it := Item{ToSubagentName: "Explore", ToSubagent: "a1", ToSubagentState: "relayed", PassedOnBy: "sm1", ToSubagentStop: true,
		BackgroundCommand: &BackgroundCommand{ID: "b1"}}
	b, err := json.Marshal(it)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"RelayTo":"Explore"`, `"RelayCall":"a1"`, `"RelayState":"relayed"`, `"RelayedBy":"sm1"`, `"RelayStop":true`, `"Shell":{"ID":"b1"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	var rec ChatRecord
	if err := json.Unmarshal([]byte(`{"ID":"c1","Unseen":true}`), &rec); err != nil || !rec.Done {
		t.Errorf("an older chat's file: %+v %v", rec, err)
	}
	if b, _ := json.Marshal(rec); !strings.Contains(string(b), `"Unseen":true`) {
		t.Errorf("Done written as %s", b)
	}
}

// A worktree chat stands for the same folder in its repository, as the
// sidebar groups it; a folder beside the worktree whose name starts with
// its name isn't in it.
func TestProjectFolder(t *testing.T) {
	p := filepath.FromSlash // the system's paths, as a chat's are
	wt := &Worktree{Repo: p("/src/app"), Path: p("/wt/app-x")}
	for _, tc := range []struct {
		r    ChatRecord
		want string
	}{
		{ChatRecord{Folder: p("/src/app")}, p("/src/app")},
		{ChatRecord{Folder: p("/wt/app-x"), Worktree: wt}, p("/src/app")},
		{ChatRecord{Folder: p("/wt/app-x/pkg/ui"), Worktree: wt}, p("/src/app/pkg/ui")},
		{ChatRecord{Folder: p("/wt/app-x2"), Worktree: wt}, p("/wt/app-x2")},
		{ChatRecord{Folder: p("/elsewhere"), Worktree: wt}, p("/elsewhere")},
	} {
		if got := tc.r.ProjectFolder(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.r, got, tc.want)
		}
	}
}
