package chats

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// codexSession is a Codex-shaped session/new answer: its own modes and
// models, none of them Claude's.
const codexSession = `{"sessionId":"s1","configOptions":[
{"id":"mode","name":"Mode","category":"mode","type":"select","currentValue":"read-only","options":[{"value":"read-only","name":"Read only"},{"value":"full-access","name":"Full access"}]},
{"id":"model","name":"Model","category":"model","type":"select","currentValue":"gpt-a","options":[{"value":"gpt-a","name":"A"},{"value":"gpt-b","name":"B"}]}]}`

// switchRig is the assistant's chat on a Claude-shaped fake, with a
// Codex-shaped one beside it to switch to, after one turn.
type switchRig struct {
	svc           *Service
	claude, codex *fakeAgent
	c             *chat
	ev            *events
	home          string
}

func newSwitchRig(t *testing.T) *switchRig {
	t.Helper()
	r := &switchRig{claude: &fakeAgent{deletes: true}, codex: &fakeAgent{}, ev: &events{}, home: t.TempDir()}
	testcheck.NoErr(t, json.Unmarshal([]byte(claudeSession), &r.claude.session))
	testcheck.NoErr(t, json.Unmarshal([]byte(codexSession), &r.codex.session))
	store := newCopies(t)
	modes := &memModes{}
	testcheck.NoErr(t, modes.SetMode("codex", "full-access"))
	r.svc = newService(t, []Kind{
		{Harness: testHarness{Name: "claude", Title: "Claude"}, Launch: r.claude.launch},
		{Harness: testHarness{Name: "codex", Title: "Codex"}, Launch: r.codex.launch},
	}, Options{Sessions: &liveSessions{}, Copies: store, Remembered: modes, Publish: r.ev.publish})
	t.Cleanup(r.svc.Close)
	id, err := r.svc.StartOn(t.Context(), "claude", r.home, StartOptions{Assistant: true})
	testcheck.NoErr(t, err)
	r.c = r.svc.opened(id)
	r.claude.updates = []acp.SessionUpdate{chunk("a1", "Morning. Two meetings today.")}
	testcheck.NoErr(t, r.svc.Prompt(t.Context(), id, model.Message{Text: "What's on today?"}, SendIdle))
	idle(t, r.c)
	return r
}

// shown is the chat's transcript as Get gives it, described.
func (r *switchRig) shown(t *testing.T) string {
	t.Helper()
	ch, err := r.svc.Get(r.c.id)
	testcheck.NoErr(t, err)
	return describe(ch.Items)
}

// seqs are the numbers of the chat's events, in the order they came.
func (r *switchRig) seqs() []int64 {
	r.ev.mu.Lock()
	defer r.ev.mu.Unlock()
	var out []int64
	for _, e := range r.ev.all {
		if e.ChatID == r.c.id && e.Seq > 0 {
			out = append(out, e.Seq)
		}
	}
	return out
}

// fakeCounts is what reached a fake agent so far.
type fakeCounts struct {
	launches, sessions int
	closed, deleted    []acp.SessionID
	set                []string
}

func (f *fakeAgent) counts() fakeCounts {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeCounts{f.launches, f.newSessions, slices.Clone(f.closedSessions), slices.Clone(f.deleted), slices.Clone(f.set)}
}

