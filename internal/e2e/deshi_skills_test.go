//go:build unix

package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// proof is the file of a skill of that name.
func proof(does, text string) string {
	return "---\nname: proof\ndescription: " + does + "\n---\n" + text + "\n"
}

// skill writes a shared skill into dir, a project's folder or the home folder.
func (b *bakery) skill(dir, name, text string) {
	b.t.Helper()
	testcheck.Write(b.t, filepath.Join(dir, ".agents", "skills", name, "SKILL.md"), text)
}

func (b *bakery) offers(want string) {
	b.t.Helper()
	until(b.t, "the commands "+want, func() bool {
		var names []string
		for _, c := range b.get(b.id).Commands {
			names = append(names, c.Name)
		}
		return strings.Join(names, " ") == want
	})
}

// onPage are the rows of agent's Skills page, each as its name, how the agent has it
// and why.
func (b *bakery) onPage(agent string) []string {
	b.t.Helper()
	var out []string
	for _, s := range must(b.c.ListSkills(b.t.Context(), connect.NewRequest(&nushiv1.ListSkillsRequest{Folder: b.folder, Agent: agent}))).Skills {
		i := slices.IndexFunc(s.Agents, func(a *nushiv1.SkillAgent) bool { return a.Agent == agent })
		if s.Source != "shared" || i < 0 || s.Problem != s.Agents[i].Problem {
			b.t.Errorf("%s's page has %v", agent, s)
			continue
		}
		out = append(out, strings.TrimSpace(s.Name+" "+s.Agents[i].State+" "+s.Problem))
	}
	return out
}

func (b *bakery) turnSkill(name string, on bool) error {
	_, err := b.c.SetSkillOn(b.t.Context(), connect.NewRequest(&nushiv1.SetSkillOnRequest{Folder: b.folder, Agent: "deshi", Source: "shared", Name: name, On: on}))
	return err
}

const (
	proofs     = "Checks a recipe page for wrong amounts."
	proofSteps = "Weigh every amount on the page again."
)

// The user names a skill, turns it off and on. The chat shows which skill went with
// a message, also after a restart, and says why one that is off didn't go.
func TestDeshiLoadsASkillTheUserNames(t *testing.T) {
	testcheck.Home(t, t.TempDir())
	b := newBakery(t, fake.Reply{fake.Text("Proofed.")}, fake.Reply{fake.Text("Proofed again.")})
	b.skill(b.folder, "proof", proof(proofs, proofSteps))
	b.say(b.id, "/proof the rye page")
	if sent := b.model(); !strings.Contains(sent, proofSteps) || !strings.Contains(sent, `"text":"/proof the rye page"`) || !strings.Contains(sent, proofs) {
		t.Errorf("the model got %s", sent)
	}
	b.offers("compact proof")
	row := b.find(b.id, "Load skill: proof")
	if !strings.Contains(row.Input, "/.agents/skills/proof/SKILL.md") || !row.OfMessage {
		t.Errorf("the row is %v", row)
	}
	b.shows(b.id, "USER_MESSAGE:/proof the rye page:", "TOOL_CALL::completed", "AGENT_MESSAGE:Proofed.:")
	b.offers("compact proof")

	testcheck.NoErr(t, b.turnSkill("proof", false))
	b.offers("compact")
	if got := b.onPage("deshi"); !slices.Equal(got, []string{"proof off"}) {
		t.Errorf("the page has %q", got)
	}
	asked := len(modelRequests(b.server))
	b.say(b.id, "/proof the scone page")
	if last := b.find(b.id, "The turn failed"); last.Text != "The turn failed: the skill proof is turned off. Turn it on in Settings › Skills" {
		t.Errorf("it says %q", last.Text)
	}
	if n := len(modelRequests(b.server)); n != asked {
		t.Errorf("%d requests went out", n-asked)
	}
	testcheck.NoErr(t, b.turnSkill("proof", true))
	b.offers("compact proof")
	b.say(b.id, "/proof the scone page")
	b.sees("Proofed again.")
}

