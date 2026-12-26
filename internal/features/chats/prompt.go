package chats

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// Send says what a prompt does while the chat is busy.
type Send int

const (
	SendIdle  Send = iota // refused
	SendQueue             // waits in the chat's queue for the agent's next chance
	SendNow               // stops the running turn and goes at once
)

// Prompt sends a message to the chat's agent, with links to the files it
// mentions or attaches (a device's uploads saved once the chat takes it)
// and its images. The turn runs in the background; its progress
// arrives as events. A chat whose agent isn't running is reopened, and the
// message waits in the queue until it is. SendNow waits for the stopped
// turn to end, or for ctx: an agent that ignores the cancel doesn't keep
// the call. A message that is one of the commands Nushi runs in the agent's
// place (TerminalCommands) is run here instead.
func (s *Service) Prompt(ctx context.Context, chatID string, m model.Message, how Send) error {
	if err := s.checkUploads(m); err != nil {
		return err
	}
	m.Images = hashed(m.Images) // here, before the chat's lock
	if c, cmd, ok := s.terminalCommandOf(chatID, m); ok {
		return s.uploadThenCommand(ctx, c, m, cmd, how)
	}
	return s.prompt(ctx, chatID, m, how) // saves the uploads once the chat takes m
}

// uploadThenCommand runs a terminal command whose message uploads files:
// they are saved first, as the command goes by its files too, and go again
// when the message doesn't.
func (s *Service) uploadThenCommand(ctx context.Context, c *chat, m model.Message, cmd model.OptionCommand, how Send) error {
	n := len(m.Files)
	c.mu.Lock()
	err := s.refusesLocked(c)
	if err == nil {
		err = s.saveUploadsLocked(c, &m)
	}
	c.mu.Unlock()
	if err != nil {
		return err
	}
	if err := s.terminalCommand(ctx, c, m, cmd, how); err != nil {
		s.dropUploads(c.id, m.Files[n:])
		return err
	}
	return nil
}

// prompt is Prompt's, for a message that goes to the agent as it is.
func (s *Service) prompt(ctx context.Context, chatID string, m model.Message, how Send) error {
	_, err := s.promptAs(ctx, chatID, m, how, nil)
	return err
}

// promptAs is prompt for the user's message, or with sched a run's (a
// schedule's, PromptScheduled; another chat's, PromptFrom): never
// steered. A schedule's is never held and never ahead of the held queue;
// another chat's is refused into one that is the user's to go on with
// (refusesRunLocked). It says whether the message went to the agent at once.
func (s *Service) promptAs(ctx context.Context, chatID string, m model.Message, how Send, sched *promptRun) (bool, error) {
	if n := size(m); n > model.MaxAgentMessage-64<<10 {
		return false, fmt.Errorf("the message is too large (%d MB including images). Keep it under %d MB", n>>20, model.MaxAgentMessage>>20)
	}
	// The assistant's chat may roll first, before its lock is taken (roll.go).
	s.rollFirst(ctx, chatID)
	c, err := s.unopened(chatID) // reopened below, under the lock the checks hold
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Each wait lets go of the lock, so everything is checked again after
	// it. Only the turn running when SendNow came is stopped: the queue
	// starts none meanwhile, and the message goes once it has ended.
	waited, sent := false, false
	defer func() {
		if waited {
			c.sendingNow--
			if !sent {
				c.deliverLocked()
			}
		}
	}()
	for {
		if err := s.refusesLocked(c); err != nil {
			return false, err
		}
		if err := c.refusesRunLocked(sched, how); err != nil {
			return false, err
		}
		if c.asleep {
			c.logLocked().Info("chat waking", "for", "a message")
		}
		c.reopenFailed, c.asleep = false, false // a message tries again, and wakes it
		c.wantedLocked()
		s.reopenLocked(c)
		if how != SendNow || c.started.IsZero() || waited {
			break
		}
		done := c.done
		if err := c.cancelLocked(); err != nil {
			return false, err
		}
		waited = true
		c.sendingNow++
		c.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			c.mu.Lock() // the deferred unlock's, and sendingNow's
			return false, ctx.Err()
		}
		c.mu.Lock()
	}
	sent, err = s.takeLocked(c, m, how, sched)
	return sent, err
}

