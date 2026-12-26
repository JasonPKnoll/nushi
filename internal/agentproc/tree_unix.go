//go:build unix

package agentproc

import (
	"os"
	"time"
)

// On Unix an agent stopped by signal ends what it runs on its SIGTERM,
// and what is left in its process group goes with the group's kill
// (acp-go), so there is no tree of its own to end (tree_windows.go).

// track does nothing on Unix.
func track() {}

// tree is nothing on Unix.
type tree struct{}

// treeOf is nothing on Unix.
func treeOf(*os.Process) tree { return tree{} }

// End ends nothing on Unix, and says nothing is left.
func (tree) End(time.Duration) bool { return true }
