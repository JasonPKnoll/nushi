//go:build !windows

package main

import (
	"fmt"
	"os"
)

// stopForSetupCommand is -stop-for-setup, which only Windows's installer
// runs: elsewhere it's a wrong argument.
func stopForSetupCommand([]string) int {
	fmt.Fprintln(os.Stderr, "nushid: -stop-for-setup is for Windows's installer")
	return 2
}
