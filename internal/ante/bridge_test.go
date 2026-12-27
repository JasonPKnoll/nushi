package ante

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afrase/acp-go/steering"
	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/ante/antetest"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/toolcall"
)

// peer is the client's side of a bridge running on a fake Ante.
type peer struct {
	*acptest.Peer
	// killHost ends the nth host the bridge started (0 the first) as its
	// process dying would.
	killHost func(n int)
}

// start runs a bridge on store's fake Ante and initializes it.
func start(t *testing.T, store *antetest.Store) *peer {
	t.Helper()
	c, _ := startDying(t, store)
	return c
}

// startDying is start, and die ends every fake host it has started as
// their processes dying would: their output ends, their input goes
// nowhere.
func startDying(t *testing.T, store *antetest.Store) (c *peer, die func()) {
	t.Helper()
	return startOn(t, store, io.Discard)
}

// startOn is startDying, and what the bridge writes the client goes to
// wire too.
func startOn(t *testing.T, store *antetest.Store, wire io.Writer) (c *peer, die func()) {
	t.Helper()
	return startWith(t, store, wire, newFakeCatalog(storedProviders...))
}

// startWith is startOn on cat's catalog and stored credentials.
func startWith(t *testing.T, store *antetest.Store, wire io.Writer, cat *fakeCatalog) (c *peer, die func()) {
	t.Helper()
	return startLogged(t, store, wire, cat, io.Discard)
}

// startLogged is startWith with the bridge's own lines to errOut.
func startLogged(t *testing.T, store *antetest.Store, wire io.Writer, cat *fakeCatalog, errOut io.Writer) (c *peer, die func()) {
	t.Helper()
	var hostsMu sync.Mutex
	var hosts []func()
	spawn := func(string) (agentproc.Program, error) { //nolint:unparam // a Spawn, which can fail
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		go func() { store.Serve(inR, outW); _ = outW.Close() }()
		kill := func() { _, _ = inR.Close(), outW.Close() }
		hostsMu.Lock()
		hosts = append(hosts, kill)
		hostsMu.Unlock()
		return agentproc.Program{In: inW, Out: outR, Kill: kill}, nil
	}
	die = func() {
		hostsMu.Lock()
		defer hostsMu.Unlock()
		for _, kill := range hosts {
			kill()
		}
	}
	c = &peer{killHost: func(n int) {
		hostsMu.Lock()
		kill := hosts[n]
		hostsMu.Unlock()
		kill()
	}}
	c.Peer = acptest.Connect(t, func(in io.Reader, out io.Writer) {
		Serve(in, io.MultiWriter(wire, out), Config{Spawn: spawn, Home: store.Home, Version: "0.2.14", Catalog: cat.read, Stored: cat.readStored, ErrOut: errOut})
	})
	c.AnswerForms(blueAndGreen)
	init, err := c.Initialize(context.Background(), &acp.InitializeRequest{ProtocolVersion: acp.LatestProtocolVersion,
		ClientCapabilities: &acp.ClientCapabilities{Elicitation: &acp.ElicitationCapabilities{Form: &acp.ElicitationFormCapabilities{}}}})
	if err != nil || !init.AgentCapabilities.LoadSession || init.AgentCapabilities.SessionCapabilities.Fork == nil || !steering.Supported(init.Meta) || init.AgentInfo.Name != AgentName {
		t.Fatalf("initialize: %+v, %v", init, err)
	}
	return c, die
}

// blueAndGreen answers a question's form as the question card would: Blue,
// noted "and green".
func blueAndGreen(*acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	blue, green := "Blue", "and green"
	return &acp.CreateElicitationResponse{Accept: &acp.ElicitationAcceptAction{Content: map[string]acp.ElicitationContentValue{
		"q0": {String: &blue}, "q0_other": {String: &green}}}}, nil
}

// turnTimeout bounds a turn's wait: a turn that never ends fails its test
// then, not at go test's 10 minutes.
const turnTimeout = 10 * time.Second

