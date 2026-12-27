package procgroup

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// root identifies a direct child even after Wait releases its handle.
// A later child with the same pid can have its own group in the tracker.
type root struct {
	pid     uint32
	started int64
}

// Tree is a child of this process and every process below it, as this
// process's tracker keeps them (tracker_windows.go, ADR 0133). The zero
// Tree has nothing in it.
type Tree struct {
	t       *tracker
	root    root
	pending *registration
}

// endPoll is how often End looks again for what is left of a tree.
const endPoll = 10 * time.Millisecond

// Track starts this process's tracker, if it hasn't started, so that the
// processes started after it are tracked (Bound starts it too); false when
// the system refused its job.
func Track() bool { return processes() != nil }

// TreeOf captures the identity of a child started after Track. It returns
// the zero Tree once Wait has released the handle. See TreeAfterWait.
func TreeOf(p *os.Process) Tree {
	var tree Tree
	_ = p.WithHandle(func(h uintptr) {
		tree = processes().tree(p.Pid, startOf(windows.Handle(h)), windows.Handle(h))
	})
	return tree
}

// TreeAfterWait identifies a child that exited before TreeOf by the
// creation time Wait read from the same handle. Never reopen its pid.
func TreeAfterWait(ps *os.ProcessState) Tree {
	if ps == nil {
		return Tree{}
	}
	u, ok := ps.SysUsage().(*syscall.Rusage)
	if !ok || u == nil {
		return Tree{}
	}
	return processes().tree(ps.Pid(), u.CreationTime.Nanoseconds(), 0)
}

// treeKey is a marker after a child's NEW_PROCESS in the port's FIFO.
// A quick start followed by a stop can beat the reader to that message.
const treeKey = 2

// registration pins the child until the reader reaches the marker, even
// if Wait releases the original handle in the meantime.
type registration struct {
	h     windows.Handle
	root  root
	ready bool
	stop  bool // End ran before the marker arrived
}

func (t *tracker) tree(pid int, started int64, h windows.Handle) Tree {
	id := root{uint32(pid), started} //nolint:gosec // a Windows pid is 32-bit
	if t == nil || id.pid == t.self || started == 0 {
		return Tree{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	tree := Tree{t: t, root: id}
	if t.roots[id] != 0 {
		return tree
	}
	r := &registration{root: id}
	tree.pending = r
	if windows.PostQueuedCompletionStatus(t.port, 0, treeKey, nil) != nil {
		return tree // End cannot confirm the group is empty
	}
	if h != 0 {
		self := windows.CurrentProcess()
		_ = windows.DuplicateHandle(self, h, self, &r.h, windows.SYNCHRONIZE, false, 0)
	}
	t.pending = append(t.pending, r)
	return tree
}

func (t *tracker) registered() {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.pending[0]
	t.pending = t.pending[1:]
	if r.h != 0 {
		_ = windows.CloseHandle(r.h)
	}
	r.ready = true
	if r.stop {
		_ = t.endGroup(t.roots[r.root])
	}
}

// End kills each process left in the tree and each the tracker is told
// of later, and waits up to wait for their handles to signal. Processes
// that broke away or whose creation the job never reported are missed.
func (tr Tree) End(wait time.Duration) bool {
	if tr.t == nil {
		return true
	}
	end := time.Now().Add(wait)
	tr.kill()
	for tr.left() {
		if !time.Now().Before(end) {
			return false
		}
		time.Sleep(endPoll)
	}
	return true
}

// Even if the reader falls behind by more than End's wait, kill the
// group when the marker eventually arrives.
func (tr Tree) kill() {
	tr.t.mu.Lock()
	defer tr.t.mu.Unlock()
	if tr.pending != nil {
		tr.pending.stop = true
	}
	_ = tr.t.endGroup(tr.t.roots[tr.root])
}

// left includes processes whose EXIT_PROCESS arrived before their handles
// signalled, whether killed by the caller, End or a late creation.
func (tr Tree) left() bool {
	t := tr.t
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep()
	return tr.pending != nil && !tr.pending.ready || t.size[t.roots[tr.root]] > 0
}
