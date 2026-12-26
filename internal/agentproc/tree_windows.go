package agentproc

import (
	"os"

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

// tree is an agent's process and all below it.
type tree = procgroup.Tree

// treeOf is the tree of the agent's process p, while Wait hasn't let go of
// it: its pid names it alone only while its handle is held.
func treeOf(p *os.Process) tree { return procgroup.TreeOf(p) }
