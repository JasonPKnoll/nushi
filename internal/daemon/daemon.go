// Package daemon builds nushid's services and wires them together: the
// one composition of the daemon, which cmd/nushid runs with the real
// leaves and internal/e2e with fakes (Leaves), so the tests run the
// daemon that ships.
package daemon

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/afrase/nushi/internal/api"
	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/events"
	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/assistant"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/github"
	"github.com/afrase/nushi/internal/features/jira"
	"github.com/afrase/nushi/internal/features/memory"
	"github.com/afrase/nushi/internal/features/otherchats"
	"github.com/afrase/nushi/internal/features/preview"
	"github.com/afrase/nushi/internal/features/remote"
	"github.com/afrase/nushi/internal/features/restart"
	"github.com/afrase/nushi/internal/features/servers"
	"github.com/afrase/nushi/internal/features/terminals"
	"github.com/afrase/nushi/internal/features/updates"
	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/proctree"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/tools"
	"github.com/afrase/nushi/internal/transcripts"
	"github.com/afrase/nushi/internal/usersettings"
)

// Leaves are the daemon's parts that reach outside it: the login shell,
// the agents' CLIs, the keychain, the network, the relay, this computer's
// processes and the process's log level. Their caller builds each when
// Start asks for it, in the order Start asks (the order the daemon has
// always started in), from what Start built before it; main's are real
// (cmd/nushid), the e2e tests' fakes (internal/daemon/daemontest).
type Leaves interface { //nolint:interfacebloat // every part that reaches outside the daemon, which main and the fakes each give as one set
	// Agents are the agents Nushi knows and the agents feature, with the
	// login shell's environment they start with.
	Agents() ([]knownagents.Agent, *agents.Service)
	// Jira is Jira Cloud, its tokens in the keychain.
	Jira(st *store.Store) *jira.Service
	// Remote is remote access: the relay and the paired devices.
	Remote(st *store.Store, publish func(model.Event)) (*remote.Service, error)
	// Kinds are the agents as chats run them, the first the default.
	Kinds(known []knownagents.Agent, agents *agents.Service) []chats.Kind
	// Processes reads and stops this computer's processes; the record
	// keeps what a clean stop of each agent and dev server ends, once
	// what a crashed daemon left was stopped (proctree.Sweep).
	Processes() (Processes, *proctree.Record)
	// Tools gives a chat's sessions the MCP server of Nushi's tools
	// (MCPTools).
	Tools(t *tools.Service) chats.Tools
	// Timing is how long chats wait and how often they look.
	Timing() chats.Timing
	// Shell starts a terminal's shell, and names it ("": each terminal
	// names its own).
	Shell(agents *agents.Service) (start terminals.Start, name string)
	// Debug sets the log's level from the debug setting, at startup and
	// when a change turns it.
	Debug(on bool)
	// Updates checks for a newer release of Nushi, while prefs say so.
	Updates(prefs updates.Prefs, publish func(model.Event), environ func() []string) *updates.Service
	// ModelsDev is the address of the public list of models for Deshi; "" for none.
	ModelsDev() string
	// GitHub is GitHub, through gh's login or tokens in the keychain.
	GitHub(st *store.Store) *github.Service
	// Push is the transport Web Push goes through.
	Push() http.RoundTripper
	// ServeDevices serves the API for paired devices' channels until stop.
	ServeDevices(devices http.Handler) (stop func())
	// Assistant is the assistant's clock, its ticks and keep-awake.
	Assistant() AssistantLeaves
}

// Processes are this computer's processes as the chats and the dev
// servers read and stop them (proctree.Tree).
type Processes interface {
	chats.Processes
	servers.Procs
}

// Daemon is the daemon's services, started.
type Daemon struct {
	Chats   *chats.Service
	Restart *restart.Service
	Tools   *tools.Service
	Hub     *events.Hub
	// Settings is the settings file (ADR 0166), looked at every second.
	Settings *usersettings.File
	// Socket is the API for this computer's app, behind the token, with
	// the chats' tools under /tools/.
	Socket http.Handler

	closeChats func()
	close      func()
}

