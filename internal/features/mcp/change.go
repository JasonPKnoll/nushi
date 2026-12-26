package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/realpath"
)

// serverConfig is an MCP server's config, as the app sends it and the
// agent's file holds it: JSON with any key the agent takes (Claude's,
// Ante's, PiG's, each its own), all of which must reach the agent as they
// came. So it stays an open object rather than a struct of the few keys
// Nushi masks. Masking is a walk over those keys by name (masked,
// unmasked): object and text read a nested object or a string as JSON
// decodes it, and a masked value is written back under its key.
type serverConfig map[string]any

// object is the object under key: the same map, so a change to it is a
// change to c; nil when key holds none.
func (c serverConfig) object(key string) serverConfig {
	o, _ := c[key].(map[string]any) // as encoding/json decodes an object
	return o
}

// text is the string under key, and whether key holds one.
func (c serverConfig) text(key string) (string, bool) {
	s, ok := c[key].(string)
	return s, ok
}

// decode reads a server's config, which must be a JSON object.
func decode(config string) (serverConfig, error) {
	var cfg serverConfig
	if err := json.Unmarshal([]byte(config), &cfg); err != nil || cfg == nil {
		return nil, errors.New("the config isn't a JSON object")
	}
	return cfg, nil
}

var validName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// namer is a Config whose agent takes other names than letters, digits,
// - and _ (Freehand's take "."): NameError says why it doesn't take
// name, or nil.
type namer interface{ NameError(name string) error }

// target refuses a server the agent's CLI shouldn't be asked about: a
// scope the agent's Shape doesn't have (Ante's and Freehand's are yours
// alone, PiG has no local ones), a folder that isn't absolute and clean
// (it names the project, and the CLI runs in it), or a name starting
// with "-", which would read as a flag, or that isn't letters, digits, -
// and _ (the agent's own rule, where it has one: namer).
func (s *Service) target(folder, scope, name string) error {
	switch shape := s.config.Shape(); {
	case !slices.Contains(shape.Scopes, scope):
		return fmt.Errorf("this agent has no %s servers: add it for %s", scope, scopeWords(shape.Scopes))
	case !filepath.IsAbs(folder) || filepath.Clean(folder) != folder:
		return fmt.Errorf("%q is not an absolute folder", folder)
	case name == "" || strings.HasPrefix(name, "-"):
		return errors.New("a name can't be empty or start with -")
	}
	if n, ok := s.config.(namer); ok {
		return n.NameError(name)
	}
	if !validName.MatchString(name) {
		return errors.New("a name can only have letters, digits, - and _, and can't start with -")
	}
	return nil
}

// scopeWords says whose servers scopes are, as a refusal offers them:
// "you (user) or the project".
func scopeWords(scopes []string) string {
	words := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		switch scope {
		case "user":
			words = append(words, "you (user)")
		case "project":
			words = append(words, "the project")
		case "local":
			words = append(words, "you in the project (local)")
		default:
			words = append(words, scope)
		}
	}
	return strings.Join(words, " or ")
}

// check refuses what the agent would refuse anyway, with a clearer reason.
func (s *Service) check(folder, scope, name, config string) error {
	if err := s.target(folder, scope, name); err != nil {
		return err
	}
	_, err := decode(config)
	return err
}

// The changes below run to the end once begun, even if the app goes: a
// CLI killed while it writes the agent's config could leave it half written,
// and an edit stopped between its remove and its add would lose the server
// (its secrets the app never had).

// Add adds a server to a scope; folder names the project for project and
// local scope. A config copied from the page has Mask for its secrets, and is
// refused until they are typed.
func (s *Service) Add(ctx context.Context, folder, scope, name, config string) error {
	ctx = context.WithoutCancel(ctx)
	if err := s.check(folder, scope, name, config); err != nil {
		return err
	}
	if cfg, _ := decode(config); hiddenIn(cfg) != "" {
		return stillHidden(hiddenIn(cfg))
	}
	if err := s.config.Add(ctx, folder, scope, name, config); err != nil {
		return err
	}
	s.notify(folder, scope)
	return nil
}

// replacer is a Config that replaces a server's config in one write
// (Ante's: one change of its settings file, under its lock; Freehand's:
// one `freehand mcp add` over the name), so nothing between a remove and
// an add can lose the server.
type replacer interface {
	Replace(ctx context.Context, folder, scope, name, config string) error
}

// Edit replaces a server's config, keeping its name and scope. An env or
// header value left as Mask keeps the value it had. Where the Config can
// (replacer) it is one write; else (Claude's CLI has no edit) a remove
// and an add, and when the add fails, the old config is put back.
func (s *Service) Edit(ctx context.Context, folder, scope, name, config string) error {
	ctx = context.WithoutCancel(ctx)
	if err := s.check(folder, scope, name, config); err != nil {
		return err
	}
	old, err := s.stored(folder, scope, name)
	if err != nil {
		return err
	}
	if config, err = unmasked(config, old); err != nil {
		return err
	}
	if r, ok := s.config.(replacer); ok {
		if err := r.Replace(ctx, folder, scope, name, config); err != nil {
			return err
		}
		s.notify(folder, scope)
		return nil
	}
	if err := s.config.Remove(ctx, folder, scope, name); err != nil {
		return err
	}
	if err := s.config.Add(ctx, folder, scope, name, config); err != nil {
		if back := s.config.Add(ctx, folder, scope, name, old); back != nil {
			return fmt.Errorf("%w; putting the old config back failed too: %w", err, back)
		}
		return err
	}
	s.notify(folder, scope)
	return nil
}

