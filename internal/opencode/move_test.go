package opencode

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// fake is a move's run of this test program as the fake opencode CLI,
// version v, with the session ses_orig1 ("Notes on the parser") in folder
// from; env adds to its environment. It returns the run and the fake's
// state and log files.
func fake(t *testing.T, v, from string, env ...string) (run model.AgentRun, state, log string) {
	t.Helper()
	self, gorace := testcheck.Self(t)
	dir := t.TempDir()
	state, log = filepath.Join(dir, "state.json"), filepath.Join(dir, "log")
	b, err := json.Marshal(fakeState{Sessions: map[string]fakeSession{"ses_orig1": {Title: "Notes on the parser", Directory: from}}})
	testcheck.NoErr(t, err)
	testcheck.Write(t, state, string(b))
	return model.AgentRun{CLI: self, Env: append([]string{gorace, fakeEnv + "=" + state, fakeVersion + "=" + v, fakeLog + "=" + log}, env...)}, state, log
}

// sessions are the fake's sessions now.
func sessions(t *testing.T, state string) map[string]fakeSession {
	t.Helper()
	b, err := os.ReadFile(state)
	testcheck.NoErr(t, err)
	var st fakeState
	testcheck.NoErr(t, json.Unmarshal(b, &st))
	return st.Sessions
}

// ran are the fake's runs, each its arguments, as they came.
func ran(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	testcheck.NoErr(t, err)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// A move asks opencode's version, forks the session, moves the fork, asks
// where it is, and gives it the original's title, each call on a private
// server (--standalone); the fork opens with session/resume (no replay),
// Drop removes it, and the original stays as it was.
func TestAMoveForksTheSessionAndMovesTheFork(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	run, state, log := fake(t, "2.5.1", from)
	moved, err := Mover{}.MoveSession(t.Context(), run, "ses_orig1", from, to)
	testcheck.NoErr(t, err)
	if moved.ID != "ses_fork1" || moved.Replays || moved.Drop == nil {
		t.Fatalf("moved %+v", moved)
	}
	want := []string{
		"--version",
		"--standalone api session.get --param sessionID=ses_orig1",
		"--standalone api session.fork --param sessionID=ses_orig1 -d {}",
		`--standalone api session.move --param sessionID=ses_fork1 -d {"directory":` + testcheck.JSON(t, to) + `}`,
		"--standalone api session.get --param sessionID=ses_fork1",
		`--standalone api session.update --param sessionID=ses_fork1 -d {"title":"Notes on the parser"}`,
	}
	if got := ran(t, log); !slices.Equal(got, want) {
		t.Errorf("ran\n%q\nwant\n%q", got, want)
	}
	got := sessions(t, state)
	if !maps.Equal(got, map[string]fakeSession{
		"ses_orig1": {Title: "Notes on the parser", Directory: from},
		"ses_fork1": {Title: "Notes on the parser", Directory: to},
	}) {
		t.Errorf("sessions %+v", got)
	}
	moved.Drop()
	if got := sessions(t, state); len(got) != 1 || got["ses_orig1"].Directory != from {
		t.Errorf("after Drop: %+v", got)
	}
}

// An opencode older than MoveMin is refused before anything is made,
// saying which version it needs: its move would only be queued.
func TestAMoveOnAnOldOpencodeIsRefused(t *testing.T) {
	from := t.TempDir()
	for _, v := range []string{"2.4.3", "2.4.4", "2.2.6"} {
		run, state, log := fake(t, v, from)
		_, err := Mover{}.MoveSession(t.Context(), run, "ses_orig1", from, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "needs opencode 2.4.5 or newer (this is "+v+"); update opencode") {
			t.Errorf("%s: %v", v, err)
		}
		if got := ran(t, log); !slices.Equal(got, []string{"--version"}) {
			t.Errorf("%s ran %q", v, got)
		}
		if got := sessions(t, state); len(got) != 1 {
			t.Errorf("%s left %+v", v, got)
		}
	}
}

// An opencode that only queues the move (2.4.3's way), whose version
// couldn't be read first, still says the old folder when asked: the move
// fails saying so and which version moving needs, and the fork, its move
// pending, is removed before anything can open it.
func TestAMoveThatOnlyQueuedIsUndone(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	run, state, log := fake(t, "unknown", from, fakeQueues+"=1")
	_, err := Mover{}.MoveSession(t.Context(), run, "ses_orig1", from, to)
	if err == nil || err.Error() != "opencode didn't move the session to "+to+": it is still in "+from+" (moving needs opencode 2.4.5 or newer)" {
		t.Errorf("err %v", err)
	}
	if got := sessions(t, state); len(got) != 1 || got["ses_orig1"] != (fakeSession{Title: "Notes on the parser", Directory: from}) {
		t.Errorf("left %+v", got)
	}
	if got := ran(t, log); got[len(got)-1] != "--standalone api session.remove --param sessionID=ses_fork1" {
		t.Errorf("last ran %q", got[len(got)-1])
	}
}

// A failed step fails the move with what opencode said, and the fork,
// once made, is removed; one that can't be removed is said too. A title
// that can't be put back leaves the move made.
func TestAMoveThatFailsRemovesTheFork(t *testing.T) {
	cases := map[string]struct {
		fails, to string // the calls that fail; the folder moved to, when not a new one
		says      string
		left      int // sessions left
	}{
		"the session is gone": {fails: "session.get ses_orig1", says: "opencode couldn't find the session: session.get failed on purpose, HTTP 500", left: 1},
		"the fork fails":      {fails: "session.fork", says: "opencode couldn't fork the session: session.fork failed on purpose, HTTP 500", left: 1},
		"the move fails":      {fails: "session.move", says: "opencode couldn't move the session to ", left: 1},
		"no such folder": {to: filepath.Join(os.TempDir(), "nushi-no-such-folder", "x"),
			says: "Directory does not exist: ", left: 1},
		"the check fails": {fails: "session.get ses_fork1", says: "opencode couldn't say where the moved session is", left: 1},
		"nor the removal": {fails: "session.move,session.remove", says: "its fork ses_fork1, left in ", left: 2},
		"the title stays": {fails: "session.update", left: 2},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			from := t.TempDir()
			to := tc.to
			if to == "" {
				to = t.TempDir()
			}
			run, state, _ := fake(t, "2.5.1", from, fakeFails+"="+tc.fails)
			moved, err := Mover{}.MoveSession(t.Context(), run, "ses_orig1", from, to)
			switch {
			case tc.says == "" && err != nil:
				t.Errorf("err %v", err)
			case tc.says == "" && moved.ID != "ses_fork1":
				t.Errorf("moved %+v", moved)
			case tc.says != "" && (err == nil || !strings.Contains(err.Error(), tc.says)):
				t.Errorf("err %v, want %q", err, tc.says)
			}
			got := sessions(t, state)
			if len(got) != tc.left || got["ses_orig1"] != (fakeSession{Title: "Notes on the parser", Directory: from}) {
				t.Errorf("left %+v", got)
			}
		})
	}
}

