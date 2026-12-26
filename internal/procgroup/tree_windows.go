package procgroup

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Tree is a child of this process and every process below it, as this
// process's tracker keeps them (tracker_windows.go, ADR 0133): the child's
// group, one whose parent ended first included. It is found by the
// child's pid and start while the child's handle is held (TreeOf), so the
// pid names that child alone, and End can then end what is left after Wait
// has let go of the child, which Kill, by the child's handle, can't. The
// zero Tree has nothing in it.
type Tree struct {
	t     *tracker
	group uint64
}

// endPoll is how often End looks again for what is left of a tree.
const endPoll = 10 * time.Millisecond

// Track starts this process's tracker, if it hasn't started, so that the
// processes started after it are tracked (Bound starts it too); false when
// the system refused its job.
func Track() bool { return processes() != nil }

// TreeOf is the tree of p, a child of this process started after Track,
// while Wait hasn't let go of p. It has nothing in it when there is no
// tracker, when the tracker hasn't been told of p (yet, or at all: p
// started before it, or the message was lost), when p and all it started
// have exited, and once Wait has let go of p.
func TreeOf(p *os.Process) Tree {
	t := processes()
	if t == nil {
		return Tree{}
	}
	var tree Tree
	_ = p.WithHandle(func(h uintptr) {
		started := startOf(windows.Handle(h))
		t.mu.Lock()
		defer t.mu.Unlock()
		if r, ok := t.roots[uint32(p.Pid)]; ok && started != 0 && r.started == started { //nolint:gosec // a Windows pid is 32-bit
			tree = Tree{t: t, group: r.group}
		}
	})
	return tree
}

// End kills every process left in the tree, and each the tracker is told
// of after, and waits up to wait for none to be left, which it reports:
// for each it killed to have exited (the job tells of an exit a moment
// before the process's handle says so), and for the tracker to have been
// told of every exit. A process the tracker wasn't told of, or one that
// broke away from its job (CREATE_BREAKAWAY_FROM_JOB), isn't in the tree.
func (tr Tree) End(wait time.Duration) bool {
	if tr.t == nil {
		return true
	}
	killed := tr.t.endGroup(tr.group)
	defer func() {
		for _, h := range killed {
			_ = windows.CloseHandle(h)
		}
	}()
	end := time.Now().Add(wait)
	for _, h := range killed {
		if !exitedBy(h, end) {
			return false
		}
	}
	for tr.t.groupLeft(tr.group) > 0 {
		if !time.Now().Before(end) {
			return false
		}
		time.Sleep(endPoll)
	}
	return true
}

// endGroup kills each process of group, and marks the group killed so
// that one told of later is killed as it comes. It returns a handle of its
// own (SYNCHRONIZE) on each, which the caller closes: the tracker closes
// its own once the job tells of the exit.
func (t *tracker) endGroup(group uint64) []windows.Handle {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.size[group] == 0 {
		return nil
	}
	t.killed[group] = true
	var killed []windows.Handle
	self := windows.CurrentProcess()
	for _, q := range t.procs {
		if q.group != group {
			continue
		}
		_ = windows.TerminateProcess(q.h, 1) // refused for one already ending
		var own windows.Handle
		if windows.DuplicateHandle(self, q.h, self, &own, windows.SYNCHRONIZE, false, 0) == nil {
			killed = append(killed, own)
		}
	}
	t.sweep()
	return killed
}

// exitedBy says h's process has exited, waiting for it until end.
func exitedBy(h windows.Handle, end time.Time) bool {
	ms := max(time.Until(end).Milliseconds(), 0)
	ev, err := windows.WaitForSingleObject(h, uint32(min(ms, windows.INFINITE-1)))
	return err == nil && ev == windows.WAIT_OBJECT_0
}

// groupLeft is how many processes of group are left, once the job has
// told of their exits or a sweep has found them exited.
func (t *tracker) groupLeft(group uint64) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep()
	return t.size[group]
}
