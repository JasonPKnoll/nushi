//go:build !windows

package folderfiles

import "testing"

// makeSparse does nothing: a Truncate past a file's end is sparse already.
func makeSparse(*testing.T, string) {}