// takeLocked takes m, once the chat may take a prompt: it goes to the
// agent at once (sent), or waits in the queue, or is refused.
func (s *Service) takeLocked(c *chat, m model.Message, how Send, sched *promptRun) (sent bool, err error) {
	if err := c.toSubagentOfLocked(&m); err != nil {
		return false, err
	}
	// A message out for steering as the turn ended starts the next turn
	// (steerQueue): one sent meanwhile goes after it, however it's sent.
	// Not when that turn was stopped or failed: the message out goes back to
	// the held queue, and a new one goes ahead of it, as in any held chat.
	queue := c.sessionOpLocked() || c.elsewhere || c.steering && !c.busyLocked() && !c.held || c.busyLocked() && how == SendQueue ||
		sched != nil && c.steering
	switch {
	case sched != nil && !queue && c.agent == nil:
		return false, errClosing // no reopen could begin
	case len(m.Images) > 0 && !c.canImage && !c.sessionOpLocked():
		// Reopening, the agent's answer isn't known yet: the queue checks.
		return false, errors.New("the agent doesn't take images")
	case queue:
	case c.busyLocked():
		return false, errors.New("the agent is still working on the last prompt")
	}
	if sched == nil {
		c.wish = nil // the user goes on with the chat (self_archive.go)
	}
	// Taken: its uploads are saved now, under the lock, and nothing refuses
	// it after them.
	if err := s.saveUploadsLocked(c, &m); err != nil {
		return false, err
	}
	behind := c.letGoForLocked(sched, how)
	switch {
	case sched != nil && (queue || behind):
		m.ID = rand.Text()
		c.queueRunLocked(m, sched)
		if behind {
			c.deliverLocked()
		}
	case sched != nil:
		c.sendRunLocked(m, sched)
		return true, nil
	case c.sessionOpLocked() && c.held:
		// A new message is the held queue's chance, and goes ahead of it,
		// as in a chat that's awake: Continue or Try again after a failed
		// turn first, then the queue.
		m.ID = rand.Text()
		c.queue = append([]model.Message{m}, c.queue...)
		c.queueChangedLocked()
		c.held = false
	case queue:
		m.ID = rand.Text()
		c.queue = append(c.queue, m)
		c.queueChangedLocked()
		if c.kind.SteerAtOnce {
			c.deliverLocked()
		}
	default:
		c.sendLocked(m)
		return true, nil
	}
	return false, nil
}

// refusesLocked says why the chat takes no prompt now; nil when it does.
// Prompt holds the chat's lock from this check until the turn has started
// or the message is queued, both of which Rest sees.
func (s *Service) refusesLocked(c *chat) error {
	if s.resting.Load() {
		return ErrRestarting
	}
	if err := c.closedLocked(); err != nil {
		return err
	}
	if err := s.folderGone(c.record); err != nil {
		return fmt.Errorf("the chat can't go on: %w", err)
	}
	if c.sessionGone {
		return errors.New("the chat can't go on: " + c.kind.goneText())
	}
	return nil
}

// toSubagentOfLocked finds what a message to a subagent (or a stop of a
// task) goes to, from the tool call it names (Message.To).
func (c *chat) toSubagentOfLocked(m *model.Message) error {
	if m.To == "" {
		return nil
	}
	find := c.toSubagentLocked
	if m.ToSubagent != nil && m.ToSubagent.Stop {
		find = c.stopTaskLocked
	}
	r, err := find(m.To)
	m.ToSubagent = r
	return err
}

// closedLocked says why a chat takes no prompts: it is archived, being
// deleted, its agent is stopping, or a git step changes its folder
// (holdFolder); nil when it takes them.
func (c *chat) closedLocked() error {
	switch {
	case c.record.Archived:
		return errors.New("the chat is archived")
	case c.switched: // before halting, which it sets too
		return errSwitched
	case c.halting:
		return errors.New("the chat is being deleted")
	case c.stopping:
		return errors.New("the chat's agent is stopping")
	case c.folder != "":
		return errors.New("the chat's " + c.folder)
	}
	return nil
}

// sendLocked shows the message in the transcript and starts a turn with it.
func (c *chat) sendLocked(m model.Message) {
	if hint, ok := c.compactsLocked(m); ok {
		c.compactLocked(hint, false)
		return
	}
	c.addLocked(c.userItem(&m))
	t := c.promptTitleLocked(m.Text)
	c.saveLocked(func(s *model.ChatRecord) {
		s.HasMessages = true
		s.Updated = time.Now()
		if s.Title == "" {
			s.Title = t
		}
	})
	c.startLocked(c.blocks(m))
}

// startLocked starts a turn with prompt, after notes of where the chat
// works (moved, its folder's branch switched) and its worktree's branch
// renamed since the last one, if they were. Without a prompt the agent goes
// on after its last turn (Continue). The notes are made and the
// prompt is written to the agent in the background; a cancel waits for
// it, or calls it off (see cancelLocked).
func (c *chat) startLocked(prompt []acp.ContentBlock) { c.startTurnLocked(prompt, startTurn) }

