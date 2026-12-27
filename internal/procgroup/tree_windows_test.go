package procgroup

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// A tree found while its command's handle was held ends what the command
// left running once Wait has let go of the command, which a kill by the
// command's handle can't: it is the command's group in the tracker.
func TestTreeEndsWhatAnExitLeftAfterWait(t *testing.T) {
	theTrackerOrFail(t)
	if !Track() {
		t.Fatal("Track said there is no tracker")
	}
	cmd := helper(context.Background(), "orphan")
	out, err := cmd.StdoutPipe()
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, cmd.Start())
	tree := TreeOf(cmd.Process) // immediately, even if NEW_PROCESS is still queued
	ping := orphanPing(t, bufio.NewReader(out))
	testcheck.NoErr(t, cmd.Wait())
	if gone(ping, 0) {
		t.Fatal("the ping ended with the command")
	}
	if TreeOf(cmd.Process).t != nil {
		t.Error("a tree found once Wait had let go of the command")
	}
	if after := TreeAfterWait(cmd.ProcessState); after.t == nil || after.root != tree.root {
		t.Fatal("Wait did not recover the original root")
	}
	if !tree.End(5 * time.Second) {
		t.Error("End said something was left")
	}
	if !gone(ping, 0) {
		t.Error("the ping outlived End")
	}
	if !tree.End(0) {
		t.Error("End of an empty tree said something was left")
	}
}

// A tree with nothing in it (the zero Tree, a process that isn't this
// one's child) ends nothing and says nothing is left.
func TestTreeOfNoChild(t *testing.T) {
	theTrackerOrFail(t)
	if !(Tree{}).End(0) {
		t.Error("the zero Tree said something was left")
	}
	self, err := os.FindProcess(os.Getpid())
	testcheck.NoErr(t, err)
	if TreeOf(self).t != nil {
		t.Error("this process is a tree of its own")
	}
}

// With the port reader held back, End cannot declare a missing root
// empty. Once the creation arrives the saved pid and start must still
// select the old group even if a new child has since reused that pid.
func TestTreeWaitsForRegistration(t *testing.T) {
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	testcheck.NoErr(t, err)
	defer func() { _ = windows.CloseHandle(port) }()
	tr := &tracker{port: port, roots: map[root]uint64{}, killed: map[uint64]bool{}}
	tree := tr.tree(10, 11, 0)
	if len(tr.pending) != 1 {
		t.Fatal("could not queue the registration marker")
	}
	if tree.End(0) {
		t.Fatal("End skipped the queued creation")
	}
	tr.roots[root{10, 11}] = 1
	tr.roots[root{10, 12}] = 2
	_, key, _, err := dequeue(port)
	testcheck.NoErr(t, err)
	if key != treeKey {
		t.Fatal("expected a registration marker")
	}
	tr.registered()
	if !tr.killed[1] || tr.killed[2] || !tree.End(0) {
		t.Fatalf("wrong groups killed: %v", tr.killed)
	}
}

// EXIT_PROCESS can precede the handle's signal both for a process killed
// by acp-go before End and for a child first reported after End's kill.
// Give the tracker only SYNCHRONIZE so that the test controls each exit.
func TestTreeWaitsForEachHandle(t *testing.T) {
	tr := &tracker{self: windows.GetCurrentProcessId(), procs: map[uint32]tracked{}, roots: map[root]uint64{}, size: map[uint64]int{}, killed: map[uint64]bool{}}
	parent, endParent := addPing(t, tr, tr.self, 1)
	tree := tr.tree(int(parent), 1, 0)
	tr.exited(parent)
	if tree.End(0) {
		t.Fatal("forgot the parent at EXIT_PROCESS")
	}
	child, endChild := addPing(t, tr, parent, 2)
	tr.exited(child)
	endParent()
	testcheck.Wait(t, "the parent to be dropped", func() bool {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		return tr.size[1] == 1
	})
	if tree.End(0) {
		t.Fatal("forgot the late child at EXIT_PROCESS")
	}
	endChild()
	if !tree.End(5 * time.Second) {
		t.Fatal("kept the group after both handles signalled")
	}
}

func addPing(t *testing.T, tr *tracker, parent uint32, started int64) (uint32, func()) {
	t.Helper()
	cmd := exec.Command("ping", "-n", "100", "127.0.0.1")
	testcheck.NoErr(t, cmd.Start())
	end := sync.OnceFunc(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	t.Cleanup(end)
	pid := uint32(cmd.Process.Pid) //nolint:gosec // a Windows pid is 32-bit
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	testcheck.NoErr(t, err)
	tr.note(pid, h, started, parent, true)
	return pid, end
}
