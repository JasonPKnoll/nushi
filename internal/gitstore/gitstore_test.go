package gitstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// needGit skips a test where git isn't installed (fails it in CI).
func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		testcheck.Lacks(t, "git")
	}
}

// open opens a store for a home under a temp data folder, with the
// assistant's excludes.
func open(t *testing.T, data string) (*Store, string, string) {
	t.Helper()
	gitDir, tree := filepath.Join(data, "assistant", "history.git"), filepath.Join(data, "assistant", "home")
	s, err := Open(t.Context(), gitDir, tree, []string{"/AGENTS.md", "/CLAUDE.md", "/.claude/"})
	testcheck.NoErr(t, err)
	return s, gitDir, tree
}

// inStore runs git on the store, as a test reads it.
func inStore(t *testing.T, gitDir, tree string, args ...string) string {
	t.Helper()
	return testcheck.Git(t, tree, append([]string{"--git-dir=" + gitDir, "--work-tree=" + tree}, args...)...)
}

// commit commits and fails the test on an error.
func commit(t *testing.T, s *Store, msg string) (string, bool) {
	t.Helper()
	hash, changed, err := s.Commit(t.Context(), msg)
	testcheck.NoErr(t, err)
	return hash, changed
}

func TestCommitIgnoresTheUsersGitSetup(t *testing.T) {
	needGit(t)
	if runtime.GOOS == "windows" {
		t.Skip("the hooks and the signing program are shell scripts")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	script := func(name string) string {
		path := filepath.Join(dir, "hooks", name)
		testcheck.Write(t, path, "#!/bin/sh\necho "+name+" >> '"+marker+"'\nexit 1\n")
		testcheck.NoErr(t, os.Chmod(path, 0o700))
		return path
	}
	for _, hook := range []string{"pre-commit", "commit-msg", "post-commit"} {
		script(hook)
	}
	signer := script("gpg")
	ignore := filepath.Join(dir, "ignore")
	testcheck.Write(t, ignore, "*.md\n")
	config := "[user]\n\tname = Someone Else\n\temail = someone@example.com\n" +
		"[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = " + signer + "\n" +
		"[core]\n\thooksPath = " + filepath.Join(dir, "hooks") + "\n\texcludesFile = " + ignore + "\n"
	global := filepath.Join(dir, "global")
	testcheck.Write(t, global, config)
	home := filepath.Join(dir, "home")
	testcheck.Write(t, filepath.Join(home, ".gitconfig"), config)
	testcheck.Write(t, filepath.Join(home, ".config", "git", "config"), config)
	testcheck.Write(t, filepath.Join(home, ".config", "git", "ignore"), "*.md\n")
	testcheck.Home(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.hooksPath")
	t.Setenv("GIT_CONFIG_VALUE_0", filepath.Join(dir, "hooks"))
	t.Setenv("GIT_CONFIG_PARAMETERS", "'commit.gpgsign'='true'")
	t.Setenv("GIT_AUTHOR_NAME", "Someone Else")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(dir, "index"))

	s, gitDir, tree := open(t, t.TempDir())
	for _, hook := range []string{"pre-commit", "post-commit"} { // the store's own hooks folder
		testcheck.Write(t, filepath.Join(gitDir, "hooks", hook), "#!/bin/sh\necho store-"+hook+" >> '"+marker+"'\n")
		testcheck.NoErr(t, os.Chmod(filepath.Join(gitDir, "hooks", hook), 0o700))
	}
	testcheck.Write(t, filepath.Join(tree, "SOUL.md"), "# About me\n")
	hash, changed := commit(t, s, "Start")
	if !changed || hash == "" {
		t.Fatalf("Commit = %q, %v; want a new commit", hash, changed)
	}

	if b, err := os.ReadFile(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a hook or the signing program ran: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the environment's GIT_INDEX_FILE was written: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the test's own reads
	for _, name := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_AUTHOR_NAME", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		testcheck.NoErr(t, os.Unsetenv(name))
	}
	raw := inStore(t, gitDir, tree, "cat-file", "commit", hash)
	if strings.Contains(raw, "gpgsig") || !strings.Contains(raw, "author Nushi <nushi@localhost>") ||
		!strings.Contains(raw, "committer Nushi <nushi@localhost>") {
		t.Fatalf("commit:\n%s", raw)
	}
	if got := inStore(t, gitDir, tree, "ls-tree", "-r", "--name-only", "HEAD"); got != "SOUL.md" {
		t.Fatalf("tracked %q; the user's excludes must not apply", got)
	}
	if got := inStore(t, gitDir, tree, "log", "-1", "--format=%s"); got != "Start" {
		t.Fatalf("message %q", got)
	}
}

func TestExcludedFilesAreNeverCommitted(t *testing.T) {
	needGit(t)
	data := t.TempDir()
	s, gitDir, tree := open(t, data)
	for _, name := range []string{"AGENTS.md", "CLAUDE.md", ".claude/settings.json", "SOUL.md",
		"memory/AGENTS.md", "memory/tea.md", "chat/2026-12-13.md"} {
		testcheck.Write(t, filepath.Join(tree, name), "invented text\n")
	}
	commit(t, s, "Start")
	want := "SOUL.md\nchat/2026-12-13.md\nmemory/AGENTS.md\nmemory/tea.md"
	if got := inStore(t, gitDir, tree, "ls-tree", "-r", "--name-only", "HEAD"); got != want {
		t.Fatalf("tracked:\n%s\nwant:\n%s", got, want)
	}

	// Opening again writes the list given now: what it names leaves the
	// next commit, and a new file there is never committed.
	s, err := Open(t.Context(), gitDir, tree, []string{"/AGENTS.md", "/CLAUDE.md", "/.claude/", "/memory/"})
	testcheck.NoErr(t, err)
	hash, _ := commit(t, s, "Schedules changed")
	if got := inStore(t, gitDir, tree, "ls-tree", "-r", "--name-only", hash); got != "SOUL.md\nchat/2026-12-13.md" {
		t.Fatalf("tracked after the list named memory/:\n%s", got)
	}
	testcheck.Write(t, filepath.Join(tree, "memory", "walks.md"), "invented text\n")
	if _, changed := commit(t, s, "Schedules changed"); changed {
		t.Fatal("a newly excluded file was committed")
	}
}

func TestACleanTreeCommitsNothing(t *testing.T) {
	needGit(t)
	s, gitDir, tree := open(t, t.TempDir())
	if hash, changed := commit(t, s, "Start"); hash != "" || changed {
		t.Fatalf("an empty tree: Commit = %q, %v; want nothing", hash, changed)
	}
	testcheck.Write(t, filepath.Join(tree, "MEMORY.md"), "# Memory\n\n")
	first, changed := commit(t, s, "Start")
	if !changed || first == "" {
		t.Fatalf("Commit = %q, %v; want a new commit", first, changed)
	}
	if hash, changed := commit(t, s, "Before dream"); hash != first || changed {
		t.Fatalf("a clean tree: Commit = %q, %v; want %q, false", hash, changed, first)
	}
	testcheck.Write(t, filepath.Join(tree, "MEMORY.md"), "# Memory\n\n2026-12-13 Likes green tea.\n")
	second, changed := commit(t, s, "Dream 2026-12-13")
	if !changed || second == first {
		t.Fatalf("Commit = %q, %v; want a commit after %q", second, changed, first)
	}
	if got := inStore(t, gitDir, tree, "rev-parse", second+"^"); got != first {
		t.Fatalf("parent %q, want %q", got, first)
	}
	testcheck.NoErr(t, os.Remove(filepath.Join(tree, "MEMORY.md")))
	if _, changed := commit(t, s, "Dream 2026-12-14"); !changed {
		t.Fatal("a removed file committed nothing")
	}
}

func TestOpenRemovesAStaleIndexLock(t *testing.T) {
	needGit(t)
	data := t.TempDir()
	s, gitDir, tree := open(t, data)
	testcheck.Write(t, filepath.Join(tree, "SOUL.md"), "# About me\n")
	commit(t, s, "Start")
	testcheck.Write(t, filepath.Join(gitDir, "index.lock"), "")
	testcheck.Write(t, filepath.Join(tree, "TODO.md"), "# To do\n\n## Done\n")
	if _, _, err := s.Commit(t.Context(), "Before dream"); err == nil {
		t.Fatal("Commit succeeded over index.lock; the test proves nothing")
	}

	s, _, _ = open(t, data)
	if _, changed := commit(t, s, "Before dream"); !changed {
		t.Fatal("nothing committed after Open")
	}
}

func TestTheTreeGetsNoGit(t *testing.T) {
	needGit(t)
	data := t.TempDir()
	s, _, tree := open(t, data)
	testcheck.Write(t, filepath.Join(tree, "SOUL.md"), "# About me\n")
	commit(t, s, "Start")
	if _, err := os.Lstat(filepath.Join(tree, ".git")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the tree has a .git: %v", err)
	}
	// The agent's own git in the tree finds no repository.
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = tree
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+data)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("git in the tree found a repository: %s", out)
	}
}