// The model reads a skill it picks by a command. One that is written in a turn is
// offered as the turn ends, and one that was edited is named with the next message.
func TestDeshisSkillsChangeWhileAChatIsOpen(t *testing.T) {
	testcheck.Home(t, t.TempDir())
	b := newBakery(t,
		fake.Reply{fake.Command{Command: "cat .agents/skills/proof/SKILL.md"}}, fake.Reply{fake.Text("Proofed.")},
		fake.Reply{fake.Command{Command: "mkdir .agents/skills/glaze && sed s/proof/glaze/ .agents/skills/proof/SKILL.md >.agents/skills/glaze/SKILL.md"}}, fake.Reply{fake.Text("Written.")},
		fake.Reply{fake.Text("Proofed the scones.")})
	b.skill(b.folder, "proof", proof(proofs, proofSteps))
	b.say(b.id, "Proof the rye page")
	if sent := b.model(); strings.Count(sent, proofSteps) != 1 {
		t.Errorf("the model got %s", sent)
	}
	b.offers("compact proof")
	b.say(b.id, "Write a skill for the glaze")
	b.offers("compact glaze proof")

	b.skill(b.folder, "proof", proof(proofs, proofSteps+" Then the oven's heat."))
	b.say(b.id, "Now the scone page")
	sent := b.model()
	news := sent[strings.LastIndex(sent, "Written."):]
	if !strings.Contains(news, "proof") || !strings.Contains(news, "glaze") {
		t.Errorf("the last message says nothing of the skills: %s", news)
	}
}

// A broken skill and one that another comes before are on the page with the reason
// and have no switch. They are on no page of an agent that can't use them either.
func TestDeshisSkillsThatCannotBeUsed(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	testcheck.NoErr(t, err)
	testcheck.Home(t, home)
	b := newBakery(t, fake.Reply{fake.Text("Proofed.")})
	folder, err := filepath.EvalSymlinks(b.folder)
	testcheck.NoErr(t, err)
	b.skill(b.folder, "glaze", "---\nname: glaze\nGlaze it.\n")
	b.skill(b.folder, "proof", proof(proofs, proofSteps))
	b.skill(home, "proof", proof("Lets dough rise.", "Cover it."))
	want := []string{"glaze unusable Not used: its front matter has no closing ---.", "proof on",
		"proof unusable Not used here: " + folder + "/.agents/skills/proof comes first."}
	if got := b.onPage("deshi"); !slices.Equal(got, want) {
		t.Errorf("the page has %q, want %q", got, want)
	}
	if err := b.turnSkill("glaze", false); err == nil || !strings.Contains(err.Error(), "no closing ---") {
		t.Errorf("its switch: %v", err)
	}
	b.say(b.id, "/glaze the buns")
	if last := b.find(b.id, "The turn failed"); !strings.Contains(last.Text, "the skill glaze can't be used: its front matter has no closing ---. Its file is "+folder) {
		t.Errorf("it says %q", last.Text)
	}
	b.say(b.id, "/proof the rye page")
	if sent := b.model(); !strings.Contains(sent, proofSteps) || strings.Contains(sent, "Cover it.") {
		t.Errorf("the model got %s", sent)
	}
	b.offers("compact proof")
	testcheck.NoErr(t, b.turnSkill("proof", false))
	testcheck.NoErr(t, os.RemoveAll(filepath.Join(b.folder, ".agents")))
	if got := b.onPage("deshi"); !slices.Equal(got, []string{"proof off"}) {
		t.Errorf("a switch is for one of the two: %q", got)
	}
}

// A Stop before the answer takes the message back with the skill it named.
func TestAStopTakesBackASkillsMessage(t *testing.T) {
	testcheck.Home(t, t.TempDir())
	b := newBakery(t, fake.Reply{fake.Silence(t.Context().Done())}, fake.Reply{fake.Text("Hello.")})
	b.skill(b.folder, "proof", proof(proofs, proofSteps))
	asked := len(modelRequests(b.server))
	b.send(b.id, "/proof the rye page")
	until(t, "the skill's row", func() bool { return len(b.get(b.id).Items) == 2 })
	until(t, "the request", func() bool { return len(modelRequests(b.server)) > asked })
	r := must(b.c.CancelTurn(t.Context(), connect.NewRequest(&nushiv1.CancelTurnRequest{ChatId: b.id, TakeBack: true})))
	if r.Message.GetText() != "/proof the rye page" {
		t.Errorf("it gave back %v", r.Message)
	}
	if got := transcript(b.get(b.id).Items); strings.Contains(got, "TOOL_CALL") || strings.Contains(got, "/proof") {
		t.Errorf("it shows\n%s", got)
	}
	b.say(b.id, "Hello")
	if sent := b.model(); strings.Contains(sent, proofSteps) {
		t.Errorf("the model still has the skill: %s", sent)
	}
}