// A session id that isn't opencode's is never handed to its CLI.
func TestAMoveTakesOnlyOpencodesSessionIDs(t *testing.T) {
	from := t.TempDir()
	run, _, log := fake(t, "2.5.1", from)
	for _, sid := range []string{"--help", "ses_a b", "", "s1"} {
		if _, err := (Mover{}).MoveSession(t.Context(), run, sid, from, t.TempDir()); err == nil {
			t.Errorf("%q moved", sid)
		}
	}
	if got := ran(t, log); len(got) != 0 {
		t.Errorf("ran %q", got)
	}
}

// The fake opencode, this test program, ends at once even when built with
// -race: the race detector otherwise sleeps a second each time it exits
// 0, and a move runs it six times, so make stress's rounds ran out of
// time.
func TestTheFakeOpencodeEndsWithoutTheRaceDetectorsSleep(t *testing.T) {
	run, _, _ := fake(t, "2.5.1", t.TempDir())
	if !slices.ContainsFunc(run.Env, func(kv string) bool {
		v, ok := strings.CutPrefix(kv, "GORACE=")
		return ok && slices.Contains(strings.Fields(v), "atexit_sleep_ms=0")
	}) {
		t.Errorf("env %q", run.Env)
	}
}

// opencode never moves by its ACP session/fork (Moves), which forks in
// place: from a worktree of the same repository it would succeed and the
// chat would run in the old checkout. Its Local moves by the Mover.
func TestOpencodeNeverMovesThroughItsACPFork(t *testing.T) {
	if (Harness{}).Info().Moves || (Local{}).Info().Moves {
		t.Error("opencode has Moves")
	}
}
