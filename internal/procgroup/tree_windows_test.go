package procgroup

import (
	"bufio"
	"context"
	"os"
	"testing"
	"time"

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
	ping := orphanPing(t, bufio.NewReader(out))
	var tree Tree
	testcheck.Wait(t, "the tracker to be told of the command", func() bool {
		tree = TreeOf(cmd.Process)
		return tree.t != nil
	})
	testcheck.NoErr(t, cmd.Wait())
	if gone(ping, 0) {
		t.Fatal("the ping ended with the command")
	}
	if TreeOf(cmd.Process).t != nil {
		t.Error("a tree found once Wait had let go of the command")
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
