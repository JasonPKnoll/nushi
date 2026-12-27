// Package opencode knows what OpenCode (opencode 2.4.3, `opencode acp`)
// does beyond ACP: how to start and stop it, and its quirks, as its
// Harness; the chats feature, which knows nothing of opencode, takes that
// through its interfaces. What it does, as seen, is in
// docs/facts/opencode.md.
package opencode

import (
	"cmp"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
)

// Harness is opencode as Nushi runs it, for the chats feature's
// interfaces. Nothing here reads opencode's files.
type Harness struct{}

// Info is what Harness is. The initialize _meta asks for a subagent's
// updates apart from its parent's: without it opencode mixes a subagent's
// text and tool calls into the parent session's updates, told apart only
// by their _meta, and they would read as the parent's reply. With it they
// come as opencode/session/child_update notifications (ChildUpdate), which
// the chat takes as the subagent's steps and state: since 2.4 a subagent
// always runs in the background, so its call says only that it does, the
// subagent's work comes after the turn, and the parent's reply to its
// result comes as its own turn.
//
// That turn, and one a background shell's end starts, ends with no usage
// report or other word (docs/facts/opencode.md), so it is taken as over
// after OwnTurnQuiet with nothing new.
//
// It takes a client's MCP servers and calls their tools from a script in
// its Code Mode tool (`execute`), asking nothing: its chats get Nushi's
// tools, each such call a plain row (MCPInCode). Where the user's config
// denies `execute` it calls them directly, and ToolCall reads those (ADR
// 0068's amendment of 2026-12-08, docs/facts/opencode.md).
//
// A new process opens its session on the catalogue it has (built in, or
// kept from its last fetch) and sends the list again once a fresh one has
// come (LateModels).
//
// The rest is as opencode is: it takes no lock on a session and refuses
// nobody (no OneWriter), and its session/delete deletes. It reopens a
// session only from a folder of the session's own project, and its
// session/fork forks in place, so a fork "into" another worktree of the
// same repository would run in the old checkout: never Moves, which would
// fork through it. A chat moves by Local's Mover instead (move.go).
func (Harness) Info() model.HarnessInfo {
	return model.HarnessInfo{
		Name: "opencode", Title: "OpenCode", Resume: "opencode --session",
		ClientMCP: true, MCPInCode: true,
		InitMeta:     model.Decoded(initMeta{ChildUpdates: true}),
		OtherSuffix:  "_custom",           // "Type your own answer" after a question
		OtherNotes:   model.ReplacesOnOne, // its text drops a one-choice question's pick (docs/facts/opencode.md)
		OwnTurnQuiet: OwnTurnQuiet,
		LateModels:   true,
	}
}

// meta is an ACP _meta object (model.Meta says why it is an open map).
type meta = model.Meta

// initMeta is initialize's _meta: ChildUpdates asks opencode for a
// subagent's updates apart from its parent's (Info).
type initMeta struct {
	ChildUpdates bool `json:"opencode/child-session-updates"`
}

// OwnTurnQuiet is how long opencode's own turn goes with no update before
// Nushi takes it as over (Info): long enough for a model's next step to
// start streaming after a tool call, short enough that the chat isn't
// shown working long after it stopped. A turn ended early starts again
// with its next update.
const OwnTurnQuiet = 10 * time.Second

// Start starts the user's opencode (r's CLI) as an ACP agent, in dir (the
// daemon's folder) and r's environment (the login shell's, ADR 0048), its
// stderr to log. opencode reads its own config, data and keys (its
// folders under ~/.config and ~/.local, the environment); Nushi never
// does.
//
// It is stopped by signal: when its input closes opencode exits at once
// and leaves the shell commands it was running, a turn's and the
// background ones, while a SIGTERM cancels its turn and takes its server
// and every command with it. Windows has no SIGTERM: there its input
// closes, and what it leaves is ended with its process tree
// (agentproc's tree_windows.go).
func (Harness) Start(dir string, r model.AgentRun, client acp.Client, log *slog.Logger) (*agentproc.Agent, error) {
	cmd := exec.Command(r.CLI, "acp") //nolint:gosec,noctx // lives until Stop or Close, not a context; the opencode found on PATH
	cmd.Dir, cmd.Env = dir, r.Env
	a, err := agentproc.Start(cmd, client, log)
	if err != nil {
		return nil, err
	}
	a.StopBySignal()
	return a, nil
}

// CLI is opencode's program, Min the oldest Nushi takes (opencode 1, npm's
// opencode-ai, was never run with it: docs/facts/opencode.md).
const (
	CLI = "opencode"
	Min = "2.0.0"
)

// Tested are the opencode versions Nushi was run with.
var Tested = []string{"2.2.6", "2.4.3", "2.5.1"}

// ConfigDir is opencode's global config folder, the user's own
// (opencode.json, skills, plugins), for a user whose home folder is home:
// $OPENCODE_CONFIG_DIR, which replaces it, else opencode in
// $XDG_CONFIG_HOME, else in ~/.config; the same on macOS and Linux. The
// path is as those name it, links unresolved.
func ConfigDir(home string) string {
	xdg := cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	return cmp.Or(os.Getenv("OPENCODE_CONFIG_DIR"), filepath.Join(xdg, "opencode"))
}

// Gone says a session/load error means opencode has no such session:
// Invalid params (-32602), "session not found: <id>", not ACP's Resource
// not found. A session of another folder ("session <id> does not belong to
// cwd: <folder>") is still opencode's, so it isn't gone.
func (Harness) Gone(err error) bool {
	e, ok := errors.AsType[*acp.Error](err)
	return ok && e.Code == acp.ErrorCodeInvalidParams && strings.Contains(e.Message, "session not found")
}

// HidesCommand says the command isn't one to offer in a chat: every one
// but compact. Over ACP the others opencode advertises (init, review,
// goal, and the user's own from its config) answer end_turn at once and
// run their turn unseen; a permission asked in it never reaches Nushi, and
// the next prompt can hang.
func (Harness) HidesCommand(name string) bool { return name != "compact" }
