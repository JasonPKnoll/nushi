package freehand

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Trust shows nothing on the trust card: Freehand runs nothing from a
// repository when opening a folder.
func TestTrustCardEmpty(t *testing.T) {
	var tr Trust
	runs, key, err := tr.Runs(t.TempDir())
	if len(runs) != 0 || key != "" || err != nil {
		t.Errorf("Runs = %v, %q, %v", runs, key, err)
	}
	if tr.Key(t.TempDir()) != "" {
		t.Error("Key isn't empty")
	}
	if ok, err := tr.Trusted(t.TempDir(), nil); !ok || err != nil {
		t.Errorf("Trusted = %v, %v", ok, err)
	}
}

// Trusts follows Freehand's projects map in $FREEHAND_HOME/config.json:
// keyed by the git root (or the folder itself outside git), on real paths.
func TestTrustsAsFreehandDoes(t *testing.T) {
	home := t.TempDir()
	fh := filepath.Join(home, "fh")
	t.Setenv("FREEHAND_HOME", fh)
	repo := filepath.Join(home, "repo")
	sub := filepath.Join(repo, "a", "b")
	plain := filepath.Join(home, "plain")
	for _, d := range []string{filepath.Join(repo, ".git"), sub, plain} {
		testcheck.NoErr(t, os.MkdirAll(d, 0o700))
	}
	link := filepath.Join(home, "link")
	testcheck.NoErr(t, os.Symlink(repo, link))
	resolvedRepo, err := filepath.EvalSymlinks(repo)
	testcheck.NoErr(t, err)
	resolvedPlain, err := filepath.EvalSymlinks(plain)
	testcheck.NoErr(t, err)

	if Trusts(repo) || Trusts(sub) || Trusts(plain) {
		t.Error("trusted with no config")
	}
	testcheck.Write(t, filepath.Join(fh, "config.json"),
		`{"projects": {"`+testcheck.InJSON(resolvedRepo)+`": "trusted", "`+testcheck.InJSON(resolvedPlain)+`": "untrusted"}}`)
	for folder, want := range map[string]bool{
		repo: true, sub: true, filepath.Join(link, "a", "b"): true,
		plain: false, home: false,
	} {
		if got := Trusts(folder); got != want {
			t.Errorf("%s: trusted %v, want %v", folder, got, want)
		}
	}
	// A non-git folder trusts itself when recorded as trusted.
	testcheck.Write(t, filepath.Join(fh, "config.json"),
		`{"projects": {"`+testcheck.InJSON(resolvedPlain)+`": "trusted"}}`)
	if !Trusts(plain) || Trusts(repo) {
		t.Error("plain folder trust didn't match")
	}
	// Broken JSON decides nothing.
	testcheck.Write(t, filepath.Join(fh, "config.json"), `not JSON`)
	if Trusts(plain) {
		t.Error("trusted from broken config.json")
	}
}
