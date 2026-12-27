package agentproc

import (
	"time"

	"github.com/afrase/nushi/internal/procgroup"
)

// Windows has no SIGTERM to send an agent stopped by signal (StopBySignal),
// so its Stop closes its input, which opencode exits on at once, leaving
// the commands it runs (docs/facts/opencode.md). acp-go's job ends those
// as it exits, but only begins to: they were seen still running a moment
// after Stop returned (a folder they hold can't be removed then), and one
// started before the agent joined that job (a moment after its start) is
// missed. So Stop, and Close, end the agent's tree as the daemon's
// tracker keeps it (procgroup.Tree, ADR 0133), into which the agent
// starts, and wait for it to be gone.

// track starts the daemon's tracker, before an agent starts, so that the
// agent and all it starts are tracked.
func track() { procgroup.Track() }

// tree keeps the agent's group even if acp-go waits for the agent before
// Stop or Close. If Wait won the race even with StopBySignal, it records
// the same creation time in ProcessState, safe to read once Done closes.
type tree struct {
	below  procgroup.Tree
	waited *Agent
}

func treeOf(a *Agent) tree {
	if !procgroup.Track() {
		return tree{}
	}
	below := procgroup.TreeOf(a.cmd.Process)
	if below == (procgroup.Tree{}) {
		return tree{waited: a}
	}
	return tree{below: below}
}

func (tr tree) End(wait time.Duration) bool {
	if a := tr.waited; a != nil {
		end := time.Now().Add(wait)
		select {
		case <-a.Done():
			return procgroup.TreeAfterWait(a.cmd.ProcessState).End(time.Until(end))
		case <-time.After(wait):
			return false
		}
	}
	return tr.below.End(wait)
}