// turnStart hands a turn to the agent, as StartPrompt does.
type turnStart func(context.Context, Agent, *acp.PromptRequest) (wait func(context.Context) (*acp.PromptResponse, error), err error)

// startTurnLocked is startLocked with what hands the turn to the agent.
//
//nolint:contextcheck // a turn outlives the request that started it
func (c *chat) startTurnLocked(prompt []acp.ContentBlock, start turnStart) {
	if c.agent == nil {
		c.noticeLocked(model.NoticeError, "The agent isn't running; send the message again to reopen the chat.")
		return
	}
	var notes *notes
	if len(prompt) > 0 { // else it goes on with none, and they wait for the next message
		notes = c.notesLocked()
	}
	sent, done := make(chan struct{}), make(chan struct{})
	c.beginOpLocked(opTurn)
	c.started, c.done, c.sent, c.heldBefore, c.held = time.Now(), done, sent, c.held, false
	c.clock.start(c.started)
	// The turn's first item is its prompt, just added.
	c.turnFrom, c.stopped, c.stoppedBy, c.steerFailed = max(len(c.items)-1, 0), false, nil, false
	c.promptTold, c.compacting, c.wish = true, false, nil
	c.commandTurn = c.commandPromptLocked()
	c.chain = chain{budget: &model.ChatBudget{}} // a turn of its own (from_chat.go); a run's sets its sender's after
	c.endOwnTurnLocked(model.NotEnded, "")       // the prompt supersedes the agent's own turn
	c.answeredLocked()                           // and brings an ended task's result to the model with it
	c.statusChangedLocked()
	c.logLocked().Info("turn started", "queued", len(c.queue))
	ctx, callOff := context.WithCancel(context.Background())
	c.callOff = callOff
	agent, req := c.agent, &acp.PromptRequest{SessionID: acp.SessionID(c.sid), Prompt: prompt}
	go func() {
		defer callOff()
		c.run(ctx, agent, req, start, notes, sent, done)
	}()
}

// backgroundLocked says a subagent the agent started (since item from)
// runs on in the background.
func (c *chat) backgroundLocked(from int) bool {
	return slices.ContainsFunc(c.items[min(from, len(c.items)):], func(it model.Item) bool { return it.Subagent != nil && it.Subagent.State == model.RunRunning })
}

// blocks makes a message the agent's content: the text, links to the files
// and the images. A link is named by the file's path in the folder, or by
// its absolute path when outside it: omp gives its model only the name, never
// the URI, so a bare name would send it to a same-named file in the folder.
func (c *chat) blocks(m model.Message) []acp.ContentBlock {
	text, files := m.Text, m.Files
	switch r := m.ToSubagent; {
	case r != nil && r.Stop:
		text = c.kind.background.StopTask(r.AgentID)
	case r != nil:
		// The files go in the message the agent forwards, by their paths,
		// not as links of the agent's own beside it: those it would be
		// told not to act on, and the subagent never told of.
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = c.filePath(f)
		}
		text, files = c.kind.toSubagents.ToSubagent(r.Agent, r.AgentID, text, paths), nil
	}
	// No words (an image alone) send no empty text: it tells no agent
	// anything, and Codex refuses it as codex-acp-go sends it, with no
	// "text" ("Invalid request: missing field `text`"). A message of
	// nothing else keeps it, so the prompt isn't empty.
	var prompt []acp.ContentBlock
	if c.kind.inProcess() { // with the message's id, whatever it holds
		prompt = append(prompt, acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: text, Meta: model.MessageIDMeta(m.ID)}})
	} else if text != "" || len(files) == 0 && len(m.Images) == 0 {
		prompt = append(prompt, acp.ContentBlock{Type: "text", Text: &acp.TextContent{Text: text}})
	}
	for _, f := range files {
		path, name := c.filePath(f), f
		if filepath.IsAbs(f) {
			name = path
		}
		prompt = append(prompt, acp.ContentBlock{Type: "resource_link", ResourceLink: &acp.ResourceLink{
			Name: name, URI: fileURI(path)}})
	}
	for _, img := range m.Images {
		prompt = append(prompt, acp.ContentBlock{Type: "image", Image: &acp.ImageContent{
			MimeType: img.MimeType, Data: base64.StdEncoding.EncodeToString(img.Data)}})
	}
	return prompt
}

