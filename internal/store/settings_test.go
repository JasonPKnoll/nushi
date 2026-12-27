package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func TestTranscriptSettings(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if !s.KeepTranscripts() || s.TranscriptDays() != 0 {
		t.Fatalf("by default: keep %v, days %d", s.KeepTranscripts(), s.TranscriptDays())
	}
	testcheck.NoErr(t, s.SetKeepTranscripts(false))
	testcheck.NoErr(t, s.SetTranscriptDays(90))
	s = New(dir)
	if s.KeepTranscripts() || s.TranscriptDays() != 90 || s.SleepAfter() != 30*time.Minute {
		t.Errorf("kept: keep %v, days %d, sleep %v", s.KeepTranscripts(), s.TranscriptDays(), s.SleepAfter())
	}
}

// A settings.json from when Claude's and then Codex's Go agent was a
// setting, v0.67.0's last among them (every write of its set goAgents'
// codex on), reads as before, the old keys ignored (claudeGoAgent,
// codexGoAgent, goAgents; ADR 0066, 0142): reading leaves the file as it
// was, and once a change is written the old keys are gone and the rest
// kept. A file written new has none of them.
func TestTheOldGoAgentSettingsAreIgnored(t *testing.T) {
	for name, old := range map[string]string{
		"v0.52.0": `{"sleepAfterMinutes":5,"claudeGoAgent":true,"goAgents":{"codex":false},"codexGoAgent":true,"checkUpdates":false}`,
		"v0.67.0": `{"sleepAfterMinutes":5,"debugLog":true,"keepTranscripts":false,"checkUpdates":false,"goAgents":{"codex":true}}`,
		"new":     "",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.json")
			if old != "" {
				testcheck.Write(t, path, old)
			}
			s := New(dir)
			if old != "" && (s.SleepAfter() != 5*time.Minute || s.CheckUpdates()) {
				t.Fatalf("read: sleep %v, updates %v", s.SleepAfter(), s.CheckUpdates())
			}
			if name == "v0.67.0" && (!s.DebugLog() || s.KeepTranscripts()) {
				t.Fatalf("read: debug %v, keep %v", s.DebugLog(), s.KeepTranscripts())
			}
			if b, _ := os.ReadFile(path); string(b) != old {
				t.Fatalf("reading wrote the file: %s", b)
			}
			testcheck.NoErr(t, s.SetTranscriptDays(7))
			b, err := os.ReadFile(path)
			testcheck.NoErr(t, err)
			var written map[string]any
			testcheck.NoErr(t, json.Unmarshal(b, &written))
			if written["claudeGoAgent"] != nil || written["codexGoAgent"] != nil || written["goAgents"] != nil ||
				written["transcriptDays"] != 7.0 || old != "" && written["sleepAfterMinutes"] != 5.0 {
				t.Errorf("written: %s", b)
			}
		})
	}
}

// The settings are read once and kept: a change is kept once it's
// written, and one that couldn't be written isn't.
func TestSettingsKept(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	testcheck.NoErr(t, s.SetDebugLog(true))
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{}`), 0o600))
	if !s.DebugLog() {
		t.Error("read settings.json again")
	}
	if os.Geteuid() == 0 || !testcheck.ModeBits {
		t.Skip("root writes in a folder whatever its mode, and Windows whatever its read-only attribute")
	}
	testcheck.NoErr(t, os.Chmod(dir, 0o500)) // its new file can't be made
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := s.SetDebugLog(false); err == nil {
		t.Fatal("wrote in a folder it can't")
	}
	if !s.DebugLog() {
		t.Error("kept a change it couldn't write")
	}
}

// A settings.json or agents.json that can't be read at all (not a parse
// error: here a folder in its place) refuses a change, naming the file,
// and is left as it was.
func TestAFileThatCantBeReadIsntWritten(t *testing.T) {
	dir := t.TempDir()
	testcheck.NoErr(t, os.Mkdir(filepath.Join(dir, "settings.json"), 0o700))
	testcheck.NoErr(t, os.Mkdir(filepath.Join(dir, "agents.json"), 0o700))
	s := New(dir)
	if err := s.SetDebugLog(true); err == nil || !strings.Contains(err.Error(), "settings.json") {
		t.Errorf("settings.json: %v", err)
	}
	if err := s.SetMode("claude", "plan"); err == nil || !strings.Contains(err.Error(), "agents.json") {
		t.Errorf("agents.json: %v", err)
	}
	if aside, _ := filepath.Glob(filepath.Join(dir, "*.unreadable-*")); len(aside) != 0 {
		t.Errorf("set aside: %v", aside)
	}
}

// A settings.json that can't be read for a while (here its mode) reads as
// the defaults and refuses a change, but isn't kept so: once it reads, its
// values are seen with no restart.
func TestSettingsThatCantBeReadArentKept(t *testing.T) {
	if os.Geteuid() == 0 || !testcheck.ModeBits {
		t.Skip("root reads a file whatever its mode, and Windows whatever its read-only attribute")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	testcheck.Write(t, path, `{"debugLog": true, "transcriptDays": 9}`)
	testcheck.NoErr(t, os.Chmod(path, 0))
	s := New(dir)
	if s.DebugLog() || s.TranscriptDays() != 0 {
		t.Errorf("unreadable: debug %v, days %d", s.DebugLog(), s.TranscriptDays())
	}
	if err := s.SetTranscriptDays(3); err == nil || !strings.Contains(err.Error(), "settings.json") {
		t.Errorf("a change over a file it can't read: %v", err)
	}
	testcheck.NoErr(t, os.Chmod(path, 0o600))
	if !s.DebugLog() || s.TranscriptDays() != 9 {
		t.Errorf("readable again: debug %v, days %d", s.DebugLog(), s.TranscriptDays())
	}
}

// ChangeSettings writes every field it's given at once and leaves the
// rest.
func TestChangeSettingsInOneWrite(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	testcheck.NoErr(t, s.SetTranscriptDays(4))
	sleep, debug, keep := 5*time.Minute, true, false
	testcheck.NoErr(t, s.ChangeSettings(model.SettingsChange{SleepAfter: &sleep, DebugLog: &debug, KeepTranscripts: &keep}))
	s = New(dir)
	if s.SleepAfter() != sleep || !s.DebugLog() || s.KeepTranscripts() || s.TranscriptDays() != 4 || !s.CheckUpdates() {
		t.Errorf("sleep %v, debug %v, keep %v, days %d, updates %v", s.SleepAfter(), s.DebugLog(), s.KeepTranscripts(), s.TranscriptDays(), s.CheckUpdates())
	}
}
