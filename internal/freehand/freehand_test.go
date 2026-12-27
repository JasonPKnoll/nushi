package freehand

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

var harness Harness

func TestInfo(t *testing.T) {
	want := model.HarnessInfo{Name: "freehand", Title: "Freehand", Resume: "freehand --resume", ClientMCP: true, MCPInCode: true, Moves: true, LateModels: true}
	if got := harness.Info(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// The errors are Freehand 0.1.3's own, from session/load.
func TestGone(t *testing.T) {
	invalid := func(message string) error {
		return fmt.Errorf("session/load: %w", &acp.Error{Code: acp.ErrorCodeInvalidParams, Message: message})
	}
	for _, c := range []struct {
		err  error
		want bool
	}{
		{invalid("Session not found."), true},
		{invalid("cwd does not match the saved session directory."), false},
		{invalid("Invalid sessionId."), false},
		{&acp.Error{Code: acp.ErrorCodeResourceNotFound, Message: "Session not found."}, false},
		{errors.New("session not found"), false},
		{nil, false},
	} {
		if got := harness.Gone(c.err); got != c.want {
			t.Errorf("Gone(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

// Home follows FREEHAND_HOME, else ~/.freehand.
func TestHome(t *testing.T) {
	home := t.TempDir()
	testcheck.Home(t, home)
	t.Setenv("FREEHAND_HOME", "")
	if got, want := Home(), filepath.Join(home, ".freehand"); got != want {
		t.Errorf("default Home = %s, want %s", got, want)
	}
	custom := filepath.Join(home, "custom-fh")
	t.Setenv("FREEHAND_HOME", custom)
	if got := Home(); got != custom {
		t.Errorf("FREEHAND_HOME Home = %s, want %s", got, custom)
	}
}

// With no freehand on PATH, initialize says so in the words the other
// bridges use for a missing CLI, not Go's exec error.
func TestServeBridgeWithoutFreehand(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("FREEHAND_HOME", t.TempDir())

	conn := acptest.Connect(t, func(in io.Reader, out io.Writer) { ServeBridge(in, out, io.Discard) })
	_, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1})
	if err == nil || !strings.Contains(err.Error(), "Freehand isn't installed: there's no freehand on PATH") {
		t.Errorf("initialize = %v", err)
	}
}

// A freehand whose `freehand acp --help` prints freehand's own usage, as
// the PyPI release of 0.1.3 does, lacks `freehand acp`; one that prints
// the subcommand's has it, and an answer that tells neither, or a failed
// run, isn't taken as lacking it.
func TestLacks(t *testing.T) {
	for _, tc := range []struct {
		out  string
		err  error
		want string
	}{
		{"usage: freehand acp [-h]\n\noptions:\n  -h, --help  show this help message and exit\n", nil, ""},
		{"usage: freehand [-h] [--version] [-p TASK] [--json] [-c] [--resume [SESSION]]\n", nil, NoACP},
		{"something else\n", nil, ""},
		{"", errors.New("exit status 2"), ""},
	} {
		var asked []string
		got := Lacks(func(args ...string) ([]byte, error) {
			asked = args
			return []byte(tc.out), tc.err
		})
		if got != tc.want || strings.Join(asked, " ") != "acp --help" {
			t.Errorf("%q: %q (asked %q)", tc.out, got, asked)
		}
	}
}
