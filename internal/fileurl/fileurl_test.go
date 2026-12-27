package fileurl

import (
	"runtime"
	"testing"
)

// paths are paths and their URLs, as the system spells them.
func paths() map[string]string {
	if runtime.GOOS == "windows" {
		return map[string]string{
			`C:\work\a b.go`:         "file:///C:/work/a%20b.go",
			`\\localhost\share\a.go`: "file://localhost/share/a.go",
			`D:\`:                    "file:///D:/",
			`\\srv\share\a b.go`:     "file://srv/share/a%20b.go",
			`C:\work\#1\notes.txt`:   "file:///C:/work/%231/notes.txt",
		}
	}
	return map[string]string{
		"/work/a b.go": "file:///work/a%20b.go",
		"/work/100%":   "file:///work/100%25",
	}
}

// A path is its URL with slashes, its spaces escaped: on Windows a
// drive's path after a slash, and a share's server as the host.
func TestOf(t *testing.T) {
	for path, want := range paths() {
		if got := Of(path); got != want {
			t.Errorf("Of(%q) = %q, want %q", path, got, want)
		}
	}
}

// A URL Of wrote reads back as its path; what isn't a file: URL, or
// names no path, reads as none.
func TestPath(t *testing.T) {
	for want, uri := range paths() {
		if got, ok := Path(uri); !ok || got != want {
			t.Errorf("Path(%q) = %q, %v, want %q", uri, got, ok, want)
		}
	}
	for _, uri := range []string{"https://example.test/a.go", "a.go", "file://", "file:///%zz"} {
		if got, ok := Path(uri); ok {
			t.Errorf("Path(%q) = %q", uri, got)
		}
	}
	if runtime.GOOS == "windows" {
		for _, host := range []string{"localhost", "LOCALHOST"} {
			if got, ok := Path("file://" + host + "/C:/work/a.go"); !ok || got != `C:\work\a.go` {
				t.Errorf("%s: %q, %v", host, got, ok)
			}
		}
	}
}
