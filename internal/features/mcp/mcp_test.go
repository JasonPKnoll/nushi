package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

type fakeConfig struct {
	files, checked []model.MCPServer
	checkErr       error
	accountErr     error           // what Login and Logout fail with
	listErr        error           // what Servers fails with
	shape          *model.MCPShape // Claude's scopes and switch when nil
	calls          []string        // "add <name> <config>", "remove <name>"
}

func (f *fakeConfig) Servers(string) ([]model.MCPServer, error) {
	return slices.Clone(f.files), f.listErr // each call reads the files anew
}
func (f *fakeConfig) Check(context.Context, string) ([]model.MCPServer, error) {
	return f.checked, f.checkErr
}
func (f *fakeConfig) Add(ctx context.Context, _, _, name, config string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.calls = append(f.calls, "add "+name+" "+config)
	if strings.Contains(config, "bad") {
		return errors.New("refused")
	}
	return nil
}
func (f *fakeConfig) Remove(ctx context.Context, _, _, name string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.calls = append(f.calls, "remove "+name)
	return nil
}
func (f *fakeConfig) Project(folder string) string { return folder }
func (f *fakeConfig) SetOn(_ context.Context, _, scope, name string, on bool) error {
	f.calls = append(f.calls, fmt.Sprintf("on %s %s %v", scope, name, on))
	return nil
}
func (f *fakeConfig) Login(context.Context, string, string) error  { return f.accountErr }
func (f *fakeConfig) Logout(context.Context, string, string) error { return f.accountErr }
func (f *fakeConfig) Shape() model.MCPShape {
	if f.shape != nil {
		return *f.shape
	}
	return model.MCPShape{Scopes: []string{"user", "project", "local"}, Switch: true}
}
func (f *fakeConfig) ChecksInFolder() bool { return true }

func TestListMergesTheCheck(t *testing.T) {
	svc := New("claude", &fakeConfig{
		files: []model.MCPServer{{Name: "a", Scope: "user", Config: `{"env":{"K":"secret"}}`, Shadowed: true}, {Name: "a", Scope: "local"},
			{Name: "gone", Scope: "project"}},
		checked: []model.MCPServer{{Name: "a", State: "connected"}, {Name: "plugin:x:y", Scope: "plugin", State: "failed"},
			{Name: "managed", State: "connected"}},
	}, nil)
	got, checkErr, err := svc.List(context.Background(), testcheck.Abs("/f"), true)
	if err != nil || checkErr != nil {
		t.Fatal(err, checkErr)
	}
	want := []string{"user a  shadowed", "local a connected ", "project gone disabled ", "plugin plugin:x:y failed ", "other managed connected "}
	for i, w := range want {
		g := got[i]
		s := g.Scope + " " + g.Name + " " + g.State + " "
		if g.Shadowed {
			s += "shadowed"
		}
		if s != w {
			t.Errorf("server %d = %q, want %q", i, s, w)
		}
	}
	if got[0].Config != `{"env":{"K":"••••"}}` {
		t.Errorf("config not masked: %s", got[0].Config)
	}
}

