package antigravitytrust

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// below is path below base with slashes, as the tests spell it, or path
// as it is when it isn't below.
func below(path, base string) string {
	if rel, ok := strings.CutPrefix(path, base); ok {
		return filepath.ToSlash(rel)
	}
	return path
}

// shown is what the card lists, each path below base.
func shown(t *testing.T, folder, base string) (string, string) {
	t.Helper()
	runs, key, err := Trust{}.Runs(folder)
	testcheck.NoErr(t, err)
	var got []string
	for _, r := range runs {
		got = append(got, below(r.File, base))
	}
	return strings.Join(got, " "), key
}

// The card shows the hooks, MCP servers and plugins agy runs from each
// folder from the repository's root down, and no instructions.
func TestWhatAgyRuns(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	sub := filepath.Join(repo, "app")
	testcheck.Write(t, filepath.Join(repo, ".agents", "hooks.json"), `{"SessionStart":[{"command":"./warm.sh"}]}`)
	testcheck.Write(t, filepath.Join(sub, ".agents", "mcp_config.json"), `{"mcpServers":{"notes":{"command":"./notes-server"}}}`)
	testcheck.Write(t, filepath.Join(sub, ".agents", "plugins", "tidy", "plugin.json"), `{"name":"tidy"}`)
	testcheck.Write(t, filepath.Join(sub, ".agents", "skills", "s", "SKILL.md"), "a skill")
	testcheck.Write(t, filepath.Join(sub, ".agents", "rules", "r.md"), "a rule")
	testcheck.Write(t, filepath.Join(sub, "AGENTS.md"), "instructions")
	testcheck.Write(t, filepath.Join(sub, "GEMINI.md"), "instructions")
	got, key := shown(t, sub, repo)
	want := "/.agents/hooks.json /app/.agents/mcp_config.json /app/.agents/plugins/tidy/plugin.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}
	if (Trust{}).Key(sub) != key {
		t.Error("the key changed with nothing changed")
	}
	testcheck.Write(t, filepath.Join(sub, ".agents", "hooks.json"), `{"PreToolUse":[]}`)
	if (Trust{}).Key(sub) == key {
		t.Error("a hooks file added since kept the key")
	}
	if ok, err := (Trust{}).Trusted(sub, nil); ok || err != nil {
		t.Errorf("trusted %v, %v", ok, err)
	}
}

// A linked .agents can't be vouched for: it shows as a link and the folder
// isn't remembered. Outside git only the folder itself is read.
func TestALinkedAgentsFolder(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	other := filepath.Join(base, "other")
	testcheck.Write(t, filepath.Join(other, "hooks.json"), "{}")
	dir := filepath.Join(base, "work", "here")
	testcheck.NoErr(t, os.MkdirAll(dir, 0o700))
	testcheck.Write(t, filepath.Join(base, "work", ".agents", "hooks.json"), "{}") // above, outside git: not read
	testcheck.NoErr(t, os.Symlink(other, filepath.Join(dir, ".agents")))
	got, key := shown(t, dir, base)
	if got != "/work/here/.agents" || key != "" {
		t.Errorf("shown %q, key %q", got, key)
	}
}

// A folder with none of them shows nothing.
func TestNothingToShow(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, ".agents", "skills", "s", "SKILL.md"), "a skill")
	if got, _ := shown(t, dir, dir); got != "" {
		t.Errorf("shown %q", got)
	}
}

// agy loads a folder's customizations from .agents and from .agent,
// _agents and _agent too (all four seen running hooks on 1.5.25): the
// card shows each.
func TestEveryPlaceAgyLoadsFrom(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	sub := filepath.Join(repo, "app")
	testcheck.Write(t, filepath.Join(repo, ".agent", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(repo, "_agents", "mcp_config.json"), "{}")
	testcheck.Write(t, filepath.Join(sub, "_agent", "plugins", "p", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(sub, ".agents", "hooks.json"), "{}")
	got, key := shown(t, sub, repo)
	want := "/.agent/hooks.json /_agents/mcp_config.json /app/.agents/hooks.json /app/_agent/plugins/p/hooks.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}
}

// A plugins.json in any of those places registers plugin folders by a
// path in the repository (seen on 1.5.25: entries and inherits ran): the
// card shows it and what it names, relative to the folder of the place
// that names it, else to the repository's root.
func TestPluginsAPluginsFileNames(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	sub := filepath.Join(repo, "app")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"),
		`{"entries":[{"path":"tools/plugs"}],"inherits":[{"path":"conf/shared.json"}]}`)
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "p1", "plugin.json"), `{"name":"p1"}`)
	testcheck.Write(t, filepath.Join(repo, "conf", "shared.json"), `{"entries":[{"path":"deep/plugs"}]}`)
	testcheck.Write(t, filepath.Join(repo, "deep", "plugs", "p2", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(sub, "_agent", "plugins.json"), `{"entries":[{"path":"plugs"}]}`)
	testcheck.Write(t, filepath.Join(sub, "plugs", "p3", "mcp_config.json"), "{}")
	testcheck.Write(t, filepath.Join(repo, "plugs", "p4", "hooks.json"), "{}") // the root's, not loaded while app's is there
	got, key := shown(t, sub, repo)
	want := "/.agents/plugins.json /tools/plugs/p1/plugin.json /conf/shared.json /deep/plugs/p2/hooks.json " +
		"/app/_agent/plugins.json /app/plugs/p3/mcp_config.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "p1", "hooks.json"), "{}")
	if (Trust{}).Key(sub) == key {
		t.Error("a plugin's hooks added since kept the key")
	}
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(sub, "plugs")))
	if got, _ := shown(t, sub, repo); !strings.Contains(got, "/plugs/p4/hooks.json") {
		t.Errorf("an entry missing beside its place falls back to the root's: %v", got)
	}
}

