//go:build !windows

package claude

import (
	"os"
	"regexp"
	"strconv"
)

// outputFile is where Claude says a background command's output goes, in
// each of its sentences for one ("Command running in background with ID:
// X.", "…was moved to the background (ID: X)…").
var outputFile = regexp.MustCompile(`Output is being written to: (/\S+/tasks/[^\s/]+?\.output)(?:\.|\s|$)`)

// taskUser is the name of Claude's own folder in the temp folder, the
// user's: claude-<uid>.
func taskUser() string { return "claude-" + strconv.Itoa(os.Getuid()) }

// tempRoot is the temp folder Claude uses when $CLAUDE_CODE_TMPDIR isn't
// set: /tmp, whatever $TMPDIR says.
func tempRoot() string { return "/tmp" }

// samePath says whether two paths, or names in one, are the same: byte
// for byte.
func samePath(a, b string) bool { return a == b }