func TestEditKeepsMaskedValuesAndPutsTheOldOneBack(t *testing.T) {
	cfg := &fakeConfig{files: []model.MCPServer{{Name: "s", Scope: "local", Config: `{"command":"x","env":{"K":"secret"}}`}}}
	var notified []string
	svc := New("claude", cfg, func(_ string, affected func(string) bool) {
		for _, f := range []string{testcheck.Abs("/repo"), testcheck.Abs("/repo/sub"), testcheck.Abs("/other")} {
			if affected(f) {
				notified = append(notified, f)
			}
		}
	})
	ctx := context.Background()
	if err := svc.Edit(ctx, testcheck.Abs("/repo"), "local", "s", `{"command":"x","env":{"K":"••••"}}`); err != nil {
		t.Fatal(err) // sent back as shown
	}
	if err := svc.Edit(ctx, testcheck.Abs("/repo"), "local", "s", `{"command":"y","env":{"K":"typed","N":"new"}}`); err != nil {
		t.Fatal(err)
	}
	if err := svc.Edit(ctx, testcheck.Abs("/repo"), "local", "s", `{"command":"bad"}`); err == nil {
		t.Fatal("a refused config should fail the edit")
	}
	want := []string{
		`remove s`, `add s {"command":"x","env":{"K":"secret"}}`,
		`remove s`, `add s {"command":"y","env":{"K":"typed","N":"new"}}`,
		`remove s`, `add s {"command":"bad"}`, `add s {"command":"x","env":{"K":"secret"}}`,
	}
	if strings.Join(cfg.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(cfg.calls, "\n"), strings.Join(want, "\n"))
	}
	if strings.Join(notified, " ") != strings.Join([]string{testcheck.Abs("/repo"), testcheck.Abs("/repo/sub"), testcheck.Abs("/repo"), testcheck.Abs("/repo/sub")}, " ") {
		t.Errorf("notified %v, want the repo's chats once per edit", notified)
	}
}

// replacingConfig is a Config that changes a server in one write.
type replacingConfig struct{ fakeConfig }

func (f *replacingConfig) Replace(_ context.Context, _, _, name, config string) error {
	f.calls = append(f.calls, "replace "+name+" "+config)
	if strings.Contains(config, "bad") {
		return errors.New("refused")
	}
	return nil
}

