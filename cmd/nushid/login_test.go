package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/features/assistant"
)

// The fallback shell is one this OS has.
func TestTheFallbackShellIsThere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a login shell is Unix's: Windows's terminals run Windows Terminal's default profile")
	}
	if st, err := os.Stat(fallbackShell); err != nil || st.Mode()&0o111 == 0 {
		t.Errorf("%s: %v", fallbackShell, err)
	}
}

func TestTheLogGoesToNUSHI_DATA(t *testing.T) {
	t.Setenv("NUSHID_DATA", "")
	t.Setenv("NUSHI_DATA", "/dev-data")
	if got := dataFolder(t.TempDir()); got != "/dev-data" {
		t.Errorf("NUSHI_DATA: %s", got)
	}
}

// The daemon keeps the data folder its launcher chose, whatever else
// sets XDG_DATA_HOME or NUSHI_DATA.
func TestTheLoginShellDoesntMoveTheDataFolder(t *testing.T) {
	t.Setenv("NUSHID_DATA", "/launcher/nushi")
	t.Setenv("NUSHI_DATA", "/profile/nushi")
	t.Setenv("XDG_DATA_HOME", "/profile/data")
	if got := dataFolder(t.TempDir()); got != "/launcher/nushi" {
		t.Errorf("%s", got)
	}
}

func TestThePasswdEntrysShell(t *testing.T) {
	passwd, err := os.ReadFile(filepath.Join("testdata", "passwd"))
	if err != nil {
		t.Fatal(err)
	}
	for uid, want := range map[string]string{
		"0":     "/bin/bash",
		"1000":  "/usr/bin/fish",
		"1001":  "", // no shell field
		"1002":  "", // a short line
		"1003":  "", // not there
		"65534": "/usr/sbin/nologin",
	} {
		if got := passwdEntryShell(passwd, uid); got != want {
			t.Errorf("%s: %q, want %q", uid, got, want)
		}
	}
	// getent prints the one entry.
	if got := passwdEntryShell([]byte("me:x:501:20::/home/me:/bin/zsh\n"), "501"); got != "/bin/zsh" {
		t.Errorf("getent: %q", got)
	}
}

// Once the daemon has its data folder, what its launcher set is gone from
// its environment, so nothing it starts inherits the real data folder.
func TestTheDaemonForgetsItsLauncher(t *testing.T) {
	for _, name := range launcherVars {
		t.Setenv(name, "/launcher")
	}
	forgetLauncher()
	for _, name := range launcherVars {
		if v, ok := os.LookupEnv(name); ok {
			t.Errorf("%s=%s", name, v)
		}
	}
}

// A terminal gets the daemon's environment without Nushi's own variables,
// as an agent does, and $SHELL naming the login shell.
func TestATerminalsEnvironment(t *testing.T) {
	env := terminalEnv([]string{"HOME=/h", "SHELL=/bin/sh", "NUSHID_DATA=/real", "NUSHID_BIN=/b", "NUSHID_LOG=/real/nushid.log",
		"NUSHI_DATA=/dev", "NUSHI_LOG=debug", "PATH=/usr/bin"}, "/usr/bin/fish")
	want := []string{"HOME=/h", "PATH=/usr/bin", "SHELL=/usr/bin/fish", "TERM=xterm-256color", "COLORTERM=truecolor"}
	if !slices.Equal(env, want) {
		t.Errorf("%q", env)
	}
}

// NUSHI_DATA gives the daemon a data folder of its own, whose assistant
// keeps its home inside it; without it the home is in ~/.nushi.
func TestTheAssistantsHomeStaysInADevDataFolder(t *testing.T) {
	data, home := filepath.FromSlash("/d/data"), filepath.FromSlash("/d/home")
	t.Setenv("NUSHI_DATA", data)
	a := (&leaves{home: home, dev: ownData()}).Assistant()
	if !a.OwnData || assistant.HomeFolder(data, a.UserHome, a.OwnData) != filepath.Join(data, "assistant", "home") {
		t.Errorf("with NUSHI_DATA: %+v", a)
	}
	t.Setenv("NUSHI_DATA", "")
	a = (&leaves{home: home, dev: ownData()}).Assistant()
	if a.OwnData || assistant.HomeFolder(data, a.UserHome, a.OwnData) != filepath.Join(home, ".nushi", "assistant") {
		t.Errorf("without it: %+v", a)
	}
}

// A daemon on a data folder of its own never opens the real ~/.deshi.
func TestDeshisHomeInADevelopmentRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DESHI_HOME", "")
	ownDeshi(dir)
	if got, want := deshi.Home(), filepath.Join(dir, "deshi"); got != want {
		t.Errorf("deshi's home is %q, want %q", got, want)
	}
	t.Setenv("DESHI_HOME", "/bakery")
	if ownDeshi(dir); deshi.Home() != "/bakery" {
		t.Errorf("the one that was named became %q", deshi.Home())
	}
}
