//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// ownSession starts cmd in a session of its own, out of the terminal's.
func ownSession(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
