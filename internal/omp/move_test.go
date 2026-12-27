package omp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
	"github.com/afrase/nushi/internal/testcheck"
)

// oneShot is a move's run of this test program as the fake one-shot omp:
// its copies go in sessions, and it writes what it ran with to the file
// that returns. env adds to its environment.
func oneShot(t *testing.T, sessions string, env ...string) (model.AgentRun, string) {
	t.Helper()
	self, gorace := testcheck.Self(t)
	ranFile := filepath.Join(t.TempDir(), "ran.json")
	return model.AgentRun{CLI: self, Env: append([]string{gorace, fakeOmpEnv + "=" + sessions, fakeOmpRan + "=" + ranFile}, env...)}, ranFile
}

// copies are the files under sessions, by their path from it.
func copies(t *testing.T, sessions string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(sessions, func(path string, _ os.DirEntry, err error) error {
		if err == nil && path != sessions {
			rel, _ := filepath.Rel(sessions, path)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

// A move runs omp in the new folder as `omp --mode rpc --fork <id>` with
// nothing of the project loaded, and hands over the copy it names, to be
// opened with session/load; Drop removes the copy, its lock file and its
// artifacts.
func TestAMoveForksTheSessionIntoTheFolder(t *testing.T) {
	// The folder as omp writes it: a temp folder's long name on Windows,
	// whose temp folder may be spelled short (RUNNER~1).
	sessions, to := t.TempDir(), acptest.Spelled(t.TempDir())
	run, ranFile := oneShot(t, sessions)
	moved, err := Mover{}.MoveSession(t.Context(), run, "original-1", "/old/folder", to)
	testcheck.NoErr(t, err)
	if moved.ID == "" || moved.ID == "original-1" || !moved.Replays || moved.Drop == nil {
		t.Fatalf("moved %+v", moved)
	}
	b, err := os.ReadFile(ranFile)
	testcheck.NoErr(t, err)
	var r ran
	testcheck.NoErr(t, json.Unmarshal(b, &r))
	want := []string{"--mode", "rpc", "--fork", "original-1", "--no-tools", "--no-extensions", "--no-skills", "--no-rules", "--no-context-files", "--no-lsp", "--no-title"}
	if realpath.Of(r.Dir) != realpath.Of(to) || !slices.Equal(r.Args, want) {
		t.Errorf("omp ran in %s with %q", r.Dir, r.Args)
	}
	made := copies(t, sessions)
	if len(made) != 5 { // its folder, the file, the lock file, the artifacts' folder and a file in it
		t.Fatalf("copies %q", made)
	}
	moved.Drop()
	if left := copies(t, sessions); len(left) != 1 || strings.Contains(left[0], string(filepath.Separator)) {
		t.Errorf("after Drop: %q", left)
	}
}

// A copy whose header doesn't name the folder as the chat spells it fails
// the move and is removed: through a link omp writes the real path, and
// omp's session/load would refuse the chat's spelling on every reopen.
func TestAMoveRefusesACopyElsewhere(t *testing.T) {
	cases := map[string]func(t *testing.T, to string) (folder string, env []string, says string){
		"another spelling": func(t *testing.T, to string) (string, []string, string) {
			t.Helper()
			if runtime.GOOS == "windows" {
				t.Skip("no symlinks without privileges")
			}
			link := filepath.Join(t.TempDir(), "link")
			testcheck.Link(t, to, link)
			spelled := acptest.Spelled(to) // as omp writes it
			return link, nil, "oh-my-pi names this folder " + spelled + ", and would refuse to reopen the chat as " + link + "; move the chat to " + spelled + " instead"
		},
		"another folder": func(_ *testing.T, to string) (string, []string, string) {
			return to, []string{fakeOmpCwd + "=/somewhere/else"}, "omp forked the session into /somewhere/else, not " + to
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			sessions := t.TempDir()
			folder, env, says := c(t, t.TempDir())
			run, _ := oneShot(t, sessions, env...)
			moved, err := Mover{}.MoveSession(t.Context(), run, "original-1", "/old/folder", folder)
			if err == nil || err.Error() != says {
				t.Errorf("moved %+v, err %v\nwant %s", moved, err, says)
			}
			if left := copies(t, sessions); len(left) != 1 { // the folder omp made, empty
				t.Errorf("left %q", left)
			}
		})
	}
}

// An omp that ends before it answers fails the move, and the copy it
// wrote first (omp writes it early: one that failed on a flag it didn't
// know had) is removed with its lock file and artifacts: a fork of the
// original that wasn't in the sessions folder before the run. The
// original and an earlier fork of it stay.
func TestAnOmpThatEndsBeforeItAnswers(t *testing.T) {
	sessions := t.TempDir()
	folder := filepath.Join(sessions, "--old-folder--")
	original := filepath.Join(folder, "2026-01-02T03-04-05-000Z_original-1.jsonl")
	earlier := filepath.Join(folder, "2026-01-02T03-05-05-000Z_earlier-fork.jsonl")
	testcheck.Write(t, original, `{"type":"session","id":"original-1","cwd":"/old/folder"}`+"\n")
	testcheck.Write(t, earlier, `{"type":"session","id":"earlier-fork","cwd":"/old/folder","parentSession":"original-1"}`+"\n")
	run, _ := oneShot(t, sessions, fakeOmpEnds+"=1")
	_, err := Mover{Sessions: sessions}.MoveSession(t.Context(), run, "original-1", "/old/folder", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "ended at start") {
		t.Errorf("err %v", err)
	}
	var files []string
	for _, f := range copies(t, sessions) {
		if !strings.HasPrefix(f, "--old-folder--") {
			files = append(files, f)
		}
	}
	if len(files) != 1 { // the folder omp made, empty
		t.Errorf("left %q", files)
	}
	for _, path := range []string{original, earlier} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s removed", path)
		}
	}
}

// What isn't a session id never reaches omp's command line.
func TestAMoveTakesOnlyASessionID(t *testing.T) {
	for _, sid := range []string{"", "-p", "--help", "../a", "a b"} {
		run, ranFile := oneShot(t, t.TempDir())
		if _, err := (Mover{}).MoveSession(t.Context(), run, sid, "/old", t.TempDir()); err == nil {
			t.Errorf("%q moved", sid)
		}
		if _, err := os.Stat(ranFile); err == nil {
			t.Errorf("%q ran omp", sid)
		}
	}
}

// Only the copy omp named is removed: a file that isn't a fork of the
// original under the id omp gave, the original above all, stays.
func TestOnlyTheCopyIsDropped(t *testing.T) {
	dir := t.TempDir()
	write := func(name, header string) string {
		path := filepath.Join(dir, name)
		testcheck.Write(t, path, `{"type":"title","v":1}`+"\n"+header+"\n")
		return path
	}
	original := write("t_original-1.jsonl", `{"type":"session","id":"original-1","cwd":"/a"}`)
	other := write("t_other.jsonl", `{"type":"session","id":"other","cwd":"/b","parentSession":"someone-else"}`)
	for _, f := range []fork{
		{file: original, id: "original-1", of: "original-1"},
		{file: original, id: "copy", of: "original-1"},
		{file: other, id: "other", of: "original-1"},
		{file: "t_other.jsonl", id: "other", of: "someone-else"}, // not absolute
	} {
		f.drop()
	}
	for _, path := range []string{original, other} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s removed", path)
		}
	}
}

// The fake one-shot omp, this test program, ends at once even when built
// with -race: the race detector otherwise sleeps a second each time it
// exits 0, and make stress's rounds pay it on every move.
func TestTheFakeOmpEndsWithoutTheRaceDetectorsSleep(t *testing.T) {
	run, _ := oneShot(t, t.TempDir())
	if !slices.ContainsFunc(run.Env, func(kv string) bool {
		v, ok := strings.CutPrefix(kv, "GORACE=")
		return ok && slices.Contains(strings.Fields(v), "atexit_sleep_ms=0")
	}) {
		t.Errorf("env %q", run.Env)
	}
}
