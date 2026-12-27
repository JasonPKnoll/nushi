// Package fileurl spells a path as a file: URL and reads one back, as
// RFC 8089 and Node's url module have them: on Windows a drive's path
// goes after a slash, with forward slashes (file:///C:/work/a.go), and a
// share's server is the URL's host (file://srv/share/a.go).
package fileurl

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// Of is the file: URL of the absolute path, its spaces and the like
// escaped.
func Of(path string) string {
	p, host := filepath.ToSlash(path), ""
	if runtime.GOOS == "windows" {
		if share, ok := strings.CutPrefix(p, "//"); ok { // \\srv\share\a.go
			host, p, _ = strings.Cut(share, "/")
		}
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Host: host, Path: p}).String()
}

// Path is the path a file: URL names, as the system spells it, which
// Of turns back into the URL: on Windows the slash before a drive goes
// and the slashes are backslashes (file:///C:/work/a.go is C:\work\a.go),
// and a host is a share's server (file://srv/share/a.go is
// \\srv\share\a.go), including a share on localhost. Elsewhere a
// host is left out, as it always was. false: no file: URL, or one of no
// path.
func Path(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || u.Path == "" {
		return "", false
	}
	if runtime.GOOS != "windows" {
		return u.Path, true
	}
	p := u.Path
	switch {
	case (u.Host == "" || strings.EqualFold(u.Host, "localhost")) &&
		len(p) > 2 && p[0] == '/' && p[2] == ':':
		p = p[1:]
	case u.Host != "":
		p = "//" + u.Host + p
	}
	return filepath.FromSlash(p), true
}
