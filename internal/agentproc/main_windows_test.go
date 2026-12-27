package agentproc

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// leavesEnv, set to a folder, makes this test binary a fake opencode
// (opencodeLike) that writes the pids of what it leaves there; sleepEnv,
// set to a number of seconds, makes it sleep that long; orphanEnv, set to
// a file, makes it start a sleep, write the sleep's pid there and exit,
// so the sleep's parent has ended before anything kills it.
const (
	leavesEnv = "NUSHI_TEST_LEAVES"
	sleepEnv  = "NUSHI_TEST_SLEEP"
	orphanEnv = "NUSHI_TEST_ORPHAN"
)

func TestMain(m *testing.M) {
	switch {
	case os.Getenv(sleepEnv) != "":
		n, _ := strconv.Atoi(os.Getenv(sleepEnv))
		time.Sleep(time.Duration(n) * time.Second)
	case os.Getenv(orphanEnv) != "":
		os.Exit(orphan(os.Getenv(orphanEnv)))
	case os.Getenv(leavesEnv) != "":
		os.Exit(opencodeLike(os.Getenv(leavesEnv)))
	default:
		m.Run()
	}
}

// opencodeLike is an agent that ends as opencode does when its input
// closes: at once, leaving what it started running. It starts a sleep of
// its own (its pid in dir's "child") and an orphan (whose sleep's pid is
// in dir's "orphan"), says "ready" on stderr, and exits once its input
// ends.
func opencodeLike(dir string) int {
	child := self(sleepEnv + "=60")
	if child.Start() != nil || os.WriteFile(filepath.Join(dir, "child"), []byte(strconv.Itoa(child.Process.Pid)), 0o600) != nil {
		return 2
	}
	if self(orphanEnv+"="+filepath.Join(dir, "orphan")).Run() != nil {
		return 2
	}
	_, _ = os.Stderr.WriteString("ready\n")
	_, _ = io.Copy(io.Discard, os.Stdin)
	return 0
}

// orphan starts a sleep, writes its pid to path and returns.
func orphan(path string) int {
	sleep := self(sleepEnv + "=60")
	if sleep.Start() != nil || os.WriteFile(path, []byte(strconv.Itoa(sleep.Process.Pid)), 0o600) != nil {
		return 2
	}
	return 0
}

// self is this test binary run with the variable v set, and the modes'
// variables of its parent cleared.
func self(v string) *exec.Cmd {
	exe, _ := os.Executable()
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), leavesEnv+"=", orphanEnv+"=", sleepEnv+"=", v)
	return cmd
}