func TestASessionThroughTheBridge(t *testing.T) {
	ctx := context.Background()
	store := &antetest.Store{Home: t.TempDir(), Waiting: make(chan string)}
	c := start(t, store)
	s, err := c.NewSession(ctx, &acp.NewSessionRequest{Cwd: "/work"})
	if err != nil {
		t.Fatal(err)
	}
	// The mode is a config option, as other agents give it, not ACP's
	// legacy modes.
	if s.Modes != nil || len(s.ConfigOptions) != 3 || s.ConfigOptions[1].Category != "thought_level" ||
		s.ConfigOptions[2].ID != "mode" || s.ConfigOptions[2].Category != "mode" || s.ConfigOptions[2].Select.CurrentValue != "strict" ||
		len(s.ConfigOptions[2].Select.Options.Ungrouped) != 3 {
		t.Errorf("modes %+v, options %+v", s.Modes, s.ConfigOptions)
	}
	sid := s.SessionID

	r := c.Turn(t, sid, "hello")
	if r.StopReason != "end_turn" || r.Usage == nil || r.Usage.TotalTokens != 12 {
		t.Errorf("result %+v", r)
	}
	c.Turn(t, sid, "please write")
	if len(c.Asked()) != 1 || !strings.Contains(strings.ReplaceAll(c.Kinds(sid), "available_commands_update ", ""), "tool_call tool_call_update") {
		t.Errorf("asked %v, updates %s", c.Asked(), c.Kinds(sid))
	}
	set, err := c.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{SessionID: sid, ConfigID: "mode",
		ValueID: &acp.SetSessionConfigOptionRequestValueID{Value: "auto"}})
	if err != nil {
		t.Fatal(err)
	}
	if o := set.ConfigOptions; len(o) != 3 || o[2].Select.CurrentValue != "auto" {
		t.Errorf("options after the mode's change: %+v", o)
	}
	testcheck.Wait(t, "the mode's config_option_update", func() bool {
		o := c.lastOptions(sid)
		return len(o) == 3 && o[2].Select.CurrentValue == "auto"
	})
	if strings.Contains(c.Kinds(sid), "current_mode_update") {
		t.Error("a legacy mode update came")
	}
	c.Turn(t, sid, "ask me")
	if len(c.Forms()) != 1 || c.Forms()[0].Form == nil || !strings.Contains(testcheck.JSON(t, c.Forms()[0].Form.RequestedSchema.Properties), `"q0_other"`) {
		t.Errorf("forms %+v", c.Forms())
	}

	wait := c.Begin(t, store.Waiting, sid, "wait")
	if ok, err := c.Steer(ctx, sid, []acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "turn left"}}}); !ok || err != nil {
		t.Errorf("steer: %v %v", ok, err)
	}
	wait()
	wait = c.Begin(t, store.Waiting, sid, "wait")
	if err := c.Cancel(context.Background(), &acp.CancelNotification{SessionID: sid}); err != nil {
		t.Error(err)
	}
	if r := wait(); r.StopReason != "cancelled" {
		t.Errorf("cancelled turn: %+v", r)
	}
	var report struct {
		Used int64 `json:"used_tokens"`
	}
	if err := c.Call(ctx, ContextMethod, map[string]any{"sessionId": sid}, &report); err != nil || report.Used != 150 {
		t.Errorf("context: %+v %v", report, err)
	}
	live := c.Texts(sid)
	want := []string{"agent:", "You said: hello", "Decision: Accept", "Reply: ", "Steered: turn left"}
	for i, w := range want[1:] {
		if i >= len(live) || !strings.Contains(live[i], w) {
			t.Fatalf("messages:\n%s\nwant %q at %d", strings.Join(live, "\n"), w, i)
		}
	}

	// A bridge started again (the daemon restarted) replays the session,
	// forks it after its first turn, and deletes the fork.
	c2 := start(t, store)
	if _, err := c2.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: sid, Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}
	replayed := c2.Texts(sid)
	if len(replayed) < 9 || !strings.HasPrefix(replayed[0], "user:op_") || !strings.HasSuffix(replayed[0], ":hello") {
		t.Fatalf("replayed:\n%s", strings.Join(replayed, "\n"))
	}
	first := strings.SplitN(replayed[1], ":", 3)[1] // the first agent message's id
	if first != strings.SplitN(replayed[0], ":", 3)[1]+".0" {
		t.Errorf("agent message id %s", first)
	}
	f, err := c2.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: sid, Cwd: "/work", Meta: harness.ForkAt(&acp.InitializeResponse{AgentInfo: &acp.Implementation{Name: AgentName}})(first)})
	if err != nil {
		t.Fatal(err)
	}
	c3 := start(t, store)
	if _, err := c3.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: f.SessionID, Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}
	if got := c3.Texts(f.SessionID); len(got) != 2 {
		t.Errorf("the fork has:\n%s\nwant the first turn", strings.Join(got, "\n"))
	}
	var list acp.ListSessionsResponse
	if err := c3.Call(ctx, "session/list", map[string]any{"cwd": "/work"}, &list); err != nil || len(list.Sessions) != 2 {
		t.Errorf("list: %+v %v", list, err)
	}
	if _, err := c3.DeleteSession(ctx, &acp.DeleteSessionRequest{SessionID: f.SessionID}); err != nil || store.Saved(string(f.SessionID)) {
		t.Errorf("delete: %v", err)
	}
}

