package agentproc

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// An agent stopped by signal, which on Windows gets none and exits at
// once as its input closes, leaving what it started (opencode's way), has
// what it left ended by the time Stop returns: its child, and an orphan
// whose parent ended first.
func TestTreeEndsWhatAStopLeft(t *testing.T) {
	a, b, left := startLeaving(t)
	testcheck.NoErr(t, a.Stop(5*time.Second))
	outlived(t, left, "stop")
	waitLog(t, b, `msg="agent exited"`)
	if got := b.String(); !strings.Contains(got, "code=0") || !strings.Contains(got, "stopped=true") {
		t.Errorf("it didn't exit of its own accord as its input closed:\n%s", got)
	}
}

// Its Close, which kills it, ends what it left by the time it returns too.
func TestTreeEndsWhatACloseLeft(t *testing.T) {
	a, _, left := startLeaving(t)
	_ = a.Close()
	outlived(t, left, "close")
}

// Failed initialization may inspect the exit before closing the agent.
// The process handle is gone by then, but its tree must still be ended.
func TestTreeEndsAfterTheAgentWasWaitedFor(t *testing.T) {
	a, _, left := startLeaving(t)
	testcheck.NoErr(t, a.cmd.Process.Kill())
	select {
	case <-a.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the agent was never waited for")
	}
	if a.below == (tree{}) || a.below.waited != nil {
		t.Fatal("the running agent's tree was not captured at StopBySignal")
	}
	_ = a.Close()
	outlived(t, left, "close after Wait")
}

// startLeaving starts a fake opencode stopped by signal, once it has
// started its child and its orphan, which it returns as handles.
func startLeaving(t *testing.T) (*Agent, *logBuffer, []windows.Handle) {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.Executable()
	testcheck.NoErr(t, err)
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), leavesEnv+"="+dir)
	log, b := newLog(slog.LevelDebug)
	a, err := Start(cmd, quiet{}, log)
	testcheck.NoErr(t, err)
	t.Cleanup(func() { _ = a.Close() })
	a.StopBySignal()
	start := time.Now()
	for !strings.Contains(b.String(), "msg=ready") { // three starts of this test binary, each scanned, can take seconds
		if time.Since(start) > 30*time.Second {
			t.Fatalf("the agent never said it was ready:\n%s", b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return a, b, []windows.Handle{leftBy(t, filepath.Join(dir, "child")), leftBy(t, filepath.Join(dir, "orphan"))}
}

// outlived fails t for each of left still running after how.
func outlived(t *testing.T, left []windows.Handle, how string) {
	t.Helper()
	for i, h := range left {
		if !gone(h, 0) {
			t.Errorf("%s outlived the %s", []string{"its child", "the orphan"}[i], how)
		}
	}
}

// leftBy is the process whose pid is in path, as a handle that keeps the
// pid its; the process is killed when t ends.
func leftBy(t *testing.T, path string) windows.Handle {
	t.Helper()
	data, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	pid, err := strconv.ParseUint(string(data), 10, 32)
	testcheck.NoErr(t, err)
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	testcheck.NoErr(t, err)
	t.Cleanup(func() {
		_ = windows.TerminateProcess(h, 1)
		_ = windows.CloseHandle(h)
	})
	return h
}
