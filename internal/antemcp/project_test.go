package antemcp

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// garden is a project at a temp folder's real path, with a nested folder
// beds/north: its .ante/settings.json holds ante (none for ""), its
// .mcp.json claude (none for ""). It returns the project and the nested
// folder.
func garden(t *testing.T, ante, claude string) (dir, sub string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub = filepath.Join(dir, "beds", "north")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if ante != "" {
		if err := os.MkdirAll(filepath.Join(dir, ".ante"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".ante", "settings.json"), []byte(ante), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if claude != "" {
		if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(claude), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, sub
}

const (
	anteProject = `{
  "model": "kimi-k3",
  "mcp_servers": {"seed-catalog": {"url": "https://seeds.example.com/mcp"}, "fs": {"command": "fs-mcp", "args": ["--root", "."]}}
}
`
	claudeProject = `{"mcpServers": {"seed-catalog": {"type": "http", "url": "https://other.example.com/mcp"}, "oven-timer": {"type": "stdio", "command": "oven-timer-mcp"}}}
`
)

func rowsOf(got []model.MCPServer) []string {
	var out []string
	for _, sv := range got {
		out = append(out, sv.Scope+" "+sv.Name+" "+filepath.Base(sv.Source)+" "+map[bool]string{true: "shadowed", false: "used"}[sv.Shadowed]+" "+sv.Config)
	}
	return out
}

// A folder's project servers are the nearest .ante/settings.json's and
// .mcp.json's, the first winning on a name; one of yours a project's of
// its name replaces is shadowed. A folder that isn't absolute has none.
func TestAProjectsServersAreListed(t *testing.T) {
	home(t, settings)
	_, sub := garden(t, anteProject, claudeProject)
	got, err := (Ante{}).Servers(sub)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`user fs settings.json shadowed {"args":["--root","/"],"command":"fs-mcp","enabled_tools":["read"],"env":{"TOKEN":"s3cret"}}`,
		`user web settings.json used {"enabled_tools":[],"type":"http","url":"https://example.com/mcp"}`,
		`project fs settings.json used {"args":["--root","."],"command":"fs-mcp"}`,
		`project seed-catalog settings.json used {"type":"http","url":"https://seeds.example.com/mcp"}`,
		`project oven-timer .mcp.json used {"type": "stdio", "command": "oven-timer-mcp"}`,
		`project seed-catalog .mcp.json shadowed {"type": "http", "url": "https://other.example.com/mcp"}`,
	}
	if rows := rowsOf(got); !slices.Equal(rows, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	if got, _ := (Ante{}).Servers(""); len(got) != 2 {
		t.Errorf("no folder: %v", rowsOf(got))
	}
}

// An Ante older than 0.4.1 reads no project's servers: their rows say so
// and replace none of yours, which is checked. A project's file that
// doesn't read is left out, yours and the other file's still listed.
func TestAProjectsServersOnAnOldAnteOrABrokenFile(t *testing.T) {
	home(t, settings)
	_, sub := garden(t, anteProject, "")
	old := filepath.Join(t.TempDir(), "ante")
	if err := os.WriteFile(old, []byte("#!/bin/sh\necho 'ante 0.3.2'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := Ante{Run: func() (model.AgentRun, error) { return model.AgentRun{CLI: old}, nil }}
	got, err := a.Servers(sub)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`user fs settings.json used {"args":["--root","/"],"command":"fs-mcp","enabled_tools":["read"],"env":{"TOKEN":"s3cret"}}`,
		`user web settings.json used {"enabled_tools":[],"type":"http","url":"https://example.com/mcp"}`,
		`project fs settings.json used {"args":["--root","."],"command":"fs-mcp"}`,
		`project seed-catalog settings.json used {"type":"http","url":"https://seeds.example.com/mcp"}`,
	}
	if rows := rowsOf(got); !slices.Equal(rows, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	for _, sv := range got {
		if held := sv.Held; (sv.Scope == "project") != (held == "Ante 0.3.2 doesn't read a project's servers (0.4.1 does): run `ante update`") {
			t.Errorf("%s %s held %q", sv.Scope, sv.Name, held)
		}
	}

	dir, sub := garden(t, anteProject, `{"mcpServers": {"oven-timer": {"command": "x"},}}`)
	got, err = (Ante{}).Servers(sub)
	if err != nil {
		t.Fatal(err)
	}
	if rows := rowsOf(got); len(rows) != 4 || slices.ContainsFunc(rows, func(r string) bool { return strings.Contains(r, ".mcp.json") }) {
		t.Errorf("with a broken %s: %q", filepath.Join(dir, ".mcp.json"), rows)
	}
}

// A project's server is added to the nearest .ante/settings.json, every
// other byte kept and its mode, or to one made in the folder; changed
// and removed in the file that has it, a .mcp.json in Claude's format.
func TestAProjectsServersChangeInTheirFile(t *testing.T) {
	ctx := context.Background()
	path := home(t, settings)
	dir, sub := garden(t, anteProject, claudeProject)
	a := Ante{}
	if err := a.Add(ctx, sub, "project", "flour-scale", `{"command":"scale-mcp","type":"stdio"}`); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".ante", "settings.json"))
	if !strings.Contains(string(b), `"model": "kimi-k3"`) || !strings.Contains(string(b), `"flour-scale": {"command":"scale-mcp"}`) ||
		!strings.Contains(string(b), `"fs": {"command": "fs-mcp", "args": ["--root", "."]}`) {
		t.Errorf("added:\n%s", b)
	}
	if fi, _ := os.Stat(filepath.Join(dir, ".ante", "settings.json")); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode())
	}
	if _, err := os.Stat(filepath.Join(sub, ".ante")); !os.IsNotExist(err) {
		t.Errorf("made the folder's own .ante: %v", err)
	}
	if err := a.Replace(ctx, sub, "project", "oven-timer", `{"type":"stdio","command":"oven-timer-mcp","args":["--warm"],"env":null}`); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, ".mcp.json"))
	if !strings.Contains(string(b), `"oven-timer": {"type": "stdio", "command": "oven-timer-mcp", "args": ["--warm"]}`) {
		t.Errorf(".mcp.json after the edit:\n%s", b)
	}
	if err := a.Remove(ctx, sub, "project", "seed-catalog"); err != nil {
		t.Fatal(err)
	}
	got, _ := a.Servers(sub)
	rows := rowsOf(got)
	if !slices.Contains(rows, `project seed-catalog .mcp.json used {"type": "http", "url": "https://other.example.com/mcp"}`) {
		t.Errorf("after the remove: %q", rows)
	}
	if b, _ := os.ReadFile(path); string(b) != settings {
		t.Errorf("your settings changed:\n%s", b)
	}

	// No .ante/settings.json anywhere: one is made in the folder.
	home(t, "")
	_, sub = garden(t, "", "")
	if err := a.Add(ctx, sub, "project", "garden-hose", `{"command":"hose-mcp"}`); err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(sub, ".ante", "settings.json")
	for p, want := range map[string]os.FileMode{made: 0o644, filepath.Dir(made): 0o755} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v, %v", p, fi.Mode(), err)
		}
	}
}