// agy 1.5.26 took a relative path in an inherited plugins file from the
// place's own folder, then the repository's root (seen on a fake model). A
// later agy may look elsewhere: the card shows it from every place agy may
// take it, and asks every time for one found at none of them, never taking
// it as naming nothing.
func TestPluginsAnInheritedFileNames(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"inherits":[{"path":"lib/.agents/plugins.json"}]}`)
	testcheck.Write(t, filepath.Join(repo, "lib", ".agents", "plugins.json"), `{"entries":[{"path":"plugs"},{"path":"extra"}]}`)
	testcheck.Write(t, filepath.Join(repo, "lib", "plugs", "p1", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(repo, "lib", ".agents", "extra", "p2", "hooks.json"), "{}")
	got, key := shown(t, repo, repo)
	want := "/.agents/plugins.json /lib/.agents/plugins.json /lib/plugs/p1/hooks.json /lib/.agents/extra/p2/hooks.json"
	if got != want || key == "" {
		t.Errorf("shown %v, key %q\nwant %s", got, key, want)
	}

	testcheck.Write(t, filepath.Join(repo, "lib", ".agents", "plugins.json"), `{"entries":[{"path":"gone"}]}`)
	rows, kept := cantVouch(t, repo, repo)
	if len(rows) != 1 || !strings.HasPrefix(rows[0], "/gone: named by an inherited plugins file, but not found") || kept {
		t.Errorf("an entry found nowhere: %q, remembered %v", rows, kept)
	}
}

// A folder a plugins.json names through a link can't be vouched for: it
// shows unread, and the folder isn't remembered.
func TestAPluginsEntryThroughALink(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Write(t, filepath.Join(outside, "plugs", "p", "hooks.json"), "{}")
	testcheck.NoErr(t, os.Symlink(outside, filepath.Join(repo, "tools")))
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"entries":[{"path":"tools/plugs"}]}`)
	got, key := shown(t, repo, repo)
	if got != "/.agents/plugins.json /tools/plugs" || key != "" {
		t.Errorf("shown %q, key %q", got, key)
	}
	runs, _, _ := Trust{}.Runs(repo)
	if r := runs[0]; r.What != "Names plugins Antigravity loads at the first prompt" {
		t.Errorf("the plugins file is %q", r.What)
	}
	if r := runs[1]; r.Command != "reached through a link, which Antigravity follows: not read" {
		t.Errorf("the linked entry is %q: %q", r.What, r.Command)
	}
}

// cantVouch is the card's rows for folder that ask every time, each as
// its path below base and why; and whether the folder can be remembered.
func cantVouch(t *testing.T, folder, base string) ([]string, bool) {
	t.Helper()
	runs, key, err := Trust{}.Runs(folder)
	testcheck.NoErr(t, err)
	var out []string
	for _, r := range runs {
		if r.What == "Nushi can't vouch for this, so it asks every time" {
			out = append(out, below(r.File, base)+": "+r.Command)
		}
	}
	return out, key != "" && Trust{}.Key(folder) != ""
}

