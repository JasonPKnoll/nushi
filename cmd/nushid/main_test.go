package main

import (
	"testing"

	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/pi"
)

// The daemon runs with no arguments or -login; anything else is refused,
// so `nushid -h` starts no daemon.
func TestDaemonArgs(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		login bool
		ok    bool
	}{
		{nil, false, true},
		{[]string{"-login"}, true, true},
		{[]string{"-psn_0_12345", "-login"}, true, true},
		{[]string{"-h"}, false, false},
		{[]string{"--help"}, false, false},
		{[]string{"-login", "extra"}, false, false},
		{[]string{"login"}, false, false},
	} {
		login, err := daemonArgs(tc.args)
		if login != tc.login || (err == nil) != tc.ok {
			t.Errorf("daemonArgs(%q) = %v, %v", tc.args, login, err)
		}
	}
}

// Every subcommand a harness hands a child process it starts as this
// executable (agentproc.SelfCommand, and the tools' MCP server the daemon
// names in session/new) is in the table, with -version, and nothing else
// is: a name missing would start the daemon in the agent's place.
func TestSubcommands(t *testing.T) {
	names := []string{
		ante.Command,
		pi.Pi.Command(),
		pi.PiG.Command(),
		freehand.Command,
		claude.AgentCommand,
		codex.AgentCommand,
		mcpserver.Command,
		"-version",
		stopForSetupFlag,
	}
	for _, name := range names {
		if _, ok := subcommand([]string{name}); !ok {
			t.Errorf("%q isn't a subcommand", name)
		}
	}
	if len(subcommands) != len(names) {
		t.Errorf("subcommands has %d names, want %d: %q", len(subcommands), len(names), names)
	}
	for _, args := range [][]string{nil, {loginFlag}, {"ante-acpx"}} {
		if _, ok := subcommand(args); ok {
			t.Errorf("subcommand(%q) is one", args)
		}
	}
}