// What can't be changed is refused, nothing written: a name a project's
// file has (add), one it hasn't, a .ante that links out of the folder,
// an Ante too old to read a project's servers; a sign-in to a server
// only the project has, which Ante does only when run in its folder.
func TestARefusedProjectChangeWritesNothing(t *testing.T) {
	ctx := context.Background()
	home(t, settings)
	dir, sub := garden(t, anteProject, claudeProject)
	before, _ := os.ReadFile(filepath.Join(dir, ".ante", "settings.json"))
	a := Ante{}
	for _, c := range []struct {
		err  error
		want string
	}{
		{a.Add(ctx, sub, "project", "oven-timer", `{"command":"x"}`), filepath.Join(dir, ".mcp.json") + " already has a server named oven-timer"},
		{a.Remove(ctx, sub, "project", "pantry"), "the project has no server named pantry here"},
		{a.Replace(ctx, sub, "project", "fs", `{"type":"sse","url":"https://h/sse"}`), "Ante doesn't speak the legacy SSE transport: use the server's Streamable HTTP URL"},
		{a.Login(ctx, sub, "oven-timer"), "Ante signs in to a project's server only when run in its folder, which Nushi doesn't do: run `ante auth login oven-timer` in " + sub + " in a terminal"},
		{a.Logout(ctx, sub, "pantry"), "Ante has no server named pantry"},
	} {
		if c.err == nil || c.err.Error() != c.want {
			t.Errorf("refused with %v, want %q", c.err, c.want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".ante", "settings.json")); !bytes.Equal(b, before) {
		t.Errorf("written:\n%s", b)
	}

	old := filepath.Join(t.TempDir(), "ante")
	if err := os.WriteFile(old, []byte("#!/bin/sh\necho 'ante 0.3.2'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a = Ante{Run: func() (model.AgentRun, error) { return model.AgentRun{CLI: old}, nil }}
	if err := a.Add(ctx, sub, "project", "flour-scale", `{"command":"x"}`); err == nil ||
		err.Error() != "Ante 0.3.2 reads no project's MCP servers (0.4.1 does): run `ante update`, or add it for you" {
		t.Errorf("an old Ante: %v", err)
	}

	outside := t.TempDir()
	victim := filepath.Join(outside, "settings.json")
	if err := os.WriteFile(victim, []byte(`{"mcp_servers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, sub = garden(t, "", "")
	if err := os.Symlink(outside, filepath.Join(sub, ".ante")); err != nil {
		t.Fatal(err)
	}
	err := (Ante{}).Add(ctx, sub, "project", "flour-scale", `{"command":"x"}`)
	if err == nil || !strings.HasSuffix(err.Error(), " is a link out of its folder: Nushi changes it only inside the folder") {
		t.Errorf("a link out: %v", err)
	}
	if b, _ := os.ReadFile(victim); string(b) != `{"mcp_servers":{}}` {
		t.Errorf("the file outside became %s", b)
	}
}

// A folder whose .ante is Ante's own (your home folder, or one ANTE_HOME
// names) holds your settings, not a project's: an add there is refused,
// your settings as they were.
func TestAProjectAddNeverGoesInYourSettings(t *testing.T) {
	ctx := context.Background()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testcheck.Home(t, folder)
	for _, anteHome := range []string{filepath.Join(folder, ".ante"), ""} {
		t.Setenv("ANTE_HOME", anteHome)
		yours := filepath.Join(folder, ".ante", "settings.json")
		if err := os.MkdirAll(filepath.Dir(yours), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(yours, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
		err := (Ante{}).Add(ctx, folder, "project", "oven-timer", `{"command":"oven-timer-mcp"}`)
		if want := yours + " is your own Ante settings, not a project's: add the server as yours"; err == nil || err.Error() != want {
			t.Errorf("ANTE_HOME %q: %v, want %q", anteHome, err, want)
		}
		if b, _ := os.ReadFile(yours); string(b) != settings {
			t.Errorf("ANTE_HOME %q: your settings became\n%s", anteHome, b)
		}
	}
}

// The check reads yours only: a project's servers are unknown, and one of
// yours a project's replaces isn't reported; with none of yours left,
// Ante isn't started.
func TestAProjectsServersAreNotChecked(t *testing.T) {
	home(t, `{"mcp_servers": {"fs": {"command": "fs-mcp"}}}`)
	_, sub := garden(t, anteProject, "")
	got, err := (Ante{}).Check(context.Background(), sub) // no Spawn: it would panic
	if err != nil {
		t.Fatal(err)
	}
	want := []model.MCPServer{{Name: "fs", Scope: "project", State: "unknown", Detail: notChecked},
		{Name: "seed-catalog", Scope: "project", State: "unknown", Detail: notChecked}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check = %+v", got)
	}
}

// The real Ante (NUSHI_ANTE_LIVE=1, on a throwaway HOME and ANTE_HOME,
// telemetry off) lists a server Nushi added to a project's file as the
// project's, and one Nushi removed no more.
func TestLiveAnteReadsAProjectsServers(t *testing.T) {
	if os.Getenv("NUSHI_ANTE_LIVE") != "1" {
		t.Skip("set NUSHI_ANTE_LIVE=1 to run the real ante")
	}
	cli, err := exec.LookPath("ante")
	if err != nil {
		t.Skip("no ante on PATH")
	}
	home(t, `{"mcp_servers": {"oven-timer": {"command": "/usr/bin/false"}}}`)
	t.Setenv("ANTE_TELEMETRY", "off")
	dir, sub := garden(t, "", "")
	if err := exec.Command("git", "init", "-q", dir).Run(); err != nil {
		t.Fatal(err)
	}
	a := Ante{Run: func() (model.AgentRun, error) { return model.AgentRun{CLI: cli, Env: os.Environ()}, nil }}
	ctx := context.Background()
	if err := a.Add(ctx, sub, "project", "seed-catalog", `{"type":"http","url":"http://127.0.0.1:9/mcp"}`); err != nil {
		t.Fatal(err)
	}
	list := func() string {
		cmd := exec.Command(cli, "mcp", "list", "--json")
		cmd.Dir = sub
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("ante mcp list: %v", err)
		}
		return string(out)
	}
	got := list()
	if !strings.Contains(got, `"seed-catalog"`) || !strings.Contains(got, `"project"`) {
		t.Errorf("listed %s", got)
	}
	t.Logf("ante mcp list --json: %s", got)
	if err := a.Remove(ctx, sub, "project", "seed-catalog"); err != nil {
		t.Fatal(err)
	}
	if got := list(); strings.Contains(got, `"seed-catalog"`) {
		t.Errorf("still listed %s", got)
	}
}