// CloseChats ends the terminals and the dev servers, then the
// assistant's scheduler, then the chats, then the assistant (what their
// last turns left for its day files) and usage, once. The terminals and the dev servers end first: a restart
// found none running a moment ago, and ending them before the agents
// (which take up to stopGrace) leaves none the time to start. A stop
// for the update (the app's Restart now while it asks for the restart)
// keeps the running dev servers before they end, for the next daemon to
// start again (servers' kept.go). Usage is written last: the chats' last
// turns end as they close. main runs it while the socket still answers
// (prompts refused, to be sent again), so a new daemon never reopens
// sessions this one's agents are still ending (ADR 0056).
func (d *Daemon) CloseChats() { d.closeChats() }

// Close stops remote access and the devices' server, then CloseChats if
// it hasn't run, then what follows the events, and lets go of the
// transcript copies' folder. Calling it again does nothing.
func (d *Daemon) Close() { d.close() }

// Start builds the daemon on its data folder dir from the leaves, the API
// behind token, and starts it. What runs on its own (the chats' loops,
// what follows the events) runs until Close or ctx's end.
func Start(ctx context.Context, dir, token string, l Leaves) (*Daemon, error) {
	hub := &events.Hub{}
	st := store.New(dir)
	// The settings file (ADR 0166), its old copy in the store's
	// settings.json.
	set := usersettings.Open(filepath.Join(dir, "User", "settings.json"), st)
	known, agentSvc := l.Agents()
	copies, err := transcripts.Open(filepath.Join(dir, "transcripts"))
	if err != nil {
		return nil, err
	}
	jiraSvc := l.Jira(st)
	shows := preview.New(hub.Publish)
	serverTools := &servers.AgentTools{}
	chatTools := &otherchats.Set{}
	todoTools := &assistant.Tools{} // the To do tool, given the assistant once it is built
	toolSvc := tools.New(jiraSvc.Tools(), shows, serverTools, chatTools, todoTools)
	remoteSvc, err := l.Remote(st, hub.Publish)
	if err != nil {
		return nil, err
	}
	kinds := l.Kinds(known, agentSvc)
	usageSvc, closeUsage := openUsage(filepath.Join(dir, "nushi.db"), st) //nolint:contextcheck // the database opens on its own context, as main's always did: ctx ends the daemon's loops, not the open
	procs, record := l.Processes()
	follow, unfollow := context.WithCancel(ctx)
	chatSvc := chats.New(ctx, kinds, chats.Options{Remembered: st, Sessions: st, Worktrees: git.Worktrees{},
		Scratch: filepath.Join(dir, "scratch"), Uploads: filepath.Join(dir, "uploads"), Publish: hub.Publish, Tools: l.Tools(toolSvc),
		Viewers: remoteSvc, Processes: procs, Record: record, Copies: copies, CopiesOn: set.KeepTranscripts, CopyDays: set.TranscriptDays,
		Sleep: set, Timing: l.Timing(), Meter: usageSvc, ChatMessages: set.AgentsMessageChats})
	shows.UseChats(chatSvc)
	chatTools.Use(chatSvc)
	// The assistant (ADR 0168), before any prompt: the chats ask it
	// whether its chat rolls first. One whose state can't be read is
	// left out, the chats go on, and GetAssistant answers it off with why
	// (unservedAssistant); its other calls answer Unimplemented. Its
	// home moves to its place now (MoveHome), before the kept terminals
	// and dev servers start at their folders and before anything of the
	// assistant runs.
	al := l.Assistant()
	asst, asstErr := newAssistant(dir, al, chatSvc, hub.Publish)
	if asstErr != nil {
		slog.Error("the assistant isn't served", "err", asstErr)
	} else if err := asst.svc.MoveHome(ctx); err != nil {
		slog.Warn("the assistant's home didn't move", "err", err)
	}
	shell, shellName := l.Shell(agentSvc)
	termSvc := terminals.New(shell, shellName, chatSvc, hub.Publish)
	termSvc.Keep(filepath.Join(dir, "terminals.json"))
	chatSvc.UseTerminals(termSvc)
	go hub.Follow(follow, termSvc.Follow)
	srvSvc := newServers(record, chatSvc, agentSvc, procs, hub.Publish)
	trustSvc := newTrust(known, st)
	srvSvc.Keep(ctx, filepath.Join(dir, "servers-kept.json"), trustSvc)
	chatSvc.UseServers(srvSvc)
	serverTools.Use(srvSvc)
	go hub.Follow(follow, srvSvc.Follow)
	agentSvc.UseChats(chatSvc)
	// The API, on the socket for the app (with the token) and on each
	// paired device's channel (ADR 0034).
	l.Debug(set.DebugLog())
	updateSvc := l.Updates(set, hub.Publish, agentSvc.Environ)
	owned := ownedRemote(set, remoteSvc)
	if asst != nil {
		owned = append(owned, ownedAssistant(set, asst.svc)...)
		owned = append(owned, ownedOffers(follow, set, asst.svc))
	}
	set.OnChange(settingsChanged(l.Debug, updateSvc, chatSvc.DropChatMessages, lookUp(known), owned)) //nolint:contextcheck // what a change starts outlives it
	takeOwned(set, owned)
	go set.Run(follow)
	runners := restart.Together{termSvc, srvSvc, updateSvc}
	if asst != nil {
		runners = append(runners, asst.sched) // a dream holds the restart
	}
	restarts := restart.New(chatSvc, runners)
	sv := api.Services{Settings: set, SettingsFile: set, ChatFiles: st, Chats: chatSvc, Agents: agentSvc, MCP: newMCP(known, agentSvc, chatSvc.MCPChanged),
		Skills: newSkills(known), Terms: termSvc, Trust: trustSvc, Hub: hub, Memory: memory.New(chatSvc), Restart: restarts,
		Jira: jiraSvc, Remote: remoteSvc, Servers: srvSvc}
	for _, a := range known {
		if a.Connections != nil {
			sv.Connections = a.Connections
			a.Connections.UseTrust(trustSvc)
			a.Connections.UseNushi(toolSvc, deshi.Wishes{Prompt: set.DeshiPrompt, Instructions: set.DeshiInstructions, ModelsDev: set.DeshiModelsDev, Catalog: l.ModelsDev()})
		}
	}
	toolDeps := otherchats.Deps{Untrusted: untrusted(trustSvc), MessageChats: set.AgentsMessageChats}
	if asst != nil {
		toolDeps.Zone, toolDeps.ActivityOn = al.Zone, asst.activityOn
	}
	chatTools.UseDeps(toolDeps)
	if asstErr != nil {
		sv.Assistant = unservedAssistant{why: "Can't start the assistant: " + asstErr.Error()}
	}
	if asst != nil {
		asst.serve(&sv)
		todoTools.Use(asst.svc)
		go hub.Follow(follow, asst.svc.Follow)
		go hub.Follow(follow, asst.sched.Follow)
	}
	sv.GitHub = l.GitHub(st)
	chatSvc.UseGitHub(sv.GitHub)
	sv.Updates = updateSvc
	sv.Usage = usageSvc
	if err := usePush(st, remoteSvc, chatSvc, kinds, l.Push()); err != nil {
		unfollow()
		return nil, err
	}
	chatSvc.Run() // once the chats have all that is set after New
	if asst != nil {
		asst.start(follow, al.Ticks(follow), al.Now)
	}
	go hub.Follow(follow, remoteSvc.Follow)
	socket, devices := api.Handlers(sv, toolSvc, token)
	stopDevices := l.ServeDevices(devices)
	closeChats := sync.OnceFunc(func() { //nolint:contextcheck // deshi gets the stop's own few seconds, past ctx's end
		// A stop while the app asks for the update's restart (its Restart
		// now), or the restart itself: the next daemon starts the servers
		// again.
		if isClosed(restarts.Due()) || restarts.Asked() {
			srvSvc.KeepRunning()
		}
		termSvc.CloseAll()
		srvSvc.CloseAll()
		if asst != nil {
			asst.close() // no run starts as the chats close
		}
		chatSvc.Close()
		if asst != nil {
			asst.closed() // the last turns' ends written
		}
		for _, a := range known {
			if a.Connections != nil {
				a.Connections.Close()
			}
		}
		closeUsage()
	})
	return &Daemon{Chats: chatSvc, Restart: restarts, Tools: toolSvc, Hub: hub, Settings: set, Socket: socket, closeChats: closeChats,
		close: sync.OnceFunc(func() {
			remoteSvc.Close()
			stopDevices() // stopping: nothing is left to tell
			closeChats()
			unfollow()
			// The copies' folder, which Windows removes nothing of while
			// it is held; no chat writes a copy once they've closed.
			_ = copies.Close()
		})}, nil
}

// isClosed says whether ch is closed, without waiting.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
