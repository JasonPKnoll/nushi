// Package claudemcp reads the MCP servers Claude Code uses in a folder, and
// asks Claude how they are. Claude's own files are the source of truth and
// are only read here (Claude Code 2.1.309; see ADR 0021):
//   - user scope: "mcpServers" in ~/.claude.json ($CLAUDE_CONFIG_DIR/.claude.json);
//   - local scope: "projects"[<project>]."mcpServers" in the same file, where
//     the project is the folder's repository (its main checkout, for a
//     worktree), or the folder itself outside git (Project);
//   - project scope: .mcp.json in the folder or any folder above it, the
//     nearest winning; one that can't be read is left out, as Claude does;
//   - plugins' servers and claude.ai connectors: only what `claude mcp list`
//     reports.
package claudemcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/procgroup"
)

// Claude reads Claude Code's MCP config.
type Claude struct{}

type servers map[string]json.RawMessage

// Servers returns the servers Claude's files give folder: user, local and
// project scope, each sorted by name, with their config as Claude has it
// and Shadowed marked as Claude picks between servers of one name.
// A .mcp.json that can't be read is left out (see Read).
func (c Claude) Servers(folder string) ([]model.MCPServer, error) {
	servers, unread, err := c.Read(folder)
	for _, u := range unread {
		slog.Warn("leaving out an MCP config", "err", u.Err) // as Claude does: the other files' servers still count
	}
	return servers, err
}

// Unread is a .mcp.json that is there but couldn't be read or parsed.
type Unread struct {
	Path string
	Err  error
}

// Read is Servers, with the .mcp.json files it left out. Each server
// another of its name wins over is marked Shadowed (shadow).
func (Claude) Read(folder string) (out []model.MCPServer, unread []Unread, err error) {
	var cfg struct {
		MCPServers servers `json:"mcpServers"`
		Projects   map[string]struct {
			MCPServers servers `json:"mcpServers"`
			Disabled   names   `json:"disabledMcpjsonServers"`
			TurnedOff  names   `json:"disabledMcpServers"` // by /mcp (or Toggle)
		} `json:"projects"`
	}
	file := claude.ConfigFile()
	if err := jsonsettings.Read(file, &cfg); err != nil {
		return nil, nil, err
	}
	out = add(nil, cfg.MCPServers, "user", file)
	key := claude.Project(folder)
	project := cfg.Projects[claude.ConfigKey(key)]
	out = add(out, project.MCPServers, "local", key)
	for i := range out {
		out[i].Off = slices.Contains(project.TurnedOff, out[i].Name)
	}
	off, approved := rejected(folder, key, project.Disabled)
	seen := map[string]bool{}
	for dir := folder; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, ".mcp.json")
		var mcp struct {
			MCPServers servers `json:"mcpServers"`
		}
		if err := jsonsettings.ReadExact(path, &mcp); err != nil {
			unread = append(unread, Unread{path, err})
		}
		for name := range mcp.MCPServers {
			if seen[name] {
				delete(mcp.MCPServers, name) // a nearer .mcp.json has it
			}
			seen[name] = true
		}
		start := len(out)
		out = add(out, mcp.MCPServers, "project", path)
		for i := start; i < len(out); i++ {
			out[i].Off, out[i].OffBy = offBy(off[out[i].Name], claude.LocalSettings(key))
			out[i].Approved = slices.Contains(approved, out[i].Name)
		}
		if dir == filepath.Dir(dir) {
			return shadow(out), unread, nil
		}
	}
}

func add(out []model.MCPServer, s servers, scope, source string) []model.MCPServer {
	start := len(out)
	for name, raw := range s {
		out = append(out, model.MCPServer{Name: name, Scope: scope, Source: source, Config: string(raw)})
	}
	slices.SortFunc(out[start:], func(a, b model.MCPServer) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// Check runs `claude mcp list` in folder, which connects to every server
// Claude would use there, and returns what it says of each: Name, State
// and Detail, and for a plugin's server or a claude.ai connector (which
// only Claude knows) also Scope and Config.
func (Claude) Check(ctx context.Context, folder string) ([]model.MCPServer, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "mcp", "list")
	cmd.Dir = folder
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("claude mcp list: %w", err)
	}
	return parseList(string(out)), nil
}

// offBy says whether files reject a server, and names one of them that
// isn't local (the settings file Nushi changes), if any.
func offBy(files []string, local string) (off bool, by string) {
	for _, f := range files {
		if f != local {
			return true, f
		}
	}
	return len(files) > 0, ""
}
