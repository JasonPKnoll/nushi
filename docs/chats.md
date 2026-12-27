# Chats

Each chat pairs one [agent](agent-setup.md) with one folder. Start with [New chat](#starting-and-arranging-chats), or jump to [shortcuts](#keys), [messages](#writing-a-message), [changes](#changes-and-review-comments), [files](#previews-and-artifacts), [worktrees](#worktrees) or [terminals](#terminals).

## The window

Before your first chat, recent folders come from Claude sessions. Hover at the left edge to peek at a hidden sidebar. **⌘K** works with the sidebar hidden. See [Themes](#themes) for layout and fonts.

The sidebar's spend counts turns completed since midnight. Click it for **Settings › Usage** or select memory to compare awake chats. **⌘J** opens Jira even before setup.

A restart restores tabs, panes, reading positions and navigation history. Find bars close.

### Settings

**⌘,** toggles [Settings](adr/0087-settings-is-a-modal.md).

**JSON** edits `User/settings.json` in the data folder ([ADR 0166](adr/0166-settings-in-one-json-file.md)).

- **Default settings** lists values and IDs. Use **⋯** to reset a setting or locate its key.
- **⌘S** writes the whole file. Following a notification preserves your draft.
- **Problems** lists syntax errors, invalid values and unknown keys. Syntax errors block row edits but leave the last valid settings active. Use **Edit as JSON** to fix them. Invalid values use defaults. Unknown keys stay.
- For **Changed on disk**, use **Compare** before choosing **Overwrite file** or **Discard my edits**.

Nushi checks for external edits every second, including through symlinks. Row edits preserve comments and order. Only nondefault preferences need entries. Resetting a setting removes its key.

**Copying settings can enable remote access, Start at login or the assistant.** The file excludes credentials, device pairings, trust decisions, allowed sites, drafts, window state and agent or assistant files. Older releases use compatibility copies in `app.json` and `settings.json`. Updating again replaces changes made there. The phone doesn't use the file.

### Reading a transcript

Pins, search and rewind can reach [older messages](adr/0026-the-transcript-lays-out-every-item.md) before you scroll to them.

**Jump to latest** resumes automatic scrolling. Amber means the agent needs you. Nushi [restores your position](adr/0154-a-transcripts-place-kept-as-an-anchor.md) unless the chat needs you or you rewound past it.

Hover for [message actions](adr/0076-messages-as-bubbles-with-actions-on-hover.md) and time. Faint text awaits the daemon. One check means sent, two mean answered. Failed sends return to the box.

Use the left rail to jump to pinned replies. Claude's fast model titles Claude pins. The phone can follow pins only. Forks inherit pins for retained messages. Without [transcript copies](adr/0085-pinned-messages-kept-by-the-daemon.md), pins disappear with the agent's messages.

### Copy text

- **Copy message** copies Markdown. Use `/copy` for the agent's latest reply or `/copy 2` for the preceding one ([ADR 0075](adr/0075-copy-is-nushis-own-command.md)).
- **⌘C**, Vim `y` and **Copy** preserve Markdown structure across selections. Text entirely inside one formatted element copies as plain text. **⇧⌘C** copies the visible text, with tabs between table cells.
- Swap the defaults under **Settings › General › Chats › Copy selected text as**. The phone offers both formats and defaults to Markdown. Markdown previews, GitHub and Jira use the same rules ([ADR 0161](adr/0161-a-selection-copies-as-markdown.md)).

If Nushi can't match rendered text to its Markdown, it copies what you see. Copying a nested code block retains its inner fences ([ADR 0155](adr/0155-code-blocks-written-inside-code-blocks.md)).

### Answer a question

Return advances through multiple questions to a final review.

Claude and Deshi can add a preview to an option, such as code, a layout or a picture. It appears beside the options, or below them in a narrow window. The phone shows a picture's description. Deshi can also ask without offering options.

**A message to Deshi while it waits takes the question back.** The message box says so and its button reads **Send instead**.

**A number key can submit a single-choice answer immediately when the text box is empty.** With text present, the number only selects. Use ↑ and ↓ to move, Space to toggle multiple choices and Esc to clear a pick.

Without a selection, text in **Other** is your answer. With a selection, the agent determines how it uses the text.

| Agent or question | What the agent receives |
| --- | --- |
| Claude and Codex single choice, Ante any choice | Your selection with a note |
| OpenCode and oh-my-pi single choice | Typing clears the selection. Selecting excludes text marked "Not sent:". |
| Other questions that accept both | Your selection plus another answer |

Reopen a question to inspect answers without resending them.

### Plans, tools and timing

The latest unfinished [plan](adr/0135-the-plan-pinned-over-the-composer.md) stays above the message box. Earlier plans remain in the transcript.

Nushi sets `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` unless your shell sets it. Use `CLAUDE_CODE_ENABLE_TODO_TOOLS=0` to disable Claude's task list. In Claude, `/plan` switches to plan mode. `/plan <what to plan>` also sends the text, even in plan mode ([ADR 0088](adr/0088-claudes-plan-runs-in-the-daemon.md)). Use Nushi's controls for terminal-only commands such as `/rewind`, `/resume` and `/permissions`.

| Time | What it measures |
| --- | --- |
| Turn | Active work. "Waiting for you" pauses the clock until you answer all prompts. |
| Tool | Time after permission. Calls under a second, denied calls, replays and unknown end times have no duration. A group spans its first start to last finish. |
| Subagent | Active time excluding waits. Claude's final `totalDurationMs` and `totalTokens` replace estimates when available. Background agents may lack token totals. |

**Reduce Motion** disables [transcript transitions](adr/0111-surfaces-and-floating-panes.md).

### Details and background tasks

**Show details** needs [804 points of chat width](adr/0092-the-details-panel-is-claude-codes-rail.md). [Side panes](adr/0123-side-panes-right-of-the-rail.md) can temporarily hide it. Widen the window to restore it.

**Context** includes a category breakdown for Claude. **Compact** sends `/compact` when the agent supports it and is idle.

Claude's **Auto-compact at** sends `/autocompact` and saves the choice per model. Choose **Auto**, 1M, 500k, 400k or 300k. Environment overrides, disabled compaction or a smaller context window can prevent changes. A project override may keep a different size. Freehand usage comes from session files and depends on known model limits and prices.

**Background tasks** retains finished results. A [Claude workflow](adr/0127-claudes-workflows-show-in-the-chat.md) reports tokens but no cost. The desktop [Workflow pane](adr/0139-the-workflow-card-says-each-thing-once-and-opens-in-place.md) refreshes steps every 3 seconds and keeps the last successful result. An hour without file activity marks a workflow stalled. On the phone, stop it from the chat menu.

## Themes

**Settings › Appearance** controls layout, themes and [fonts](adr/0114-app-and-code-fonts.md). Terminals have separate font settings. Published themes retain their original contrast. The phone uses bundled fonts and its own light or dark mode.

### Customize a theme

Choose **New from** to copy the current theme with all tokens. **Show folder** opens `themes` in the data folder (`~/Library/Application Support/Nushi/themes` on Mac). Save a JSON edit to see it immediately ([ADR 0086](adr/0086-color-themes.md)).

```json
{
  "name": "Midnight",
  "from": "nord",
  "dark": { "base": "#1B1F27", "accent": "#5E81AC", "syntax.keyword": "#81A1C1" },
  "light": { "accentSoft": "#D2DEEC" }
}
```

`name` defaults to the filename. `from` selects the built-in theme for unspecified colors. Choose `nushi` (default), `vivid`, `solarized`, `nord`, `catppuccin`, `tokyo-night`, `gruvbox`, `dracula` or `one-dark`.

Use `#RRGGBB` or `#AARRGGBB` in `dark` and `light`. Alpha comes first. See `theme/tokens.dart` or an exported theme for the complete list.

Older themes derive missing surfaces from `base`, `raised` or `text`. `githubGood` and `githubGoodSoft` default to `done` and `doneSoft`.

Settings lists JSON errors, unknown tokens and invalid colors. Valid entries still apply. Contrast warnings identify color pairs below 4.5:1 for text, 3:1 for marks or 2:1 for the terminal's current search hit.

## Starting and arranging chats

Press **⌘N** and Enter to reuse the last agent. Its [mark](user/agent-marks.md) identifies the chat. New chats inherit the agent's last supported choices. Each chat keeps its model, effort and mode across sleep and restarts.

**Check the trust card before starting.** It lists hooks, MCP servers and extensions that can run in the folder. For pull requests, Nushi checks the head after checkout and asks every time for a fork. Leaving the prompt declines it.

### Changes while the agent works

A picker applies supported changes immediately. A clock and **Queued** mean the change must wait for a turn, reopen or move. Ultracode also waits for background tasks and side chats ([ADR 0060](adr/0060-a-chat-keeps-its-picks.md)).

Choose another value to replace a pending change. Choose the current value to cancel it. Nushi applies pending changes before the next queued message. Messages don't enter a running turn while a setting waits for that turn to end. A background task or side chat holding Ultracode alone doesn't block messages.

**Stop** and sleep preserve pending changes. Restarting the daemon clears them. If the agent refuses a value, Nushi restores the active value and explains why.

### Chats without folders

**No folder** gives the chat a private `scratch/<chat id>` directory in the data folder. Archiving removes it only if empty and unused by a fork. Even `.DS_Store` keeps it. Nushi also clears unused empty scratch folders at startup.

Reopening or using a terminal or `!` command recreates an empty folder as needed. **Deleting a chat can delete its scratch files.** Review the dialog first ([ADR 0067](adr/0067-forking-a-chat-makes-a-new-chat.md)).

### Arrange the sidebar

**Arrange** controls [grouping, sorting and row details](adr/0089-sidebar-sections-are-the-macs.md). **Reset to defaults** preserves sections. The phone keeps its own order.

Manual sorting works within projects. Global sorts also affect **Archived**, which normally lists recent archives first.

Use **⇅** on a project to override the sidebar sort or choose **Sidebar’s sort** to restore it. Overrides live in `sidebar.projectSorts` by folder, with `"ascending"` for the alternate direction ([ADR 0120](adr/0120-each-project-sorts-its-own-way.md)).

- **⌘D** toggles a pin. Archiving or moving a chat to a custom section unpins it. Removing a section returns chats to their regular groups.
- An archived chat keeps its unsent draft and its [side chat](#side-chats) until you delete it.
- The phone shares pins and colors. Forks and saved or archived side chats inherit the color.

### Projects and tiles

Projects remain after the last chat leaves. **Remove from sidebar** requires no active chats, including pins and section members. It forgets placement, tile and sort. A new chat there restores the project.

**Change tile…** accepts PNG, JPEG, GIF or WebP up to 16 MB. A custom image overrides the emoji or initials. Nushi saves a [copy](adr/0112-project-tiles.md) in `tiles` and deletes it when you replace the image, reset the tile or remove the project. Hover animations pause with Reduce Motion or while Nushi is in the background. Automatic icons skip SVG and `.ico`.

### Project rail

**Settings › Appearance › Project rail** requires Project grouping, a sidebar at least 250 points wide and a window about 810 points wide. Smaller windows show all projects.

Tile badges count chats that need you. Opening a chat normally selects its project. With **Pinned from every project** on by default, another project's pin leaves your filter unchanged.

## Keys

On Linux, use Ctrl in place of ⌘ unless the table gives a different shortcut.

| Action | Mac | Linux or Windows exceptions |
| --- | --- | --- |
| Toggle sidebar | ⌘\ | |
| Open a visible chat, pins first | ⌘1–9. Hold ⌘ to show numbers. | |
| Back or forward across chats, GitHub and Jira | ⌘[ or ⌘] | Linux Alt+Left or Alt+Right |
| Previous or next sidebar chat | ⌥⌘↑ or ⌥⌘↓ | Linux Ctrl+Page Up or Ctrl+Page Down |
| Next or previous tab | ⌃Tab or ⌃⇧Tab, also ⇧⌘] or ⇧⌘[ | Ctrl+Tab or Ctrl+Shift+Tab, also Ctrl+Shift+] or Ctrl+Shift+[ |
| Chat, Changes or Pull request | ⌃⌘1–3 | Linux Ctrl+Alt+1–3, Windows Ctrl+Shift+1–3 |
| Close focused file, browser tab or terminal | ⌘W | |
| Save file | ⌘S | |
| Command palette | ⌘K or ⇧⌘P | |
| [Find](#find) | ⌘F | |
| [Next typo](#spell-check) | `⌘;` | Linux F7 |
| Open file | ⌘P | |
| Toggle Files or its tree | ⇧⌘E or ⇧⌘Y | |
| Wrap read-only source | ⌥Z | |
| Fold or unfold a read-only block | ⌥⌘[ or ⌥⌘] | Ctrl+- or Ctrl+= |
| Toggle line comments in the new editor | ⌘/ | Ctrl+/ |
| Go to line or line and column (`12:5`) in the new editor | ⌃G | Ctrl+Shift+G |
| Stop a turn | Esc, or ⌃C in [Vim mode](#vim-mode-in-the-transcript) | Ctrl+C in Vim mode copies a selection first |
| Rewind with Vim mode off | Esc twice | |

When no text field has focus, typing a character appends it to the message box. Navigation, shortcuts, menus, selections and focused editors or terminals keep their own keys ([ADR 0121](adr/0121-type-to-write.md)).

### Change shortcuts

Search **Settings › Keyboard shortcuts** by action or binding, such as `cmd k` or `ctrl+tab`. Use a function key or include ⌘, ⌃ or ⌥ (Ctrl or Alt on Linux). **Take it** removes the previous action's binding. Fixed shortcuts appear last.

Alternate shortcuts for tabs and the palette require the default primary binding and an unclaimed alternate key. Only overrides appear in `keyboard.shortcuts`. **Problems** flags invalid edits ([ADR 0146](adr/0146-you-choose-your-own-keys.md), [ADR 0166](adr/0166-settings-in-one-json-file.md)).

A focused [terminal](#terminals) keeps its own shortcuts. On Mac, other ⌘ shortcuts reach Nushi. On Linux and Windows, most Ctrl shortcuts belong to the shell. Use Ctrl+Shift+P for the palette. Chat and tab navigation, sidebar controls and Ctrl+Shift+B, Ctrl+Shift+E and Ctrl+Shift+Y still work.

## Vim mode in the transcript

Enable **Settings › General › Vim mode** on desktop ([ADR 0157](adr/0157-vim-keys-in-the-transcript.md)). Press Esc in the message box to enter Normal mode. If a completion menu is open, the first Esc closes it. The cursor returns to its last visible position or starts on the newest visible message or top line.

**Use ⌃C to stop a turn in Vim mode.** Esc no longer stops work. Use the chat menu or palette to rewind.

| Action | Keys |
| --- | --- |
| Move by character or screen line | `h` `l` or `j` `k`, or arrow keys |
| Move by word | `w` `b` `e` or `ge`. Use `W` `B` `E` or `gE` for whitespace boundaries. |
| Line start, first nonblank or end | `0` `^` `$` |
| Find a character on this line | `f` `t` `F` `T`. Repeat with `;` or `,`. |
| Block, start or end of loaded text | `{` `}`, `gg` or `G` |
| Scroll half or full page | ⌃D ⌃U, ⌃F ⌃B or Page Down and Page Up. Ctrl+F remains Find on Linux and Windows. |
| Top, middle or bottom visible line | `H` `M` `L` |
| Center the current line or move it near the top or bottom | `zz` `zt` `zb` |
| Open, close or toggle a fold in Normal mode | `zo` `zc` `za` or Enter to toggle |
| Search, next, previous, word at cursor | `/` `n` `N` `*` |
| Visual, Visual line, swap selection ends | `v` `V` `o` |
| Select a word or block | `iw` `aw` `iW` `aW` `ip` `ap` |
| Select inside or around quotes or brackets | `i"` `a"` `i(` `a(`. Other quote and bracket pairs work too. Backticks must be visible. |
| Copy a selection or a line | `y` or ⌘C in Visual, `yy` or `Y` in Normal |
| Reply or ask a side chat about a selection | `r` or `s` |
| Return to Normal | Esc or ⌃[ |
| Return to the message box | `i` `a` `A` `I` or click the box |

Prefix a motion with a count, such as `3j` or `2f,`. Folds ignore counts. Esc cancels an unfinished key sequence. Amber indicates an unavailable action. Click a waiting question to use its number keys. Operators and registers aren't available.

Search wraps in both directions. Enter moves to the next match. Esc preserves your position. Searching in Visual extends the selection. A click moves the cursor. Dragging or double-clicking returns to mouse selection.

### Customize Vim keys

In **Settings › Keyboard shortcuts**, search for a binding such as `gg` or `ctrl d`. Enter one or two keys, such as `zg`. Pause or press Enter to keep a single key. Changes apply immediately through `vim.bindings`, for example `{"down": ["n"]}`.

A binding can't duplicate or start another binding in the same mode, start with 1–9 or use the stop key. Entering Vim mode and stopping a turn require single Control shortcuts. Esc can also enter Vim mode. Rebinding either action releases its old behavior.

Arrows, page keys, Enter for folds, copy shortcuts, digits and the second keys of text objects stay fixed.

## The palette

Use **⇧⌘P** in a terminal because **⌘K** clears it. The palette lists pinned chats before recent and archived chats. It omits unavailable actions.

### Side chats

Press **⇧⌘B** to ask a question in a separate conversation with the current chat's context. The side chat inherits mode, model and effort. Changes there affect only that side chat. **Context** lists its usage separately.

- **⇧⌘B** or **−** hides the pane without ending the chat. A dot marks ongoing work or an unseen result.
- Open a task card to inspect a side chat's subagent or workflow. Stop and reply actions there apply to the side chat. The task pane hides with it.
- **Keep as chat** creates a separate sidebar chat with the same conversation and settings.
- **×** ends the session. A side chat with messages appears in **Archived**. **Undo** restores it within 10 seconds if its parent remains available and the slot is free.

After two minutes without an open window, the side chat stops running. It can reopen with the main chat after an update, including its draft ([ADR 0027](adr/0027-what-lives-only-in-memory.md)). If the parent is asleep, **⇧⌘B** wakes it. If the agent lost the session, Nushi archives the conversation when possible.

Deleting, manually sleeping, reloading or moving the main chat ends its side chat. Archiving stops the side chat and keeps it. It opens again once you unarchive the main chat. An assistant [focus chat](assistant.md#focus-chats) uses the same space. **Close and open** stops the previous chat before replacing it. Reopen a focus chat from its task.

### Reply to selected text

Press **R** on selected text to include a Markdown quote with your next message. **Side chat** asks separately. Clipboard preferences affect neither action.

On the phone, a nonempty reply keeps its original quote even if you change the selection.

## Find

**⌘F** searches the focused view. Enter and Shift+Enter move between matches.

| View | Search order and scope |
| --- | --- |
| Chat | Newest first. Searches messages, thoughts, notices, question text, tool titles and output, including folded rows. Excludes diffs, plans, form controls, attachments and images. |
| Terminal | Newest scrollback first. Use ↑ for older matches and ↓ for newer ones, as in chat. |
| Changes | File paths and both sides of each diff. Enter continues into the next file. |
| Files | Top to bottom in the visible text. Includes rendered Markdown, editor text, source, CSV headers and all CSV rows. |
| Mac web views | Visible page text in HTML previews or browser tabs (ADR 0143). |

Chat search ignores case. New output doesn't displace your current match. Folded rows show match counts. Search covers the [whole conversation](adr/0144-find-counts-the-whole-chat.md), including messages Nushi hasn't loaded yet. Rendering Markdown can change a count. If the daemon fails, **Searching loaded messages** offers **Load all**.

Large files and diffs count in batches of 10,000. Navigation still reaches every match. For CSV matches past the 500 visible rows, the search bar gives the row number.

## When a turn fails

Nushi waits for you to retry a failed chat turn.

- **Continue** sends "Continue." if the agent produced work, including thoughts, tool calls, plans or questions. An error message alone or activity from an earlier subagent doesn't count.
- **Try again** resends your last message with images to its original recipient, including a subagent, if nothing came back.
- In **Deshi**, both actions resume the recorded message without sending another copy.

Neither action rewinds files or clears your draft. The button stays while the error is the last item in an active chat. It becomes unavailable during work or rewind. After restart, the notice requires a transcript copy.

### What happens to queued messages

Stopping a turn or reaching an error holds the queue. Your recovery action or next message goes first. A successful model turn releases the remaining messages, even after sleep or a folder move. Local commands such as Claude's `/context` or **Compact** don't release them.

If an agent accepted a message mid-turn, earlier work still counts toward **Continue**. If it refused the message, Nushi keeps it for the next turn and sends nothing else into the current one.

An agent may retry its own model request. Deshi shows a countdown and replaces partial output. Freehand's **Retried** marker counts attempts. Repeated text can remain. The marker survives a restart only in Nushi's transcript copy.

## Writing a message

On the phone, press Return to start a new line. Tap **Send** to send the message. During a turn, tap **Queue** or **Stop and send**.

On desktop, choose how Enter works in **Settings › General** ([ADR 0147](adr/0147-enter-starts-a-new-line.md)).

| Action | Default | **Enter starts a new line** on |
| --- | --- | --- |
| Send while idle | ⏎ or ⌘⏎ | ⌘⏎ |
| Queue during a turn | ⏎ | ⌘⏎ |
| Stop and send immediately | ⌘⏎ | ⇧⌘⏎ |
| Insert a line | ⇧⏎, ⌥⏎ or ⌃⏎ | Also ⏎ |

The same desktop shortcuts work in replies, review comments and subagent boxes. An open completion menu takes Enter first.

**Queue** can deliver a message during the current turn if the agent accepts it. Otherwise it waits. Use **Stop and send** when the new instruction should interrupt the current turn.

### Files and photos

Attach with **⌘U**, drop or paste. Use `@` for file and folder paths.

| Limit | Amount |
| --- | --- |
| Files per message | 10 |
| Desktop file | 100 MB |
| Images combined | 20 MB. Agents may reject messages above about 22 MB. |
| Phone upload | 8 MB per file, 100 MB retained per chat. Oldest files go first. |

Supported images travel as images. Other desktop files travel as [links to their current locations](adr/0091-attached-files-go-as-links.md). Claude asks before reading outside the chat folder. If an agent can't accept a pasted picture, Nushi warns you. A copied URL or text with a picture representation pastes as text.

The phone uploads complete files to the daemon's data folder. They stay until deletion of the chat or eviction at the limit. If an [older daemon](adr/0004-connect-over-unix-socket.md) refuses uploads, update it on the Mac.

Sent file chips open supported files inside the chat folder. Other chips reveal the file in Finder.

### Markdown and code boxes

On desktop, the composer [hides Markdown markers](adr/0160-the-box-draws-markdown-and-hides-its-markers.md) until the cursor reaches them. Sending, copying and undo preserve the original text, including `**bold**`, `*italic*`, `~~strike~~` and `[link](url)`. Commit messages skip this preview.

A blank item ends automatic list continuation. **⌘Z** removes the new line and marker together.

On the phone, the [message box shows plain text](adr/0175-the-phone-edits-plain-text.md). Markdown markers stay visible while you edit. The transcript formats the message after you send it.

To create a [code box](adr/0169-a-code-box-in-the-prompt-box.md) in a desktop chat or side chat, start a line with at least three backticks or tildes. Optionally add a language. Press the **new line** shortcut. **Plain Enter sends by default**, even inside code.

- Nushi adds a closing fence and preserves both fences in copied and sent text. Pasting nested blocks lengthens the outer fence as needed ([ADR 0155](adr/0155-code-blocks-written-inside-code-blocks.md)).
- Press ← at the start to edit the language. Highlighting waits for a pause above 2,000 characters and stops above 20,000.
- Tab indents four spaces. Shift+Tab removes an indent. New lines keep their indentation. File suggestions stay off inside the box.
- Use ↑ or ↓ at the first or last line to leave the box. Typing the closing fence on the last line also exits. Backspace removes an empty box. Cutting through a fence restores plain text.

Phone, command, reply and comment boxes use ordinary fences. So do blocks nested in quotes or lists.

### Run a command with !

**A leading `!` runs a shell command immediately**, even during a turn ([ADR 0148](adr/0148-a-message-starting-with-bang-runs-a-command.md)). In the desktop main chat, check **Runs in** before pressing **Run** or the send shortcut. A leading space keeps the message literal. A lone `!` does nothing. The phone and side chats send `!x` as text.

Nushi opens a separate terminal in the chat folder. Your shell runs with `-l -c`, so interactive-only aliases from `.zshrc` or `.bashrc` may be missing. Other attachments stay in the draft. Review the [output card](#running-a-code-block) before your next message.

## Spell check

**Settings › General › Check spelling while typing** starts on. Nushi uses the system checker on Mac and Windows, and enchant with Hunspell, Nuspell or Aspell on Linux. Underlines appear once you leave a word. They never block sending.

`⌘;` or Linux **F7** finds the next typo. Press 1–4 for a suggestion. **⌘Z** undoes a correction.

**Ignore** lasts until you quit. **Add to dictionary** updates the system dictionary or Linux's `$XDG_CONFIG_HOME/enchant/<language>.dic`.

Nushi checks the first 20,000 prompt characters. It skips code, paths, URLs, names, short words, identifiers and words the agent used in this chat. It checks hyphenated words in parts. Comments, reviews, replies and pull request descriptions use spelling checks. Subagent fields, question notes, pull request titles, commit messages and Jira transitions don't.

On the phone, your browser and keyboard handle spelling in the message box. Their settings determine which words they mark. The desktop dictionary and exclusions apply only on the computer.

## Rewind

**Rewind changes conversation history only. Files stay on disk.** The agent forgets the selected message and everything after it. The message returns after any existing draft text.

Choose **Rewind** on one of your messages. With Vim mode off, press Esc twice quickly for a searchable list, newest first. **Selecting a message in that list rewinds immediately.** The chat menu and palette work in either mode.

Stop active work before rewinding. **Stopping…** stays until the agent finishes. If cancellation fails, Nushi explains why. The daemon's `CancelTurn` request may return after 5 seconds while the turn continues. **Sleep** or **Archive** stops the agent. A return of your message waits without a timeout and locks only the requesting device's box.

### Stop before an answer

If the agent hasn't answered, **Stop** returns your message. Work by a background subagent from an earlier turn doesn't count as an answer. After input during a running turn, subagent steps count as current work.

A running subagent, command or workflow can prevent automatic rewind. Nushi returns the message but warns that the agent still has it. Codex and Ante also can't rewind to messages sent within a turn.

### Deshi

Use **Rewind to here** on a reply or right-click a command to return to just after that step. There's no confirmation. **Undo** restores the conversation until you continue. It also removes the returned draft if unchanged. Choose **Continue** to proceed without a new message. Background work continues.

## Fork

Choose **Fork chat** for a separate conversation, or **Fork from here** on an agent reply to include only messages through that point. Deshi also offers the latter on commands. The agent must support the requested fork.

**Both conversations share files, folder and worktree.** The [fork](adr/0067-forking-a-chat-makes-a-new-chat.md) inherits the agent, mode, model and effort. Its title ends in "(fork)". During a turn, only finished work transfers. Freehand requires the turn to end first.

A running workflow stays with the original chat. Its copied card points back there. This also applies to saved or archived side chats. Archiving a side chat stops workflows it started itself.

**Undo** is available for 10 seconds, until another fork replaces the notice or the new chat receives work. It deletes the fork's record, transcript and [agent session](adr/0015-delete-takes-the-agents-history.md) where supported. Freehand and oh-my-pi keep their sessions. The original chat and shared worktree remain. A failed deletion leaves the fork in the sidebar.

## Changes and review comments

Choose a scope in **Changes** before reviewing files.

| Scope | What you see |
| --- | --- |
| **Uncommitted** | Working changes in the chat folder. Stage and commit here. |
| **Branch** | Changes since the branch diverged from its base or the base's upstream, whichever came later. A rebase onto `origin/main` works even if local `main` lags. |
| **Commits** | Read-only changes for selected commits. |

Folder chats start with uncommitted changes. Worktree chats normally start with the branch. **Push** sends the chat's branch from any scope in its own folder.

### Review another worktree

Use the menu at the left of the bar to select [related worktrees](adr/0081-related-worktrees.md) or **Other worktrees** in the same repository. Other worktrees compare against the default branch. You can comment there, but staging and committing require the chat's own folder.

**Reading a diff can run repository filters.** Select a worktree, choose a scope or click **Reload** to read it. After a turn, **Changed** prompts you to refresh. Nushi remembers a previously viewed worktree and reads it again when restoring Changes after a restart.

If the agent committed in a separate worktree and the chat has no changes or commits of its own, choose **Show its changes**. The **Commits in** row identifies the worktree. This shortcut excludes merged worktrees and work by subagents or workflows.

**Move chat here** replaces **Push** in another worktree. It uses the same [move rules](#worktrees) as the Environment widget. Moving resets the scope. You can't move into a removed worktree.

A removed worktree stays visible only while selected. **Removed** or **Merged, removed** identifies it. Its commits remain readable only while Git retains them.

### Navigate and stage

The file tree takes focus first. You can't reassign these keys.

| Keys | Action |
| --- | --- |
| ↑ and ↓ | Select a row and show the selected file's diff |
| Home and End | First and last file |
| ← and → | Fold, expand or move to the parent or first child |
| Enter | Toggle the selected folder |
| Space | Toggle staging for the row |
| Tab | Move to the diff |

A dash means partial staging. Clicking it stages everything. Hover over a block or press Tab for **Stage** or **Unstage**. These actions change only [Git's index](adr/0079-stage-and-commit-from-changes.md).

If no block buttons appear, stage the file as a whole. This applies to new, deleted, renamed, unmerged, large, binary or filtered files, links and submodules. It also applies when staged content changed again or the diff hides changes such as line endings.

If only the index changed, Nushi refreshes and retries once. If the file text changed, Nushi refuses the operation and reloads the diff.

### Commit and push

Write a message under the files. When Claude or Codex is idle, **✨** can draft one from the staged changes and chat context. This leaves no chat entry and never replaces text you type meanwhile.

Press **Commit** or **⌘⏎** to commit the staged files shown. Nushi uses your `git commit` identity, `commit.*` settings, hooks and GPG or SSH signing. Signing or hook failures stop the commit. Text entered during a commit stays for the next one.

If the index changes or includes files outside the chat folder, review the staged files again. Nushi refuses to commit a different set and warns when the agent could still change files.

**Push (n)** shows commits missing from the remote as of the last fetch. **Publish** creates a remote branch. Except for the default branch, publishing requires commits beyond the branch base.

Nushi runs the equivalent of `git push` only for the branch shown, including your credential helper, SSH agent and pre-push hook. It never force-pushes or sends tags or submodules. It checks the current branch again before pushing.

1. A separate push destination in `branch.<name>.pushRemote` or `remote.pushDefault` takes priority.
2. Otherwise Nushi uses the same-named upstream branch.
3. Without an upstream, it chooses the only remote or `origin` and sets tracking.

Use a terminal for detached HEAD, a local or differently named upstream, multiple remotes without `origin` or custom `remote.<name>.push` refspecs.

Nushi asks before pushing the remote's default branch, using its fetched HEAD or falling back to `main` or `master`. The host enforces other protection rules. Hover over **Push failed** for Git's error. A successful push lets Nushi [find the chat's pull request](github.md#a-chats-pull-request).

### Comment on a diff

Choose **View › Show Diffs Unified** for deletions above insertions in one column. The [layout preference](adr/0107-unified-diff.md) applies to Changes, tool calls and pull requests. New or deleted files, narrow views and the phone always use one column.

Drag over code to copy without line numbers or diff markers. Drag over line numbers to comment.

1. Select a line number or the blue **+**.
2. Write a comment. Selecting different lines moves the draft with its text.
3. Choose **Send to agent** to collect comments from all views in the chat box. With a side chat, use **▾ › Send to side chat** to collect them there instead.
4. Check the cards before sending. Multiple cards have matching numbers in your draft and the agent's text (`<!-- reply 2 -->`).

**Comments go to the selected chat's agent**, even for files in a different worktree. Cards identify the folder and branch. Nushi keeps comments separate across branches and worktrees, including replacements at the same path.

Removing a draft card or its queued message removes the comment. An unsent comment follows its lines or appears above the file if the lines disappear. A draft keeps its original quote and warns when outdated. Comments on missing files or other scopes appear above the list.

After the agent changes commented lines, open the sent count above the diff to review them. Sent comments on changed or committed files disappear when the turn ends. Changing or removing another worktree can also retire its sent comments.

## Previews and artifacts

**Preview** on a tool row follows file changes. **Artifacts** lists files the agent wrote.

| File | Preview |
| --- | --- |
| Markdown | Rendered document. With two or more headings, use the left rail to jump between sections. |
| Images and PDF | Supported images and documents. See [Linux differences](install.md#on-linux). |
| HTML and SVG | A web view that can load neighboring assets, scripts and network resources. External links open in your browser. |
| CSV | First 500 rows. [Find](#find) searches all rows. |
| Code, text, JSON, YAML and logs | Source with syntax highlighting when available |
| [Mermaid](#mermaid-diagrams) | Diagram and source |

Click the path to copy it. Paths outside the chat folder copy in full. **View source** (`</>`) shows the underlying text.

### Files and tabs

With **Preview tabs** on, a single click replaces the italic tab. Double-click, press Enter, edit or pin to keep it. Hiding the pane preserves tabs. HTML reloads when you return. The phone shows one preview.

- Folders display up to 500 entries. **Search files…** includes closed folders and returns the best 200 matches. For example, "trvw" finds `tree_view.dart`.
- The eye reveals ignored files except `.git`. **Open file** skips ignored files and known binaries.
- For unfamiliar filenames, Nushi checks the first 8 KB for valid UTF-8 without NUL. The `#!` line takes priority over the filename for highlighting.

### Read source and inspect changes

**⌥Z** toggles read-only source wrapping. Rendered content, diffs and message code always wrap. The phone remembers the choice until reload. **Tab size** accepts 2, 4 or 8 columns and defaults to 4. **Show whitespace** leaves copied and saved text unchanged.

A green dot marks a changed file and its parent folders. The comparison uses the branch base, the point before the chat's own commits or the last commit (ADR 0131). Outside Git, dots mark files the chat wrote. Nushi skips nested repositories.

**Blame** uses [`git blame`](security/git.md). Click an author to open the commit in **Changes**. If the commit falls outside the available range, Nushi copies its ID.

Blame applies across chats and sessions until disabled. Enabling it in a preview opens the source. Uncommitted and unsaved lines have no author. Nushi explains missing results for ignored, untracked, linked or nontext files and files above 1 MiB or 10,000 lines.

### Edit and save

On Mac, **⌘S** saves immediately. Switching files, chats, terminals, apps or text fields also saves. Menus, Find, the palette and rendered text selection don't trigger a save. There's no timer.

Nushi preserves the byte order mark, line endings and final newline. Go files, Makefiles and mostly tab-indented files use tabs. Others use spaces.

The editor requires writable UTF-8 text that can round-trip unchanged. Files over 1 MiB, mixed endings, lone carriage returns, multiple hard links or ownership and permission restrictions can prevent editing. The phone never edits files.

| Notice | What to do |
| --- | --- |
| **Merged a change from disk** | Nushi combined edits to separate lines. Your text remains unsaved. Choose **Compare** to inspect it. |
| **Changed on disk** | Edits overlap or touch neighboring lines. **Compare** shows both. **Overwrite file** keeps your version. **Discard my edits** keeps the disk version. |
| **Deleted on disk** | **Save** recreates the file. **Discard** drops your edits. |
| **Read-only: it’s over 1 MiB.** | Copy any unsaved text you need. |

With no unsaved edits, Nushi loads external changes directly. Undo can't cross a disk change. Closing the tab, pane or app, deleting a chat or disabling the assistant attempts a save first. If saving fails, you can cancel or discard.

After a save, each agent whose chat folder contains the file receives a tag such as `<nushi-edited path="a.go"/>` with its next message. A daemon restart clears pending tags.

### Quote a file

**Quote** adds selected text and a comment to your next message. **Q** opens the comment box in read-only source or a Markdown preview. **Quote in reply** skips the comment.

Source quotes include the path and line numbers. Rendered Markdown quotes omit line numbers. Right-click source to copy a location such as `docs/roadmap.md:12`.

### Artifacts

The widget shows five files or 50 with **Show more**. **Artifacts…** in the palette opens the full list even without the details panel. Pins come first, then the last turn's writes and files open now or within the last hour.

Nushi includes up to 1,000 writes from older unloaded messages and files from Claude workflows. Nushi can miss files that shell commands create.

A missing file shows **Gone** while its folder exists. Removing the folder, including a worktree under `.claude/worktrees/<name>`, hides those entries. The phone can't check paths. It groups older files separately and has no artifact pins.

### Browser tabs

Browser tabs reload when you return. Logins stay separate from Safari. **⌘L** focuses the address field, which accepts addresses only. **⌘R** reloads.

- `example.com` uses HTTPS. Type `http://` explicitly for a public HTTP site.
- `localhost:3000`, `3000`, `192.168.1.20` and `.local` names use HTTP.
- Entering `file:///Users/me/notes.md` or `/Users/me/notes.md` opens **Files**. Pages can't navigate to file links. Mail links open Mail.

Local chat links open in a new built-in tab when there's room. Other sites open in your default browser. Disable **Settings › General › Open local links in built-in browser** to use your browser for both.

**External sites can't access your computer or local network by default.** Local pages always have access. To visit a local address from an external page, type the address yourself.

**Local network access** lets the current external site reach `localhost` and your network. Reload after changing it. Review exceptions under **Manage allowed sites…**.

**Clear browsing data** signs you out of built-in tabs and clears their cookies, storage, cache and preview storage. Your default browser keeps its data.

### Dev servers

**Servers** reads `.agents/launch.json` and `.claude/launch.json` in the chat folder. Nushi watches the last eight folders whose menus you opened.

| Entry | Behavior |
| --- | --- |
| No port | Nushi tries 3000. "No answer on guessed port 3000" means you may need to specify the port. |
| `"nushi": {"noTab": true}` | Starts without opening a tab. Click the name to open one. |
| `"nushi": {"noPort": true}` | Runs a worker without a port, `PORT` or a connection check. |

**Logs** shows live output, state and port. Scroll up to pause following. Output can't accept input, open links, change the title or write to your clipboard. The daemon retains logs in memory for running servers and the last five completed servers per folder.

Running servers delay daemon updates. **Restart now** during an update restarts eligible servers with fresh logs and no new tabs. Changed entries or folders the agent no longer trusts stay stopped. Ordinary restarts, crashes and logout don't restart servers.

### What agents can open and run

**Opening HTML runs the page.** Claude and Codex use their own permission prompts for `show`. A standing approval lets pages open without prompting again. Freehand, OpenCode and Deshi ask nothing. Freehand's and OpenCode's calls appear as `freehand mcp call nushi show …` or an `execute` script.

Previews wait until the chat is visible. In narrow windows and on the phone, open them manually.

Codex's `visualize` skill makes a page for OpenAI's own app. In Nushi its reply has a link that opens the page. OpenAI's design controls aren't there.

These five agents can also use `preview_list`, `preview_start`, `preview_stop` and `preview_logs`. A server name can contain up to 64 letters, digits or `: _ . -` characters (ADR 0095). Use **Servers** for entries marked **Agent can't name it**. Claude and Codex show the command when asking to start a server. Freehand, OpenCode and Deshi can start one without asking.

### What agents can read across chats

Claude, Codex, Freehand, OpenCode and Deshi have two beta tools for other chats ([security](security/chats-and-transcripts.md), [ADR 0158](adr/0158-an-agent-reads-the-other-chats.md)).

- `chats_list` lists open chats across projects with ID, title, agent, model, folder, state and last change, plus any branch, pull requests, pin and color. On request it lists archived chats instead, 50 at a time. It excludes the requesting chat and side chats. The state `unread` means a turn ended that you haven't looked at. `failed` means the last turn failed.
- `chat_read` reads the latest 40,000 characters and can request older text. It includes messages and tool titles, excluding tool inputs, results, thoughts and images. It neither wakes a sleeping chat nor marks it seen. It reads an archived chat from [Nushi's copy](#history).

**The requesting agent and its provider receive the text, including any secrets you typed.** Another chat can contain misleading instructions. Claude and Codex use their own prompts. Freehand, OpenCode and Deshi can read without asking. Enabling the [assistant](assistant.md#other-chats) also makes its conversation and activity tools available.

### Messages between chats

Disable **Settings › General › Chats › Agents can message chats** to block `chat_send` and `chat_new`. This also drops pending messages from other chats. The other chat tools stay available ([security](security/chats-and-transcripts.md#messaging-other-chats-chat_send-chat_new), [ADR 0170](adr/0170-agents-start-chats-and-message-other-chats.md)).

- `chat_send` gives another open chat its own turn. A busy chat queues it behind the current turn. It is refused after you stop a turn there, or while a message of yours waits there after a stop or failure, until you write in that chat. A chat that failed, or that another agent stopped, takes it and goes on.
- `chat_new` starts a chat in the sender's folder or another project with an open chat. It uses a ready agent and remembered settings. The sender can specify a supported model and effort without changing your defaults. It can also ask for a new worktree, on a branch from that folder's last commit. An unsupported choice or untrusted folder prevents startup.

Click **From** to open the sender. A received message can't be rewound, recalled with ↑ or returned to your draft by **Stop**. With `notify`, the sender gets a new turn once the recipient finishes its work. It can read the answer with `chat_read`.

Nushi limits consecutive exchanges to 10 until you send a message or a schedule runs. A single request allows at most 100 messages and new chats combined. Agent permission settings apply. Freehand, OpenCode and Deshi can act without asking.

### What agents can change across chats

Ask an agent to tidy up, for example "archive the bakery chats whose pull request is merged". These tools act at once, as your own clicks do ([security](security/chats-and-transcripts.md#archiving-chats-chats_archive), [ADR 0174](adr/0174-an-agent-archives-and-deletes-chats.md)).

- `chat_rename` changes an open chat's title, including the sender's.
- `chats_archive` archives chats or brings them back. Chats it brings back stay asleep where possible. A chat can also archive itself once its turn finishes. It stays open if the turn fails, is stopped or reaches a limit, or if you send a message first.
- **`chats_delete` deletes chats for good.** It takes what **Delete…** takes, including the scratch folder and its files. Codex archives its own history instead, and the answer says so. Worktrees and branches stay, and the agent gets their paths. A chat can't delete itself.
- `chats_update` pins and colors chats, changes their model or effort, or stops their turn. A new model or effort applies to that chat only and wakes it if asleep. Freehand and Deshi take it once their turn ends. A chat can't stop its own turn.

The last three take up to 20 chats per call. Renames and updates need an open chat. `chats_archive` and `chats_delete` leave a chat alone while something runs or waits there, and tell the agent why. To end that work too, say so. The agent then calls with `stop`. A message of yours that waits stays in an archived chat and goes with a deleted one.

The chat shows who archived it or stopped its turn, such as "Archived by “Shop tidy”." No agent can change the assistant's chat this way.

**Archiving, renaming and updating may happen without a prompt.** `chats_delete` is marked as destructive, so an agent that goes by that mark asks first in modes that prompt. Freehand, OpenCode and Deshi never ask.

### Links and images

A recognized file path in an agent message, such as `lib/a.dart:12`, opens a preview if the file belongs to the folder or the chat wrote it. A bare extensionless path may stay plain text.

Markdown links also accept absolute paths, `~/`, `file://`, `file://~/…` and paths relative to the chat folder. **A relative link using `../` can leave the folder.** Nushi decodes escapes such as `%20` and strips line suffixes such as `:12` and `#L12`. File links require a chat. Unsupported schemes such as `sandbox:`, `attachment:` and `javascript:` open nothing.

Hover to inspect the destination. The tooltip preserves the complete web host and port, escapes non-ASCII hosts and warns about omitted usernames. Long paths may shorten.

Markdown images such as `![Menu](out/menu.png)` and HTML `<img>` use the same file lookup. Remote images wait for **Load image**. Missing or unsupported sources and files over 20 MB show a reason. The phone shows text for local images in messages.

### Mermaid diagrams

Preview `.mmd` and `.mermaid` files or a complete ```` ```mermaid ```` block in Markdown. Invalid diagrams show source and an error.

On the phone, use **Show diagram** or open the file full screen. Nushi bundles Mermaid at build time (`make mermaid`). Viewing a diagram requires no network download.

## Worktrees

A worktree gives a chat a separate checkout and branch. **New worktree…** creates `.worktrees/<two words>` on `nushi/<two words>` ([ADR 0016](adr/0016-a-worktree-per-chat.md)).

Use **Worktree** in the details panel or below an empty chat. **None** selects the main checkout.

### Move a chat

Moving restarts the agent in the new folder. A chat with messages needs an agent that supports moving sessions. OpenCode requires 2.4.5 or later. For oh-my-pi, use the path omp expects, such as `/tmp/x` instead of `/private/tmp/x`. Avoid symlinks.

**Wait for active work before moving, rewinding, keeping a side chat or renaming a branch.** This includes questions, permission prompts, workflows, subagents, background commands and Claude Monitor. After a background task ends, Nushi can wait up to 30 seconds for an agent response. Moving can end an oh-my-pi command left running after **Stop**.

Claude's own **EnterWorktree** doesn't move the chat. Choose **Move chat here** on its latest call before Claude exits that worktree. Archived chats, side chats and the phone lack this action ([ADR 0150](adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md)).

A moved conversation on an existing remote branch can find its pull request if the branch isn't the remote default. Nushi uses the last fetched state.

### Branch names and switching

Once a turn ends with a chat title, Nushi names the branch after it, such as `nushi/bump-go-1-27-3`. A push or manual rename prevents this. The folder name stays unchanged.

Use **Rename branch…** in a worktree or switch branches from **Environment** in the repository folder. Switching requires every chat sharing the checkout, including side chats, to be idle. None can start a turn until Git finishes.

Your next message tells the agent about the change. The agent's history retains `<nushi-branch-renamed from="…" to="…"/>`, `<nushi-branch-switched …/>` or `<nushi-moved folder="…" branch="…"/>`. A terminal resume can show these tags.

### Identify related worktrees

The **Worktrees** widget tracks subagents, Claude workflows and worktrees the agent explicitly creates with commands such as `git worktree add ../report-export`. Select a row to inspect its diff, changes and commits ahead in [Changes](#changes-and-review-comments).

Nushi recognizes Claude's `isolation: 'worktree'` and file tool writes. It may miss shell-only workflow edits, scripts that hide the `worktree` command or relative paths from unrelated directories. It doesn't claim worktrees you made by hand. A subagent or workflow can take over a row the main agent created.

Nushi uses the worktree's `.git` file to [identify the checkout](adr/0081-related-worktrees.md). Reusing its path doesn't transfer comments.

**Merged** means Git finds the commits on the chat branch or base. For squash merges, Nushi can check GitHub after removal if you signed in to that host. It rechecks an open pull request at most hourly. Otherwise the row says **Removed**.

## Terminals

Press ⌃\` to show the terminals under a chat. Each new tab starts in the chat’s folder. It uses your login shell. On [Windows](adr/0132-terminals-on-windows-run-on-conpty.md), it uses the Windows Terminal default profile or falls back to PowerShell.

| Action | Mac | Linux |
| --- | --- | --- |
| Open or close a tab | ⌘T or ⌘W | Ctrl+Shift+T or Ctrl+Shift+W |
| Select a tab | ⌥⌘1–9 | Alt+1–9 |
| Find in scrollback | ⌘F | Ctrl+Shift+F |
| Select all, including scrollback | ⌘A | Ctrl+Shift+A |
| Clear | ⌘K | Ctrl+Shift+K |

Double-click and drag to select words, triple-click and drag for lines, or hold ⌥ for a block. ⇧-click extends the selection. Hold ⇧ while dragging if the program uses the mouse.

[The daemon runs the shells](adr/0022-the-daemon-owns-terminals.md). You can quit the app and reconnect to a running command. The daemon keeps the last 1 MB of output in memory. [Cleared text stays hidden](https://github.com/afrase/nushi/issues/122) when you reconnect.

A daemon restart ends the shells. Nushi [saves tab details](adr/0027-what-lives-only-in-memory.md) in `terminals.json`, including names, order and folders. It discards output, input and environment variables. When you use a restored tab, Nushi starts a new shell without repeating the command. Linux restores the last working folder. Other systems use the original folder. If that folder is gone, the shell starts in the chat’s folder.

Archiving or deleting a chat closes its terminals.

### Running a code block

On Mac, select ▷ after the agent finishes a `bash`, `sh`, `shell`, `zsh`, `console` or `terminal` block. **This runs the commands in your shell.** Nushi uses the previous or visible tab if it’s at a prompt. Otherwise it opens a tab in the chat’s folder.

Nushi strips leading `$ ` and `% ` prompts. In a `console` block, it skips lines without a prompt. Bash runs the lines one at a time. Select `>_` to see the terminal or ✕ to send ⌃C.

**Check the output card before you send your next message.** It includes the command, exit code and last 400 lines of output, up to 32 KB. Failed commands count too. Select the card to inspect it or ✕ to remove it. Running the block again replaces the card. [Nothing goes to the agent until you send](adr/0084-a-code-block-runs-in-your-terminal.md).

A stopped or unfinished command adds no card. If a completed command has no card, check shell integration. Nushi needs OSC 133 marks to detect the end of a command. Fish 4 supplies them, as do zsh and bash with shell integration.

## Sleep

[Sleep](adr/0032-idle-chats-sleep.md) stops the agent. Send a message to resume the session or choose **Wake** to reopen it without a prompt. By default, a chat sleeps after 30 idle minutes if it can do so safely. You can change the interval in Settings.

Sleep, Archive and Reload ask before stopping background tasks. When the chat reopens, a notice lists interrupted tasks and results the agent hadn’t handled. Claude Code tells its model on your next message.

If the agent is still stopping after automatic sleep, your message waits. After manual sleep, wait for the agent to stop before sending.

After a daemon restart, all chats start asleep. Opening a chat wakes it if you used it within the past hour or the sleep interval, whichever is shorter. Older chats display the [saved transcript](adr/0103-an-asleep-chat-lets-go-of-its-transcript.md) until you send a message or choose **Wake**. A chat without a copy must wake to show its history. The assistant always keeps a copy and waits until you use it.

## History

Choose **Sessions** under **New chat** to [open a terminal session](adr/0035-open-sessions-started-elsewhere.md). Typing filters titles. For Claude and Codex, pause or press Enter to search all messages and replies under **What was said**. This excludes tool output and thinking.

The agent owns the session. You can resume it in a terminal. Nushi keeps a [read-only transcript](adr/0047-nushis-copy-of-transcripts.md) by default and never sends that copy to the agent.

- After Claude compacts a session, the copy supplies earlier messages. If you edit or rewind the session elsewhere, Claude’s version takes over where the two differ.
- Deshi keeps the whole session after compaction. If a request fails because the chat may be too long, **Compact without the model** sends nothing.
- Select **Compacted here** to read the summary the agent kept.

**Settings › Chat history** can clear transcript copies or expire them after 30, 90 or 365 days. Selections persist across pages.

Turning off **Keep transcripts** lets you keep or delete existing copies. Both choices keep your chats. **If the agent deleted a session, its copy may be the only transcript left.**

**Missing sessions.** At startup, Claude Code [deletes old sessions](adr/0015-delete-takes-the-agents-history.md) according to `cleanupPeriodDays`, which defaults to 30 days. With **Keep transcripts** on, Nushi can briefly reopen up to three uncopied Claude chats per hour, oldest first. It sends no prompt and uses no tokens. It can only copy what Claude still has. Clearing a copy prevents another automatic copy until you use that chat again.

If Claude deletes a session, Nushi keeps the chat, worktree, branch and scratch files. You can read any saved copy, **Start a new chat here** or choose **Delete…**. Check the notice for files, changes or commits before deleting.

For an archived Codex session, run `codex unarchive <id>` and select **Try again**.

## The assistant's chat

The [assistant](assistant.md) works in its own home. Its [single chat](adr/0168-the-assistant-one-endless-chat.md) continues across agent sessions and agent changes. You can’t clear its transcript, archive, move, fork, rewind, rename, pin or delete the chat. Scheduled prompts wait until the chat is idle. **Stop** discards the scheduled prompt. A missed run offers **Run now**.

## Notifications

**Settings › General › Notifications** controls sound and the badge: the Dock's on Mac, the app icon's on Linux, the taskbar button's on Windows. Sound starts off. The badge counts chats that need you. Notifications appear when another chat or app is in front. Opening the chat clears them.

- Clicking a notification opens its chat. On Mac and Windows, it also starts Nushi if it's closed.
- On Mac and Windows, Nushi checks saved notifications after it loads your chats. It clears those for the chat in front, deleted chats and prompts that no longer need an answer.
- A question or permission request clears when the agent no longer needs an answer. If the agent stops, the card expires. Answer any new request on its new card.
- A completion waits two seconds in case the agent continues. A failed turn or crash shows the error. Stopping a turn sends no notification.
- A [Claude workflow](adr/0141-a-workflow-shows-its-plan.md) reports its result once. Stopped workflows use the failure setting.
- A quiet scheduled run in the [assistant's chat](assistant.md) sends no notification to the Mac or phone.
