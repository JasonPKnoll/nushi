package freehandmcp

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/filelock"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// freehandWrote is a config.json exactly as Freehand writes it
// (json.dumps, indent 1, a final line break), with keys Nushi doesn't
// model on a server; the token is made up, joined so no scanner takes it
// whole.
var freehandWrote = `{
 "model": "gpt-9",
 "projects": {
  "/work/app": "trusted"
 },
 "mcp_servers": {
  "fs": {
   "command": "fs-mcp",
   "args": [
    "--root",
    "/srv"
   ],
   "env": {
    "FS_TOKEN": "` + "tok_" + "fs0123456789" + `"
   }
  },
  "notes": {
   "command": "notes-mcp",
   "args": [],
   "persistent": true,
   "cwd": "/work/notes"
  }
 },
 "theme": "dark"
}
`

// contents is the file at path, or the test fails.
func contents(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	testcheck.NoErr(t, err)
	return string(b)
}

// An added server goes last in mcp_servers, in Freehand's own format and
// key order, every other byte of the file as it was: what Freehand
// itself would write for it.
func TestAddKeepsEveryOtherKeyAndServer(t *testing.T) {
	path := home(t, freehandWrote)
	testcheck.NoErr(t, Freehand{}.Add(t.Context(), testcheck.Abs("/work/app"), "user", "web",
		`{"type":"http","headers":{"X-Team":"core"},"url":"https://web.example.com/mcp"}`))
	testcheck.NoErr(t, Freehand{}.Add(t.Context(), testcheck.Abs("/work/app"), "user", "db.v2",
		`{"env":{"DB":"x"},"command":"db-mcp","persistent":true,"cwd":"/srv/db"}`))
	want := strings.Replace(freehandWrote, `   "cwd": "/work/notes"
  }
 },`, `   "cwd": "/work/notes"
  },
  "web": {
   "url": "https://web.example.com/mcp",
   "headers": {
    "X-Team": "core"
   }
  },
  "db.v2": {
   "command": "db-mcp",
   "args": [],
   "env": {
    "DB": "x"
   },
   "persistent": true,
   "cwd": "/srv/db"
  }
 },`, 1)
	if got := contents(t, path); got != want {
		t.Errorf("wrote\n%s\nwant\n%s", got, want)
	}
}

// An edit through the service changes only what the form changed: a key
// Nushi doesn't show (cwd, persistent) comes back with the form's config
// and stays as written, a value typed again replaces the masked one,
// and a key the form took out goes.
func TestAnEditKeepsWhatTheFormDidntChange(t *testing.T) {
	path := home(t, freehandWrote)
	svc := mcp.New("freehand", Freehand{}, nil)
	list, _, err := svc.List(t.Context(), testcheck.Abs("/work/app"), false)
	testcheck.NoErr(t, err)
	var notes, fs string
	for _, s := range list {
		switch s.Name {
		case "notes":
			notes = s.Config
		case "fs":
			fs = s.Config
		}
	}
	if notes != `{"command":"notes-mcp","cwd":"/work/notes","persistent":true}` {
		t.Fatalf("notes shown as %s", notes)
	}
	testcheck.NoErr(t, svc.Edit(t.Context(), testcheck.Abs("/work/app"), "user", "notes", strings.Replace(notes, `"notes-mcp"`, `"notes-mcp","args":["--v2"]`, 1)))
	if strings.Contains(fs, "0123456789") || !strings.Contains(fs, mcp.Mask) {
		t.Fatalf("fs shown as %s", fs)
	}
	testcheck.NoErr(t, svc.Edit(t.Context(), testcheck.Abs("/work/app"), "user", "fs", strings.Replace(fs, mcp.Mask, "tok_"+"new", 1)))
	want := strings.NewReplacer(`   "args": [],`, `   "args": [
    "--v2"
   ],`, "tok_"+"fs0123456789", "tok_"+"new").Replace(freehandWrote)
	if got := contents(t, path); got != want {
		t.Errorf("wrote\n%s\nwant\n%s", got, want)
	}
	testcheck.NoErr(t, svc.Edit(t.Context(), testcheck.Abs("/work/app"), "user", "notes", `{"command":"notes-mcp","args":["--v2"]}`))
	if got := contents(t, path); strings.Contains(got, "cwd") || strings.Contains(got, "persistent") {
		t.Errorf("kept what the form took out:\n%s", got)
	}
}