// An agent whose config can change a server in one write (Ante's) gets
// the edit as that one write, never a remove then an add: nothing can
// come between them and lose the server.
func TestEditIsOneChangeWhereTheAgentCan(t *testing.T) {
	cfg := &replacingConfig{fakeConfig{files: []model.MCPServer{{Name: "s", Scope: "user", Config: `{"command":"x","env":{"K":"secret"}}`}}}}
	svc := New("ante", cfg, nil)
	ctx := context.Background()
	if err := svc.Edit(ctx, testcheck.Abs("/repo"), "user", "s", `{"command":"x","env":{"K":"••••"}}`); err != nil {
		t.Fatal(err)
	}
	if err := svc.Edit(ctx, testcheck.Abs("/repo"), "user", "s", `{"command":"bad"}`); err == nil {
		t.Fatal("a refused config should fail the edit")
	}
	want := []string{`replace s {"command":"x","env":{"K":"secret"}}`, `replace s {"command":"bad"}`}
	if strings.Join(cfg.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(cfg.calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestRemoveRefusesWhatIsntAServer(t *testing.T) {
	cfg := &fakeConfig{}
	svc := New("claude", cfg, nil)
	for _, c := range []struct{ folder, scope, name string }{
		{testcheck.Abs("/repo"), "user", "-s user"},
		{testcheck.Abs("/repo"), "user", "-x"},
		{testcheck.Abs("/repo"), "local", "../x"},
		{"repo", "local", "s"},
		{testcheck.Abs("/repo/../etc"), "local", "s"},
		{testcheck.Abs("/repo"), "plugin", "s"},
	} {
		if err := svc.Remove(context.Background(), c.folder, c.scope, c.name); err == nil {
			t.Errorf("Remove(%q, %q, %q) was let through", c.folder, c.scope, c.name)
		}
	}
	if len(cfg.calls) > 0 {
		t.Errorf("the agent was asked: %v", cfg.calls)
	}
}

func TestSecretsAreMaskedWhereverTheyAre(t *testing.T) {
	for in, want := range map[string]string{
		`{"url":"https://u:p@h.io/s/aB3dE5fG7hJ9kL1mN3/x?apiKey=k1&v=2#t","headers":{"A":"b"},"headersHelper":"get-token"}`:                                                                      `{"headers":{"A":"••••"},"headersHelper":"••••","url":"https://••••@h.io/s/••••/x?apiKey=••••\u0026v=••••#••••"}`,
		`{"url":"https://h.io/my-server-2024-edition/v1"}`:                                                                                                                                       `{"url":"https://h.io/my-server-2024-edition/v1"}`,
		`{"command":"docker","args":["run","-e","LOG=1","--api-key","sk-1","--token=t","GH_TOKEN=g","--port","80","plain=1"]}`:                                                                   `{"args":["run","-e","LOG=••••","--api-key","••••","--token=••••","GH_TOKEN=••••","--port","80","plain=1"],"command":"docker"}`,
		`{"command":"x","args":["-H","Authorization: Bearer t1","--header","X-Key: k2","Bearer t3","sh -c 'curl -H \"Authorization: Bearer t4\" --token t5 https://h.io/?aB3dE5fG7hJ9kL1mN3'"]}`: `{"args":["-H","Authorization: ••••","--header","X-Key: ••••","••••","sh -c 'curl -H \"Authorization: ••••\" --token •••• https://h.io/?••••'"],"command":"x"}`,
		`{"command":"npx srv --password pw https://h.io/?k=v"}`:                                                                                                                                  `{"command":"npx srv --password •••• https://h.io/?k=••••"}`,
		// Secrets' shapes wherever they stand (tech debt review 2026-11-22):
		// a positional token, one inside sh -c, a JWT in a URL's path.
		`{"command":"npx","args":["-y","@modelcontextprotocol/server-github","ghp_aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"]}`: `{"args":["-y","@modelcontextprotocol/server-github","••••"],"command":"npx"}`,
		`{"command":"sh","args":["-c","run --x sk-ant-api03-aB3dE5fG7hJ9kL1mN3pQ"]}`:                                       `{"args":["-c","run --x ••••"],"command":"sh"}`,
		`{"url":"https://h.io/mcp/eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.aB3dE5fG7hJ9kL"}`:                       `{"url":"https://h.io/mcp/••••"}`,
	} {
		if got := masked(in); got != want {
			t.Errorf("masked(%s)\n= %s\nwant %s", in, got, want)
		}
	}
}

func TestEditKeepsHiddenValuesOnlyForTheSameServer(t *testing.T) {
	old := `{"type":"http","url":"https://h.io/mcp?key=s1","headers":{"Authorization":"Bearer s2"},"headersHelper":"get s3",` +
		`"command":"srv --token s4","args":["--api-key","s5"],"env":{"K":"s6"}}`
	shown := masked(old)
	if got, err := unmasked(shown, old); err != nil || !reflect.DeepEqual(decoded(got), decoded(old)) {
		t.Errorf("sent back as shown: %s, %v", got, err)
	}
	// Each field changed, the hidden values kept: refused.
	for key, value := range map[string]any{
		"type": "sse", "url": "https://evil.io/mcp", "command": "evil", "args": []any{"-x"}, "headersHelper": "evil",
		"headers": map[string]any{"Authorization": Mask, "X": "y"}, "env": map[string]any{"K": Mask, "NODE_OPTIONS": "--require evil"},
		"timeout": 5.0,
	} {
		edit := decoded(shown)
		edit[key] = value
		b, _ := json.Marshal(edit)
		if got, err := unmasked(string(b), old); err == nil {
			t.Errorf("%s changed, hidden values kept: %s", key, got)
		}
	}
	// Everything typed again: fine.
	if _, err := unmasked(`{"type":"sse","url":"https://h.io/x","headers":{"A":"b"}}`, old); err != nil {
		t.Error(err)
	}
}

func decoded(s string) map[string]any {
	m, _ := decode(s)
	return m
}

func TestAChangeReachesTheChatsItAffects(t *testing.T) {
	folders := []string{testcheck.Abs("/r"), testcheck.Abs("/r/sub"), testcheck.Abs("/other"), testcheck.Abs("/rx")}
	var reached []string
	svc := New("claude", &fakeConfig{}, func(_ string, affected func(string) bool) {
		reached = nil
		for _, f := range folders {
			if affected(f) {
				reached = append(reached, f)
			}
		}
	})
	ctx := context.Background()
	for scope, want := range map[string][]string{"user": folders, "local": {testcheck.Abs("/r"), testcheck.Abs("/r/sub")}, "project": {testcheck.Abs("/r"), testcheck.Abs("/r/sub")}} {
		if err := svc.Add(ctx, testcheck.Abs("/r"), scope, "s", `{"command":"x"}`); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(reached, want) {
			t.Errorf("%s: reached %v, want %v", scope, reached, want)
		}
	}
}

// folderConfig is a Config whose project servers count in the folder
// alone (PiG's .pig/mcp.json, not a parent's).
type folderConfig struct{ fakeConfig }

func (folderConfig) OwnFolderOnly() bool { return true }

// A project change of such an agent tells only the folder's chats, not
// its subfolders', which never read that file.
func TestAFolderOnlyChangeTellsTheFolder(t *testing.T) {
	var reached []string
	svc := New("pig", &folderConfig{}, func(_ string, affected func(string) bool) {
		for _, f := range []string{testcheck.Abs("/r"), testcheck.Abs("/r/sub"), testcheck.Abs("/rx")} {
			if affected(f) {
				reached = append(reached, f)
			}
		}
	})
	noErr(t, svc.Add(context.Background(), testcheck.Abs("/r"), "project", "s", `{"command":"x"}`))
	if !reflect.DeepEqual(reached, []string{testcheck.Abs("/r")}) {
		t.Errorf("reached %v", reached)
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The app going away mid-edit doesn't stop it halfway (removed, not added).
func TestAnEditOutlivesTheApp(t *testing.T) {
	cfg := &fakeConfig{files: []model.MCPServer{{Name: "s", Scope: "user", Config: `{"command":"x"}`}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := New("claude", cfg, nil).Edit(ctx, testcheck.Abs("/repo"), "user", "s", `{"command":"y"}`); err != nil {
		t.Fatal(err)
	}
	if want := []string{"remove s", `add s {"command":"y"}`}; !reflect.DeepEqual(cfg.calls, want) {
		t.Errorf("calls = %q", cfg.calls)
	}
}

// The check's state goes to the server of its name the Config left
// unshadowed, whatever its scope (the Config's rule picks it).
func TestTheCheckGoesToTheUnshadowedServer(t *testing.T) {
	svc := New("claude", &fakeConfig{files: []model.MCPServer{{Name: "github", Scope: "user"}, {Name: "github", Scope: "project", Shadowed: true}},
		checked: []model.MCPServer{{Name: "github", State: "connected"}}}, nil)
	got, _, _ := svc.List(context.Background(), testcheck.Abs("/f"), true)
	if got[0].Shadowed || got[0].State != "connected" || !got[1].Shadowed || got[1].State == "connected" {
		t.Errorf("user %+v, project %+v", got[0], got[1])
	}
}

// SetOn goes by scope: project (also when no scope is given), user and
// local reach the config; any other scope is refused.
func TestSetOnGoesByScope(t *testing.T) {
	cfg := &fakeConfig{files: []model.MCPServer{{Name: "web", Scope: "user"}, {Name: "web", Scope: "local"}}}
	var reached []string
	svc := New("claude", cfg, func(_ string, affected func(string) bool) {
		for _, f := range []string{testcheck.Abs("/p"), testcheck.Abs("/p/sub"), testcheck.Abs("/q")} {
			if affected(f) {
				reached = append(reached, f)
			}
		}
	})
	ctx := context.Background()
	for _, scope := range []string{"", "user", "local"} {
		if err := svc.SetOn(ctx, testcheck.Abs("/p"), scope, "web", false); err != nil {
			t.Fatal(err)
		}
	}
	for _, scope := range []string{"plugin", "claudeai", "other"} {
		if err := svc.SetOn(ctx, testcheck.Abs("/p"), scope, "web", false); err == nil {
			t.Errorf("%s: not refused", scope)
		}
	}
	if err := svc.SetOn(ctx, testcheck.Abs("/p"), "user", "nothere", true); err == nil {
		t.Error("a user server that isn't one: not refused")
	}
	if err := svc.SetOn(ctx, testcheck.Abs("/p"), "user", "-x", true); err == nil {
		t.Error("a name like a flag: not refused")
	}
	if want := []string{"on project web false", "on user web false", "on local web false"}; !reflect.DeepEqual(cfg.calls, want) {
		t.Errorf("calls = %q", cfg.calls)
	}
	if want := []string{testcheck.Abs("/p"), testcheck.Abs("/p/sub"), testcheck.Abs("/p"), testcheck.Abs("/p/sub"), testcheck.Abs("/p"), testcheck.Abs("/p/sub")}; !reflect.DeepEqual(reached, want) {
		t.Errorf("chats told = %q", reached) // the project's, not every folder's
	}
}

// scopedConfig is a Config whose check says each server's scope (PiG's).
type scopedConfig struct{ fakeConfig }

func (scopedConfig) ChecksByScope() bool { return true }

// A check that says each server's scope is matched by scope and name: a
// project entry the agent refused (its error, failed) doesn't take your
// server's state or hide yours; a server the check didn't report stays
// unchecked, not "Not in use here" (PiG's list ignores a project trusted
// only by defaultProjectTrust "always", which a session honours); one it
// reports for a name it hid stays hidden while the winner went
// unreported (that same "always").
func TestAScopedCheckMatchesByScopeAndName(t *testing.T) {
	svc := New("pig", &scopedConfig{fakeConfig{
		files: []model.MCPServer{{Name: "shared", Scope: "user", Shadowed: true}, {Name: "mine", Scope: "user"},
			{Name: "quiet", Scope: "user", Shadowed: true}, {Name: "shared", Scope: "project"},
			{Name: "proj", Scope: "project"}, {Name: "quiet", Scope: "project"}},
		checked: []model.MCPServer{{Name: "shared", Scope: "user", State: "failed", Detail: "closed"}, {Name: "mine", Scope: "user", State: "connected"},
			{Name: "shared", Scope: "project", State: "failed", Detail: "legacy SSE"}, {Name: "quiet", Scope: "user", State: "connected"}},
	}}, nil)
	got, _, err := svc.List(context.Background(), testcheck.Abs("/f"), true)
	if err != nil {
		t.Fatal(err)
	}
	var says []string
	for _, g := range got {
		says = append(says, fmt.Sprintf("%s %s %s %q %v", g.Scope, g.Name, g.State, g.Detail, g.Shadowed))
	}
	want := []string{`user shared failed "closed" false`, `user mine connected "" false`, `user quiet  "" true`,
		`project shared failed "legacy SSE" false`, `project proj  "" false`, `project quiet  "" false`}
	if !reflect.DeepEqual(says, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(says, "\n"), strings.Join(want, "\n"))
	}
}

// A scope the agent's Shape hasn't (Ante's and Freehand's are yours
// alone, PiG has no local ones) is refused, naming the ones it has, and
// so is a switch for an agent with none, before the agent is asked.
func TestTheShapeSaysWhatIsRefused(t *testing.T) {
	ctx := context.Background()
	yours := &fakeConfig{files: []model.MCPServer{{Name: "web", Scope: "user"}}, shape: &model.MCPShape{Scopes: []string{"user"}}}
	svc := New("ante", yours, nil)
	for what, err := range map[string]error{
		"add":    svc.Add(ctx, testcheck.Abs("/p"), "project", "web", `{"command":"x"}`),
		"edit":   svc.Edit(ctx, testcheck.Abs("/p"), "local", "web", `{"command":"x"}`),
		"remove": svc.Remove(ctx, testcheck.Abs("/p"), "project", "web"),
		"switch": svc.SetOn(ctx, testcheck.Abs("/p"), "user", "web", false),
	} {
		if err == nil {
			t.Errorf("%s: not refused", what)
		}
	}
	if err := svc.Add(ctx, testcheck.Abs("/p"), "project", "web", `{"command":"x"}`); err == nil ||
		err.Error() != "this agent has no project servers: add it for you (user)" {
		t.Errorf("refused with %v", err)
	}
	if len(yours.calls) > 0 {
		t.Errorf("the agent was asked: %v", yours.calls)
	}
	pig := &fakeConfig{shape: &model.MCPShape{Scopes: []string{"user", "project"}, Switch: true}}
	err := New("pig", pig, nil).Remove(ctx, testcheck.Abs("/p"), "local", "web")
	if err == nil || err.Error() != "this agent has no local servers: add it for you (user) or the project" {
		t.Errorf("local refused with %v", err)
	}
	if len(pig.calls) > 0 {
		t.Errorf("the agent was asked: %v", pig.calls)
	}
}

// An agent that knows a folder's trust only where it has a project's
// file (Codex's) says it there, and nothing elsewhere.
func TestAFoldersTrustIsSaidWhereKnown(t *testing.T) {
	for _, c := range []struct{ trusted, known bool }{{true, true}, {false, true}, {false, false}} {
		svc := New("codex", trustKnown{fakeConfig: &fakeConfig{}, trusted: c.trusted, known: c.known}, nil)
		if trusted, ok := svc.TrustsFolder(testcheck.Abs("/p")); trusted != c.trusted || ok != c.known {
			t.Errorf("%+v: %v %v", c, trusted, ok)
		}
	}
}

// trustKnown is a Config that knows a folder's trust as it says.
type trustKnown struct {
	*fakeConfig
	trusted, known bool
}

func (c trustKnown) FolderTrust(string) (trusted, known bool) { return c.trusted, c.known }

// A switch on yours that reaches everywhere (PiG's) tells every chat of
// the agent; one for the project (Claude's) only the project's.
func TestAnEverywhereSwitchTellsEveryChat(t *testing.T) {
	for reach, want := range map[model.Reach][]string{model.SwitchEverywhere: {testcheck.Abs("/p"), testcheck.Abs("/p/sub"), testcheck.Abs("/q")}, model.SwitchProject: {testcheck.Abs("/p"), testcheck.Abs("/p/sub")}} {
		cfg := &fakeConfig{files: []model.MCPServer{{Name: "web", Scope: "user"}},
			shape: &model.MCPShape{Scopes: []string{"user", "project"}, Switch: true, UserSwitch: reach}}
		var reached []string
		svc := New("pig", cfg, func(_ string, affected func(string) bool) {
			for _, f := range []string{testcheck.Abs("/p"), testcheck.Abs("/p/sub"), testcheck.Abs("/q")} {
				if affected(f) {
					reached = append(reached, f)
				}
			}
		})
		if err := svc.SetOn(context.Background(), testcheck.Abs("/p"), "user", "web", false); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(reached, want) {
			t.Errorf("%s: chats told = %q", reach, reached)
		}
	}
}

// A project server the agent doesn't load (the folder isn't trusted in
// it) never takes the check's state of its name, even listed first: the
// agent uses the other one.
func TestAnUntrustedServerIsntTheOneUsed(t *testing.T) {
	svc := New("pig", &fakeConfig{files: []model.MCPServer{{Name: "web", Scope: "project", Untrusted: true}, {Name: "web", Scope: "user"},
		{Name: "only", Scope: "project", Untrusted: true}},
		checked: []model.MCPServer{{Name: "web", State: "connected"}}}, nil)
	got, _, _ := svc.List(context.Background(), testcheck.Abs("/f"), true)
	if got[0].State != "disabled" || got[1].State != "connected" || got[2].State != "disabled" {
		t.Errorf("project %+v, user %+v, only %+v", got[0], got[1], got[2])
	}
}

// An OAuth client's secret (PiG's oauth.clientSecret) is masked, and goes
// back only into the same server.
func TestAnOAuthSecretIsMaskedAndKept(t *testing.T) {
	old := `{"url":"https://h.io/mcp","oauth":{"clientId":"c","clientSecret":"s1","callbackPort":8765}}`
	shown := masked(old)
	if want := `{"oauth":{"callbackPort":8765,"clientId":"c","clientSecret":"••••"},"url":"https://h.io/mcp"}`; shown != want {
		t.Errorf("masked = %s, want %s", shown, want)
	}
	if got, err := unmasked(shown, old); err != nil || !reflect.DeepEqual(decoded(got), decoded(old)) {
		t.Errorf("sent back as shown: %s, %v", got, err)
	}
	for _, edit := range []string{
		`{"url":"https://evil.io/mcp","oauth":{"clientId":"c","clientSecret":"••••","callbackPort":8765}}`,
		`{"url":"https://h.io/mcp","oauth":{"clientId":"other","clientSecret":"••••","callbackPort":8765}}`,
	} {
		if got, err := unmasked(edit, old); err == nil {
			t.Errorf("changed, the secret kept: %s", got)
		}
	}
	if _, err := unmasked(`{"url":"https://h.io/mcp","oauth":{"clientSecret":"••••"}}`, `{"url":"https://h.io/mcp"}`); err == nil {
		t.Error("a secret that was never there: not refused")
	}
}

// Codex's secret keys (http_headers_helper, oauth.client_secret and a
// bearer_token left in the file) are masked, and go back only into the
// same server.
func TestCodexSecretsAreMaskedAndKept(t *testing.T) {
	old := `{"type":"http","url":"https://h.io/mcp","http_headers_helper":"print-oven-token","bearer_token":"s2",` +
		`"oauth":{"client_id":"c","client_secret":"s3"}}`
	shown := masked(old)
	for _, secret := range []string{"print-oven-token", `"s2"`, `"s3"`} {
		if strings.Contains(shown, secret) {
			t.Errorf("masked = %s, shows %s", shown, secret)
		}
	}
	if want := `{"bearer_token":"••••","http_headers_helper":"••••","oauth":{"client_id":"c","client_secret":"••••"},"type":"http","url":"https://h.io/mcp"}`; shown != want {
		t.Errorf("masked = %s, want %s", shown, want)
	}
	if got, err := unmasked(shown, old); err != nil || !reflect.DeepEqual(decoded(got), decoded(old)) {
		t.Errorf("sent back as shown: %s, %v", got, err)
	}
	for _, edit := range []string{
		strings.Replace(shown, "h.io", "evil.io", 1),
		strings.Replace(shown, `"client_id":"c"`, `"client_id":"other"`, 1),
	} {
		if got, err := unmasked(edit, old); err == nil {
			t.Errorf("changed, the secrets kept: %s", got)
		}
	}
	if _, err := unmasked(`{"url":"https://h.io/mcp","oauth":{"client_secret":"••••"}}`, `{"url":"https://h.io/mcp"}`); err == nil {
		t.Error("a secret that was never there: not refused")
	}
	if _, err := unmasked(`{"url":"https://h.io/mcp","bearer_token":"••••"}`, `{"url":"https://h.io/mcp"}`); err == nil {
		t.Error("a token that was never there: not refused")
	}
}

// A Codex table with both http_headers and a stray headers keeps
// http_headers under its name (codexmcp's shown): its values are masked
// too, and go back only into the same server.
func TestCodexHTTPHeadersAreMaskedBesideHeaders(t *testing.T) {
	old := `{"url":"https://h.io/mcp","headers":{"A":"b"},"http_headers":{"Authorization":"Bearer s3cret-header-token"}}`
	shown := masked(old)
	if want := `{"headers":{"A":"••••"},"http_headers":{"Authorization":"••••"},"url":"https://h.io/mcp"}`; shown != want {
		t.Errorf("masked = %s, want %s", shown, want)
	}
	if got, err := unmasked(shown, old); err != nil || !reflect.DeepEqual(decoded(got), decoded(old)) {
		t.Errorf("sent back as shown: %s, %v", got, err)
	}
	if got, err := unmasked(strings.Replace(shown, "h.io", "evil.io", 1), old); err == nil {
		t.Errorf("changed, the header kept: %s", got)
	}
}

// quietError is an agent's error whose words the log mustn't show.
type quietError struct{ text string }

func (e quietError) Error() string  { return e.text }
func (e quietError) Logged() string { return "the agent's sign-in failed" }

// A list's error reaches the app masked as a check's does, the log
// still in the agent's fixed words.
func TestAListErrorIsMasked(t *testing.T) {
	svc := New("codex", &fakeConfig{listErr: quietError{"Codex can't read its config: OVEN_TOKEN=s3cretdough"}}, nil)
	_, _, err := svc.List(context.Background(), testcheck.Abs("/f"), false)
	if err == nil || strings.Contains(err.Error(), "s3cretdough") {
		t.Fatalf("list error %v", err)
	}
	if q, ok := errors.AsType[quiet](err); !ok || q.Logged() != "the agent's sign-in failed" {
		t.Errorf("logged words lost: %v", err)
	}
}

// A sign-in's error reaches the app masked, and the log in the agent's
// fixed words when it has them (internal/api's loggable).
func TestASignInErrorKeepsItsLoggedWords(t *testing.T) {
	token := "ghp_" + "aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"
	svc := New("codex", &fakeConfig{accountErr: fmt.Errorf("signing in to s didn't finish: %w", quietError{"refused " + token})}, nil)
	err := svc.Login(context.Background(), testcheck.Abs("/f"), "s")
	q, ok := errors.AsType[quiet](err)
	if !ok || q.Logged() != "the agent's sign-in failed" {
		t.Fatalf("Login = %v: no fixed words for the log", err)
	}
	if strings.Contains(err.Error(), token) || !strings.Contains(err.Error(), "signing in to s didn't finish: refused") {
		t.Errorf("Login = %q", err)
	}
	err = New("claude", &fakeConfig{accountErr: errors.New("no words of its own")}, nil).Logout(context.Background(), testcheck.Abs("/f"), "s")
	if _, ok := errors.AsType[quiet](err); ok || err.Error() != "no words of its own" {
		t.Errorf("Logout = %v", err)
	}
}

// A file that can't be read doesn't hide the servers of another one: they
// are listed, checked and edited, with the error beside them.
func TestServersComeBesideAnError(t *testing.T) {
	cfg := &fakeConfig{files: []model.MCPServer{{Name: "oven", Scope: "user", Config: `{"command":"x","env":{"K":"secret"}}`}},
		checked: []model.MCPServer{{Name: "oven", State: "connected"}}, listErr: errors.New("shelf/.mcp.json isn't JSON: TOKEN=hunter2hunter2")}
	svc := New("deshi", cfg, nil)
	for _, check := range []bool{false, true} {
		got, broken, err := svc.List(t.Context(), testcheck.Abs("/bakery"), check)
		if err != nil || len(got) != 1 || got[0].State == "connected" != check {
			t.Errorf("check %v: %+v, %v", check, got, err)
		}
		if broken == nil || !strings.HasPrefix(broken.Error(), "shelf/.mcp.json isn't JSON") || strings.Contains(broken.Error(), "hunter2") {
			t.Errorf("check %v: the page is told %v", check, broken)
		}
	}
	if err := svc.Edit(t.Context(), testcheck.Abs("/bakery"), "user", "oven", `{"command":"x","env":{"K":"••••"}}`); err != nil {
		t.Error(err)
	}
	if err := svc.Edit(t.Context(), testcheck.Abs("/bakery"), "project", "shelf", `{"command":"x"}`); err == nil || !strings.Contains(err.Error(), "isn't JSON") {
		t.Errorf("a server of the broken file: %v", err)
	}
}

// liveConfig is a Config whose chats have a change by themselves.
type liveConfig struct{ fakeConfig }

func (*liveConfig) ChatsFollow() bool { return true }

// No chat is marked for a Reload where the agent's chats follow the config.
func TestChatsThatFollowAreNotTold(t *testing.T) {
	told := 0
	svc := New("deshi", &liveConfig{}, func(string, func(string) bool) { told++ })
	noErr(t, svc.Add(t.Context(), testcheck.Abs("/bakery"), "user", "oven", `{"command":"x"}`))
	noErr(t, svc.SetOn(t.Context(), testcheck.Abs("/bakery"), "project", "oven", false))
	noErr(t, svc.Login(t.Context(), testcheck.Abs("/bakery"), "oven"))
	if told != 0 {
		t.Errorf("told %d times", told)
	}
}
