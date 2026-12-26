package launchfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Source is where an entry was written.
type Source struct {
	Path     string // AgentsFile or ClaudeFile
	FromMain bool   // read from the main checkout (Read's main)
	Index    int    // its place in that file's configurations
}

// Entry is one configured dev server, resolved in the folder as Claude
// resolves it: ${workspaceFolder} and ${workspaceRoot} are the folder,
// and the name and port derived when not given.
type Entry struct {
	// Name is the entry's name, or one derived from its last argument or
	// its url's host when it has none (NameDerived). Repository text: it
	// is shown only marked, and only when ValidName says so is it fit for
	// notes or tool text.
	Name        string
	NameDerived bool
	// Command and Args are what runs: runtimeExecutable, runtimeArgs,
	// program, args; node program args without runtimeExecutable. No
	// command means the entry attaches to a server already running at URL.
	Command string
	Args    []string
	// Cwd is the absolute folder the command runs in, inside the folder
	// (no link leads out of it) when Read ran: CheckCwd checks it again
	// at the start. Empty for an entry with no command.
	Cwd string
	// Port is the port the server is to listen on: the entry's, its
	// localhost url's, the command's (env PORT, --port or -p, a
	// localhost:N or :NNNN in the arguments), else 3000 with a command
	// (PortGuessed). Zero for an entry attaching to an address that isn't
	// local with no port or env PORT, and for one with NoPort.
	Port        int
	PortGuessed bool
	// NoPort is the entry's "nushi": {"noPort": true}: a server that
	// listens on no port (a worker), running while its program does.
	NoPort bool
	// NoTab is its "nushi": {"noTab": true}: its start opens no tab.
	NoTab bool
	Env   map[string]string
	// AutoPort is the entry's autoPort: nil when unset.
	AutoPort *bool
	// URL is where the server's page opens instead of
	// http://localhost:<port>, as Claude writes it; empty when not set.
	URL    string
	Source Source
	// Hash is a SHA-256 (hex) of what the entry resolves to, so a server
	// started from it can tell when it changed. Empty with a Problem.
	Hash string
	// Problem says why the entry can't be used, in fixed words naming the
	// key at fault; empty when it can.
	Problem string
}

// name is Claude's rule for a name (its candidates'): what may appear in
// a note or a tool's text.
var name = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_.-]{0,63}$`)

// ValidName says whether name is fit to name a server outside its own
// row: a note, a hold, a tool's text. Others are addressed by index.
func ValidName(s string) bool { return name.MatchString(s) }

// place is the folder entries are resolved in: Read's folder, open as a
// root so nothing leads out of it.
type place struct {
	folder string
	root   *os.Root
}

// entry reads one of configurations as Claude parses it
// (docs/facts/claude.md), resolved in p.
func (p place) entry(raw json.RawMessage) Entry {
	c, err := decodeConfig(raw)
	e := Entry{Name: c.name}
	if err != nil {
		e.Problem = err.Error()
		return e
	}
	if err := p.resolve(c, &e); err != nil {
		e.Problem = err.Error()
		return e
	}
	e.Hash = hash(e)
	return e
}

// resolve fills e from c, in Claude's order of checks.
func (p place) resolve(c config, e *Entry) error {
	command, args := c.command()
	if command == "" {
		switch {
		case c.vsCode:
			return errors.New(`VS Code "command" and "node-terminal" entries aren't supported: give "runtimeExecutable", "program", or a "url" alone`)
		case c.url == nil:
			return errors.New(`needs "runtimeExecutable", "program", or a "url" alone`)
		}
	}
	autoPort, err := decodeAutoPort(c.autoPort)
	if err != nil {
		return err
	}
	port, err := decodePort(c.port)
	if err != nil {
		return err
	}
	o, err := c.own(command != "", port)
	if err != nil {
		return err
	}
	var to target
	if c.url != nil {
		var s string
		if json.Unmarshal(c.url, &s) != nil || strings.TrimFunc(s, isJSSpace) == "" {
			return errors.New(`"url" must be a non-empty string`)
		}
		if to, err = parseURL(s); err != nil {
			return err
		}
	}
	if command != "" {
		e.Command = p.variables(command)
		e.Args = make([]string, len(args))
		for i, a := range args {
			e.Args[i] = p.variables(a)
		}
		if e.Cwd, err = p.cwd(p.variables(c.cwd)); err != nil {
			return err
		}
	}
	if to.local && port != 0 && to.port != port {
		return errors.New(`"url" is a localhost address on another port than the entry's: it must be the entry's own server`)
	}
	if !o.noPort {
		port, e.PortGuessed = c.portOf(port, to, command != "")
	}
	if port < 0 || port > 65535 {
		return errors.New("the port the command names isn't from 1 to 65535")
	}
	if err := checkEnv(c.env); err != nil {
		return err
	}
	e.Port, e.Env, e.AutoPort, e.URL, e.NoPort, e.NoTab = port, c.env, autoPort, to.href, o.noPort, o.noTab
	if e.Name == "" {
		e.NameDerived = true
		if command != "" {
			e.Name = derivedName(e.Args)
		} else {
			e.Name = to.host
		}
	}
	return nil
}

