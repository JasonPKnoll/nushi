package folderfiles

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/afrase/nushi/internal/testcheck"
)

// makeSparse marks path sparse, so a Truncate past its end takes no disk:
// NTFS gives an extended file its whole size otherwise.
func makeSparse(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	testcheck.NoErr(t, err)
	var n uint32
	testcheck.NoErr(t, windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil))
	testcheck.NoErr(t, f.Close())
}
