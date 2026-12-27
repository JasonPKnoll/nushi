//go:build unix

package jsonsettings

import (
	"errors"
	"syscall"
)

// systemLoop says err is the system's word for a loop of links: ELOOP.
func systemLoop(err error) bool { return errors.Is(err, syscall.ELOOP) }
