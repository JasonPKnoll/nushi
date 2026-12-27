// Package jsonsettings reads an agent's settings files, and changes a
// JSON one a key at a time (ADR 0051's way): every other byte kept
// (change.go), the file replaced at once.
package jsonsettings

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/tailscale/hujson"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/regularfile"
)

// maxFile is the largest settings file read.
const maxFile = 64 << 20

// mu is held from a file's read to its write, so two of Nushi's changes
// can't lose one another (an agent's own write still can: it doesn't ask).
var mu sync.Mutex

// ReadFile reads an agent's settings file (JSON, or Codex's TOML, omp's
// YAML, opencode's JSONC): a regular file of at most 64 MiB, a link to one
// followed; a fifo or device fails at once rather than waiting.
func ReadFile(path string) ([]byte, error) { return regularfile.Read(path, maxFile) }

// Read reads the JSON settings file at path into v, through ReadFile; a
// missing one is empty, leaving v as it was. Its error says the file
// "doesn't read", as every agent's Skills page words it (NoSwitch).
func Read(path string, v any) error { return read(path, v, json.Unmarshal) }

// ReadExact is Read for an agent that takes a key only as it is written,
// as Claude does: json.Unmarshal also takes "MCPSERVERS" for mcpServers,
// so a second key could hide the one the agent reads.
func ReadExact(path string, v any) error { return read(path, v, UnmarshalExact) }

// UnmarshalExact is json.Unmarshal, but a key counts only as it is written.
func UnmarshalExact(b []byte, v any) error {
	return jsonv2.Unmarshal(b, v, json.DefaultOptionsV1(), jsonv2.MatchCaseInsensitiveNames(false))
}

func read(path string, v any, unmarshal func([]byte, any) error) error {
	b, err := ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = unmarshal(b, v)
	}
	if err != nil {
		return fmt.Errorf("%s doesn't read: %w", path, err)
	}
	return nil
}

// Edit reads the JSON settings file at path, changes it through change
// (which gets its settings by key; none for a new file) and writes it
// back as EditText does: only the keys change changed are written,
// every other byte kept (a change the text can't take that way is
// refused, the file left as it was). created says there was none and
// one was made.
func Edit(path string, change func(map[string]json.RawMessage) error) (created bool, err error) {
	return EditIndented(path, "  ", change)
}

// EditIndented is Edit, but a file written whole (a new one, or one
// holding null) is indented by indent, as the agent writes its own
// (Freehand's one space), so its next write of the file changes nothing
// around what Nushi wrote. A file that is there keeps its own
// indentation either way (Unit).
func EditIndented(path, indent string, change func(map[string]json.RawMessage) error) (created bool, err error) {
	return edit(path, func(b []byte, missing bool) ([]byte, error) {
		return apply(path, b, missing, indent, change)
	})
}

// EditCommented is Edit for a JSON file with comments and trailing
// commas (VS Code's JSON with comments): Nushi's own settings file
// (internal/usersettings), which the user edits by hand. It is read
// through hujson's Standardize, and only the keys change changed are
// written into its text, so comments, order and a trailing comma
// survive (a comment inside a replaced value goes with it). Agents'
// files go through Edit, which keeps refusing such a file: an agent that
// writes strict JSON might not read it back.
func EditCommented(path string, change func(map[string]json.RawMessage) error) (created bool, err error) {
	return edit(path, func(b []byte, missing bool) ([]byte, error) {
		if missing {
			return applyIn(path, b, missing, "  ", true, change)
		}
		text, bom := Commented(b)
		out, err := applyIn(path, text, missing, "  ", true, change)
		if err != nil || bytes.Equal(out, text) {
			return b, err // unchanged: left as it was
		}
		// The line break Commented put at the end alone is taken off
		// again: a file with none keeps none.
		if body := bytes.TrimPrefix(b, []byte(byteOrderMark)); len(text) == len(body)+1 {
			out = bytes.TrimSuffix(out, []byte("\n"))
		}
		if bom {
			out = append([]byte(byteOrderMark), out...)
		}
		return out, nil
	})
}

// byteOrderMark is UTF-8's, which some editors put first in a file.
const byteOrderMark = "\ufeff"

// Commented is the text b of a JSON file with comments made ready for
// hujson, as VS Code reads one: a byte order mark taken off (bom says
// there was one), a last line ended, so a line comment at the very end
// is closed, and a text with no value at all (empty, blanks, comments
// alone) given an empty object after what it has. Lines and their
// order stay, so a line counted in text is b's.
func Commented(b []byte) (text []byte, bom bool) {
	text, bom = bytes.CutPrefix(b, []byte(byteOrderMark))
	text = slices.Clip(text)
	if len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")) {
		text = append(text, '\n')
	}
	if _, err := hujson.Parse(bytes.Clone(text)); err != nil {
		// Only a text holding no value reads once one is put after it.
		if _, err := hujson.Parse(append(bytes.Clone(text), "{}"...)); err == nil {
			text = append(text, "{\n}\n"...)
		}
	}
	return text, bom
}

