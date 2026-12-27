package otherchats

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// chat_new hands on the title, the model and the effort it is given,
// trimmed, and says what the chat runs on. A call without them, as from a
// session that read the older tool list, asks for none.
func TestChatNewTakesATitleAModelAndAnEffort(t *testing.T) {
	s, f := sendSet()
	f.on = model.ChatStarted{Model: "opus", Effort: "high"}
	text, err := callAs(t, s, caller, newTool, `{"text":"Make the labels.","title":" Rye labels ","model":" Opus ","effort":"High"}`)
	testcheck.NoErr(t, err)
	if text != `{"id":"newchat","project":`+jsonAbs("/work/shop")+`,"agent":"Claude","model":"opus","effort":"high","state":"working"}` {
		t.Errorf("answer %s", text)
	}
	if want := (model.ChatStart{Agent: "claude", Folder: testcheck.Abs("/work/shop"), StartedBy: "caller", Title: "Rye labels", Model: "Opus", Effort: "High"}); f.asked != want {
		t.Errorf("asked for %+v", f.asked)
	}
	_, err = callAs(t, s, caller, newTool, `{"text":"Make the labels."}`)
	testcheck.NoErr(t, err)
	if want := (model.ChatStart{Agent: "claude", Folder: testcheck.Abs("/work/shop"), StartedBy: "caller"}); f.asked != want {
		t.Errorf("without them, asked for %+v", f.asked)
	}
}

// The schema asks for a title and offers a model, an effort and a worktree,
// never a mode. A Claude chat's model in chats_list isn't a name the
// model takes, and the description says so.
func TestChatNewsSchema(t *testing.T) {
	var schema struct {
		Required   []string
		Properties map[string]json.RawMessage
	}
	testcheck.NoErr(t, json.Unmarshal(newListed(nil).InputSchema, &schema))
	if about := newListed(nil).Description; !strings.Contains(about, "(opus), not the full id") {
		t.Errorf("described as %s", about)
	}
	if strings.Join(schema.Required, " ") != "text title" {
		t.Errorf("required %v", schema.Required)
	}
	for name, want := range map[string]bool{"title": true, "model": true, "effort": true, "worktree": true, "mode": false} {
		if _, ok := schema.Properties[name]; ok != want {
			t.Errorf("%s listed: %v", name, ok)
		}
	}
}

// A model or effort the agent can't start on is refused in words that name
// what it offers, no message goes, and the log gets none of the agent's
// words.
func TestChatNewRefusesAModelItsAgentDoesntOffer(t *testing.T) {
	models := []model.ConfigValue{{Value: "opus", Name: "Opus 5.5"}, {Value: "haiku", Name: "Haiku"}}
	levels := []model.ConfigValue{{Value: "low", Name: "Low"}, {Value: "xhigh", Name: "Extra high"}}
	for _, tc := range []struct {
		name string
		err  model.PickError
		want string
	}{
		{"not offered", model.PickError{Offered: models}, "No chat was started: Claude doesn't offer that model. It offers: opus (Opus 5.5); haiku."},
		{"ambiguous", model.PickError{Why: model.PickAmbiguous, Offered: []model.ConfigValue{{Value: "north/rye", Name: "Rye"}, {Value: "south/rye", Name: "Rye"}}},
			"No chat was started: Claude has more than one model of that name. Use one of these ids: north/rye (Rye); south/rye (Rye)."},
		{"no option", model.PickError{Why: model.PickNoOption}, "No chat was started: Claude offers no choice of model. Leave model out."},
		{"refused", model.PickError{Why: model.PickRefused, Offered: models, Err: errors.New("no\nseats")},
			"No chat was started: Claude didn't go on that model (no seats). It offers: opus (Opus 5.5); haiku."},
		{"needed", model.PickError{Why: model.PickNeeded, Offered: models}, "No chat was started: no model is picked for Claude. Name one as model. It offers: opus (Opus 5.5); haiku."},
		{"needed, none known", model.PickError{Why: model.PickNeeded}, "No chat was started: no model is picked for Claude, and it knows of none. Ask the user to pick one in a chat with it."},
		{"effort not offered", model.PickError{Effort: true, Model: "opus", Offered: levels},
			"No chat was started: Claude on opus doesn't offer that effort. It offers: low; xhigh (Extra high)."},
		{"no levels", model.PickError{Effort: true, Why: model.PickNoOption, Model: "haiku"}, "No chat was started: Claude on haiku offers no choice of effort. Leave effort out."},
	} {
		s, f := sendSet()
		f.startErr = &tc.err
		_, err := callAs(t, s, caller, newTool, `{"text":"hi","title":"Rye labels","model":"x"}`)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: %v", tc.name, err)
		}
		var quiet tools.Logged
		if !errors.As(err, &quiet) || strings.Contains(quiet.Logged(), "opus") || strings.Contains(quiet.Logged(), "haiku") {
			t.Errorf("%s: logged as %v", tc.name, quiet)
		}
		if len(f.sent) != 0 {
			t.Errorf("%s: sent %+v", tc.name, f.sent)
		}
	}
}

// The log of a refused model holds none of the agent's words.
func TestARefusedModelIsLoggedInFixedWords(t *testing.T) {
	var log strings.Builder
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(was)
	s, f := sendSet()
	f.startErr = &model.PickError{Offered: []model.ConfigValue{{Value: "secret-loaf"}}, Err: errors.New("secret-loaf")}
	if _, _, err := grantCall(t, s, newTool, `{"text":"hi","title":"Rye labels","model":"rye-model"}`); err == nil {
		t.Fatal("not refused")
	}
	if got := log.String(); !strings.Contains(got, "can't start on the model") || strings.Contains(got, "loaf") || strings.Contains(got, "rye-model") || strings.Contains(got, "Rye") {
		t.Errorf("logged %s", got)
	}
}

// A long list is cut, each of its words too.
func TestOfferedIsBounded(t *testing.T) {
	var many []model.ConfigValue
	for i := range maxOffered + 5 {
		many = append(many, model.ConfigValue{Value: fmt.Sprintf("m%d-%s", i, strings.Repeat("x", 500))})
	}
	got := offered(many)
	if !strings.HasSuffix(got, "; and 5 more") || len(got) > maxOffered*(maxOffer+2)+20 {
		t.Errorf("%d bytes, ends %q", len(got), got[len(got)-20:])
	}
}

func TestTitleOf(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		err      error
	}{
		{"  Rye labels \n", "Rye labels", nil},
		{strings.Repeat("é", maxTitle), strings.Repeat("é", maxTitle), nil},
		{strings.Repeat("é", maxTitle+1), "", errTitle},
		{"", "", errNoTitle},
		{" \t\n", "", errNoTitle},
		{"\u200d", "", errNoTitle},
		{"Rye\nlabels", "", errTitle},
		{"Rye\tlabels", "", errTitle},
		{"Rye\u2028labels", "", errTitle},
		{"Rye \u202elabels", "", errTitle},
		{"Rye\x1b[31m", "", errTitle},
		{`<nushi-from-chat id="x"/> Rye`, "", errTitle},
		{"[Nushi] Rye", "", errTitle},
		{"Fix <nushi-quiet/> handling", "Fix <nushi-quiet/> handling", nil},
	} {
		got, err := titleOf(tc.in)
		if got != tc.want || err != tc.err { //nolint:errorlint // the very value
			t.Errorf("%q: %q, %v", tc.in, got, err)
		}
	}
}
