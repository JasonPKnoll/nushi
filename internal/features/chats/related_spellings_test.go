package chats

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The chat in a linked worktree, as a chat in a Nushi worktree is: its
// agent makes another worktree from the repository's top, as Nushi's own
// .worktrees/ layout has it, or names it with ~/, and the command claims
// it (ADR 0081's amendment of 2026-12-11).

// linkedRepo is a repository whose chat runs in its linked worktree
// .worktrees/quiet-heron, current in git's list, the main folder first.
func linkedRepo(t *testing.T) (repo, folder string, f *fakeCheckouts) {
	t.Helper()
	repo, f = fakeRepo(t)
	folder = filepath.Join(repo, ".worktrees", "quiet-heron")
	testcheck.NoErr(t, os.MkdirAll(folder, 0o700))
	f.with(func() {
		f.entries[0].Current = false
		f.entries = append(f.entries, model.WorktreeEntry{Path: folder, Branch: "nushi/quiet-heron", Head: f.entries[0].Head, Current: true})
	})
	return repo, folder, f
}

// worktreeAt lists a worktree at path, on branch, at the main folder's
// head.
func (f *fakeCheckouts) worktreeAt(path, branch string) {
	f.with(func() {
		f.entries = append(f.entries, model.WorktreeEntry{Path: path, Branch: branch, Head: f.entries[0].Head})
	})
}

// A command run from the repository's top claims the worktree it names by
// a path relative to that top: a cd before it, or git -C.
func TestRelatedOwnFromTheRepositorysTop(t *testing.T) {
	for _, tc := range []struct{ name, command string }{
		{"cd", "cd {repo} && git worktree add .worktrees/tidy-feed -b tidy-feed"},
		{"git -C", "git -C {repo} worktree add .worktrees/tidy-feed"},
		{"./", "cd {repo}; git worktree add ./.worktrees/tidy-feed main"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, folder, f := linkedRepo(t)
			made := filepath.Join(repo, ".worktrees", "tidy-feed")
			f.worktreeAt(made, "tidy-feed")
			svc, c := relatedChat(t, testHarness{Name: "claude"}, folder, &memSessions{}, f)
			ownCommand(t, c, "own1", strings.ReplaceAll(tc.command, "{repo}", repo))
			got := related(t, svc, c)
			if len(got) != 1 || got[0].Path != made || got[0].CallID != "own1" || !got[0].Own {
				t.Errorf("records: %+v; want %s, own1's", got, made)
			}
		})
	}
}

// A path with ~/ for the home folder claims the worktree under it, the
// home spelled as set or by its real path; another folder's ~ doesn't.
func TestRelatedOwnWithTheHomeFolder(t *testing.T) {
	repo, folder, f := linkedRepo(t)
	home := filepath.Dir(repo)
	testcheck.Home(t, home)
	made := filepath.Join(repo, ".worktrees", "tidy-feed")
	other := filepath.Join(repo, ".worktrees", "other-feed")
	f.worktreeAt(made, "tidy-feed")
	f.worktreeAt(other, "other-feed")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, folder, &memSessions{}, f)
	tilde := "~/" + filepath.Base(repo) + "/.worktrees/tidy-feed"
	ownCommand(t, c, "own1", "git worktree add "+tilde+" -b tidy-feed")
	ownCommand(t, c, "own2", "git worktree add ~someone/"+filepath.Base(repo)+"/.worktrees/other-feed")
	got := related(t, svc, c)
	if len(got) != 1 || got[0].Path != made || got[0].CallID != "own1" {
		t.Errorf("records: %+v; want only %s, own1's", got, made)
	}
}

// From the chat's own folder, a worktree made inside it is claimed by its
// path relative to that folder, and a sibling by ../ as before. A sibling
// at the repository's top with the same relative path as the nested one
// is claimed too: both are named by a command that says worktree, the
// precision the rule accepts.
func TestRelatedOwnNestedAndSibling(t *testing.T) {
	repo, folder, f := linkedRepo(t)
	nested := filepath.Join(folder, ".worktrees", "inner")
	sibling := filepath.Join(repo, ".worktrees", "next-door")
	sameName := filepath.Join(repo, ".worktrees", "inner")
	unnamed := filepath.Join(repo, ".worktrees", "unnamed")
	for p, b := range map[string]string{nested: "inner", sibling: "next-door", sameName: "inner-top", unnamed: "unnamed"} {
		f.worktreeAt(p, b)
	}
	svc, c := relatedChat(t, testHarness{Name: "claude"}, folder, &memSessions{}, f)
	ownCommand(t, c, "own1", "git worktree add .worktrees/inner -b inner")
	ownCommand(t, c, "own2", "git worktree add ../next-door -b next-door")
	got := byPath(related(t, svc, c))
	for p, call := range map[string]string{nested: "own1", sibling: "own2", sameName: "own1"} {
		if k := got[p]; k.CallID != call {
			t.Errorf("%s: %+v; want %s's", p, k, call)
		}
	}
	if k, ok := got[unnamed]; ok {
		t.Errorf("a worktree no command names: %+v", k)
	}
}

// A subagent's steps are read with the same spellings (the twin): its
// command from the repository's top claims the worktree too.
func TestRelatedSubagentFromTheRepositorysTop(t *testing.T) {
	repo, folder, f := linkedRepo(t)
	made := filepath.Join(repo, ".worktrees", "tidy-feed")
	f.worktreeAt(made, "tidy-feed")
	svc, c := relatedChat(t, testHarness{Name: "claude"}, folder, &memSessions{}, f)
	startSubagent(t, c, "a1")
	step(t, c, "a1", "s1", shell(t, "cd "+repo+" && go test ./.worktrees/tidy-feed/..."))
	if got := lookSettled(t, svc, c); len(got) != 1 || got[0].Path != made || got[0].CallID != "a1" || got[0].Own {
		t.Errorf("records: %+v; want %s, a1's", got, made)
	}
}

func TestSpellings(t *testing.T) {
	of := func(p string) string { return p }
	at := where{folder: "/h/code/atlas/.worktrees/brisk", main: "/h/code/atlas", home: "/h"}
	got := spellings("/h/code/atlas/.worktrees/feed", at, of)
	for _, want := range []string{"/h/code/atlas/.worktrees/feed", "../feed", ".worktrees/feed", "~/code/atlas/.worktrees/feed"} {
		if !slices.Contains(got, want) {
			t.Errorf("spellings %v lack %q", got, want)
		}
	}
	// Outside the home folder: no ~ spelling; no main folder: none of its.
	got = spellings("/srv/feed", where{folder: "/srv/brisk", home: "/h"}, of)
	if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "~") }) || len(got) != 2 {
		t.Errorf("spellings %v; want the path and ../feed", got)
	}
	// A home spelled through a link: the real path's ~ spelling too.
	links := map[string]string{"/link": "/h"}
	ofLink := func(p string) string {
		if r, ok := links[p]; ok {
			return r
		}
		return p
	}
	got = spellings("/h/code/feed", where{folder: "/h/code/brisk", home: "/link"}, ofLink)
	if !slices.Contains(got, "~/code/feed") {
		t.Errorf("spellings %v lack ~/code/feed", got)
	}
}
