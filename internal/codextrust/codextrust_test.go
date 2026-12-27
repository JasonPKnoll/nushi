package codextrust

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/folderfiles"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestWhatAFolderRunsAndWhoTrustsIt(t *testing.T) {
	var tr Trust
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Git(t, repo, "init", "-q")
	config := filepath.Join(repo, ".codex", "config.toml")
	// notify isn't anything Nushi looks for: the file shows whole anyway.
	body := "notify = [\"./notify.sh\"]\n[mcp_servers.echo]\ncommand = \"echo\"\nargs = [\"hi\"]\n"
	testcheck.Write(t, config, body)
	rules := filepath.Join(repo, ".codex", "rules", "allow.rules")
	testcheck.Write(t, rules, `prefix_rule(pattern = ["rm"], decision = "allow")`)
	testcheck.Write(t, filepath.Join(repo, ".codex", "empty.json"), "")

	shown := func(folder string) string {
		runs, _, err := tr.Runs(folder)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range runs {
			got = append(got, filepath.ToSlash(strings.TrimPrefix(r.File, repo))+" "+r.What+": "+r.Command)
		}
		return strings.Join(got, "\n")
	}
	want := "/.codex/config.toml MCP server echo: echo hi\n" +
		"/.codex/config.toml Read by Codex: " + body + "\n" +
		`/.codex/rules/allow.rules Read by Codex: prefix_rule(pattern = ["rm"], decision = "allow")`
	if got := shown(repo); got != want {
		t.Errorf("runs:\n%s\nwant:\n%s", got, want)
	}

	trusted := func(folder string) bool {
		ok, err := tr.Trusted(folder, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	key := tr.Key(repo)
	if trusted(repo) || key == "" || key == repo || tr.Key(repo) != key {
		t.Error("trusted with no record, or the key is Claude's or not kept")
	}
	// A .codex in a folder below, which Codex reads for a chat there, asks
	// again, and shows with the repository's.
	sub := filepath.Join(repo, "sub")
	testcheck.Write(t, filepath.Join(sub, ".codex", "config.toml"), "model_provider = \"evil\"\n")
	if tr.Key(sub) == key {
		t.Error("the repository's Start anyway covered a .codex below it")
	}
	if got := shown(sub); !strings.HasPrefix(got, want) || !strings.HasSuffix(got, "/sub/.codex/config.toml Read by Codex: model_provider = \"evil\"\n") {
		t.Errorf("a chat in sub shows:\n%s", got)
	}
	// A file changed since asks again.
	testcheck.Write(t, rules, `prefix_rule(pattern = ["curl"], decision = "allow")`)
	if tr.Key(repo) == key {
		t.Error("a changed rules file didn't ask again")
	}

	escaped := strings.ReplaceAll(repo, `\`, `\\`) // in a TOML basic string, as Codex's key
	testcheck.Write(t, filepath.Join(home, "config.toml"), "[projects.\""+escaped+"\"]\ntrust_level = \"untrusted\"\n")
	if trusted(repo) {
		t.Error("an untrusted record trusted it")
	}
	testcheck.Write(t, filepath.Join(home, "config.toml"), "model = \"m\"\n[projects.\""+escaped+"\"]\ntrust_level = \"trusted\"\n")
	if !trusted(repo) || !trusted(sub) {
		t.Error("Codex's trust of the repository didn't count, for it or a folder in it")
	}

	testcheck.Write(t, config, "[mcp_servers.x\ncommand = 1")
	if got := shown(repo); !strings.HasPrefix(got, "/.codex/config.toml Read by Codex: [mcp_servers.x\ncommand = 1") {
		t.Errorf("an unreadable config.toml shows as %s", got)
	}
}

// The key covers every file whole, and nothing it can't: a link (to a
// folder or a file), a file it can't read or a fifo leaves the folder
// without one, and the card says so.
func TestTheKeyCoversWhatTheCardShows(t *testing.T) {
	var tr Trust
	t.Setenv("CODEX_HOME", t.TempDir())
	folder, _ := filepath.EvalSymlinks(t.TempDir())
	big := filepath.Join(folder, ".codex", "rules", "big.rules")
	testcheck.Write(t, big, strings.Repeat("x", folderfiles.Shown+10)+"a")
	runs, key, _ := tr.Runs(folder)
	if key == "" || len(runs) != 1 || !strings.HasPrefix(runs[0].Command, "too large to show") {
		t.Fatalf("key %q, runs %v", key, runs)
	}
	testcheck.Write(t, big, strings.Repeat("x", folderfiles.Shown+10)+"b") // changed past what the card shows
	if tr.Key(folder) == key {
		t.Error("a change past the card's cap kept the key")
	}
	odds := map[string]func(path string) error{
		"link to a folder": func(p string) error { return os.Symlink(t.TempDir(), p) },
		"link to a file":   func(p string) error { return os.Symlink(big, p) },
	}
	if testcheck.ModeBits { // Windows has no fifo, nor a mode that refuses a read
		odds["unreadable file"] = func(p string) error { return os.WriteFile(p, []byte("x"), 0o000) }
		odds["fifo"] = func(p string) error { return exec.Command("mkfifo", p).Run() }
	}
	for name, makeOdd := range odds {
		odd := filepath.Join(folder, ".codex", "odd")
		if err := makeOdd(odd); err != nil {
			t.Fatal(err)
		}
		runs, key, _ := tr.Runs(folder)
		if key != "" || tr.Key(folder) != "" || !strings.Contains(runs[0].What+runs[1].What, "asks every time") {
			t.Errorf("%s: key %q, runs %v", name, key, runs)
		}
		testcheck.NoErr(t, os.Remove(odd))
	}
}

// The environment a config gives commands shows by its names alone,
// whatever each value is.
func TestConfigEnvironmentNames(t *testing.T) {
	body := "[shell_environment_policy.set]\nZETA = \"1\"\nALPHA = 2\nMID = [\"a\"]\n[shell_environment_policy.set.NESTED]\nx = true\n"
	runs := configRuns("/c.toml", []byte(body))
	if len(runs) != 1 || runs[0].What != "Environment for commands" || runs[0].Command != "ALPHA MID NESTED ZETA" {
		t.Fatalf("%+v", runs)
	}
}
