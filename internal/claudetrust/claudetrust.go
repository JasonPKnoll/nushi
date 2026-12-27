// Package claudetrust tells whether Claude Code trusts a folder, and what a
// folder brings along for Claude to run there. It only reads Claude's files
// (Claude Code 2.1.309; see ADR 0023 and Claude's permissions docs, "What
// runs before you trust a folder"):
//   - trust is projects[<key>].hasTrustDialogAccepted in ~/.claude.json,
//     where the key is the repository's root (its main checkout, for a
//     worktree), or the folder outside git, which then covers the folders
//     under it;
//   - an SDK session (Nushi's) never asks, and runs a repository's hooks,
//     env block and helper commands, its skills' hooks, and its .mcp.json
//     servers whether the folder is trusted or not.
package claudetrust

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"

	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/claudemcp"
	"github.com/afrase/nushi/internal/git"
	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// Trust reads Claude Code's trust and settings files.
type Trust struct{}

// Key is the folder Claude keys a folder's trust on (real paths): its
// repository's main checkout, or the folder itself outside git. It is read
// from the files rather than asked of git, which a repository's own config
// (core.worktree) can steer: the nearest folder up with a .git folder is a
// main checkout; one with a .git file is a worktree of the repository it
// names only when that repository names it back. Anything else, or a
// repository that sets core.worktree, keys on the folder itself.
func (Trust) Key(folder string) string { return claude.Project(folder) }

// Trusted says whether folder is trusted: by Claude (its trust dialog was
// accepted there), or by one of also, keys Nushi was told to trust.
func (Trust) Trusted(folder string, also []string) (bool, error) {
	var cfg struct {
		Projects map[string]struct {
			Accepted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if err := jsonsettings.Read(claude.ConfigFile(), &cfg); err != nil {
		return false, err
	}
	ok := func(dir string) bool {
		return cfg.Projects[claude.ConfigKey(dir)].Accepted || slices.Contains(also, dir)
	}
	folder = realpath.Of(folder)
	top, key := git.TrustRoot(folder)
	if ok(key) {
		return true, nil
	}
	if top != "" { // in a repository only its key counts
		return false, nil
	}
	// Outside git, a folder above counts too, but never the home folder or
	// /: trusting your home would trust every download under it (Claude
	// keeps home trust for one session only).
	home := realpath.Of(homeDir())
	for dir := filepath.Dir(folder); dir != home && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if ok(dir) {
			return true, nil
		}
	}
	return false, nil
}

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// Runs lists what folder brings for Claude to run: its .mcp.json servers
// (in it or a folder above, and not turned off), and the hooks, env block
// and helper commands in its .claude/settings.json and settings.local.json
// and its skills' hooks, in the folder and at its repository's root.
func (t Trust) Runs(folder string) ([]model.FolderRun, string, error) {
	out, err := runs(folder)
	return out, t.Key(folder), err
}

func runs(folder string) ([]model.FolderRun, error) {
	servers, unread, err := claudemcp.Claude{}.Read(folder)
	if err != nil {
		return nil, err
	}
	var out []model.FolderRun
	// Nushi can't tell what one it can't read runs, but Claude might read
	// it (or read it later): it shows, and the card still asks.
	for _, u := range unread {
		what, text := "MCP servers Nushi couldn't read", u.Err.Error()
		if b, err := jsonsettings.ReadFile(u.Path); err == nil {
			text = whole(u.Path, b)
		}
		out = append(out, model.FolderRun{File: u.Path, What: what, Command: text})
	}
	for _, s := range servers {
		if s.Scope == "project" && !s.Off {
			out = append(out, model.FolderRun{File: s.Source, What: "MCP server " + s.Name, Command: serverCommand(s.Config)})
		}
	}
	dirs := []string{folder}
	if top, _ := git.TrustRoot(realpath.Of(folder)); top != "" && top != realpath.Of(folder) {
		dirs = append(dirs, top)
	}
	home := realpath.Of(homeDir())
	for _, dir := range dirs {
		if realpath.Of(dir) == home {
			continue // ~/.claude is the user's own config, not the folder's
		}
		for _, name := range []string{"settings.json", "settings.local.json"} {
			runs, err := settingsRuns(filepath.Join(dir, ".claude", name))
			if err != nil {
				return nil, err
			}
			out = append(out, runs...)
		}
		skills, err := skillFiles(filepath.Join(dir, ".claude", "skills"))
		if err != nil {
			return nil, err // the card says so, and can't be remembered
		}
		for _, path := range skills {
			if front, ok := skillHooks(path); ok {
				out = append(out, model.FolderRun{File: path, What: "Hooks in skill " + filepath.Base(filepath.Dir(path)), Command: whole(path, front)})
			}
		}
	}
	return out, nil
}

// skillFiles lists each skill's SKILL.md in skills. It reads the folder
// rather than globbing: the folder's own path may hold a pattern's
// characters.
func skillFiles(skills string) ([]string, error) {
	entries, err := os.ReadDir(skills)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("reading %s: %w", skills, err)
	}
	var out []string
	for _, e := range entries {
		path := filepath.Join(skills, e.Name(), "SKILL.md")
		if _, err := os.Stat(path); err == nil {
			out = append(out, path)
		} else if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
	}
	return out, nil
}

