package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// ownSession starts cmd in a process group of its own, Windows's nearest
// to a session out of the terminal's; the tests that use it are Unix's.
func ownSession(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}
