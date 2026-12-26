package store

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// The sessions are read once, then kept as they're saved and deleted: a
// file changed behind the store isn't read again, and a save that
// couldn't be written isn't kept.
func TestSessionsKept(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	titles := func() []string {
		t.Helper()
		got, err := s.Sessions()
		testcheck.NoErr(t, err)
		var out []string
		for _, sess := range got {
			out = append(out, sess.ID+":"+sess.Title)
		}
		return out
	}
	testcheck.NoErr(t, s.SaveSession(model.ChatRecord{ID: "b", Title: "B"})) // before the first read
	if got := titles(); !slices.Equal(got, []string{"b:B"}) {
		t.Fatalf("read: %q", got)
	}
	testcheck.NoErr(t, s.SaveSession(model.ChatRecord{ID: "a", Title: "A"}))
	testcheck.NoErr(t, s.SaveSession(model.ChatRecord{ID: "b", Title: "B2"}))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "sessions", "c.json"), []byte(`{"ID":"c"}`), 0o600))
	if got := titles(); !slices.Equal(got, []string{"a:A", "b:B2"}) {
		t.Errorf("saved: %q", got)
	}
	testcheck.NoErr(t, s.DeleteSession("a"))
	if err := s.DeleteSession("a"); err == nil {
		t.Error("deleted a session that was gone")
	}
	if testcheck.ModeBits { // Windows writes in a folder whatever its read-only attribute
		testcheck.NoErr(t, os.Chmod(filepath.Join(dir, "sessions"), 0o500)) // its new file can't be made
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "sessions"), 0o700) })
		if err := s.SaveSession(model.ChatRecord{ID: "b", Title: "B3"}); err == nil {
			t.Fatal("wrote in a folder it can't")
		}
		if got := titles(); !slices.Equal(got, []string{"b:B2"}) {
			t.Errorf("deleted, then a failed save: %q", got)
		}
		testcheck.NoErr(t, os.Chmod(filepath.Join(dir, "sessions"), 0o700))
	}
	if got, err := New(dir).Sessions(); err != nil || len(got) != 2 { // b and c, from the files
		t.Errorf("a new store: %+v, %v", got, err)
	}
}

// A file's HasMessages is the session's, read in the one decode; one
// without it is worked out (TestOldAndBrokenSessionFiles).
func TestSessionsHasMessages(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"said.json":   `{"ID":"said","HasMessages":true}`,
		"titled.json": `{"ID":"titled","Title":"T","HasMessages":false}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, "sessions", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Sessions()
	if err != nil || len(got) != 2 || !got[0].HasMessages || got[1].HasMessages {
		t.Errorf("sessions = %+v, %v", got, err)
	}
}

func TestOldAndBrokenSessionFiles(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if err := s.SaveSession(model.ChatRecord{ID: "new", SessionID: "x"}); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"titled.json":     `{"ID":"titled","SessionID":"t","Title":"Fix it"}`, // before the flag
		"empty.json":      `{"ID":"empty","SessionID":"e"}`,
		"broken.json":     `{"ID":`,
		"unreadable.json": ``,
		".nushi-123":      `{"ID":"orphan"}`, // a write's temporary file, left by a crash
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, "sessions", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	testcheck.NoErr(t, os.Chmod(filepath.Join(dir, "sessions", "unreadable.json"), 0))
	got, err := s.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, sess := range got {
		has[sess.ID] = sess.HasMessages
	}
	if want := map[string]bool{"new": false, "titled": true, "empty": false}; !reflect.DeepEqual(has, want) {
		t.Errorf("has messages = %v, want %v", has, want)
	}
}

// Pins of the user's messages, kept while they could be pinned, go as the
// record loads: only the agent's messages are pinned (ADR 0085).
func TestUserMessagePinsDroppedOnLoad(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	testcheck.NoErr(t, s.SaveSession(model.ChatRecord{ID: "c", SessionID: "c"}))
	body := `{"ID":"c","SessionID":"c","Pins":[{"Item":"u1","Kind":1,"Start":"x","Runes":3},{"Item":"m1","Kind":2,"Start":"y","Runes":4,"Title":"The plan"}]}`
	testcheck.Write(t, filepath.Join(dir, "sessions", "c.json"), body)
	only := `{"ID":"u","SessionID":"u","Pins":[{"Item":"u1","Kind":1,"Start":"x","Runes":3}]}`
	testcheck.Write(t, filepath.Join(dir, "sessions", "u.json"), only)
	got, err := New(dir).Sessions()
	testcheck.NoErr(t, err)
	pins := map[string][]model.MessagePin{}
	for _, sess := range got {
		pins[sess.ID] = sess.Pins
	}
	want := map[string][]model.MessagePin{
		"c": {{Item: "m1", Kind: model.AgentMessage, Start: "y", Runes: 4, Title: "The plan"}},
		"u": nil,
	}
	if !reflect.DeepEqual(pins, want) {
		t.Errorf("pins %+v, want %+v", pins, want)
	}
}

// A record whose only fault is a field of another shape (a newer build's,
// read going back: ADR 0108) lists with its other fields. One that
// doesn't parse, or can't be read at all, is left as it is and its chat's
// id is Unreadable, so nothing forgets what's kept for it, until a save
// or a delete of that id.
func TestUnreadableSessionFiles(t *testing.T) {
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions")
	files := map[string]string{
		"shape.json":                      `{"ID":"shape","SessionID":"s","Title":"Kept","Mode":["new"]}`,
		"broken.json":                     `{"ID":`,
		url.PathEscape("a/b c") + ".json": `nope`,
		"locked.json":                     `{"ID":"locked"}`,
	}
	for name, body := range files {
		testcheck.Write(t, filepath.Join(sessions, name), body)
	}
	locks := os.Geteuid() != 0 && testcheck.ModeBits // root reads a file whatever its mode, Windows whatever its read-only attribute
	if locks {
		testcheck.NoErr(t, os.Chmod(filepath.Join(sessions, "locked.json"), 0))
	}
	s := New(dir)
	got, err := s.Sessions()
	testcheck.NoErr(t, err)
	want, read := []string{"a/b c", "broken", "locked"}, 1
	if !locks {
		want, read = []string{"a/b c", "broken"}, 2 // locked.json read too
	}
	if i := slices.IndexFunc(got, func(r model.ChatRecord) bool { return r.ID == "shape" }); len(got) != read || i < 0 ||
		got[i].Title != "Kept" || got[i].SessionID != "s" {
		t.Errorf("sessions: %+v", got)
	}
	if u := s.Unreadable(); !slices.Equal(u, want) {
		t.Errorf("unreadable %q, want %q", u, want)
	}
	if u := New(dir).Unreadable(); !slices.Equal(u, want) { // asked first, it reads them
		t.Errorf("a new store's unreadable %q", u)
	}
	for name, body := range files {
		if b, err := os.ReadFile(filepath.Join(sessions, name)); err == nil && string(b) != body {
			t.Errorf("%s changed: %q", name, b)
		}
	}
	if aside, _ := filepath.Glob(filepath.Join(sessions, "*.unreadable-*")); len(aside) != 0 {
		t.Errorf("set aside: %v", aside)
	}
	testcheck.NoErr(t, s.DeleteSession("broken"))
	if u := s.Unreadable(); slices.Contains(u, "broken") {
		t.Errorf("deleted, still unreadable: %q", u)
	}
}
