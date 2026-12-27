package agentproc

import "strings"

// bareKept are what Bare keeps of the environment on Windows: PATH, and
// where Windows' own folders and programs are, which programs read
// (PATHEXT finds npm's .cmd shims). SystemRoot, without which Winsock and
// the system's crypto fail to load, os/exec adds itself.
var bareKept = []string{"PATH", "PATHEXT", "SYSTEMDRIVE", "WINDIR", "COMSPEC"}

// sameVar says whether two variables' names are one: Windows ignores case
// (Path is PATH).
func sameVar(a, b string) bool { return strings.EqualFold(a, b) }

// homeVars are the variables naming home as the user's folder: Windows'
// programs read USERPROFILE, not HOME.
func homeVars(home string) []string { return []string{"USERPROFILE=" + home} }