// filePath is where a message's file is: its path in the chat's folder,
// or its own when outside it.
func (c *chat) filePath(f string) string {
	if filepath.IsAbs(f) {
		return filepath.Clean(f)
	}
	return filepath.Join(c.record.Folder, f)
}

// size is about how much of a prompt's frame a message takes: its text, and
// its images in base64.
func size(m model.Message) int {
	n := len(m.Text)
	for _, img := range m.Images {
		n += base64.StdEncoding.EncodedLen(len(img.Data))
	}
	return n
}

// promptTitleLocked is the title a prompt gives a chat that has none: none
// when it is one of the agent's commands alone (/compact, /init) or one
// that sets the context's handling (/autocompact 300k), which names
// nothing the chat is about, so the next prompt titles it. A command with
// words after it (a skill: /review the login change) titles the chat as
// typed, as those words say what it is about.
func (c *chat) promptTitleLocked(prompt string) string {
	if untitled(prompt, c.commandsLocked()) {
		return ""
	}
	return title(prompt)
}

// noTitleCommands are the commands that title no chat even with words
// after them: what they take is a setting, not a subject.
var noTitleCommands = []string{"compact", "autocompact"}

// untitled says prompt is one of cmds that titles no chat: alone on its
// first line, or one of noTitleCommands.
func untitled(prompt string, cmds []model.Command) bool {
	name, rest, ok := slashCommand(prompt, cmds)
	return ok && (rest == "" || slices.Contains(noTitleCommands, name))
}

// slashCommand says prompt's first word is a slash and the name of one of
// cmds: that name, and what follows it on its first line.
func slashCommand(prompt string, cmds []model.Command) (name, rest string, ok bool) {
	line, _, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
	first := line
	if end := strings.IndexFunc(line, unicode.IsSpace); end >= 0 {
		first, rest = line[:end], strings.TrimSpace(line[end:])
	}
	name, ok = strings.CutPrefix(first, "/")
	if !ok || name == "" || !slices.ContainsFunc(cmds, func(c model.Command) bool { return strings.TrimPrefix(c.Name, "/") == name }) {
		return "", "", false
	}
	return name, rest, true
}

// title makes a chat's title from its first prompt: the first line, cut short.
func title(prompt string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
	if r := []rune(line); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return line
}

// startTurn sends the prompt, or, without one, has the agent go on
// (Continue).
func startTurn(ctx context.Context, agent Agent, req *acp.PromptRequest) (func(context.Context) (*acp.PromptResponse, error), error) {
	if len(req.Prompt) > 0 {
		return agent.StartPrompt(ctx, req)
	}
	on, ok := agent.(Continuer)
	if !ok {
		return nil, errNoContinue
	}
	return on.Continue(ctx, req.SessionID)
}

// stopNotices are how a turn that didn't fail ended when it didn't end
// normally, by ACP's stop reason, which is the notice's status.
var stopNotices = map[string]string{
	model.NoticeCancelled:       "Stopped",
	model.NoticeRefusal:         "The agent refused to go on",
	model.NoticeMaxTokens:       "The agent stopped: it reached its token limit",
	model.NoticeMaxTurnRequests: "The agent stopped: it reached its limit of requests in one turn",
}

// stopNoticeLocked says how a turn stopped, for a reason that needs it. Such a
// turn isn't finished, whatever its verdict, so the chat's wish to be archived
// goes (self_archive.go).
func (c *chat) stopNoticeLocked(reason string) {
	text := stopNotices[reason]
	if reason == model.NoticeCancelled && c.stoppedBy != nil {
		text = stoppedByText(*c.stoppedBy)
	}
	if text != "" {
		c.wish = nil
		c.noticeLocked(reason, text)
	}
}

