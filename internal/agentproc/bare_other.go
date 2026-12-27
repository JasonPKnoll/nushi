//go:build !windows

package agentproc

// bareKept are what Bare keeps of the environment: PATH alone.
var bareKept = []string{"PATH"}

// sameVar says whether two variables' names are one: the same bytes.
func sameVar(a, b string) bool { return a == b }

// homeVars are the variables naming home besides HOME: none.
func homeVars(string) []string { return nil }
