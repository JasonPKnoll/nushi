package claude

import (
	"os"
	"path/filepath"
	"regexp"
)

// outputFile is where Claude says a background command's output goes, in
// each of its sentences for one ("Command running in background with ID:
// X.", "…was moved to the background (ID: X)…"): C:\…\tasks\X.output,
// whose folders' names may have spaces (a user's folder's).
var outputFile = regexp.MustCompile(`Output is being written to: ([A-Za-z]:\\[^\n]*?\\tasks\\[^\s\\]+?\.output)(?:\.|\s|$)`)

// taskUser is the name of Claude's own folder in the temp folder: claude,
// as Windows gives Node no uid (the temp folder is the user's own).
func taskUser() string { return "claude" }

// tempRoot is the temp folder Claude uses when $CLAUDE_CODE_TMPDIR isn't
// set, as Node's os.tmpdir finds it: TEMP, else TMP, else the Windows
// folder's temp (Go's os.TempDir reads TMP first).
func tempRoot() string {
	for _, v := range []string{"TEMP", "TMP"} {
		if d := os.Getenv(v); d != "" {
			return filepath.Clean(d)
		}
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = os.Getenv("windir")
	}
	return filepath.Join(root, "temp")
}

// samePath says whether two paths, or names in one, are the same: ASCII
// letters without case, and every other byte as it is. That's stricter
// than NTFS, which takes É for é too, so a path that differs from the
// temp folder's spelling only in such a letter's case is refused, never
// wrongly taken; and Unicode's folding would be looser, taking Uſers for
// Users, two folders on NTFS.
func samePath(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		if lower(a[i]) != lower(b[i]) {
			return false
		}
	}
	return true
}

// lower is c in lower case when it's an ASCII letter.
func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
