package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// On Windows Claude's task file is under the temp folder's claude folder,
// named with a drive and backslashes, and a user's folder in it may have
// a space; its ASCII letters' case may differ from the temp folder's
// spelling (samePath folds no other letter's).
func TestBackgroundCommandOnWindows(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "Pat Doe", "Desk", "Temp")
	t.Setenv("CLAUDE_CODE_TMPDIR", tmp)
	dir := filepath.Join(tmp, "claude", "c-work-app", "s1", "tasks")
	testcheck.NoErr(t, os.MkdirAll(dir, 0o700))
	file := filepath.Join(dir, "b1.output")
	testcheck.Write(t, file, "built\n\n[exited with code 0]\n")
	for _, named := range []string{file, strings.ToUpper(file[:1]) + asciiLower(file[1:])} {
		text := "Command running in background with ID: b1. Output is being written to: " + named + ". You will be notified when it completes."
		id, got, ok := harness.BackgroundCommand(model.Item{Tool: "Bash", TaskID: "b1", Text: text})
		if !ok || id != "b1" || got != named {
			t.Errorf("BackgroundCommand(%q) = %q %q %v", named, id, got, ok)
		}
	}
	out, _, _, err := harness.ReadBackgroundCommand("b1", file)
	if err != nil || !strings.Contains(out, "built") {
		t.Errorf("ReadBackgroundCommand = %q, %v", out, err)
	}
	// Unicode's folding takes ſ for s and the Kelvin sign for k; NTFS
	// doesn't, so these are other folders.
	for _, other := range []string{strings.Replace(file, `\Desk\`, `\Deſk\`, 1), strings.Replace(file, `\Desk\`, `\Des`+"\u212A"+`\`, 1)} {
		if !strings.EqualFold(other, file) || taskFile("b1", other) {
			t.Errorf("took %q for Claude's task file", other)
		}
	}
}

// asciiLower is s with its ASCII letters in lower case, and every other
// character as it is.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// Claude's temp folder is Node's os.tmpdir: TEMP before TMP, the other
// way round from Go's os.TempDir.
func TestTempRootIsNodes(t *testing.T) {
	t.Setenv("TMP", `C:\tmp-a\`)
	t.Setenv("TEMP", `C:\temp-b\`)
	if got := tempRoot(); got != `C:\temp-b` {
		t.Errorf("tempRoot = %q, want TEMP's", got)
	}
	t.Setenv("TEMP", "")
	if got := tempRoot(); got != `C:\tmp-a` {
		t.Errorf("tempRoot without TEMP = %q, want TMP's", got)
	}
}