// EditText changes the settings file at path, of any format (Codex's
// TOML, omp's YAML, opencode's JSONC), through change, which gets its
// text (nil for a missing file) and returns the new text, keeping every
// byte it doesn't mean to change. The file is written only when the text
// changed,
// through atomicfile.Rewrite: replaced at once with its mode, a new one
// made private with its folder; a link (your dotfiles') followed, to
// change the file it points at. A file you locked (read-only), a link to
// nothing, a loop of links and a folder that can't be written are
// refused in plain words (writable, plain), the file left as it was; so
// is a change that refuses. created says there was none and one was made.
func EditText(path string, change func(old []byte) ([]byte, error)) (created bool, err error) {
	return edit(path, func(b []byte, _ bool) ([]byte, error) { return change(b) })
}

// edit is EditText's work, change also told whether the file is missing,
// under mu from the read to the write, so two of Nushi's changes can't
// lose one another.
func edit(path string, change func(b []byte, missing bool) ([]byte, error)) (created bool, err error) {
	mu.Lock()
	defer mu.Unlock()
	b, err := ReadFile(path)
	missing := os.IsNotExist(err)
	switch {
	case loop(err):
		return false, plain(path, err)
	case err != nil && !missing:
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	out, err := change(b, missing)
	if err != nil || bytes.Equal(out, b) {
		return false, err // unchanged: not written
	}
	if err := writable(path); err != nil {
		return false, err
	}
	if err := atomicfile.Rewrite(path, out); err != nil {
		return false, plain(path, err)
	}
	return missing, nil
}

// EditIn is Edit for the file name (a relative path) inside the folder
// base, through an os.Root of base: no folder on the way, nor the file,
// can lead out of base, even one swapped for a link meanwhile (a
// repository's .claude or .pig). A link on the way is followed as PiG
// follows it, while it stays in base (linked); os.Root then holds the
// write to base, should a link be swapped in meanwhile.
func EditIn(base, name string, change func(map[string]json.RawMessage) error) (created bool, err error) {
	return editIn(base, name, func(path string, b []byte, missing bool) ([]byte, error) {
		return apply(path, b, missing, "  ", change)
	})
}

// EditTextIn is EditText for the file name inside the folder base, held
// in base as EditIn is (a repository's .codex/config.toml): change gets
// its text and whether it is missing, and returns the new text, which
// replaces the file through a new one beside it, keeping its mode (a new
// one is 0644, its folder made 0755).
func EditTextIn(base, name string, change func(old []byte, missing bool) ([]byte, error)) (created bool, err error) {
	return editIn(base, name, func(_ string, b []byte, missing bool) ([]byte, error) { return change(b, missing) })
}

// ReadIn reads the file name inside the folder base as EditIn finds it:
// a link on the way followed while it stays in base, one that leads out
// refused in the words EditIn's are.
func ReadIn(base, name string) ([]byte, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close() //nolint:errcheck // read-only
	full := filepath.Join(base, name)
	if name, err = linked(base, name); err != nil {
		return nil, plain(full, err)
	}
	return regularfile.ReadIn(root, name, maxFile)
}

// editIn is EditIn's and EditTextIn's work: change gets the file's path,
// its bytes and whether it is missing, under mu from the read to the
// write.
func editIn(base, name string, change func(path string, b []byte, missing bool) ([]byte, error)) (created bool, err error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return false, err
	}
	defer root.Close() //nolint:errcheck // nothing written through it
	mu.Lock()
	defer mu.Unlock()
	full := filepath.Join(base, name)
	if name, err = linked(base, name); err != nil {
		return false, plain(full, err)
	}
	path := filepath.Join(base, name)
	b, err := regularfile.ReadIn(root, name, maxFile)
	created = os.IsNotExist(err)
	if err != nil && !created {
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	out, err := change(path, b, created)
	if err != nil || bytes.Equal(out, b) {
		return false, err // unchanged: not written
	}
	if err := writeIn(root, path, name, out); err != nil {
		return false, plain(full, err)
	}
	return created, nil
}

// apply changes the JSON settings file at path, b as read (none when
// missing), through change, and returns its new text. Only what change
// changed is written into b (changed); a missing file, or one holding
// null, is written whole, indented by indent.
func apply(path string, b []byte, missing bool, indent string, change func(map[string]json.RawMessage) error) ([]byte, error) {
	return applyIn(path, b, missing, indent, false, change)
}

// applyIn is apply, the file JSON with comments and trailing commas when
// commented (EditCommented).
func applyIn(path string, b []byte, missing bool, indent string, commented bool, change func(map[string]json.RawMessage) error) ([]byte, error) {
	settings := map[string]json.RawMessage{}
	if !missing {
		std, err := standard(b, commented)
		if err == nil {
			err = json.Unmarshal(std, &settings)
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
	}
	whole := missing || settings == nil // nothing to keep
	if settings == nil {                // the file holds null
		settings = map[string]json.RawMessage{}
	}
	if err := change(settings); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if !whole {
		out, err := changed(b, settings, commented)
		if err != nil {
			return nil, fmt.Errorf("%w: change it in %s", err, path)
		}
		return out, nil
	}
	var w bytes.Buffer
	enc := json.NewEncoder(&w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	if err := enc.Encode(settings); err != nil {
		return nil, err
	}
	return []byte(unescapeHTML(w.String())), nil
}

// SetKeyIn is EditIn for one top-level key: change gets its value (nil
// when absent) and returns the new one. For a file the repository may
// commit, where a rewrite of the rest would be a diff nobody asked for
// (every edit keeps the rest's bytes now).
func SetKeyIn(base, name, key string, change func(old json.RawMessage) (json.RawMessage, error)) error {
	_, err := EditIn(base, name, func(m map[string]json.RawMessage) error {
		v, err := change(m[key])
		m[key] = v
		return err
	})
	return err
}

// writeIn replaces name inside root with data at once
// (atomicfile.ReplaceIn), keeping its mode; a new file is 0644 (a
// repository's settings), its folder made 0755 if it's missing. name is
// no link: linked has followed it. A file without its owner's write bit
// is refused, path naming it: the user locked it, and PiG fails there
// too. A folder Nushi can't write in fails (plain words it, in EditIn):
// the new file is made beside the old one, where PiG writes a file that
// is there in place.
func writeIn(root *os.Root, path, name string, data []byte) error {
	mode := os.FileMode(0o644)
	if fi, err := root.Stat(name); err == nil {
		mode = fi.Mode().Perm()
		if mode&0o200 == 0 {
			return readOnly(path)
		}
	}
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return atomicfile.ReplaceIn(root, name, data, mode)
}

// linked is the file name inside base is, as the system finds it: a link
// on its way (the file, or a folder such as a linked .pig) followed, the
// folders resolved for real before a link's target is joined, so ".."
// after a linked folder goes where the system goes (PiG writes that
// file). The result, relative to base's real path, must still be inside
// it: one that leads out is refused in plain words, as is a link to
// nothing, no folder made for it (PiG creates the link's target when
// the target's folder is there, and fails when it isn't). A missing file
// whose folders are there is name as resolved, to be made.
func linked(base, name string) (string, error) {
	full := filepath.Join(base, name)
	inside, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	var target string
	switch fi, err := os.Lstat(full); {
	case err == nil && fi.Mode()&os.ModeSymlink != 0:
		if target, err = filepath.EvalSymlinks(full); errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%s is a link to a missing file: Nushi leaves it as it is", full)
		} else if err != nil {
			return "", fmt.Errorf("%s: %w", full, err)
		}
	case err == nil || errors.Is(err, fs.ErrNotExist):
		if target, err = resolved(full); err != nil {
			return "", err
		}
	default:
		return "", err
	}
	rel, err := filepath.Rel(inside, target)
	if err != nil || !filepath.IsLocal(rel) {
		return "", outOfFolder(full)
	}
	return rel, nil
}

// resolved is path, not itself a link, with the deepest folder on its way
// that is there resolved for real; a link to nothing on the way is
// refused.
func resolved(path string) (string, error) {
	dir, rest := filepath.Dir(path), filepath.Base(path)
	for {
		r, err := filepath.EvalSymlinks(dir)
		if err == nil {
			return filepath.Join(r, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if fi, lerr := os.Lstat(dir); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%s is a link to a missing folder: Nushi leaves it as it is", dir)
		}
		if dir == filepath.Dir(dir) {
			return "", err
		}
		dir, rest = filepath.Dir(dir), filepath.Join(filepath.Base(dir), rest)
	}
}

// writable refuses to replace your settings file at path when you locked
// it (no owner's write bit; PiG and the system's own write fail there
// too), through a link or not, or when it or its folder is a link to
// nothing, which Rewrite would otherwise replace with a file or fail on.
// The message names the file the link leads to.
func writable(path string) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(path)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s is a link to a missing file: Nushi leaves it as it is", path)
		} else if err != nil {
			return plain(path, err)
		}
		path = target
	}
	if _, err := resolved(path); err != nil {
		return plain(path, err)
	}
	if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o200 == 0 {
		return readOnly(path)
	}
	return nil
}

func readOnly(path string) error {
	return fmt.Errorf("%s is read-only: Nushi leaves it as it is", path)
}

// plain is err, met on the way to path or writing it, in the words the
// other refusals use: a loop of links, a link out of the folder (os.Root's
// refusal of one swapped in since the check), a folder Nushi can't write
// in. Any other error is err.
func plain(path string, err error) error {
	switch {
	case loop(err):
		return fmt.Errorf("%s is a loop of links: Nushi leaves it as it is", path)
	case err != nil && strings.HasSuffix(err.Error(), "path escapes from parent"): // os.Root's, unexported
		return outOfFolder(path)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%s can't be written: Nushi leaves it as it is", filepath.Dir(path))
	}
	return err
}

// loop says err is a loop of links: the system's (systemLoop), or
// EvalSymlinks' own (unexported).
func loop(err error) bool {
	return systemLoop(err) || err != nil && strings.HasSuffix(err.Error(), "EvalSymlinks: too many links")
}

// outOfFolder refuses path, a link that leads out of its folder.
func outOfFolder(path string) error {
	return fmt.Errorf("%s is a link out of its folder: Nushi changes it only inside the folder", path)
}