// A file's link is its `@path`, the path as the system spells it (on
// Windows a drive's, with backslashes), its spaces escaped.
func TestFlatten(t *testing.T) {
	link, mentioned := "file:///a%20b/c.go", `@/a\ b/c.go`
	if runtime.GOOS == "windows" {
		link, mentioned = "file:///C:/a%20b/c.go", `@C:\a\ b\c.go`
	}
	got, _, err := flatten([]acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "look at"}},
		{Type: "resource_link", ResourceLink: &acp.ResourceLink{URI: link, Name: "c.go"}},
		{Type: "text", Text: &acp.TextContent{Text: "please"}}}, nil, contextUse{})
	if err != nil || got != "look at "+mentioned+" please" {
		t.Errorf("flatten = %q, %v", got, err)
	}
	got, _, err = flatten([]acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: "[Nushi] a note."}},
		{Type: "text", Text: &acp.TextContent{Text: "go on"}}}, nil, contextUse{})
	if err != nil || got != "[Nushi] a note.\n\ngo on" {
		t.Errorf("two texts: %q, %v", got, err)
	}
}

func TestResultText(t *testing.T) {
	for raw, want := range map[string]string{
		`{"Completed":{"exit_code":1,"stderr":"no such file\n"}}`: "Exit code 1\n\n```\nno such file\n```",
		`{"file_type":{"Text":{"lines":["a\n","b\n"]}}}`:          "```\na\nb\n```",
		`"Tool call denied by user."`:                             "Tool call denied by user.",
		`{"summary":"File written"}`:                              "File written",
	} {
		if got := result(json.RawMessage(raw)); got != want {
			t.Errorf("result(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestIDs(t *testing.T) {
	id := "ses_" + ulid()
	if !isSessionID(id) || isSessionID("ses_../../etc") || isSessionID("ses_"+strings.Repeat("U", 26)) {
		t.Errorf("isSessionID(%s)", id)
	}
}

// A Write's old text is read only from a regular file, at most 1 MB, so a
// path the model names can't block the bridge or fill its memory.
func TestWritesOldText(t *testing.T) {
	dir := t.TempDir()
	small, big, fifo := dir+"/small", dir+"/big", dir+"/fifo"
	testcheck.NoErr(t, os.WriteFile(small, []byte("before"), 0o600))
	testcheck.NoErr(t, os.WriteFile(big, make([]byte, toolcall.MaxOld+1), 0o600))
	testcheck.Fifo(t, fifo)
	testcheck.NoErr(t, os.Symlink(small, dir+"/link"))
	s := &session{cwd: dir}
	done := make(chan map[string]toolcall.Old)
	go func() {
		olds := map[string]toolcall.Old{}
		for _, p := range []string{"small", "big", "fifo", "/dev/zero", "link", "new"} {
			ev := event{Name: "ToolStart", Payload: json.RawMessage(`{"id":"` + p + `","name":"Write","args":{"file_path":"` + p + `","content":"x"}}`)}
			maps.Copy(olds, s.readOlds(ev))
		}
		done <- olds
	}()
	select {
	case olds := <-done:
		if olds["small"].Text != "before" || olds["new"] != (toolcall.Old{}) {
			t.Errorf("olds: %+v", olds)
		}
		for _, p := range []string{"big", "fifo", "/dev/zero", "link"} {
			if olds[p].Text != "" || olds[p].Note == "" {
				t.Errorf("%s: %+v, want no text and a note", p, olds[p])
			}
		}
		call := s.toolCall(toolUse{ID: "big", Name: "Write", Args: json.RawMessage(`{"file_path":"big","content":"x"}`)}, "pending", olds)
		if len(call.Content) != 2 || !strings.Contains(call.Content[1].Content.Content.Text.Text, "over 1 MB") {
			t.Errorf("the diff doesn't say why its old text is missing: %+v", call.Content)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reading the old texts blocked")
	}
}

// Only Ante's shell's command is a call's whole title: any other tool's
// title starts with its name, a "command" argument or not.
func TestToolTitles(t *testing.T) {
	s := &session{cwd: "/work"}
	for name, want := range map[string]string{"Bash": "ls", "mcp__x__run": "mcp__x__run ls"} {
		call := s.toolCall(toolUse{ID: "c", Name: name, Args: json.RawMessage(`{"command":"ls"}`)}, "pending", nil)
		if call.Title != want {
			t.Errorf("%s's title = %q, want %q", name, call.Title, want)
		}
	}
}

// A prompt's image goes to a new file in the bridge's own folder; one
// that isn't an image it can read goes as it is.
func TestImagesInAFolderOfTheBridges(t *testing.T) {
	b := &bridge{}
	png := base64.StdEncoding.EncodeToString([]byte("png"))
	text, over, err := flatten([]acp.ContentBlock{{Type: "image", Image: &acp.ImageContent{Data: png, MimeType: "image/png"}}}, b.images, contextUse{})
	if err != nil || over != 0 {
		t.Fatal(over, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(b.imgDir) })
	path := strings.TrimPrefix(text, "@")
	fi, err := os.Lstat(filepath.Dir(path))
	if err != nil || filepath.Dir(path) != b.imgDir || fi.Mode().Perm() != 0o700 || strings.Contains(path, "ante-paste-cache") {
		t.Errorf("image at %s (%v, %v)", path, fi, err)
	}
	if got, _ := os.ReadFile(path); string(got) != "png" {
		t.Errorf("image holds %q", got)
	}
}

// The list reads each saved session's meta.json in a fixture ANTE_HOME:
// newest first, the title or else the first message's first line (Ante
// adds the folder's files to it), the message count, a folder through a
// link matching the real one, and what isn't a session left out.
func TestList(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	resolved, _ := filepath.EvalSymlinks(work)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(work, link); err != nil {
		t.Fatal(err)
	}
	meta := func(dir, body string) {
		if err := os.MkdirAll(filepath.Join(home, "sessions", dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "sessions", dir, "meta.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const older, newer, elsewhere = "ses_01M5NT3J93ZQA28RSPG7Q9S84D", "ses_01M5NT3J93ZQA28RSPG7Q9S84E", "ses_01M5NT3J93ZQA28RSPG7Q9S84F"
	meta(older, `{"id":"`+older+`","provider":"fireworks","dir":"`+resolved+`","first_user_message":"hello\n\n<folder-structure>\n- `+resolved+`/\n</folder-structure>",
		"message_count":2,"started_time":"2026-10-24T01:58:47.331430Z","last_active_time":"2026-10-24T01:59:41.407206Z"}`)
	meta(newer, `{"id":"`+newer+`","dir":"`+resolved+`","title":"Fix the tests","first_user_message":"hi","last_active_time":"2026-10-25T01:00:00Z"}`)
	meta(elsewhere, `{"id":"`+elsewhere+`","dir":"/elsewhere","first_user_message":"yo","last_active_time":"2026-10-26T01:00:00Z"}`)
	meta("ses_broken", `{"id":"ses_broken","dir":"`+resolved+`"}`)
	meta("ses_01M5NT3J93ZQA28RSPG7Q9S84G", `{not json`)
	b := &bridge{home: home}
	got := b.list(link).Sessions
	if len(got) != 2 || got[0].SessionID != newer || got[0].Title != "Fix the tests" || got[0].Meta != nil ||
		got[1].Title != "hello" || got[1].Meta["messageCount"] != 2 || got[1].UpdatedAt != "2026-10-24T01:59:41.407206Z" || got[1].Cwd != resolved {
		t.Errorf("list(%s) = %+v", link, got)
	}
	if len(got) == 2 && testcheck.JSON(t, got[1].Meta) != `{"messageCount":2}` {
		t.Errorf("meta on the wire %s", testcheck.JSON(t, got[1].Meta))
	}
	if all := b.list("").Sessions; len(all) != 3 || all[0].SessionID != elsewhere {
		t.Errorf("list() = %+v, want the three sessions, the newest first", all)
	}
}

// A session's events.jsonl that a process holds open counts as open
// elsewhere.
func TestOpenFiles(t *testing.T) {
	dir := t.TempDir()
	open, closed := filepath.Join(dir, "a", "events.jsonl"), filepath.Join(dir, "b", "events.jsonl")
	for _, f := range []string{open, closed} {
		testcheck.NoErr(t, os.MkdirAll(filepath.Dir(f), 0o700))
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.OpenFile(open, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	got := openFiles([]string{open, closed}, func(f string) string { return filepath.Base(filepath.Dir(f)) })
	if len(got) != 1 || got["a"] != "another app" {
		t.Errorf("open = %v, want a only", got)
	}
}

func TestWithoutFolder(t *testing.T) {
	for in, want := range map[string]string{
		"hello\n\n<folder-structure>\n- /work/\n  - a.go\n\n</folder-structure>": "hello",
		"hello":                  "hello",
		"see <folder-structure>": "see <folder-structure>",
	} {
		if got := withoutFolder(in); got != want {
			t.Errorf("withoutFolder(%q) = %q", in, got)
		}
	}
}
