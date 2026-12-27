package opencodetrust

import (
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// Keep Git and OpenCode's own config in a fake home. Each test also
// bounds the walk above its project, which goes past the home folder.
func TestMain(m *testing.M) { testcheck.RunInTempHome(m) }
