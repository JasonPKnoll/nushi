package ante

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A project's settings are the nearest .ante/settings.json from the
// folder up, through a linked .ante; never Ante's own folders, $ANTE_HOME
// and ~/.ante when that is elsewhere, nor a link to one; a linked .ante
// without the file is passed over, as a folder without it is.
func TestProjectSettings(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	anteHome := filepath.Join(home, "ante-home")
	testcheck.Home(t, home)
	t.Setenv("ANTE_HOME", anteHome)
	app := filepath.Join(home, "code", "app")
	testcheck.NoErr(t, os.MkdirAll(app, 0o700))
	testcheck.Write(t, filepath.Join(home, ".ante", "settings.json"), "{}")
	testcheck.Write(t, filepath.Join(anteHome, "settings.json"), "{}")
	if p := ProjectSettings(app); p != "" {
		t.Errorf("~/.ante read as the project's: %s", p)
	}
	if p := ProjectSettings(home); p != "" {
		t.Errorf("in the home folder: %s", p)
	}
	code := filepath.Join(home, "code", ".ante", "settings.json")
	testcheck.Write(t, code, "{}")
	if p := ProjectSettings(app); p != code {
		t.Errorf("nearest = %q, want %q", p, code)
	}
	shared := filepath.Join(home, "shared")
	testcheck.Write(t, filepath.Join(shared, "settings.json"), "{}")
	testcheck.NoErr(t, os.Symlink(shared, filepath.Join(app, ".ante")))
	if p, want := ProjectSettings(app), filepath.Join(app, ".ante", "settings.json"); p != want {
		t.Errorf("through a link = %q, want %q", p, want)
	}
	testcheck.NoErr(t, os.Remove(filepath.Join(shared, "settings.json")))
	if p := ProjectSettings(app); p != code {
		t.Errorf("a linked .ante without the file = %q, want %q", p, code)
	}
	testcheck.NoErr(t, os.Remove(filepath.Join(app, ".ante")))
	testcheck.NoErr(t, os.Symlink(anteHome, filepath.Join(app, ".ante")))
	if p := ProjectSettings(app); p != code {
		t.Errorf("a link to $ANTE_HOME = %q, want %q", p, code)
	}
}