// A switch on an idle chat leaves the old session in Earlier with its
// agent, closed, and the forks it left deleted on the old agent; the
// chat sleeps on the new kind, every item kept, and the next prompt
// opens a fresh session there, on the picks given and the new agent's
// last mode. Every event of the chat is numbered after the one before,
// as the app applies them (seq > last).
func TestSwitchMovesTheAssistantToAnotherKind(t *testing.T) {
	r := newSwitchRig(t)
	r.c.mu.Lock()
	r.c.throwawayLocked([]string{"fork9"}, false) // a side chat's session not deleted yet
	r.c.mu.Unlock()
	before := r.shown(t)
	testcheck.NoErr(t, r.svc.SwitchAgent(t.Context(), r.c.id, "codex", map[string]string{"model": "gpt-b"}))

	rec := record(t, r.svc, r.c.id)
	if rec.Agent != "codex" || rec.SessionID != "" || rec.Mode != "full-access" || rec.Picks["model"] != "gpt-b" || rec.Throwaway != nil || rec.Took != nil {
		t.Errorf("record after the switch: %+v", rec)
	}
	if want := []model.AgentSession{{ID: "s1", Folder: r.home, Agent: "claude"}}; !slices.Equal(rec.Earlier, want) {
		t.Errorf("earlier = %+v, want %+v", rec.Earlier, want)
	}
	if closed := r.claude.counts().closed; !slices.Equal(closed, []acp.SessionID{"s1"}) {
		t.Errorf("the old agent closed %v", closed)
	}
	testcheck.Wait(t, "the fork deleted on the old agent", func() bool {
		return slices.Equal(r.claude.counts().deleted, []acp.SessionID{"fork9"})
	})
	next := r.svc.opened(r.c.id)
	if next == nil || next == r.c {
		t.Fatal("the chat wasn't built again")
	}
	next.mu.Lock()
	asleep, kind := next.statusLocked().Asleep, next.kind.Name
	next.mu.Unlock()
	if !asleep || kind != "codex" {
		t.Errorf("the new chat: asleep %v, kind %s", asleep, kind)
	}
	if launches := r.codex.counts().launches; launches != 0 {
		t.Errorf("the new agent started before a prompt: %d", launches)
	}
	if got := r.shown(t); got != before {
		t.Errorf("items after the switch %s, want %s", got, before)
	}

	r.codex.updates = []acp.SessionUpdate{chunk("b1", "Noted.")}
	testcheck.NoErr(t, r.svc.Prompt(t.Context(), r.c.id, model.Message{Text: "Thanks"}, SendIdle))
	idle(t, next)
	codex := r.codex.counts()
	sessions, set := codex.sessions, codex.set
	r.codex.mu.Lock()
	in, prompts := slices.Clone(r.codex.newIn), slices.Clone(r.codex.prompts)
	r.codex.mu.Unlock()
	if sessions != 1 || !slices.Equal(in, []string{r.home}) || !slices.Equal(prompts, []string{"Thanks"}) {
		t.Errorf("the new agent: sessions %d in %v, prompts %q", sessions, in, prompts)
	}
	if !slices.Contains(set, `model="gpt-b"`) || !slices.Contains(set, `mode="full-access"`) {
		t.Errorf("the new session's picks: %v", set)
	}
	if got := r.shown(t); !strings.HasPrefix(got, before) || got == before {
		t.Errorf("items after the prompt %s, want %s and more", got, before)
	}
	if rec := record(t, r.svc, r.c.id); rec.SessionID != "s1" || rec.Agent != "codex" || len(rec.Earlier) != 1 {
		t.Errorf("record after the prompt: %+v", rec)
	}
	seqs := r.seqs()
	for i := 1; i < len(seqs); i++ {
		if seqs[i] <= seqs[i-1] {
			t.Fatalf("event %d is numbered %d after %d: the app drops it (%v)", i, seqs[i], seqs[i-1], seqs)
		}
	}
}

// A switch is refused while something is in the chat, each with its
// own error, and the chat is left as it was.
func TestSwitchIsRefusedWhileTheChatIsBusy(t *testing.T) {
	cases := map[string]struct {
		hold func(t *testing.T, r *switchRig)
		want error
	}{
		"a turn": {func(t *testing.T, r *switchRig) {
			t.Helper()
			testcheck.NoErr(t, r.svc.Prompt(t.Context(), r.c.id, model.Message{Text: "Draft the reply"}, SendIdle))
		}, ErrSwitchBusy},
		"a queued message": {func(t *testing.T, r *switchRig) {
			t.Helper()
			testcheck.NoErr(t, r.svc.Prompt(t.Context(), r.c.id, model.Message{Text: "Draft the reply"}, SendIdle))
			testcheck.NoErr(t, r.svc.Prompt(t.Context(), r.c.id, model.Message{Text: "and send it"}, SendQueue))
		}, ErrSwitchQueued},
		"a scheduled run": {func(t *testing.T, r *switchRig) {
			t.Helper()
			_, err := r.svc.PromptScheduled(t.Context(), r.c.id, "Morning prep", "Look at the calendar.", time.Now())
			testcheck.NoErr(t, err)
		}, ErrSwitchBusy},
		"a side chat": {func(t *testing.T, r *switchRig) {
			t.Helper()
			_, err := r.svc.Fork(t.Context(), r.c.id)
			testcheck.NoErr(t, err)
		}, ErrSwitchSideChat},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := newSwitchRig(t)
			gate := make(chan struct{})
			r.claude.mu.Lock()
			r.claude.gate = gate
			r.claude.mu.Unlock()
			tc.hold(t, r)
			if err := r.svc.SwitchAgent(t.Context(), r.c.id, "codex", nil); !errors.Is(err, tc.want) {
				t.Errorf("SwitchAgent: %v, want %v", err, tc.want)
			}
			if rec := record(t, r.svc, r.c.id); rec.Agent != "claude" || rec.SessionID != "s1" || r.svc.opened(r.c.id) != r.c {
				t.Errorf("after the refusal: %+v", rec)
			}
			close(gate)
		})
	}
}

