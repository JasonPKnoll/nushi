// Package agents finds the agents chats can run on this machine: each one's
// CLI on the login shell's PATH (Env: the environment agents start with),
// its version, and what else it needs.
// Finding them only asks each CLI what it is (Probe), run as the user
// as its chats run it. Every agent speaks ACP itself or through Nushi's
// own bridge or Go agent, so nothing is set up (ADR 0037, 0066, 0142).
package agents

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
	"github.com/afrase/nushi/internal/shellenv"
)

// Agent is one agent as main describes it.
type Agent struct {
	Name, Title string
	CLI         string   // its program, looked for on PATH: "claude"
	Also        []string // where else it may be: Ante's ~/.ante/bin/ante
	Min         string   // the oldest version Nushi runs: Ante's bridge follows 0.2.14
	Tested      []string // the CLI's versions Nushi was tried with, oldest first
	// SignedIn says whether the CLI is signed in, "yes" or "no", or ""
	// when it can't tell cheaply; run runs the CLI with args (Probe).
	SignedIn func(run func(args ...string) ([]byte, error)) string
	// Version reads the CLI's own version with run (the CLI run with args,
	// its stdout; with bare not nil, in an environment of the agents' PATH
	// and bare alone, in bare's HOME: agentproc.Bare); nil: versionIn of what --version printed. PiG
	// 0.8.0's --version names only the Pi it ports.
	Version func(run func(bare []string, args ...string) ([]byte, error)) string
	// Lacks says what Nushi needs that this CLI lacks, where its version
	// can't tell ("" nothing, or it can't tell); run runs the CLI with
	// args (Probe). Freehand's PyPI 0.1.3 has no `freehand acp`, which
	// builds of its main branch, also 0.1.3, have.
	Lacks func(run func(args ...string) ([]byte, error)) string
	// BuiltIn, for an agent in the daemon's own process (ADR 0173), says why
	// no chat can start, in a few words; nil when one can. Such an agent has
	// no CLI: it is always installed, and nothing is looked for or run.
	BuiltIn func() error
	// SignIn is what the user runs in a terminal to sign the CLI in:
	// "codex login". "": Nushi doesn't know it.
	SignIn string
	// NoSignIn are the ids of sign-in methods the agent may offer through
	// ACP that Nushi doesn't (chats' Kind.NoSignIn, ADR 0145).
	NoSignIn []string
}

// Probe runs a program and returns its stdout: Run's, or a test's. env,
// when not nil, is its whole environment, and dir, when not "", its
// working folder.
type Probe func(ctx context.Context, path string, env []string, dir string, args ...string) ([]byte, error)

// ProbeTimeout bounds a Probe's run: a CLI asked its version that hangs
// (a prompt, a network wait) is stopped with what it started.
var ProbeTimeout = 10 * time.Second

// Run is the Probe that runs the program in env's environment (nil, or
// env returning nil: the daemon's) unless given one, for at most
// ProbeTimeout.
func Run(env func() []string) Probe {
	return func(ctx context.Context, path string, given []string, dir string, args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // a CLI found on PATH, asked its version or sign-in
		cmd.Dir = dir
		switch {
		case given != nil:
			cmd.Env = given
		case env != nil:
			cmd.Env = env()
		}
		procgroup.Bound(cmd)
		return cmd.Output()
	}
}

// Status is an agent as found now.
type Status struct {
	Agent
	Path     string // its CLI; "" when it isn't installed
	Version  string // as the CLI says it; "" when that couldn't be read
	Problem  string // why it can't run, in a few words; "" when it can
	SignedIn string // "yes", "no", or "" (unknown)
	Ready    bool   // a chat can start
}

// Env is the environment agents start with (internal/shellenv): the login
// shell's, read again when asked. Finding an agent looks on its PATH.
type Env interface {
	Environ() []string
	LookPath(name string) string
	Refresh(ctx context.Context, maxAge time.Duration)
	Status() model.ShellEnv
}

// Chats are the chats feature: told when an agent is ready, for its chats
// that couldn't start it.
type Chats interface {
	AgentReady(agent string)
}

type Service struct {
	agents []Agent
	probe  Probe
	env    Env
	chats  Chats

	mu     sync.Mutex
	found  map[string]string // each agent as last logged
	probed map[string]probed // each agent as last asked
}

// probed is an agent as its CLI last answered, and the file that was.
type probed struct {
	file   program
	status Status
}

// program is a CLI's file as it was found: another path, or the same with
// a new time or size (an update), is another program.
type program struct {
	path, target string // as found, and with its links followed
	mod          time.Time
	size         int64
}