// Remove removes a server from a scope.
func (s *Service) Remove(ctx context.Context, folder, scope, name string) error {
	ctx = context.WithoutCancel(ctx)
	if err := s.target(folder, scope, name); err != nil {
		return err
	}
	if err := s.config.Remove(ctx, folder, scope, name); err != nil {
		return err
	}
	s.notify(folder, scope)
	return nil
}

// stored is a server's config as the agent has it.
func (s *Service) stored(folder, scope, name string) (string, error) {
	servers, err := s.config.Servers(folder)
	for _, sv := range servers { // also beside an error, which is another file's
		if sv.Scope == scope && sv.Name == name {
			return sv.Config, nil
		}
	}
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("no %s server %q", scope, name)
}

// notify tells the chats the change reaches: every chat for user scope;
// for project and local scope the chats in folder's project or below
// folder (a .mcp.json counts for the folders under it), or in folder
// alone for an agent that reads only its own (ownFolder). Chats that have
// the change by themselves aren't told (live).
func (s *Service) notify(folder, scope string) {
	if s.changed == nil {
		return
	}
	if l, ok := s.config.(live); ok && l.ChatsFollow() {
		return
	}
	if scope == "user" {
		s.changed(s.agent, func(string) bool { return true })
		return
	}
	if o, ok := s.config.(ownFolder); ok && o.OwnFolderOnly() {
		s.changed(s.agent, func(f string) bool { return f == folder })
		return
	}
	project := s.config.Project(folder)
	s.changed(s.agent, func(f string) bool {
		return realpath.Under(f, folder) || s.config.Project(f) == project
	})
}

// ownFolder is a Config whose project servers count in their folder
// alone, not in the folders under it (PiG reads only the session's own
// .pig/mcp.json, docs/facts/pig.md), so a change there tells only that
// folder's chats.
type ownFolder interface{ OwnFolderOnly() bool }

// live is a Config whose agent's open chats use a change from their next
// message on (Deshi's), so none is marked as needing a Reload.
type live interface{ ChatsFollow() bool }

// SetOn turns a server on or off: a project server for folder's project
// (on approves it), a local one there, and one of yours where the shape's
// UserSwitch says (for the project, or everywhere). An agent whose Shape
// has no Switch (Ante's, Freehand's) is refused, as is a scope it hasn't
// (target); the agent's Config refuses a server it can't turn off. An
// empty scope is project, as before scopes were asked.
func (s *Service) SetOn(ctx context.Context, folder, scope, name string, on bool) error {
	ctx = context.WithoutCancel(ctx)
	if !s.config.Shape().Switch {
		return errors.New("this agent can't turn a server off: remove it instead")
	}
	if scope == "" {
		scope = "project"
	}
	if err := s.target(folder, scope, name); err != nil {
		return err
	}
	if scope != "project" { // the server must be one of the scope asked
		if _, err := s.stored(folder, scope, name); err != nil {
			return err
		}
	}
	if err := s.config.SetOn(ctx, folder, scope, name, on); err != nil {
		return err
	}
	reach := "project" // per project, whatever the scope (Claude's /mcp)
	if scope == "user" && s.config.Shape().UserSwitch == model.SwitchEverywhere {
		reach = "user" // in your own file (PiG's): every chat
	}
	s.notify(folder, reach)
	return nil
}

// Login signs in to a server that needs it (any scope: a plugin's or a
// connector's name too), waiting until the browser is done; Logout forgets
// the sign-in. A sign-in counts wherever the server is used.
func (s *Service) Login(ctx context.Context, folder, name string) error {
	return s.account(ctx, folder, name, s.config.Login)
}

func (s *Service) Logout(ctx context.Context, folder, name string) error {
	return s.account(ctx, folder, name, s.config.Logout)
}

func (s *Service) account(ctx context.Context, folder, name string, do func(context.Context, string, string) error) error {
	if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder {
		return fmt.Errorf("%q is not an absolute folder", folder)
	}
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsFunc(name, unicode.IsControl) {
		return fmt.Errorf("%q is not a server's name", name)
	}
	if err := do(ctx, folder, name); err != nil {
		return maskedErr(err) // the agent's last line: the browser's or a server's words
	}
	s.notify(folder, "user")
	return nil
}

// quiet is an error whose words the log mustn't show, as internal/api's
// log reads it: Logged says it in fixed words instead (an agent's words
// may quote a value no mask catches).
type quiet interface {
	error
	Logged() string
}

// maskedError is an agent's error in masked words, with the fixed words
// the log says instead, when it had them.
type maskedError struct{ text, logged string }

func (e maskedError) Error() string  { return e.text }
func (e maskedError) Logged() string { return e.logged }

// maskedErr is err's words masked (maskText), keeping the fixed words
// the log says for it when an error in its chain has them (quiet).
func maskedErr(err error) error {
	text := maskText(err.Error())
	if q, ok := errors.AsType[quiet](err); ok {
		return maskedError{text: text, logged: q.Logged()}
	}
	return errors.New(text)
}