// A change waits while Freehand holds its lock, reads the file again
// once it has it, and keeps what Freehand wrote meanwhile.
func TestWritesUnderFreehandsLock(t *testing.T) {
	path := home(t, freehandWrote)
	unlock, err := filelock.Lock(filepath.Join(filepath.Dir(path), "config.lock"), 0)
	testcheck.NoErr(t, err)
	trying := make(chan struct{})
	defer func(l func(string, time.Duration) (func(), error)) { lock = l }(lock)
	lock = func(p string, _ time.Duration) (func(), error) {
		close(trying)
		return filelock.Lock(p, 30*time.Second)
	}
	done := make(chan error, 1)
	go func() {
		done <- Freehand{}.Add(context.Background(), "/f", "user", "late", `{"url":"https://late.example.com"}`)
	}()
	<-trying
	// Freehand's own write under its lock: what it read before, and a
	// server of its own. Had Nushi written already, this loses its server.
	meanwhile := strings.Replace(freehandWrote, `  "fs": {`, `  "early": {
   "url": "https://early.example.com"
  },
  "fs": {`, 1)
	testcheck.Write(t, path, meanwhile)
	unlock()
	testcheck.NoErr(t, <-done)
	got := contents(t, path)
	if !strings.Contains(got, `"early"`) || !strings.Contains(got, `"late"`) {
		t.Errorf("lost a server:\n%s", got)
	}
}

// A lock held past the wait fails the change, naming the lock, and
// nothing is written.
func TestAHeldLockWritesNothing(t *testing.T) {
	path := home(t, freehandWrote)
	unlock, err := filelock.Lock(filepath.Join(filepath.Dir(path), "config.lock"), 0)
	testcheck.NoErr(t, err)
	defer unlock()
	defer func(d time.Duration) { lockWait = d }(lockWait)
	lockWait = 0
	err = Freehand{}.Remove(t.Context(), "/", "user", "fs")
	if err == nil || !strings.Contains(err.Error(), "config.lock is held") {
		t.Errorf("err %v", err)
	}
	if contents(t, path) != freehandWrote {
		t.Error("written without the lock")
	}
}

// A file that isn't JSON, or whose mcp_servers isn't an object, is
// refused, naming the file, and never written.
func TestABrokenFileIsRefusedUnwritten(t *testing.T) {
	for _, broken := range []string{`{"mcp_servers": {`, `{"mcp_servers": ["fs"]}`, `["fs"]`} {
		path := home(t, broken)
		for what, err := range map[string]error{
			"add":    Freehand{}.Add(t.Context(), "/", "user", "x", `{"command":"x"}`),
			"remove": Freehand{}.Remove(t.Context(), "/", "user", "fs"),
		} {
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("%s %s: err %v", broken, what, err)
			}
		}
		if contents(t, path) != broken {
			t.Errorf("%s: written", broken)
		}
	}
}

// Adding a name that is there, or editing or removing one that isn't, is
// refused, and nothing is written; so is what Freehand couldn't use.
func TestRefusedChangesWriteNothing(t *testing.T) {
	path := home(t, freehandWrote)
	f := Freehand{}
	ctx := t.Context()
	for name, err := range map[string]error{
		"there":         f.Add(ctx, "/", "user", "fs", `{"command":"x"}`),
		"not there":     f.Replace(ctx, "/", "user", "x", `{"command":"x"}`),
		"remove gone":   f.Remove(ctx, "/", "user", "gone"),
		"project scope": mcp.New("freehand", f, nil).Add(ctx, "/", "project", "x", `{"command":"x"}`),
		"leading _":     f.Add(ctx, "/", "user", "_x", `{"command":"x"}`),
		"remove scope":  mcp.New("freehand", f, nil).Remove(ctx, "/", "local", "fs"),
		"sse":           f.Add(ctx, "/", "user", "x", `{"type":"sse","url":"https://x.example.com/sse"}`),
		"switch":        f.SetOn(ctx, "/", "user", "fs", false),
		"login":         f.Login(ctx, "/", "docs"),
		"logout":        f.Logout(ctx, "/", "docs"),
	} {
		if err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	if contents(t, path) != freehandWrote {
		t.Error("a refused change wrote")
	}
	if !reflect.DeepEqual(Freehand{}.Shape(), model.MCPShape{Scopes: []string{"user"}, NoSignIn: true}) || (Freehand{}).ChecksInFolder() {
		t.Error("not yours alone without sign-in, checked outside the folder")
	}
}

// Remove takes an entry Freehand skips, as its own remove does, and the
// last server leaves an empty mcp_servers, its closing brace on a line
// of its own where Freehand writes "{}" (its next write does).
func TestRemove(t *testing.T) {
	path := home(t, `{
 "mcp_servers": {
  "broken": {
   "args": [
    "x"
   ]
  }
 }
}
`)
	testcheck.NoErr(t, Freehand{}.Remove(t.Context(), "/", "user", "broken"))
	if got := contents(t, path); got != "{\n \"mcp_servers\": {\n }\n}\n" {
		t.Errorf("wrote %q", got)
	}
}

// With no Freehand home yet, an add makes it, private, and a config.json
// as Freehand writes one; Freehand's lock file is beside it.
func TestAddMakesTheFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fh")
	t.Setenv("FREEHAND_HOME", dir)
	testcheck.NoErr(t, Freehand{}.Add(t.Context(), "/", "user", "fs", `{"command":"fs-mcp"}`))
	if got := contents(t, filepath.Join(dir, "config.json")); got != "{\n \"mcp_servers\": {\n  \"fs\": {\n   \"command\": \"fs-mcp\",\n   \"args\": []\n  }\n }\n}\n" {
		t.Errorf("wrote %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.lock")); err != nil {
		t.Error(err)
	}
}