// programAt is the program at path; false when it can't be read.
func programAt(path string) (program, bool) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return program{}, false
	}
	st, err := os.Stat(target)
	if err != nil {
		return program{}, false
	}
	return program{path: path, target: target, mod: st.ModTime(), size: st.Size()}, true
}

// New is the agents service: agents found with probe on env's PATH.
func New(agents []Agent, probe Probe, env Env) *Service {
	return &Service{agents: agents, probe: probe, env: env}
}

// UseChats gives the service the chats feature, once there is one.
func (s *Service) UseChats(c Chats) { s.chats = c }

// Environ is the environment an agent starts with.
func (s *Service) Environ() []string { return s.env.Environ() }

// Environment reads the shell's environment again if the last reading is
// older than maxAge, and says how the last went.
func (s *Service) Environment(ctx context.Context, maxAge time.Duration) model.ShellEnv {
	s.env.Refresh(ctx, maxAge)
	return s.env.Status()
}

// agent is the agent named name, and whether it is known.
func (s *Service) agent(name string) (Agent, bool) {
	i := slices.IndexFunc(s.agents, func(a Agent) bool { return a.Name == name })
	if i < 0 {
		return Agent{}, false
	}
	return s.agents[i], true
}

// List finds every agent, all at once, and tells the chats which are ready.
func (s *Service) List(ctx context.Context) []Status { return s.list(ctx, s.find) }

// Remembered is List without waiting for a CLI that has answered before:
// an agent whose program is the file it was then comes as it was found
// then. A sign-in since, or an update behind a version manager's shim
// (whose file stays), shows only with List.
func (s *Service) Remembered(ctx context.Context) []Status {
	return s.list(ctx, func(ctx context.Context, a Agent) Status {
		if a.BuiltIn != nil {
			return builtIn(a)
		}
		if now, ok := programAt(s.lookPath(a.CLI, a.Also)); ok {
			s.mu.Lock()
			last, asked := s.probed[a.Name]
			s.mu.Unlock()
			if asked && last.file == now {
				return last.status
			}
		}
		return s.find(ctx, a)
	})
}

func (s *Service) list(ctx context.Context, find func(context.Context, Agent) Status) []Status {
	out := make([]Status, len(s.agents))
	var wg sync.WaitGroup
	for i, a := range s.agents {
		wg.Go(func() { out[i] = find(ctx, a) })
	}
	wg.Wait()
	s.logFound(out)
	for _, st := range out {
		if st.Ready { // its chats that couldn't start it (it was installed meanwhile) may now
			s.chats.AgentReady(st.Name)
		}
	}
	return out
}

// logFound logs each agent found, when it changed since the last time.
func (s *Service) logFound(found []Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found == nil {
		s.found = map[string]string{}
	}
	for _, st := range found {
		args := []any{"agent", st.Name, "path", st.Path, "version", st.Version, "problem", st.Problem, "signed_in", st.SignedIn, "ready", st.Ready}
		if line := fmt.Sprint(args...); s.found[st.Name] != line {
			s.found[st.Name] = line
			slog.Info("agent found", args...)
		}
	}
}

// find looks for a and asks its CLI what it is, which Remembered gives
// again; not what a caller that went away cut short.
func (s *Service) find(ctx context.Context, a Agent) Status {
	if a.BuiltIn != nil {
		return builtIn(a)
	}
	path := s.lookPath(a.CLI, a.Also)
	if path == "" {
		return Status{Agent: a, Problem: "Not installed"}
	}
	file, ok := programAt(path) // before it's asked: an update meanwhile is another
	st := s.ask(ctx, a, path)
	if ok && ctx.Err() == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.probed == nil {
			s.probed = map[string]probed{}
		}
		s.probed[a.Name] = probed{file: file, status: st}
	}
	return st
}

// builtIn is how an agent in the daemon's own process is.
func builtIn(a Agent) Status {
	st := Status{Agent: a, Ready: true}
	if err := a.BuiltIn(); err != nil {
		st.Problem, st.Ready = err.Error(), false
	}
	return st
}

// ask asks a's CLI at path what it is.
func (s *Service) ask(ctx context.Context, a Agent, path string) Status {
	st := Status{Agent: a, Path: path}
	st.Version = s.version(ctx, a, st.Path)
	old, _ := agentproc.Older(st.Version, a.Min) // false when either is none
	if a.Min != "" && st.Version != "" && old {
		st.Problem = fmt.Sprintf("Needs %s or newer", a.Min)
	}
	run := func(args ...string) ([]byte, error) { return s.probe(ctx, st.Path, nil, "", args...) }
	if a.Lacks != nil && st.Problem == "" {
		st.Problem = a.Lacks(run)
	}
	if a.SignedIn != nil && st.Problem == "" {
		st.SignedIn = a.SignedIn(run)
	}
	st.Ready = st.Problem == ""
	return st
}