func TestAParentRepositoryIsLeftAlone(t *testing.T) {
	needGit(t)
	parent := t.TempDir()
	testcheck.Git(t, parent, "init", "--quiet")
	// The parent's own commit would start git's maintenance in the
	// background, whose lock comes and goes while the test compares.
	testcheck.Git(t, parent, "config", "maintenance.auto", "false")
	testcheck.Git(t, parent, "config", "gc.auto", "0")
	testcheck.Write(t, filepath.Join(parent, "notes.txt"), "invented\n")
	testcheck.Git(t, parent, "add", "notes.txt")
	testcheck.Git(t, parent, "commit", "--quiet", "-m", "dotfiles")
	data := filepath.Join(parent, "data")
	before := snapshot(t, filepath.Join(parent, ".git"))

	s, gitDir, tree := open(t, data)
	testcheck.Write(t, filepath.Join(tree, "SOUL.md"), "# About me\n")
	hash, changed := commit(t, s, "Start")
	if !changed {
		t.Fatal("nothing committed")
	}
	if got := inStore(t, gitDir, tree, "rev-parse", "HEAD"); got != hash {
		t.Fatalf("the store's HEAD %q, want %q", got, hash)
	}
	if after := snapshot(t, filepath.Join(parent, ".git")); !slices.Equal(before, after) {
		t.Fatalf("the parent repository changed:\nbefore %v\nafter  %v", before, after)
	}
}