// A server named as Nushi's own tools server isn't added: Freehand refuses
// a session whose client names a server as one of the user's, so no
// Freehand chat would start.
func TestAddRefusesTheToolsServersName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fh")
	t.Setenv("FREEHAND_HOME", dir)
	err := Freehand{}.Add(t.Context(), "/", "user", "nushi", `{"command":"fs-mcp"}`)
	if err == nil || !strings.Contains(err.Error(), "pick another name") {
		t.Errorf("Add = %v, want a refusal that says to pick another name", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		t.Error("wrote config.json for a refused name")
	}
}

// A config becomes Freehand's entry: no type, no null, args for a
// command, keys in the order Freehand's add writes them, any other key
// as it came.
func TestEntryOf(t *testing.T) {
	for config, want := range map[string]string{
		`{"command":"fs-mcp"}`: `{"command":"fs-mcp","args":[]}`,
		`{"persistent":true,"env":{"A":"-x"},"args":["--","-y"],"command":"npx","type":"stdio"}`:                  `{"command":"npx","args":["--","-y"],"env":{"A":"-x"},"persistent":true}`,
		`{"cwd":"/srv","_literal":true,"command":"x","url":null}`:                                                 `{"command":"x","args":[],"_literal":true,"cwd":"/srv"}`,
		`{"type":"http","url":"https://x.example.com/mcp?a=1&b=2","headers":{"Authorization":"Bearer ${TOKEN}"}}`: `{"url":"https://x.example.com/mcp?a=1&b=2","headers":{"Authorization":"Bearer ${TOKEN}"}}`,
	} {
		got, err := entryOf(config)
		testcheck.NoErr(t, err)
		if string(got) != want {
			t.Errorf("%s:\n got %s\nwant %s", config, got, want)
		}
	}
}

// What Freehand couldn't use, or would take otherwise than meant, is
// refused.
func TestEntryOfRefuses(t *testing.T) {
	for _, config := range []string{
		`[]`,
		`null`,
		`{"type":"sse","url":"https://x.example.com/sse"}`,
		`{"type":"ws","url":"https://x.example.com"}`,
		`{"command":"x","url":"https://x.example.com"}`,
		`{"env":{"A":"b"}}`,
		`{"type":"http","command":"x"}`,
		`{"command":" "}`,
		`{"url":"file:///etc/passwd"}`,
		`{"url":"https://x.example.com","env":{"A":"b"}}`,
		`{"url":"https://x.example.com","persistent":true}`,
		`{"command":"x","headers":{"A":"b"}}`,
		`{"command":"x","args":[1]}`,
		`{"command":"x","env":{"A":1}}`,
		`{"command":"x","persistent":"yes"}`,
		`{"command":"x","env":{"A=B":"c"}}`,
		`{"command":"x","env":{"":"c"}}`,
		`{"command":"x","env":{"A":"b\u0000"}}`,
		`{"command":"x","args":["a\u0000"]}`,
		`{"url":"https://x.example.com","headers":{"A":"b\r\nX-Other: c"}}`,
		`{"url":"https://x.example.com","headers":{"A: b":"c"}}`,
	} {
		if got, err := entryOf(config); err == nil {
			t.Errorf("%s gave %s", config, got)
		}
	}
}

// A name Freehand takes and Nushi's other agents don't (a "." in it) is
// added, edited and removed through the service; one Freehand refuses
// isn't.
func TestADottedName(t *testing.T) {
	path := home(t, `{"mcp_servers": {"docs.v2": {"command": "docs-mcp"}}}`)
	svc := mcp.New("freehand", Freehand{}, nil)
	testcheck.NoErr(t, svc.Edit(t.Context(), testcheck.Abs("/work/app"), "user", "docs.v2", `{"command":"docs-mcp","args":["--v2"]}`))
	testcheck.NoErr(t, svc.Add(t.Context(), testcheck.Abs("/work/app"), "user", "wiki.v1", `{"command":"wiki-mcp"}`))
	testcheck.NoErr(t, svc.Remove(t.Context(), testcheck.Abs("/work/app"), "user", "docs.v2"))
	for _, bad := range []string{"_docs", ".docs", "-docs", "docs v2"} {
		if err := svc.Add(t.Context(), testcheck.Abs("/work/app"), "user", bad, `{"command":"x"}`); err == nil {
			t.Errorf("added %q", bad)
		}
	}
	if got := contents(t, path); got != `{"mcp_servers": {"wiki.v1": {"command":"wiki-mcp","args":[]}}}` {
		t.Errorf("wrote %s", got)
	}
}
