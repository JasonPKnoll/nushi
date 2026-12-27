package antetrust

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

func TestTheNearestSettingsShowWhole(t *testing.T) {
	var tr Trust
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("ANTE_HOME", filepath.Join(repo, "home", ".ante"))
	sub := filepath.Join(repo, "a", "b")
	testcheck.NoErr(t, os.MkdirAll(sub, 0o700))
	if runs, key, _ := tr.Runs(sub); len(runs) != 0 || key == "" {
		t.Errorf("no settings: runs %v, key %q", runs, key)
	}
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(repo, ".ante"), 0o700))
	settings := filepath.Join(repo, ".ante", "settings.json")
	testcheck.NoErr(t, os.WriteFile(settings, []byte(`{"tools":["Bash"]}`), 0o600))
	runs, key, _ := tr.Runs(sub)
	if len(runs) != 1 || runs[0].File != settings || runs[0].Command != `{"tools":["Bash"]}` || key == "" {
		t.Fatalf("runs %v, key %q", runs, key)
	}
	if tr.Key(sub) != key {
		t.Error("the key changed with nothing changed")
	}
	testcheck.NoErr(t, os.WriteFile(settings, []byte(`{"tools":["Bash","Write"]}`), 0o600))
	if tr.Key(sub) == key {
		t.Error("a changed file kept its key")
	}

	// Ante's own settings, in its home, aren't the folder's.
	home := filepath.Join(repo, "home")
	testcheck.NoErr(t, os.MkdirAll(filepath.Join(home, ".ante"), 0o700))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(home, ".ante", "settings.json"), []byte(`{"model":"x"}`), 0o600))
	if runs, _, _ := tr.Runs(home); len(runs) != 1 || runs[0].File != settings {
		t.Errorf("home: %v", runs)
	}

	// A .ante that is a link can't be vouched for.
	linked := filepath.Join(repo, "c")
	testcheck.NoErr(t, os.MkdirAll(linked, 0o700))
	testcheck.NoErr(t, os.Symlink(filepath.Join(repo, ".ante"), filepath.Join(linked, ".ante")))
	if runs, key, _ := tr.Runs(linked); len(runs) != 1 || key != "" {
		t.Errorf("link: runs %v, key %q", runs, key)
	}
}

// With ANTE_HOME elsewhere, ~/.ante's settings are yours, not a folder's
// under the home folder: the card shows none of them, as the Skills page
// takes nothing from them (the same walk, ante.ProjectSettings).
func TestYourOtherAnteFolderIsNoProjects(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	testcheck.Home(t, home)
	t.Setenv("ANTE_HOME", filepath.Join(home, "ante-home"))
	app := filepath.Join(home, "code", "app")
	testcheck.NoErr(t, os.MkdirAll(app, 0o700))
	testcheck.Write(t, filepath.Join(home, ".ante", "settings.json"), `{"exclude_skills": ["release"]}`)
	if runs, _, _ := (Trust{}).Runs(app); len(runs) != 0 {
		t.Errorf("runs %v", runs)
	}
}