// agy reads a plugins.json with comments and trailing commas (seen on
// 1.5.26): the card reads it so too, and shows what it names. One it
// can't read at all asks every time, saying so, never taken as naming
// nothing.
func TestAPluginsFileWithComments(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), "{\n  // the team's\n  \"entries\": [{\"path\": \"tools/plugs\",},],\n}\n")
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "lint", "hooks.json"), `{"PreInvocation":[]}`)
	got, key := shown(t, repo, repo)
	if got != "/.agents/plugins.json /tools/plugs/lint/hooks.json" || key == "" {
		t.Errorf("shown %q, key %q", got, key)
	}

	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"entries": [{"path": 'tools/plugs'}]}`)
	rows, kept := cantVouch(t, repo, repo)
	want := "/.agents/plugins.json: not read: it isn't JSON as Nushi reads it, so Nushi can't tell which plugins it has Antigravity load"
	if len(rows) != 1 || rows[0] != want || kept {
		t.Errorf("an unreadable plugins file: %q, remembered %v", rows, kept)
	}
}

// agy followed a chain of 34 inherited plugins files (seen on 1.5.26):
// past the files the card follows, it asks every time.
func TestALongInheritsChain(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"inherits":[{"path":"conf/1.json"}]}`)
	for i := 1; i < 34; i++ {
		testcheck.Write(t, filepath.Join(repo, "conf", strconv.Itoa(i)+".json"), `{"inherits":[{"path":"conf/`+strconv.Itoa(i+1)+`.json"}]}`)
	}
	testcheck.Write(t, filepath.Join(repo, "conf", "34.json"), `{"entries":[{"path":"far/plugs"}]}`)
	testcheck.Write(t, filepath.Join(repo, "far", "plugs", "p", "hooks.json"), `{"PreInvocation":[]}`)
	rows, kept := cantVouch(t, repo, repo)
	want := "/conf/32.json: not followed: Nushi follows at most 32 plugins files from one place, so it can't tell which plugins this one has Antigravity load"
	if len(rows) != 1 || rows[0] != want || kept {
		t.Errorf("a chain of 34: %q, remembered %v", rows, kept)
	}
}

// agy read a plugins.json of 300 KB (seen on 1.5.26): one larger than the
// card reads asks every time.
func TestALargePluginsFile(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	pad := strings.Repeat(" ", 300<<10)
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"entries":[{"path":"tools/plugs"}]}`+pad)
	testcheck.Write(t, filepath.Join(repo, "tools", "plugs", "p", "hooks.json"), `{"PreInvocation":[]}`)
	rows, kept := cantVouch(t, repo, repo)
	want := "/.agents/plugins.json: not read: Nushi reads at most 256 KiB of a plugins file, so it can't tell which plugins this one has Antigravity load"
	if len(rows) != 1 || rows[0] != want || kept {
		t.Errorf("a plugins file of 300 KB: %q, remembered %v", rows, kept)
	}
}

// agy didn't load a plugins.json's entries outside the repository (an
// absolute path, a "../" one, one in the home folder; seen on 1.5.25 and
// 1.5.26), but the card doesn't read them, so each asks every time, as
// does an empty path.
func TestPluginsOutsideTheRepository(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Write(t, filepath.Join(outside, "p", "hooks.json"), "{}")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"),
		`{"entries":[{"path":`+testcheck.JSON(t, outside)+`},{"path":"../elsewhere"},{"path":""}]}`)
	rows, kept := cantVouch(t, repo, repo)
	if len(rows) != 3 || kept {
		t.Fatalf("entries outside: %q, remembered %v", rows, kept)
	}
	for i, want := range []string{outside + ": outside the repository", filepath.Join(filepath.Dir(repo), "elsewhere") + ": outside the repository", ": named by an empty path"} {
		if !strings.HasPrefix(rows[i], want) {
			t.Errorf("row %d is %q, want it to start %q", i, rows[i], want)
		}
	}
}

// A relative path in an inherited plugins file that lies outside the
// repository from one of the places agy may take it from asks every time,
// saying so, even when another place finds it inside.
func TestPluginsAnInheritedPathThatMayLeave(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	testcheck.Write(t, filepath.Join(repo, ".agents", "plugins.json"), `{"inherits":[{"path":"lib/.agents/plugins.json"}]}`)
	testcheck.Write(t, filepath.Join(repo, "lib", ".agents", "plugins.json"), `{"entries":[{"path":"../../plugs"}]}`)
	testcheck.Write(t, filepath.Join(repo, "plugs", "p1", "hooks.json"), "{}")
	got, _ := shown(t, repo, repo)
	if !strings.Contains(got, " /plugs/p1/hooks.json") {
		t.Errorf("the place inside isn't shown: %v", got)
	}
	rows, kept := cantVouch(t, repo, repo)
	why := ": outside the repository, where Antigravity may take a path an inherited plugins file names from: not read, as Nushi can't vouch for what lies there"
	want := []string{filepath.Join(filepath.Dir(filepath.Dir(repo)), "plugs") + why, filepath.Join(filepath.Dir(repo), "plugs") + why}
	if !slices.Equal(rows, want) || kept {
		t.Errorf("rows %q, remembered %v\nwant %q", rows, kept, want)
	}
}