// lookPath finds name on the agents' PATH, else the first of also that is
// a program (on Windows, with one of PATHEXT's extensions: ante.exe).
func (s *Service) lookPath(name string, also []string) string {
	if p := s.env.LookPath(name); p != "" {
		return p
	}
	for _, p := range also {
		if p := shellenv.LookPath(p, s.env.Environ()); p != "" {
			return p
		}
	}
	return ""
}

// version is the CLI's version at path, as a's Version reads it, else
// versionIn of its --version; "" when that can't be read.
func (s *Service) version(ctx context.Context, a Agent, path string) string {
	if a.Version != nil {
		return a.Version(func(bare []string, args ...string) ([]byte, error) {
			var env []string // nil and "": as a chat runs it
			var dir string
			if bare != nil {
				env, dir = agentproc.Bare(s.env.Environ(), bare)
			}
			return s.probe(ctx, path, env, dir, args...)
		})
	}
	if out, err := s.probe(ctx, path, nil, "", "--version"); err == nil {
		return versionIn(string(out))
	}
	return ""
}

var versionRE = regexp.MustCompile(`\d+\.\d+(\.\d+)?(-[0-9A-Za-z.-]+)?`)

// versionIn finds the version in what `--version` printed: "2.1.310
// (Claude Code)", "codex-cli 0.163.0", "ante 0.2.14"; without build
// metadata ("0.5.3+1.4.0.74f46864", PiG's, is 0.5.3).
func versionIn(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return versionRE.FindString(line)
}

// Run finds what starting the agent named name takes, or says why it
// can't start. It asks no CLI anything, so it's quick.
func (s *Service) Run(name string) (model.AgentRun, error) {
	a, ok := s.agent(name)
	if !ok {
		return model.AgentRun{}, fmt.Errorf("Nushi doesn't know the agent %q", name)
	}
	if a.BuiltIn != nil {
		return model.AgentRun{Env: s.Environ()}, a.BuiltIn()
	}
	r := model.AgentRun{CLI: s.lookPath(a.CLI, a.Also), Env: s.Environ()}
	if r.CLI == "" {
		return r, fmt.Errorf("%s isn't installed: there's no %s on PATH%s", a.Title, a.CLI, alsoIn(a.Also))
	}
	return r, nil
}

// alsoIn names the folders of also, the other places an agent's CLI is
// looked for, after "on PATH": " or in ~/.local/bin", your home folder as
// "~". "" for none.
func alsoIn(also []string) string {
	home, _ := os.UserHomeDir()
	var dirs []string
	for _, p := range also {
		d := filepath.Dir(p)
		if rel, err := filepath.Rel(home, d); home != "" && err == nil && filepath.IsLocal(rel) {
			d = "~/" + filepath.ToSlash(rel)
		}
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 0 {
		return ""
	}
	return " or in " + strings.Join(dirs, " or ")
}

// Explain adds to why the agent named name failed to start, when its CLI
// is a version it wasn't tested with, which versions it was.
func (s *Service) Explain(name string) func(error) error {
	return func(err error) error {
		a, ok := s.agent(name)
		run, rerr := s.Run(name)
		if !ok || rerr != nil || len(a.Tested) == 0 {
			return err
		}
		v := s.version(context.Background(), a, run.CLI)
		if v == "" || slices.Contains(a.Tested, v) {
			return err
		}
		return &UntestedError{Err: err, Title: a.Title, Tested: a.Tested, Version: v}
	}
}

// UntestedError is a failed start of an agent whose CLI is a version
// Nushi wasn't tested with, as Explain marks it. It is typed so the API
// can keep the hint beside the short why it gives the app.
type UntestedError struct {
	Err     error
	Title   string   // the agent's: "Ante"
	Tested  []string // the versions Nushi was tested with
	Version string   // the CLI's own
}

// Note is the hint itself: which versions Nushi was tested with.
func (e *UntestedError) Note() string {
	return fmt.Sprintf("Nushi was tested with %s %s; this is %s", e.Title, strings.Join(e.Tested, " and "), e.Version)
}

func (e *UntestedError) Error() string { return e.Err.Error() + " (" + e.Note() + ")" }

func (e *UntestedError) Unwrap() error { return e.Err }
