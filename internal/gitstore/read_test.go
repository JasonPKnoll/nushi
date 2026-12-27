package gitstore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// hostile puts the store's data folder inside a parent repository and
// sets a git config, by every route git reads one, that would change what
// a read prints (colours, no prefixes, renames, quoted paths, line
// numbers, another conflict style) or run a program (an external diff, a
// textconv); the program writes to the returned marker if it ever runs.
func hostile(t *testing.T) (data, marker string) {
	t.Helper()
	dir := t.TempDir()
	parent := filepath.Join(dir, "parent")
	testcheck.NoErr(t, os.Mkdir(parent, 0o700))
	testcheck.Git(t, parent, "init", "--quiet")
	marker = filepath.Join(dir, "ran")
	program := filepath.Join(dir, "program")
	testcheck.Write(t, program, "#!/bin/sh\necho ran >> '"+marker+"'\n")
	testcheck.NoErr(t, os.Chmod(program, 0o700))
	attributes := filepath.Join(dir, "attributes")
	testcheck.Write(t, attributes, "* diff=hostile merge=hostile\n")
	config := "[color]\n\tui = always\n\tdiff = always\n\tgrep = always\n" +
		"[diff]\n\texternal = " + program + "\n\tnoprefix = true\n\trenames = copies\n\tcontext = 7\n" +
		"[diff \"hostile\"]\n\ttextconv = " + program + "\n" +
		"[merge]\n\tconflictStyle = diff3\n[merge \"hostile\"]\n\tdriver = " + program + " %A\n" +
		"[core]\n\tquotePath = true\n\tattributesFile = " + attributes + "\n" +
		"[grep]\n\tlineNumber = true\n\tpatternType = perl\n\tcolumn = true\n"
	global := filepath.Join(dir, "global")
	testcheck.Write(t, global, config)
	home := filepath.Join(dir, "home")
	testcheck.Write(t, filepath.Join(home, ".gitconfig"), config)
	testcheck.Home(t, home)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_PARAMETERS", "'diff.external'='"+program+"'")
	t.Setenv("GIT_EXTERNAL_DIFF", program)
	return filepath.Join(parent, "data"), marker
}

// noneRan fails the test if the hostile config's program ran.
func noneRan(t *testing.T, marker string) {
	t.Helper()
	if b, err := os.ReadFile(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a program from the user's git config ran: %q, %v", b, err)
	}
}

// committed writes files (a path to its text) into tree and commits them.
func committed(t *testing.T, s *Store, tree, msg string, files map[string]string) string {
	t.Helper()
	for name, text := range files {
		testcheck.Write(t, filepath.Join(tree, name), text)
	}
	hash, changed := commit(t, s, msg)
	if !changed {
		t.Fatalf("%s committed nothing", msg)
	}
	return hash
}

func TestHeadLogAndShow(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	ctx := t.Context()

	if hash, when, err := s.Head(ctx); err != nil || hash != "" || !when.IsZero() {
		t.Fatalf("an empty store: Head = %q, %v, %v; want nothing", hash, when, err)
	}
	if log, err := s.Log(ctx, "", 0); err != nil || len(log) != 0 {
		t.Fatalf("an empty store: Log = %v, %v; want none", log, err)
	}

	before := time.Now().Add(-time.Second)
	first := committed(t, s, tree, "Start", map[string]string{"SOUL.md": "# About me\n", "memory/tea.md": "green\n"})
	second := committed(t, s, tree, "Dream", map[string]string{"memory/tea.md": "green\nsencha\n"})
	third := committed(t, s, tree, "Before dream", map[string]string{"TODO.md": "# To do\n"})

	hash, when, err := s.Head(ctx)
	testcheck.NoErr(t, err)
	if hash != third || when.Before(before.Truncate(time.Second)) || when.After(time.Now()) {
		t.Fatalf("Head = %q at %v; want %q about now", hash, when, third)
	}
	for _, c := range []struct {
		path string
		max  int
		want []string
	}{
		{"", 0, []string{third, second, first}},
		{"", 2, []string{third, second}},
		{"memory/tea.md", 0, []string{second, first}},
		{"memory", 1, []string{second}},
		{"SOUL.md", 0, []string{first}},
		{"nothing.md", 0, nil},
	} {
		got, err := s.Log(ctx, c.path, c.max)
		testcheck.NoErr(t, err)
		if !slices.Equal(got, c.want) {
			t.Errorf("Log(%q, %d) = %v, want %v", c.path, c.max, got, c.want)
		}
	}

	for _, c := range []struct {
		commit, path, want string
		ok                 bool
	}{
		{third, "memory/tea.md", "green\nsencha\n", true},
		{first, "memory/tea.md", "green\n", true},
		{first, "TODO.md", "", false},
		{third, "memory", "", false}, // a folder is no file
		{third, "tea.md", "", false},
	} {
		got, ok, err := s.Show(ctx, c.commit, c.path)
		testcheck.NoErr(t, err)
		if string(got) != c.want || ok != c.ok {
			t.Errorf("Show(%s, %q) = %q, %v; want %q, %v", c.commit[:7], c.path, got, ok, c.want, c.ok)
		}
	}
	for _, commit := range []string{"0123456789abcdef0123456789abcdef01234567", "--output=x", ""} {
		if _, _, err := s.Show(ctx, commit, "SOUL.md"); err == nil {
			t.Errorf("Show(%q) succeeded; want an error", commit)
		}
	}
	noneRan(t, marker)
}

