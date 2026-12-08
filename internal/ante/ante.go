// Package ante runs Ante as one of Nushi's agents. Ante speaks its own
// protocol (`ante serve`), not ACP, so Nushi brings an ACP agent for it,
// the bridge: `nushid ante-acp` runs it, an `ante serve --stdio` per
// session underneath (ADR 0030). Nothing outside this package knows Ante's
// protocol; the chats feature takes its Harness through its interfaces.
// It follows Ante 0.2.14's protocol (crates/protocol-shape/src/msg.rs).
package ante

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/shellenv"
)

// Command is the nushid subcommand that runs the bridge.
const Command = "ante-acp"

// CLI is Ante's program, Min the Ante whose protocol the bridge follows
// (older ones are refused, newer ones tried).
const (
	CLI = "ante"
	Min = "0.2.14"
)

// Tested are the Ante versions the bridge was run with (0.3.2 on a fake
// model, docs/facts/ante.md).
// 0.4.1 the same way on 2026-12-01: turns, a tool call, the options, a
// session made by 0.3.2 opened, and the MCP check.
var Tested = []string{Min, "0.3.2", "0.4.1"}

// Also is where Ante's installer puts it, for when it isn't on PATH.
func Also() []string {
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(Home(), "bin", "ante"), filepath.Join(home, ".ante", "bin", "ante")}
}

// Harness is Ante as Nushi runs it, for the chats feature's interfaces.
// Nothing here reads Ante's files: Local adds that.
type Harness struct{}

// Local is Harness with what reads Ante's files and processes on this Mac
// (open.go, times.go). Tests use Harness alone.
type Local struct{ Harness }

// Info is what Harness is.
func (Harness) Info() model.HarnessInfo {
	return model.HarnessInfo{Name: "ante", Title: "Ante", Resume: "ante --resume", CacheInInput: true, Moves: true,
		OtherSuffix: "_other", OtherNotes: model.NotesOnAll} // the bridge's "Other" after a question, its answer's note (pauses.go)
}

// Start starts the bridge, as claude.Harness does Claude's Go agent: this
// executable's Command, in dir (the daemon's folder) and r's environment
// (the login shell's, ADR 0048), its stderr to log.
func (Harness) Start(dir string, r model.AgentRun, client acp.Client, log *slog.Logger) (*agentproc.Agent, error) {
	cmd, err := agentproc.SelfCommand(Command, dir, r.Env) // the bridge finds the CLI on that PATH
	if err != nil {
		return nil, err
	}
	return agentproc.Start(cmd, client, log)
}

// ServeBridge is the Command: it finds ante and runs the bridge for the
// client on in and out (the process's stdin and stdout) until the client
// goes. Its own lines and each host's stderr go to errOut (the process's
// stderr), which the daemon logs with the chat's attributes. It has no
// failure to return: one that stops Ante running (not installed, too old)
// is initialize's error.
func ServeBridge(in io.Reader, out, errOut io.Writer) {
	log := agentproc.NewLog(errOut, Command)
	defer log.Close()
	cfg := Config{Home: Home(), ErrOut: log}
	bin, err := binary()
	if err == nil {
		cfg.Version, err = version(bin, log)
	}
	cfg.Problem = err
	cfg.Spawn = bridged(bin, errOut, log)
	cfg.Catalog = func() ([]provider, error) { return catalog(bin) }
	cfg.Stored = func() ([]string, error) { return stored(bin) }
	Serve(in, out, cfg)
}