// shown is the most of a file the trust card shows: all of it, or nothing
// but where it is, never a part that would look like all of it.
const shown = 256 << 10

func whole(path string, b []byte) string {
	if len(b) > shown {
		return fmt.Sprintf("too large to show (%d KB): read %s", (len(b)+1023)>>10, path)
	}
	return string(b)
}

// serverCommand is the command line a server runs, or the URL it connects to.
func serverCommand(config string) string {
	var c struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
		URL     string   `json:"url"`
	}
	_ = jsonsettings.UnmarshalExact([]byte(config), &c)
	return cmp.Or(strings.Join(append([]string{c.Command}, c.Args...), " "), c.URL)
}

// helper says a setting names a command Claude runs on its own (Claude Code
// 2.1.309's credential helpers apiKeyHelper, awsAuthRefresh,
// awsCredentialExport, gcpAuthRefresh, otelHeadersHelper and
// proxyAuthHelper, and any it adds named the same way).
func helper(setting string) bool {
	return strings.HasSuffix(setting, "Helper") || strings.HasSuffix(setting, "AuthRefresh") || strings.HasSuffix(setting, "CredentialExport")
}

// settingsRuns lists what a settings file has Claude run: its hooks, its
// env block (the names only) and its helper commands.
func settingsRuns(path string) ([]model.FolderRun, error) {
	var s map[string]json.RawMessage
	if err := jsonsettings.Read(path, &s); err != nil {
		return nil, err
	}
	var out []model.FolderRun
	var hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Command string `json:"command"`
			Prompt  string `json:"prompt"`
		} `json:"hooks"`
	}
	_ = jsonsettings.UnmarshalExact(s["hooks"], &hooks)
	for _, event := range slices.Sorted(maps.Keys(hooks)) {
		for _, m := range hooks[event] {
			for _, h := range m.Hooks {
				out = append(out, model.FolderRun{File: path, What: "Hook on " + event, Command: cmp.Or(h.Command, h.Prompt)})
			}
		}
	}
	var env map[string]json.RawMessage // the names alone are shown
	if json.Unmarshal(s["env"], &env) == nil && len(env) > 0 {
		out = append(out, model.FolderRun{File: path, What: "Environment variables", Command: strings.Join(slices.Sorted(maps.Keys(env)), " ")})
	}
	for _, h := range slices.Sorted(maps.Keys(s)) {
		var cmd string
		if helper(h) && json.Unmarshal(s[h], &cmd) == nil && cmd != "" {
			out = append(out, model.FolderRun{File: path, What: h, Command: cmd})
		}
	}
	return out, nil
}

// skillHooks returns a skill's front matter, raw, when it has hooks: the
// word anywhere in it, or a key that YAML reads as hooks (any case, any
// depth, in any of its documents, aliases and merges resolved), or YAML
// that doesn't decode. Nushi doesn't guess which commands Claude would read
// out of it. Without a closing "---" line, the whole file counts.
func skillHooks(path string) ([]byte, bool) {
	b, err := jsonsettings.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, []byte("---")) {
		return nil, false
	}
	front := b
	if loc := closing.FindIndex(b[3:]); loc != nil {
		front = bytes.TrimRight(b[:3+loc[1]], "\n")
	}
	if bytes.Contains(bytes.ToLower(front), []byte("hooks")) {
		return front, true
	}
	yamlText := bytes.TrimPrefix(front, []byte("---"))
	if loc := closing.FindIndex(yamlText); loc != nil {
		yamlText = yamlText[:loc[0]]
	}
	dec := yaml.NewDecoder(bytes.NewReader(yamlText))
	for {
		var doc any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return nil, false
		}
		if err != nil || hasHooksKey(doc) {
			return front, true
		}
	}
}

// closing is the line that ends front matter: "---" alone.
var closing = regexp.MustCompile(`\n---[ \t\r]*(\n|\z)`)

// hasHooksKey says a decoded YAML value has a key reading hooks, in any
// case, at any depth. The front matter is anyone's YAML, walked whole, so
// it is read as yaml.v3 decodes any document: a mapping is its
// map[string]any, or map[any]any when a key isn't a string.
func hasHooksKey(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if strings.EqualFold(k, "hooks") || hasHooksKey(x) {
				return true
			}
		}
	case map[any]any:
		for k, x := range v {
			if strings.EqualFold(fmt.Sprint(k), "hooks") || hasHooksKey(k) || hasHooksKey(x) {
				return true
			}
		}
	case []any:
		if slices.ContainsFunc(v, hasHooksKey) {
			return true
		}
	}
	return false
}
