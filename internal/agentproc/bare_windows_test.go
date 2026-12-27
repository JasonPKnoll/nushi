package agentproc

import (
	"slices"
	"testing"
)

// On Windows a bare run keeps Path whatever its case, and what a program
// needs to start, names its home in USERPROFILE too, and keeps nothing
// else of the user's.
func TestBareOnWindows(t *testing.T) {
	env := []string{`Path=C:\bin`, `windir=C:\Windows`, `PATHEXT=.EXE;.CMD`, `USERPROFILE=C:\Users\pat`, `APPDATA=C:\Users\pat\AppData\Roaming`, "SECRET_TOKEN=x"}
	got, dir := Bare(env, []string{`HOME=C:\tmp\h`})
	want := []string{`HOME=C:\tmp\h`, `USERPROFILE=C:\tmp\h`, `Path=C:\bin`, `windir=C:\Windows`, `PATHEXT=.EXE;.CMD`}
	if !slices.Equal(got, want) || dir != `C:\tmp\h` {
		t.Errorf("Bare = %q in %q, want %q in %q", got, dir, want, `C:\tmp\h`)
	}
}
