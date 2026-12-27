package servers

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// trustAs is the trust card's check: what it finds in any folder.
type trustAs struct {
	runs []model.FolderRun
	err  error
}

func (t trustAs) Check(string, string) ([]model.FolderRun, string, error) { return t.runs, "", t.err }

var (
	trustedFolder   = trustAs{}
	untrustedFolder = trustAs{runs: []model.FolderRun{{What: "A hook", Command: "make hooks"}}}
)

// shows notes the pages the servers asked the Mac to show.
type shows struct {
	mu   sync.Mutex
	urls []string
}

func (s *shows) publish(e model.Event) {
	if e.ShowURL != "" {
		s.mu.Lock()
		s.urls = append(s.urls, e.ShowURL)
		s.mu.Unlock()
	}
}

// restarted keeps s's running servers as the restart's stop does, stops
// them, and returns the next daemon's service on the same chats, with its
// kept servers brought back (synchronously, where Keep goes on in the
// background) with trust.
func restarted(t *testing.T, s *Service, trust Trust) *Service {
	t.Helper()
	path := filepath.Join(t.TempDir(), "servers-kept.json")
	s.Keep(t.Context(), path, trustedFolder)
	s.KeepRunning()
	s.CloseAll()
	next := New(s.Options)
	next.ReadyWithin = s.ReadyWithin
	t.Cleanup(next.CloseAll)
	next.mu.Lock()
	next.kept = &kept{path: path, trust: trust}
	next.mu.Unlock()
	next.bringBack(t.Context(), readKept(path, time.Now()))
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the kept file stays after it was read: %v", err)
	}
	return next
}

// After the restart the servers run again, each on its port, a worker on
// none; no tab opens, though the agent's start had opened one.
func TestServersComeBackAfterARestart(t *testing.T) {
	p := freePort(t)
	s, _, _ := setup(t, entry("web", p), `{"name": "worker", "runtimeExecutable": "$SERVER", "runtimeArgs": ["-never"], "nushi": {"noPort": true}}`)
	var shown shows
	s.Publish = shown.publish
	_, err := s.Start(t.Context(), "c", Pick{Name: "web", Agent: true})
	testcheck.NoErr(t, err)
	_, err = s.Start(t.Context(), "c", Pick{Name: "worker"})
	testcheck.NoErr(t, err)
	row(t, s, "web", Running)
	row(t, s, "worker", Running)
	testcheck.Wait(t, "the agent's start to show its page", func() bool {
		shown.mu.Lock()
		defer shown.mu.Unlock()
		return len(shown.urls) == 1
	})

	next := restarted(t, s, trustedFolder)
	if r := row(t, next, "web", Running); r.Port != p {
		t.Errorf("web came back on port %d, want %d", r.Port, p)
	}
	if r := row(t, next, "worker", Running); r.Port != 0 || r.URL != "" {
		t.Errorf("the worker came back with a port: %+v", r)
	}
	shown.mu.Lock()
	defer shown.mu.Unlock()
	if len(shown.urls) != 1 {
		t.Errorf("the restart opened a tab: %v", shown.urls)
	}
}

// An entry the launch file changed while the daemon restarted isn't
// started, and its row says why; the others come back.
func TestAChangedEntryIsntStartedAgain(t *testing.T) {
	p, q := freePort(t), freePort(t)
	s, _, folder := setup(t, entry("web", p), entry("docs", q))
	for _, name := range []string{"web", "docs"} {
		_, err := s.Start(t.Context(), "c", Pick{Name: name})
		testcheck.NoErr(t, err)
		row(t, s, name, Running)
	}
	path := filepath.Join(t.TempDir(), "servers-kept.json")
	s.Keep(t.Context(), path, trustedFolder)
	s.KeepRunning()
	s.CloseAll()
	file := `{"configurations": [` + entry("web", p, "-delay", "1ms") + `,` + entry("docs", q) + `]}`
	testcheck.Write(t, filepath.Join(folder, ".agents", "launch.json"), strings.ReplaceAll(file, "$SERVER", inJSON(fakeServer)))

	next := New(s.Options)
	t.Cleanup(next.CloseAll)
	next.mu.Lock()
	next.kept = &kept{path: path, trust: trustedFolder}
	next.mu.Unlock()
	next.bringBack(t.Context(), readKept(path, time.Now()))
	if r := row(t, next, "web", Failed); r.Error != notBackChanged || r.ServerID != "" {
		t.Errorf("web's row: %+v", r)
	}
	row(t, next, "docs", Running)
}

