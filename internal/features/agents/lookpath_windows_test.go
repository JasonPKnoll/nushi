package agents

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/shellenv"
)

// An agent in one of its places off PATH (Ante's ~/.ante/bin, agy's
// ~/.local/bin) is found by its name without the extension, as on PATH:
// ante.exe for ante; a file there without one of PATHEXT's extensions
// isn't a program.
func TestLookPathAlsoTakesExtensions(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	for _, p := range []string{filepath.Join(dir, "ante.exe"), plain} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := New(nil, Run(nil), shellenv.Off([]string{"PATH=" + t.TempDir(), "PATHEXT=.COM;.EXE"}))
	if got, want := s.lookPath("ante", []string{filepath.Join(dir, "nope"), filepath.Join(dir, "ante")}), filepath.Join(dir, "ante.exe"); got != want {
		t.Errorf("lookPath = %q, want %q", got, want)
	}
	if got := s.lookPath("plain", []string{plain}); got != "" {
		t.Errorf("lookPath found %q, a file without a program's extension", got)
	}
}