//nolint:contextcheck // a turn outlives the request that started it
func (c *chat) run(ctx context.Context, agent Agent, req *acp.PromptRequest, start turnStart, n *notes, sent, done chan struct{}) {
	blocks, t := n.blocks()
	req.Prompt = append(blocks, req.Prompt...)
	wait, err := start(ctx, agent, req)
	close(sent)
	went := err == nil
	var resp *acp.PromptResponse
	if err == nil {
		if t != nil { // it went: the agent has the branch's name
			c.mu.Lock()
			c.toldLocked(t)
			c.mu.Unlock()
		}
		resp, err = wait(context.Background())
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if log := c.logLocked().With("took", time.Since(c.started).Round(time.Millisecond)); err != nil {
		log.Warn("turn failed", "err", err)
	} else {
		log.Info("turn ended", "stop", resp.StopReason)
	}
	c.clock.stop(time.Now())
	c.endOpLocked()
	c.started = time.Time{}
	close(done)
	c.notPassedOnLocked()
	used := c.kind.promptUsage(resp, err)
	if used != nil && !noTokens(used) { // a local command's answer (/compact, /context) keeps the last turn's counts
		c.turnUsageLocked(tokens(&used.InputTokens), tokens(&used.OutputTokens), tokens(used.CachedReadTokens), tokens(used.CachedWriteTokens))
	}
	c.meterLocked(model.UsageTurn, used)
	quit := errors.Is(err, acp.ErrClosed) // the agent's connection ended: watch says so
	select {
	case <-agent.Done():
		quit = true
	default:
	}
	// Between turns, before the next one starts, and before how this one
	// ended: Try again sits on a failed turn's notice while it is last.
	c.nameBranchLocked()
	var failed string  // the failed turn's notice
	if !c.compacting { // else it has no message, and one of before waits on
		c.unsentLocked(neverBegan(err, went))
	}
	back := c.takenByOtherLocked(err)
	switch {
	case back:
	case c.stoppedUnsentLocked(err):
		c.stopNoticeLocked(model.NoticeCancelled)
	case err != nil && !quit && c.compacting && neverBegan(err, went):
		c.addLocked(notCompacted(err))
	case err != nil && !quit:
		_, long := errors.AsType[TooLong](err)
		_, atConnection := errors.AsType[AtConnection](err)
		failed = c.addLocked(failedTurn(ErrorWords(err), long, atConnection))
	case err == nil:
		c.stopNoticeLocked(string(resp.StopReason))
	}
	c.lookRelatedLocked()
	end, failure := c.verdictLocked(resp, err, quit)
	if back { // the message waits in the queue: no turn ran
		end, failure = model.TurnStopped, ""
	}
	quiet := c.quietEndLocked(end)
	acted := c.actedLocked() // read before the turn is said to have ended, as quiet is
	if failed != "" {        // the assistant's chat may go on in a fresh session (assistant_mend.go)
		c.svc.mendTurnLocked(c, err, failed)
	}
	// The copy has the turn's last items before the turn is said to have
	// ended: whoever reads it then reads them.
	c.copyLocked(true)
	c.turnEndedLocked(end, failure, quiet)
	held := c.runEndLocked(model.ScheduledEnd{End: end, Quiet: quiet, Failure: failure, Acted: acted})
	if !c.stopping && !c.halting { // else what waits in the queue ends by it too
		c.endedBy = ""
	}
	c.holdAfterTurnLocked(end, back, held, used)
	c.compacting = false
	c.wishedLocked(end)
	c.deliverLocked()
	c.goesOnLocked()
	c.idleAfterTurnLocked()
	c.tellEndedLocked() // a turn another chat asked to hear of, once nothing follows it
}

// commandPromptLocked says the turn's prompt, its first item, is one of
// the agent's commands (slashCommand), or /compact or /autocompact, which
// the Context card sends whether the agent lists them or not. What a Compacter
// lists are skills, which go to its model as any message does: its own command is no
// prompt (compacting).
func (c *chat) commandPromptLocked() bool {
	if _, ok := c.agent.(Compacter); ok {
		return false
	}
	if c.turnFrom >= len(c.items) || c.items[c.turnFrom].Kind != model.UserMessage {
		return false
	}
	text := c.items[c.turnFrom].Text
	if _, _, ok := slashCommand(text, c.commandsLocked()); ok {
		return true
	}
	cmds := make([]model.Command, len(noTitleCommands))
	for i, n := range noTitleCommands {
		cmds[i].Name = n
	}
	_, _, ok := slashCommand(text, cmds)
	return ok
}

// noTokens says u counts no tokens at all: the answer to a command the
// agent runs itself (Claude's /context, /autocompact), with no model call.
func noTokens(u *acp.Usage) bool {
	return u.InputTokens == 0 && u.OutputTokens == 0 && u.TotalTokens == 0 && tokens(u.CachedReadTokens) == 0 && tokens(u.CachedWriteTokens) == 0
}

// tokens is a count the agent may not report, as 0 when it doesn't.
func tokens(n *uint64) int64 {
	if n == nil {
		return 0
	}
	return int64(*n) //nolint:gosec // token counts, far below the limits
}

// fileURI is the file: URL of the absolute path, as RFC 8089 writes it:
// on Windows the drive's path after a slash, with forward slashes
// (file:///C:/work/a.go), not the path's own backslashes.
func fileURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}
