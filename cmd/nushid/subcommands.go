package main

import (
	"context"
	"fmt"
	"os"

	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/pi"
)

// subcommands are the programs this executable also is, by its first
// argument: the bridges and Go agents the daemon runs agents through
// (agentproc.SelfCommand), a chat's agent's MCP server of Nushi's tools,
// -version, and -stop-for-setup, which Windows's installer runs. Each returns the process's exit code. A new one goes here, and
// in TestSubcommands, never in another check of os.Args in main.
var subcommands = map[string]func() int{
	ante.Command: func() int { // the bridge Nushi runs Ante through
		ante.ServeBridge(os.Stdin, os.Stdout, os.Stderr)
		return 0
	},
	pi.Pi.Command(): func() int { // and Pi
		pi.Pi.ServeBridge(os.Stdin, os.Stdout, os.Stderr)
		return 0
	},
	pi.PiG.Command(): func() int { // and PiG
		pi.PiG.ServeBridge(os.Stdin, os.Stdout, os.Stderr)
		return 0
	},
	freehand.Command: func() int { // and Freehand
		freehand.ServeBridge(os.Stdin, os.Stdout, os.Stderr)
		return 0
	},
	claude.AgentCommand: func() int { // Claude, through its Go agent (ADR 0066)
		return failed(runClaudeAgent())
	},
	codex.AgentCommand: func() int { // Codex, through its Go agent (ADR 0142)
		return failed(runCodexAgent())
	},
	mcpserver.Command: func() int { // a chat's agent's MCP server of Nushi's tools
		return mcpserver.ServeDaemon(context.Background(), os.Getenv(mcpserver.SocketEnv), os.Getenv(mcpserver.KeyEnv),
			os.Stdin, os.Stdout, os.Stderr)
	},
	"-version": func() int { // which build this is, for a person or a script
		fmt.Println("nushid", version()) //nolint:forbidigo // -version's answer
		return 0
	},
	stopForSetupFlag: func() int { // the daemons of an install stopped before its files change
		return stopForSetupCommand(os.Args[2:])
	},
}

// stopForSetupFlag is the subcommand Windows's installer runs before it
// replaces or removes the install's files (stopforsetup_windows.go).
const stopForSetupFlag = "-stop-for-setup"

// subcommand is the subcommand args (the process's, after its name)
// run, if their first is one.
func subcommand(args []string) (run func() int, ok bool) {
	if len(args) == 0 {
		return nil, false
	}
	run, ok = subcommands[args[0]]
	return run, ok
}

// failed is a Go agent's exit code: 1 when it failed (its Main logged
// why), else 0.
func failed(err error) int {
	if err != nil {
		return 1
	}
	return 0
}