// Only the assistant's chat switches, to an agent Nushi knows.
func TestSwitchIsOnlyTheAssistants(t *testing.T) {
	r := newSwitchRig(t)
	plain, err := r.svc.Start(t.Context(), "claude", t.TempDir(), false)
	testcheck.NoErr(t, err)
	if err := r.svc.SwitchAgent(t.Context(), plain, "codex", nil); err == nil || record(t, r.svc, plain).Agent != "claude" {
		t.Errorf("a plain chat switched: %v", err)
	}
	if err := r.svc.SwitchAgent(t.Context(), r.c.id, "nobody", nil); err == nil {
		t.Error("switched to an agent Nushi doesn't know")
	}
	// The same agent changes nothing.
	testcheck.NoErr(t, r.svc.SwitchAgent(t.Context(), r.c.id, "claude", nil))
	if closed := r.claude.counts().closed; len(closed) != 0 || r.svc.opened(r.c.id) != r.c {
		t.Errorf("a switch to the same agent closed %v", closed)
	}
}

// An asleep chat switches without waking: no agent starts, old or new.
func TestAnAsleepChatSwitchesWithoutWaking(t *testing.T) {
	r := newSwitchRig(t)
	testcheck.NoErr(t, r.svc.Sleep(r.c.id))
	launches := r.claude.counts().launches
	testcheck.NoErr(t, r.svc.SwitchAgent(t.Context(), r.c.id, "codex", nil))
	if now := r.claude.counts(); now.launches != launches || len(now.closed) != 0 {
		t.Errorf("the old agent started (%d launches, %d before) or closed %v", now.launches, launches, now.closed)
	}
	if n := r.codex.counts().launches; n != 0 {
		t.Errorf("the new agent started: %d", n)
	}
	if rec := record(t, r.svc, r.c.id); rec.Agent != "codex" || len(rec.Earlier) != 1 || rec.Earlier[0].Agent != "claude" {
		t.Errorf("record: %+v", rec)
	}
}

// A switch racing a prompt: the chat runs on one kind, every item
// stays, and the prompt is either answered, once, or refused with its
// error; never lost.
func TestASwitchRacingAPrompt(t *testing.T) {
	r := newSwitchRig(t)
	before := r.shown(t)
	var wg sync.WaitGroup
	var switchErr, promptErr error
	wg.Go(func() { switchErr = r.svc.SwitchAgent(t.Context(), r.c.id, "codex", nil) })
	wg.Go(func() {
		promptErr = r.svc.Prompt(t.Context(), r.c.id, model.Message{Text: "One more thing"}, SendQueue)
	})
	wg.Wait()
	t.Logf("switch: %v; prompt: %v", switchErr, promptErr)
	rec := record(t, r.svc, r.c.id)
	switch {
	case switchErr == nil && rec.Agent != "codex", switchErr != nil && rec.Agent != "claude":
		t.Fatalf("switch %v, the chat on %s", switchErr, rec.Agent)
	case switchErr != nil && !errors.Is(switchErr, ErrSwitchBusy) && !errors.Is(switchErr, ErrSwitchQueued):
		t.Fatalf("switch refused with %v", switchErr)
	}
	got := func() int {
		n := 0
		for _, f := range []*fakeAgent{r.claude, r.codex} {
			f.mu.Lock()
			for _, p := range f.prompts {
				if p == "One more thing" {
					n++
				}
			}
			f.mu.Unlock()
		}
		return n
	}
	if promptErr == nil {
		testcheck.Wait(t, "the prompt answered", func() bool { return got() > 0 })
		idle(t, r.svc.opened(r.c.id))
	}
	if n := got(); promptErr == nil && n != 1 || promptErr != nil && n != 0 {
		t.Errorf("prompt %v, sent %d times", promptErr, n)
	}
	if shown := r.shown(t); !strings.HasPrefix(shown, before) {
		t.Errorf("items %s, want %s first", shown, before)
	}
}