func TestPathsAreLiteral(t *testing.T) {
	needGit(t)
	if runtime.GOOS == "windows" {
		t.Skip("Windows refuses a quote and a star in a file's name")
	}
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	odd := `notes/a "quoted" *.md`
	hash := committed(t, s, tree, "Start", map[string]string{odd: "one\n", "notes/a b.md": "two\n"})
	got, ok, err := s.Show(t.Context(), hash, odd)
	testcheck.NoErr(t, err)
	if !ok || string(got) != "one\n" {
		t.Fatalf("Show(%q) = %q, %v", odd, got, ok)
	}
	if _, ok, _ := s.Show(t.Context(), hash, "notes/*.md"); ok {
		t.Fatal("a star matched as a glob")
	}
	if log, _ := s.Log(t.Context(), "notes/*", 0); len(log) != 0 {
		t.Fatalf("Log of a glob = %v; want none", log)
	}
	changes, err := s.Changes(t.Context(), hash, committed(t, s, tree, "Dream", map[string]string{odd: "one\nmore\n"}), 10)
	testcheck.NoErr(t, err)
	if len(changes) != 1 || changes[0].Path != odd || !slices.Equal(changes[0].Added, []string{"more"}) {
		t.Fatalf("Changes = %+v", changes)
	}
	noneRan(t, marker)
}

func TestChanges(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	from := committed(t, s, tree, "Start", map[string]string{
		"MEMORY.md":     "# Memory\n\nMika likes tea.\nBen walks at noon.\n",
		"memory/old.md": "Cai moved to Atlas.\n",
		"picture.bin":   "\x00\x01\x02",
		"same.md":       "kept\n",
	})
	testcheck.NoErr(t, os.Remove(filepath.Join(tree, "memory", "old.md")))
	to := committed(t, s, tree, "Dream", map[string]string{
		"MEMORY.md":     "# Memory\n\nMika likes green tea.\nBen walks at noon.\nDana starts Monday.\n",
		"memory/new.md": "Cai moved to Atlas.\n",
		"picture.bin":   "\x00\x03",
	})
	ctx := t.Context()

	got, err := s.Changes(ctx, from, to, 10)
	testcheck.NoErr(t, err)
	want := []Change{
		{Path: "MEMORY.md", Added: []string{"Mika likes green tea.", "Dana starts Monday."}, Removed: []string{"Mika likes tea."}},
		{Path: "memory/new.md", Added: []string{"Cai moved to Atlas."}},
		{Path: "memory/old.md", Removed: []string{"Cai moved to Atlas."}},
		{Path: "picture.bin"},
	}
	if !changesEqual(got, want) {
		t.Fatalf("Changes =\n%+v\nwant\n%+v", got, want)
	}

	// A cap keeps the first lines of each file and counts the rest.
	got, err = s.Changes(ctx, from, to, 1)
	testcheck.NoErr(t, err)
	want = []Change{
		{Path: "MEMORY.md", Removed: []string{"Mika likes tea."}, More: 2},
		{Path: "memory/new.md", Added: []string{"Cai moved to Atlas."}},
		{Path: "memory/old.md", Removed: []string{"Cai moved to Atlas."}},
		{Path: "picture.bin"},
	}
	if !changesEqual(got, want) {
		t.Fatalf("Changes capped at 1 =\n%+v\nwant\n%+v", got, want)
	}
	got, err = s.Changes(ctx, from, to, 0)
	testcheck.NoErr(t, err)
	want = []Change{{Path: "MEMORY.md", More: 3}, {Path: "memory/new.md", More: 1}, {Path: "memory/old.md", More: 1}, {Path: "picture.bin"}}
	if !changesEqual(got, want) {
		t.Fatalf("Changes with no lines =\n%+v\nwant\n%+v", got, want)
	}

	if got, err := s.Changes(ctx, to, to, 10); err != nil || len(got) != 0 {
		t.Fatalf("Changes of a commit with itself = %+v, %v; want none", got, err)
	}
	if _, err := s.Changes(ctx, "--output=x", to, 10); err == nil {
		t.Fatal("Changes took an option for a commit")
	}
	noneRan(t, marker)
}

