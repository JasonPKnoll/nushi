package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// installed starts a copy of this test binary as folder's program name,
// standing in as how says (runSetupTarget), and waits until a daemon's
// stop event is there. The copy is ended when the test is.
func installed(t *testing.T, folder, name, how string) *exec.Cmd {
	t.Helper()
	path := filepath.Join(folder, name)
	if _, err := os.Stat(path); err != nil {
		copyTestBinary(t, path)
	}
	cmd := exec.Command(path)
	cmd.Env = append(os.Environ(), setupTarget+"="+how)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})
	if how == "daemon" {
		name, err := windows.UTF16PtrFromString(stopEventName(cmd.Process.Pid))
		if err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(10 * time.Second); ; {
			if event, err := windows.OpenEvent(windows.SYNCHRONIZE, false, name); err == nil {
				_ = windows.CloseHandle(event)
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the stand-in daemon made no stop event")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	return cmd
}

// copyTestBinary links this test binary to path, or copies it where it
// can't be linked: a new file is scanned by the virus checker before it
// first runs, which can take seconds.
func copyTestBinary(t *testing.T, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Link(self, path) == nil {
		return
	}
	from, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close() //nolint:errcheck // read only
	to, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(to, from); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
}

// exits says whether cmd's process exits within d.
func exits(cmd *exec.Cmd, d time.Duration) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid)) //nolint:gosec // a Windows pid is a DWORD
	if err != nil {
		return true // gone already
	}
	defer windows.CloseHandle(h) //nolint:errcheck // the test's own handle

	s, err := windows.WaitForSingleObject(h, uint32(d/time.Millisecond)) //nolint:gosec // seconds at most
	return err == nil && s == windows.WAIT_OBJECT_0
}

// The installer's stop ends the install's daemon by its stop event and
// leaves another folder's alone.
func TestStopForSetupStopsTheDaemon(t *testing.T) {
	folder, other := t.TempDir(), t.TempDir()
	daemon := installed(t, folder, "nushid.exe", "daemon")
	elsewhere := installed(t, other, "nushid.exe", "daemon")
	if got := stopForSetup(folder, 10*time.Second); got != setupStopped {
		t.Fatalf("got %d, want %d", got, setupStopped)
	}
	if !exits(daemon, 0) {
		t.Error("the install's daemon still runs")
	}
	if exits(elsewhere, 0) {
		t.Error("another folder's daemon was stopped")
	}
	if got := stopForSetup(t.TempDir(), time.Second); got != setupStopped {
		t.Errorf("a folder with nothing running: got %d", got)
	}
}

// While the install's app is open nothing is stopped: it would start its
// daemon again.
func TestStopForSetupLeavesAnOpenApp(t *testing.T) {
	folder := t.TempDir()
	daemon := installed(t, folder, "nushid.exe", "daemon")
	installed(t, folder, "nushi.exe", "deaf")
	if got := stopForSetup(folder, 10*time.Second); got != setupAppOpen {
		t.Fatalf("got %d, want %d", got, setupAppOpen)
	}
	if exits(daemon, 200*time.Millisecond) {
		t.Error("the daemon was stopped with its app open")
	}
}

// A nushid with no stop event that doesn't go in time is said to run
// still.
func TestStopForSetupSaysWhatStillRuns(t *testing.T) {
	folder := t.TempDir()
	installed(t, folder, "nushid.exe", "deaf")
	start := time.Now()
	if got := stopForSetup(folder, 300*time.Millisecond); got != setupStillRunning {
		t.Fatalf("got %d, want %d", got, setupStillRunning)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("waited %s, past the 300ms asked", waited)
	}
}

// Its argument is one absolute folder.
func TestStopForSetupNeedsAFolder(t *testing.T) {
	for _, args := range [][]string{nil, {"Programs"}, {`C:\a`, `C:\b`}} {
		if got := stopForSetupCommand(args); got != 2 {
			t.Errorf("%q: got %d, want 2", args, got)
		}
	}
}
