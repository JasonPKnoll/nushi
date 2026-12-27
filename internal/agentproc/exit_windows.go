package agentproc

import (
	"fmt"
	"os"
	"strconv"
)

// killedBy is never a signal: a Windows process ends with an exit code
// alone, a killed one's too.
func killedBy(*os.ProcessState) (string, bool) { return "", false }

// exitCode is an exit code as Windows' crash reports write it: a status
// with its top bit set (a crash's 0xC0000005, a process's exit(-1)) in
// hex, an NTSTATUS's form, where Go's uint32 of it would read 4294967295
// (and a 32-bit int -1; cmd's %ERRORLEVEL% is that signed int too); any
// other in decimal.
func exitCode(code int) string {
	if c := uint32(code); c >= 0x80000000 { //nolint:gosec // a Windows exit code is 32-bit
		return fmt.Sprintf("0x%08X", c)
	}
	return strconv.Itoa(code)
}
