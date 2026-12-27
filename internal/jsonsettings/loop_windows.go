package jsonsettings

import (
	"errors"

	"golang.org/x/sys/windows"
)

// systemLoop says err is Windows's word for a loop of links: a name it
// can't resolve (ERROR_CANT_RESOLVE_FILENAME), which an open of a link
// to itself, or through linked folders that lead to each other, fails
// with, where Unix says ELOOP.
func systemLoop(err error) bool { return errors.Is(err, windows.ERROR_CANT_RESOLVE_FILENAME) }