// snapshot is every file under dir with a hash of its bytes, sorted.
func snapshot(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	testcheck.NoErr(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path) //nolint:gosec // a test's own temp folder
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		files = append(files, path+" "+hex.EncodeToString(sum[:8]))
		return nil
	}))
	return files
}

func TestCommitEndsWithItsContext(t *testing.T) {
	needGit(t)
	s, _, tree := open(t, t.TempDir())
	testcheck.Write(t, filepath.Join(tree, "SOUL.md"), "# About me\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := s.Commit(ctx, "Start"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Commit with its context ended: %v, want context.Canceled", err)
	}
}

// A crash while git commit moves the branch leaves its ref locks too:
// Open clears them as it clears index.lock, so later commits go.
func TestOpenRemovesStaleRefLocks(t *testing.T) {
	needGit(t)
	data := t.TempDir()
	s, gitDir, tree := open(t, data)
	testcheck.Write(t, filepath.Join(tree, "SOUL.md"), "# About me\n")
	commit(t, s, "Start")
	testcheck.Write(t, filepath.Join(gitDir, "HEAD.lock"), "")
	testcheck.Write(t, filepath.Join(gitDir, "refs", "heads", "main.lock"), "")
	testcheck.Write(t, filepath.Join(tree, "TODO.md"), "# To do\n\n## Done\n")
	if _, _, err := s.Commit(t.Context(), "Before dream"); err == nil {
		t.Fatal("Commit succeeded over the ref locks; the test proves nothing")
	}

	s, _, _ = open(t, data)
	if _, changed := commit(t, s, "Before dream"); !changed {
		t.Fatal("nothing committed after Open")
	}
}

// A file committed before the exclude list named it leaves the index at
// the next Open, stays on disk and in the older commits, and the next
// commit records it as gone. A .gitignore in the tree untracks nothing.
func TestOpenUntracksANewlyExcludedFile(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, gitDir, tree := open(t, data)
	mcp := `{"mcpServers": {"mail": {"command": "invented-mail-server"}}}` + "\n"
	first := committed(t, s, tree, "Start", map[string]string{
		".mcp.json": mcp, "SOUL.md": "# About me\n", "notes.md": "Atlas launch notes\n", "skills/a.md": "a\n",
	})
	testcheck.Write(t, filepath.Join(tree, ".gitignore"), "notes.md\n")

	s, err := Open(t.Context(), gitDir, tree, []string{"/AGENTS.md", "/CLAUDE.md", "/.claude/", "/.mcp.json", "/skills/"})
	testcheck.NoErr(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the test's own reads
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("GIT_EXTERNAL_DIFF", "")
	if got := inStore(t, gitDir, tree, "ls-files"); got != "SOUL.md\nnotes.md" {
		t.Fatalf("tracked after Open:\n%s", got)
	}
	if got, err := os.ReadFile(filepath.Join(tree, ".mcp.json")); err != nil || string(got) != mcp {
		t.Fatalf(".mcp.json on disk = %q, %v; want it kept", got, err)
	}
	second, changed := commit(t, s, "Schedules changed")
	if !changed {
		t.Fatal("the untracked files' removal was not committed")
	}
	if got := inStore(t, gitDir, tree, "ls-tree", "-r", "--name-only", second); got != ".gitignore\nSOUL.md\nnotes.md" {
		t.Fatalf("the new commit holds:\n%s", got)
	}
	if got, ok, err := s.Show(t.Context(), first, ".mcp.json"); err != nil || !ok || string(got) != mcp {
		t.Fatalf("the older commit's .mcp.json = %q, %v, %v; want it kept", got, ok, err)
	}
	if _, err := Open(t.Context(), gitDir, tree, []string{"/.mcp.json"}); err != nil {
		t.Fatalf("Open again, with nothing to untrack: %v", err)
	}
	noneRan(t, marker)
}