// portOf is the port of an entry that has one: its own (written), else
// its localhost url's, else its command's, else 3000 with a command, a
// guess (guessed).
func (c config) portOf(written int, to target, hasCommand bool) (port int, guessed bool) {
	switch {
	case written != 0:
		return written, false
	case to.local && to.port != 0:
		return to.port, false
	}
	if port = c.commandPort(); port == 0 && hasCommand {
		return 3000, true
	}
	return port, false
}

// checkEnv refuses an env name a variable can't have. One with "=" sets
// the variable before it, so "NODE_OPTIONS=x" would set NODE_OPTIONS
// under a name the row doesn't mark (flagged); no shell could set an
// empty one or one with NUL either.
func checkEnv(env map[string]string) error {
	for k := range env {
		if k == "" || strings.ContainsAny(k, "=\x00") {
			return errors.New(`"env" names must be non-empty, without "=" or NUL`)
		}
	}
	return nil
}

// variables is s with ${workspaceFolder} and ${workspaceRoot} the
// folder, the variables Claude puts in a command, its arguments and cwd.
func (p place) variables(s string) string {
	return strings.NewReplacer("${workspaceFolder}", p.folder, "${workspaceRoot}", p.folder).Replace(s)
}

// cwd is where a command runs: cwd (relative to the folder, or absolute)
// when given, else the folder. It must be a folder inside the folder,
// through no link out of it.
func (p place) cwd(cwd string) (string, error) {
	if cwd == "" {
		return p.folder, nil
	}
	return cwdIn(p.root, p.folder, cwd)
}

// CheckCwd checks again that cwd, an Entry's Cwd read from folder (Read's
// folder), is a folder inside folder through no link out of it, as it was
// when read: the starter calls it just before running the command, since
// a folder can have been swapped for a link since (Claude checks at the
// start). A swap between this and the spawn isn't caught.
func CheckCwd(folder, cwd string) error {
	if !filepath.IsAbs(folder) || !filepath.IsAbs(cwd) {
		return errors.New(`"cwd" and its project must be absolute paths`)
	}
	folder = filepath.Clean(folder)
	root, err := os.OpenRoot(folder)
	if err != nil {
		return errors.New(`"cwd": the project's folder can't be opened`)
	}
	defer root.Close() //nolint:errcheck // read-only
	_, err = cwdIn(root, folder, cwd)
	return err
}

// cwdIn is cwd (relative to folder, or absolute) checked through root,
// folder's: a folder inside it through no link out of it. A path from a
// drive's root but of no drive (Windows's \x) is at a drive's root,
// outside the project, never a folder of the project's.
func cwdIn(root *os.Root, folder, cwd string) (string, error) {
	if !filepath.IsAbs(cwd) && cwd != "" && os.IsPathSeparator(cwd[0]) {
		return "", errors.New(`"cwd" must be a folder inside the project's`)
	}
	if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(folder, cwd)
	}
	rel, err := filepath.Rel(folder, filepath.Clean(cwd))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New(`"cwd" must be a folder inside the project's`)
	}
	fi, err := root.Stat(rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", errors.New(`"cwd" names no folder in the project`)
	case err != nil:
		return "", errors.New(`"cwd" must be a folder inside the project's, through no link out of it`)
	case !fi.IsDir():
		return "", errors.New(`"cwd" must be a folder`)
	}
	return filepath.Join(folder, rel), nil
}

// derivedName is Claude's name for an entry with none and a command: its
// last argument without its extension, ":" made "-", or "preview" when
// that leaves less than two characters (UTF-16 units, as JavaScript
// counts them: one emoji is two).
func derivedName(args []string) string {
	if len(args) == 0 || args[len(args)-1] == "" {
		return "preview"
	}
	last := args[len(args)-1]
	if i := strings.LastIndexByte(last, '.'); i >= 0 && i < len(last)-1 {
		last = last[:i]
	}
	last = strings.ReplaceAll(last, ":", "-")
	if utf16Len(last) < 2 {
		return "preview"
	}
	return last
}

// utf16Len is s's length in UTF-16 units, JavaScript's length.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1) // an invalid byte is U+FFFD, one unit
	}
	return n
}

// hash is a SHA-256 of what e resolves to: what runs, and how it's
// checked (NoPort, left out when false so other entries keep their hash).
// NoTab changes neither, so a running server needs no restart for it.
func hash(e Entry) string {
	b, _ := json.Marshal(struct { // strings, ints and bools: it can't fail
		Name, Command string
		Args          []string
		Cwd           string
		Port          int
		Env           map[string]string
		AutoPort      *bool
		URL           string
		NoPort        bool `json:",omitempty"`
	}{e.Name, e.Command, e.Args, e.Cwd, e.Port, e.Env, e.AutoPort, e.URL, e.NoPort})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