// A folder whose trust card would show now (or whose check fails) starts
// nothing, each row saying why.
func TestAnUntrustedFolderStartsNothing(t *testing.T) {
	for name, trust := range map[string]Trust{
		"untrusted":   untrustedFolder,
		"check fails": trustAs{err: errors.New("unreadable settings")},
		"no check":    nil,
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := setup(t, entry("web", freePort(t)))
			_, err := s.Start(t.Context(), "c", Pick{Name: "web"})
			testcheck.NoErr(t, err)
			row(t, s, "web", Running)
			next := restarted(t, s, trust)
			if r := row(t, next, "web", Failed); r.Error != notBackUntrusted || busy(next) {
				t.Errorf("web's row: %+v", r)
			}
		})
	}
}

// A folder no chat has any more starts nothing: its servers would stop
// at once. Another chat in the folder starts them in place of the one
// that started them.
func TestServersComeBackOnlyWhereAChatIs(t *testing.T) {
	s, chats, folder := setup(t, entry("web", freePort(t)))
	_, err := s.Start(t.Context(), "c", Pick{Name: "web"})
	testcheck.NoErr(t, err)
	row(t, s, "web", Running)
	chats.mu.Lock()
	delete(chats.chats, "c")
	chats.mu.Unlock()
	chats.set(model.ChatRecord{ID: "e", Folder: folder, Archived: true})
	next := restarted(t, s, trustedFolder)
	if busy(next) {
		t.Fatal("a server came back in a folder with no chat")
	}

	s, chats, folder = setup(t, entry("web", freePort(t)))
	_, err = s.Start(t.Context(), "c", Pick{Name: "web"})
	testcheck.NoErr(t, err)
	row(t, s, "web", Running)
	chats.mu.Lock()
	delete(chats.chats, "c")
	chats.mu.Unlock()
	chats.set(model.ChatRecord{ID: "d", Folder: folder})
	next = restarted(t, s, trustedFolder)
	if !busy(next) {
		t.Fatal("the server didn't come back for the folder's other chat")
	}
	next.mu.Lock()
	from := next.alive[0].chatID
	next.mu.Unlock()
	if from != "d" {
		t.Errorf("started from chat %q, want d", from)
	}
}

// The kept file counts only right after the restart's stop: one written
// longer ago (the app didn't start the new daemon then), from a clock
// gone back, or that doesn't parse starts nothing, and goes; a crash
// leaves none. Nothing running keeps no file.
func TestTheKeptFileCountsOnlyRightAfterTheRestart(t *testing.T) {
	s, _, folder := setup(t, entry("web", freePort(t)))
	path := filepath.Join(t.TempDir(), "servers-kept.json")
	s.Keep(t.Context(), path, trustedFolder)
	s.KeepRunning()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file kept with nothing running: %v", err)
	}
	if got := readKept(path, time.Now()); got != nil {
		t.Errorf("no file read as %v", got)
	}
	at := time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)
	kept := `{"at": "` + at.Format(time.RFC3339) + `", "servers": [{"folder": ` + testcheck.JSON(t, folder) + `, "chat": "c", "name": "web", "hash": "x"}]}`
	for name, c := range map[string]struct {
		text string
		now  time.Time
		n    int
	}{
		"fresh":      {kept, at.Add(30 * time.Second), 1},
		"too old":    {kept, at.Add(keptFor + time.Second), 0},
		"in future":  {kept, at.Add(-keptFor - time.Second), 0},
		"not JSON":   {"{", at, 0},
		"not a list": {`{"at": "` + at.Format(time.RFC3339) + `", "servers": 3}`, at, 0},
	} {
		testcheck.Write(t, path, c.text)
		if got := readKept(path, c.now); len(got) != c.n {
			t.Errorf("%s: read %d servers, want %d", name, len(got), c.n)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the file stays: %v", name, err)
		}
	}
}
