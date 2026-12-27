//go:build unix

package agentproc

import (
	"os"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// exitCode is an exit code as the shell writes it.
func exitCode(code int) string { return strconv.Itoa(code) }

// killedBy is the signal that ended ps's process, by name ("SIGKILL"),
// if one did.
func killedBy(ps *os.ProcessState) (string, bool) {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return unix.SignalName(ws.Signal()), true
	}
	return "", false
}
