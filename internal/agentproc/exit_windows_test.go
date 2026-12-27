package agentproc

import "testing"

// A Windows exit code with its top bit set reads in hex, as Windows'
// crash reports write it, not as a uint32's decimal.
func TestExitCodeOnWindows(t *testing.T) {
	for code, want := range map[uint32]string{0: "0", 1: "1", 0xFFFFFFFF: "0xFFFFFFFF", 0xC0000005: "0xC0000005"} {
		if got := exitCode(int(code)); got != want { // as ExitCode gives it: on a 32-bit build, negative
			t.Errorf("exitCode(%d) = %q, want %q", code, got, want)
		}
	}
}