// Home is Ante's own folder: $ANTE_HOME, else ~/.ante.
func Home() string {
	if h := os.Getenv("ANTE_HOME"); h != "" {
		return h
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ante")
}

// binary finds ante: on PATH, else where its installer puts it.
func binary() (string, error) {
	if p, err := exec.LookPath(CLI); err == nil {
		return p, nil
	}
	for _, p := range Also() {
		if p := shellenv.LookPath(p, os.Environ()); p != "" { // ante.exe on Windows
			return p, nil
		}
	}
	return "", errors.New("Ante isn't installed: there's no ante on PATH or in ~/.ante/bin")
}

// version checks ante's version, refusing one older than Min; one it
// wasn't run with, it says so to log.
func version(bin string, log *agentproc.Log) (string, error) {
	out, err := agentproc.Version(bin)
	if err != nil {
		return "", err
	}
	v := strings.TrimPrefix(out, "ante ")
	if err := check(v); err != nil {
		return "", err
	}
	if !slices.Contains(Tested, v) {
		log.Warnf("ante %s isn't one the bridge was run with: %s", v, strings.Join(Tested, ", "))
	}
	return v, nil
}

// check refuses a version older than Min, or one it can't read; a newer
// one, of any major, is tried (ADR 0030).
func check(v string) error {
	got, want := agentproc.Numbers(v), agentproc.Numbers(Min)
	switch {
	case got == nil:
		return fmt.Errorf("couldn't read ante's version from %q", v)
	case slices.Compare(got, want) < 0:
		return fmt.Errorf("Ante %s is older than the %s Nushi needs: run `ante update`", v, Min)
	}
	return nil
}

// catalog reads Ante's providers and their models (`ante catalog`): its
// built-in ones and the user's own, from $ANTE_HOME/catalog.json. A
// catalog.json Ante can't parse (half written, or broken) it skips with a
// warning, still listing its built-in ones and exiting 0 (0.4.1,
// docs/facts/ante.md): that is errCatalogSkipped, with what it listed.
// The warning's words aren't kept: they can quote the file.
func catalog(bin string) ([]provider, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "catalog")
	procgroup.Bound(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err // an exit status: no words of Ante's in it
	}
	var c struct {
		Providers []provider `json:"providers"`
	}
	if err := json.Unmarshal(out, &c); err != nil {
		return nil, err
	}
	if bytes.Contains(stderr.Bytes(), []byte("Failed to parse catalog")) {
		return c.Providers, errCatalogSkipped
	}
	return c.Providers, nil
}

// stored lists the providers Ante has a credential stored for (`ante auth
// list --json`, 0.3 on): those a secret or a sign-in says it's used by,
// whatever its state (only "set" was seen; a sign-in that ran out is still
// one Ante can say so about, in its own words, when a turn uses it). The
// list names credentials and never holds one's value.
func stored(bin string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "auth", "list", "--json")
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var l struct {
		Credentials []struct {
			UsedBy []string `json:"used_by"`
		} `json:"credentials"`
	}
	if err := json.Unmarshal(out, &l); err != nil {
		return nil, err
	}
	var ids []string
	for _, c := range l.Credentials {
		ids = append(ids, c.UsedBy...)
	}
	return ids, nil
}

// ForkAt says how to fork a session at a message, if the agent is the
// bridge: its own meta, which cuts after the turn that has the message
// (Ante forks at an input).
func (Harness) ForkAt(init *acp.InitializeResponse) func(messageID string) meta {
	if init.AgentInfo == nil || init.AgentInfo.Name != AgentName {
		return nil
	}
	return func(messageID string) meta {
		return anteMeta(forkMeta{AfterMessage: messageID})
	}
}

// Context asks the bridge what fills a session's context (Ante's
// ContextReport): no model call, nothing kept in the conversation.
func (Harness) Context(ctx context.Context, call func(ctx context.Context, method string, params, result any) error, sessionID string) (model.ContextUsage, error) {
	var r struct {
		SystemPrompt int64  `json:"system_prompt_tokens"`
		SystemTools  int64  `json:"system_tools_tokens"`
		MCPTools     int64  `json:"mcp_tools_tokens"`
		Memory       int64  `json:"memory_tokens"`
		Skills       int64  `json:"skills_tokens"`
		Messages     int64  `json:"messages_tokens"`
		Used         int64  `json:"used_tokens"`
		Limit        *int64 `json:"limit_tokens"`
		Buffer       int64  `json:"compact_buffer_tokens"`
	}
	if err := call(ctx, ContextMethod, contextParams{acp.SessionID(sessionID)}, &r); err != nil {
		return model.ContextUsage{}, err
	}
	cats := []model.ContextCategory{{Name: "System prompt", Tokens: r.SystemPrompt}, {Name: "System tools", Tokens: r.SystemTools},
		{Name: "MCP tools", Tokens: r.MCPTools}, {Name: "Memory files", Tokens: r.Memory}, {Name: "Skills", Tokens: r.Skills},
		{Name: "Messages", Tokens: r.Messages, Part: model.PartMessages}}
	if r.Limit != nil && *r.Limit > 0 {
		limit := *r.Limit
		cats = append(cats, model.ContextCategory{Name: "Free space", Tokens: max(0, limit-r.Used-r.Buffer), Kind: "free"},
			model.ContextCategory{Name: "Autocompact buffer", Tokens: r.Buffer, Part: model.PartBuffer})
		for i := range cats {
			cats[i].Percent = float64(cats[i].Tokens) * 100 / float64(limit)
		}
	}
	var md strings.Builder
	md.WriteString("| Category | Tokens | Percent |\n|---|---|---|\n")
	for _, c := range cats {
		fmt.Fprintf(&md, "| %s | %d | %.1f%% |\n", c.Name, c.Tokens, c.Percent)
	}
	return model.ContextUsage{Markdown: md.String(), Categories: cats}, nil
}