// changesEqual compares changes, nil and empty line lists alike.
func changesEqual(a, b []Change) bool {
	return slices.EqualFunc(a, b, func(x, y Change) bool {
		return x.Path == y.Path && x.More == y.More && slices.Equal(x.Added, y.Added) && slices.Equal(x.Removed, y.Removed)
	})
}

func TestLines(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	hash := committed(t, s, tree, "Start", map[string]string{
		"MEMORY.md":          "# Memory\n\nMika likes tea.\n",  // 3
		"TODO.md":            "# To do\nno newline at the end", // 2
		"empty.md":           "",
		"picture.bin":        "\x00\x01\n\n\n",
		"chat/2026-12-12.md": "Mika: hello\nBen: hi\n",
		"chat/2026-12-13.md": "Dana: morning\n",
		"chatter.md":         "not under chat/\n", // 1
	})
	ctx := t.Context()
	for _, c := range []struct {
		skip []string
		want int
	}{
		{nil, 9},
		{[]string{"chat/"}, 6},
		{[]string{"chat"}, 6},
		{[]string{"chat/", "TODO.md"}, 4},
	} {
		got, err := s.Lines(ctx, hash, c.skip...)
		testcheck.NoErr(t, err)
		if got != c.want {
			t.Errorf("Lines(skip %q) = %d, want %d", c.skip, got, c.want)
		}
	}
	noneRan(t, marker)
}

func TestReadsWhileTheTreeIsGone(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	first := committed(t, s, tree, "Start", map[string]string{"SOUL.md": "# About me\n"})
	second := committed(t, s, tree, "Dream", map[string]string{"SOUL.md": "# About me\n\nLikes tea.\n"})
	testcheck.NoErr(t, os.RemoveAll(tree))
	ctx := t.Context()

	if hash, _, err := s.Head(ctx); err != nil || hash != second {
		t.Fatalf("Head = %q, %v; want %q", hash, err, second)
	}
	if log, err := s.Log(ctx, "SOUL.md", 0); err != nil || !slices.Equal(log, []string{second, first}) {
		t.Fatalf("Log = %v, %v", log, err)
	}
	if got, ok, err := s.Show(ctx, first, "SOUL.md"); err != nil || !ok || string(got) != "# About me\n" {
		t.Fatalf("Show = %q, %v, %v", got, ok, err)
	}
	if got, err := s.Changes(ctx, first, second, 5); err != nil || len(got) != 1 || len(got[0].Added) != 2 {
		t.Fatalf("Changes = %+v, %v", got, err)
	}
	if n, err := s.Lines(ctx, second); err != nil || n != 3 {
		t.Fatalf("Lines = %d, %v", n, err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a read made the tree again: %v", err)
	}
	noneRan(t, marker)
}

func TestWhen(t *testing.T) {
	needGit(t)
	data, marker := hostile(t)
	s, _, tree := open(t, data)
	ctx := t.Context()
	before := time.Now().Add(-time.Second).Truncate(time.Second)
	first := committed(t, s, tree, "Start", map[string]string{"SOUL.md": "# About me\n"})
	committed(t, s, tree, "Dream", map[string]string{"SOUL.md": "# About me\n\nLikes tea.\n"})
	testcheck.NoErr(t, os.RemoveAll(tree)) // read from the store alone
	when, err := s.When(ctx, first)
	testcheck.NoErr(t, err)
	if when.Before(before) || when.After(time.Now()) {
		t.Errorf("When = %v; want about now", when)
	}
	for _, commit := range []string{"0123456789abcdef0123456789abcdef01234567", "--output=x", ""} {
		if _, err := s.When(ctx, commit); err == nil {
			t.Errorf("When(%q) succeeded; want an error", commit)
		}
	}
	noneRan(t, marker)
}
