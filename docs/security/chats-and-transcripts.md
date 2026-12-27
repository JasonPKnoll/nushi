# Chats, transcripts and history

[Security notes](../security.md)

### Chat notifications on the Mac

- **Sends:** Notification Center receives the chat id, notification id, title and body, which can include the chat title and a failure.
  - With `NUSHI_DATA` set, Nushi adds the SHA-256 hash of that setting to distinguish notifications from different data folders.
- **Reads:** After the first chat list, Nushi checks its delivered notification ids for this data folder. It clears notifications for open and deleted chats and prompts that no longer need answers.
- **Limits:** Reading notification history never opens a chat, answers a prompt or clears a device pairing alert.
- **See:** `app/macos/Runner/Alerts.swift`, `app/lib/alerts/alerts.dart`.

### Messaging other chats (`chat_send`, `chat_new`)

This beta feature defaults to on. A message runs as instructions under the receiving agent's permissions. A sandboxed chat can send instructions to a chat in Bypass permissions, which can execute them without asking.

- **Sends:** `chat_send` and `chat_new` deliver the original text to the receiving agent and provider after `<nushi-from-chat id="…" title="…"/>`. A leading `/` reaches the agent as text without invoking Nushi commands.
  - With `notify`, the sender receives a turn containing only `<nushi-chat-ended id="…" title="…" end="done"/>` once the receiving turn ends and nothing else runs there.
- **Runs:** `chat_new` starts the CLI as New chat does. It uses the remembered mode, model and effort. The caller can override model and effort, never the mode. With `worktree` Nushi adds a git worktree and branch in the project's repository, as New chat does.
  - In a folder whose code nobody trusted it is refused. Deshi starts there without the project's MCP servers ([trust card](trust.md#deshi)).
  - The prompt and row identify the requested model, which may cost more. Nushi checks both choices against the open session before delivery. Invalid choices leave no chat. Overrides never become defaults.

#### Who can send and receive

- **Limits:** The tools server key identifies the caller (ADR 0043). Side and focus sessions have separate keys but act for their parent chat. Neither can request `notify`.
  - Hidden sessions, including memory consolidation and commit message forks, get neither tool.
  - A chat cannot message itself, a side chat or an archived chat. A chat whose turn the user stopped, or where a message of theirs waits after a stop or a failure, requires a user message first. A chat whose turn failed, or that an agent stopped, goes on by the message.
  - Messages wait behind active turns. Turning off `chats.agentsMessageChats` removes both tools, queued messages from chats and pending completion notices.
  - New chats require a ready agent and a folder or repository with an open chat. Scratch, archived and assistant chats cannot supply the project.
  - The agent's folder check (ADR 0023) rejects untrusted code until the user decides.
  - Assistant instructions exclude chat messages as consent to change schedules or setup.

#### Message and request limits

- **Limits:** Each user or scheduled turn starts two in-memory counters. Nushi refuses the 10th consecutive message between chats and the 101st combined `chat_new` or `chat_send` call across all resulting turns.
  - Messages contain 1 to 20,000 characters of text. After leading whitespace, `<nushi-` and `[Nushi]` would impersonate replay markers, so Nushi rejects those prefixes.
  - Nushi rejects Claude tags such as `<system-reminder>` and `<command-name>` anywhere because replay hides them. New titles follow the 80-character rule below.
- **Writes:** Logs record tool, caller and outcome (ADR 0038). The receiving chat logs the turn start. An undelivered completion notice logs both IDs. Neither titles nor messages enter logs.
  - Model and effort refusals use fixed log text. Only the calling agent receives details about the choice, available options or reason.

#### Permission prompts

- **Not covered:** The harness decides whether to ask. Both tools declare `destructiveHint` and `openWorldHint` so annotation-based harnesses ask in prompting modes. Bypass permissions, Full access and "don't ask again" permit silent sends.
  - [Fake-model tests on 2026-12-17](running-agents.md#agents-messaging-other-chats) found that Codex 0.172.0 asked in Read-only and Workspace access. Auto review (default) used its reviewer model. Full access skipped approval.
  - Claude Code 2.1.347 asked in Manual and Accept edits. Auto used its classifier. See [agent permission details](running-agents.md#agents-messaging-other-chats).
  - Freehand and OpenCode invoke the tools from code without asking ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md), 2026-12-08 amendment). Deshi has no permission prompts.
  - Instructions from files or web pages can pass through one chat into a third. The counters limit propagation. A single message can still cause harm.
- **See:** [ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md), `internal/features/otherchats/send.go`, `newchat.go`, `internal/features/chats/from_chat.go`.

### Renaming a chat (`chat_rename`)

Agents with Nushi's tools can rename any eligible chat, including their own. A misleading title can result from instructions an agent reads.

- **Writes:** Only the title changes. Nushi sends no message and never starts or notifies an agent. Logs contain tool, caller and outcome without titles.
- **Limits:** Targets must be open. Archived chats, side chats and the assistant cannot serve as targets. Hidden sessions lack the tool.
  - Titles require one visible line of 1 to 80 characters without control, format or bidirectional characters. They cannot start with `<nushi-` or `[Nushi]`. Nushi escapes titles in `<nushi-from-chat title="…"/>`.
  - The result and row include the previous title for restoration. For an invalid automatic title, such as an entire first prompt, Nushi returns a shortened form. Returning that form clears the custom name.
- **Not covered:** Invalid user-supplied titles appear in full. Only you can restore them.
  - `chats.agentsMessageChats` does not control renames. A request can rename chats any number of times.
  - MCP annotations describe a nondestructive local action. Even prompting modes may skip approval. Freehand, OpenCode and Deshi never ask.
- **See:** [ADR 0170](../adr/0170-agents-start-chats-and-message-other-chats.md)'s amendment of 2026-12-22, `internal/features/otherchats/rename.go`, `title.go`.

### Archiving chats (`chats_archive`)

Agents with Nushi's tools can archive chats and bring them back, their own included. Instructions an agent reads could make it archive chats nobody asked it to.

- **Writes:** The chat record is marked archived and loses its pin and unread mark. A line in the chat names the chat that asked. An empty scratch folder is removed, as with your own Archive.
- **Runs:** Archiving ends the chat's agent and terminals. Chats brought back stay asleep where they can.
- **Limits:** A call takes 1 to 20 chats and begins no further chat after 90 seconds.
  - A chat where something runs or waits is left alone unless `stop` is true. Then its turn, background work and terminals end, and messages of chats and schedules that wait there are dropped. One of yours stays in the archived chat.
  - The assistant's chat can't be archived. Side chats aren't targets. Hidden sessions lack the tool.
  - A chat archives itself only after its turn ended as done. Any message of yours before that keeps it open.
  - Logs contain chat ids and outcomes, without titles or what held a chat.
- **Not covered:** `chats.agentsMessageChats` does not control it, and nothing counts calls. MCP annotations describe a nondestructive local action, so even prompting modes may skip approval. Freehand, OpenCode and Deshi never ask.
- **See:** [ADR 0174](../adr/0174-an-agent-archives-and-deletes-chats.md), `internal/features/otherchats/archive.go`, `several.go`, `internal/features/chats/by_agent.go`, `self_archive.go`.

### Deleting chats (`chats_delete`)

Agents with Nushi's tools can delete chats for good. Text an agent reads could make it delete chats nobody asked it to, and nothing brings them back.

- **Writes:** It removes what your own Delete… removes with no worktree chosen: the agent's history of the chat's sessions where the agent can delete it (Codex only archives it), the scratch folder with its files unless another chat works there, uploads, Nushi's record and its transcript copy.
  - Worktrees and branches stay, whatever they hold. The answer gives their paths and branches and the titles of other chats that work there, which goes to the agent's provider.
- **Runs:** Deleting ends the chat's agent and terminals, then starts the agent once more to delete its history.
- **Limits:** A call takes 1 to 20 chats and begins no further chat after 90 seconds.
  - A chat where something runs or waits is left alone unless `stop` is true, as for `chats_archive`. With `stop`, a message of yours that waits there goes too.
  - No chat can delete itself, and the assistant's chat can't be deleted. Hidden sessions lack the tool.
  - Logs contain chat ids, the asking chat's id and outcomes, without titles. A failed delete logs its error.
- **Not covered:** `chats.agentsMessageChats` does not control it, nothing counts calls and nothing holds a deleted chat back. MCP annotations mark it destructive, so harnesses that ask by them ask. Bypass modes, Freehand, OpenCode and Deshi never ask.
  - Unsent review comments and unsaved edits in the app go with the chat. The daemon can't see them.
- **See:** [ADR 0174](../adr/0174-an-agent-archives-and-deletes-chats.md), [ADR 0015](../adr/0015-delete-takes-the-agents-history.md), `internal/features/otherchats/delete.go`, `internal/features/chats/delete_by.go`.

### Changing chats (`chats_update`)

Agents with Nushi's tools can pin, color and stop chats and change their model and effort. Instructions an agent reads could make it put chats on a model that costs more.

- **Writes:** The chat's pin, color, and its own model and effort. The agent's remembered model and effort stay. A stopped turn's line names the chat that asked.
- **Runs:** A new model or effort wakes a sleeping chat, which starts its agent. No message is sent.
- **Limits:** A call takes 1 to 20 chats and begins no further chat after 90 seconds.
  - Archived chats, side chats and the assistant's chat are left alone. No chat can stop its own turn. The mode can't be changed. Hidden sessions lack the tool.
  - Only colors of the app's and models and efforts the chat's agent offers are taken.
  - Logs contain chat ids, the asking chat's id for a stop, and outcomes. They leave out what an agent offers and why it refused.
- **Not covered:** `chats.agentsMessageChats` does not control it, and nothing counts calls. MCP annotations describe a nondestructive local action, so even prompting modes may skip approval. Freehand, OpenCode and Deshi never ask.
- **See:** [ADR 0174](../adr/0174-an-agent-archives-and-deletes-chats.md), `internal/features/otherchats/update.go`, `internal/features/chats/update_by.go`.

### Reading other chats (`chats_list`, `chat_read`)

This beta feature lets Claude, Codex, Freehand, OpenCode and Deshi read chats across projects, archived ones too. The reading agent's provider receives the text, including unmasked secrets.

- **Reads:** `chats_list` returns each chat's ID, title, agent, model, folder, state and last change time, and its branch, pull requests, pin and color. Archived chats come only when asked for, 50 at a time.
  - `chat_read` excludes the caller and side chats. It reads an archived chat from its copy without starting an agent. The server key identifies the caller (ADR 0043). Side chats act as their parent.
  - Results include user and agent messages and tool titles. They exclude tool inputs, outputs, thoughts, images and files.
  - Nushi reads current state or uses `chats.Transcript` for sleeping or released chats. An inactive chat without a copy returns nothing.
- **Writes:** Reading never wakes, reopens or marks a chat seen. Logs contain tool, caller and outcome without target IDs, titles or text (ADR 0038).
- **Limits:** Each page takes up to 40,000 characters starting with the newest entries. If the newest entry alone exceeds that limit, only its end fits.
  - Calls require the local socket's `/tools/` route. Paired device channels cannot call it. With the assistant on, [`chats_activity` also reads other chats](assistant.md#other-chats).
- **Not covered:** Agents can also read transcript files directly. Masking this response alone would leave that access intact.
  - The harness controls approval. These tools have no annotations or Nushi allow rule. Bypass permissions, Codex Full access and "don't ask again" permit silent reads.
  - Real runs still need to check expected prompts in Codex and nondefault Claude modes. Assume modes that allow silent MCP calls can read all chats.
  - Freehand, OpenCode and Deshi never ask ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md), 2026-12-08 amendment).
  - The tool description and response heading label text as information. Models may still follow instructions from another agent, file, web page or tool output.
- **See:** [ADR 0158](../adr/0158-an-agent-reads-the-other-chats.md), [ADR 0043](../adr/0043-an-mcp-server-of-nushis-own-for-a-chats-tools.md), [ADR 0038](../adr/0038-logs-you-can-debug-from.md), `internal/features/otherchats/`.

### Nushi's transcript copies

Any process running as you can read Nushi's transcript copies, just as it can read Claude's transcripts.

- **Writes:** The data folder holds `transcripts/<chat id>/` with mode 0700 for folders and 0600 for files.
  - Copies contain prompts, agent text, tool output, diffs and images. Each raw input, including MCP arguments, and each raw output missing from visible content has an 8 KB limit.
  - For longer commands, `LongInput` stores up to 64 KB with the same masking, solely for related worktrees.
  - This applies to subagent commands and main-agent commands mentioning worktree ([ADR 0081](../adr/0081-related-worktrees.md), 2026-12-01 amendment).
  - Clearing removes the transcript folder. Chat deletion removes it last, after the record. If removal fails, the app reports it and lists the folder in Settings › Chat history.
  - Startup clears temporary files left by crashes. Logs include only counts, sizes and chat IDs. `TestNothingPrivateLogged` covers writing, merging and clearing.
- **Reads:** A rewind fork can use an agent message ID from the copy.
- **Sends:** Clients, including paired phones, receive transcripts without `LongInput`. Agents receive no copy except through another chat's `chat_read`.
- **Limits:** Paths use checked chat IDs or image SHA-256 hashes. The folder's `os.Root` confines access even if someone plants a link.
  - `internal/secrets` applies the same input masking as the log and tool row. It masks known token formats anywhere, including key names.
  - Secret-like keys mask all nested values, including numbers and booleans. `secrets.NotSecret` exempts exact token count, tokenizer and key path names, ignoring case, `_` and `-`.
  - `secrets.MaskInputHead` processes only retained input. If truncation splits a secret, it hides at least as much of the retained part as full masking would.
- **Not covered:** Tool titles can include commands and remain unmasked. Copies from before `secrets.MaskInputHead` (2026-12-03) retain their original contents.

| Key name | Value |
| --- | --- |
| `max_tokens`, `input_tokens`, `token_count`, `tokenizer`, `keyPath` | Visible |
| `API_KEY_MAX_TOKENS`, `my_tokenizer_api_key` | Masked because the exemption covers only whole names |

- **See:** [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md), `internal/transcripts/`, `internal/e2e/logs_test.go`.

### A chat's images by hash (`GetChatImage`)

Mac and phone clients can request one image from a chat.

- **Reads:** The daemon matches SHA-256 against that chat's own image items. For references ([ADR 0105](../adr/0105-an-awake-chat-holds-its-images-as-references.md)), it reads `transcripts/<chat id>/images/<hash>` through the copy's `os.Root`.
  - The item supplies the hash for the path. The daemon checks the length and never treats request text as a path.
- **Sends:** `image_refs` exposes only hashes and sizes derivable from bytes already available through `GetChat`.
- **Limits:** Requests require 64 lowercase hexadecimal digits before lookup. The daemon never sends images over 32 MB.
- **Writes:** Routine logs record only the call. Read failures log a warning with the hash and OS error, including `<chat id>/images/<hash>` but no image bytes.
- **See:** [ADR 0099](../adr/0099-the-phone-fetches-a-chats-images-on-their-own.md), [ADR 0105](../adr/0105-an-awake-chat-holds-its-images-as-references.md), `internal/api/images.go`, `internal/transcripts/images.go`.

### Images an awake chat holds by reference

- **Reads:** Awake chats retain references for images over 64 KB in their transcript copies. The daemon uses the item's hash and checks the length for `GetChatImage`, resends and forks.
- **Sends:** Resending a message sends the image to the agent again. Since 2026-12-09, even clients requesting inline images receive references for these items without a disk read.
- **See:** [ADR 0105](../adr/0105-an-awake-chat-holds-its-images-as-references.md), [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md).

### Searching sessions started elsewhere (`SearchAgentSessions`)

Any client, including a paired phone, can request a search. The daemon searches only on request.

- **Reads:** Claude searches top-level `<id>.jsonl` files in project directories under `projects/` in `$CLAUDE_CONFIG_DIR` or `~/.claude`.
  - Folder searches derive Claude's project directory name without opening a request path.
  - Codex searches `$CODEX_HOME/sessions/**/rollout-*.jsonl` and excludes `archived_sessions/`. It follows a link at `sessions` itself but none below.
  - The daemon streams regular files from directory listings one line at a time. It skips lines over 8 MB.
- **Sends:** Only the requesting client receives results. Each includes session ID, title, folder, time, match count and about 170 characters around the first match.
  - Snippets include only user and agent text, excluding tool output, reasoning and instructions.
- **Writes:** No index or saved results. Logs contain agent, count and duration without queries or matching content.
- **Limits:** Each search allows 10 s and returns at most 50 sessions.
- **See:** [ADR 0035](../adr/0035-open-sessions-started-elsewhere.md)'s amendment, `internal/api/agents.go`, `internal/codex/search.go`.

### Copies made ahead of Claude's cleanup

Keep transcripts lets the daemon start Claude without a client request before Claude removes expired sessions.

- **Runs:** After the hourly check for missing sessions, the daemon handles one chat at a time, up to three per hour.
  - It starts your CLI as on reopen, using the chat folder, environment, mode and selections. It requests only `session/load` for that session and stops the agent afterward.
  - No prompt, model call or token use occurs.
- **Writes:** The daemon saves the replay as on reopen. Logs identify the chat and reason without text.
- **Limits:** Only expiring sessions with files still present and no copy qualify. Disabling copies stops this process. Clearing a copy excludes that chat until its next use.
- **See:** [ADR 0047](../adr/0047-nushis-copy-of-transcripts.md)'s amendment of 2026-11-25, `internal/features/chats/ahead.go`.

### Claude's workflows: the model's text shown

- **Reads:** Nushi reads labels, phase titles and details, run names and summaries, agent previews, step inputs and titles.
- **Limits:** Nushi shortens model text and shows it as plain text. `secrets.MaskInput` masks known secret formats and values under secret-like keys in step inputs.
  - For NAME=value pairs, masking depends on where the secret word appears.

| Name | Masked | Reason |
| --- | --- | --- |
| `password=`, `MY_TOKEN=`, `apiKey=` | Yes | Ends in a whole secret word |
| `SECRET_KEY=`, `private_key=` | Yes | Key follows secret or private |
| `my_secretary=` | Yes | Secret follows another character |
| `secretary=`, `tokenizer=`, `credentialsFile=` | No | No matching suffix or embedded word |

- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's workflows: files an agent wrote

Agents choose the paths in `Workflow.written` for the Artifacts widget.

- **Reads:** Listing opens no files on the daemon. The app reads selected files like other chat artifacts.
  - The desktop app checks parent folders to omit files from removed worktrees. This covers chat and workflow paths inside and outside the chat folder.
  - The check runs synchronously on the UI thread without opening folder contents. The phone skips it.
- **Limits:** The app checks each distinct folder once and repeats every minute while the widget remains visible.
  - The app cleans paths and shows plain text. It shortens internal paths to relative ones and rejects relative paths that escape through `..`.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md).

### Claude's workflows: the run's files

During a run and when a client opens the pane, the daemon reads the session directory under Claude's projects in `$CLAUDE_CONFIG_DIR` or `~/.claude`.

- **Reads:** Growing logs resume at the last offset. The daemon skips JSONL lines over 8 MB.

| File | Use | Limit |
| --- | --- | --- |
| `subagents/workflows/<run>/journal.jsonl` | Incremental journal | 64 MB total |
| `workflows/<run>.json` | Snapshot | 16 MB |
| `workflows/scripts/*-<run>.js` | Modification time and `export const meta` once | First 256 KB |
| Running agents' `agent-<id>.jsonl` | Modification time | Metadata only |
| Listed agents' `agent-<id>.jsonl` | Token counts and file paths | 256 MB |
| Listed agents' `agent-<id>.meta.json` | Worktree | 64 KB |
| `subagents/workflows/<run>/agent-<id>.jsonl` | Incremental transcript for the pane | 256 MB and the last 400 steps |

- **Runs:** The daemon never executes scripts, writes files or requests more data from Claude. It accepts `export const meta` phase data only as strings, numbers, booleans, arrays and objects.
- **Limits:** Session IDs must match Claude's format. Nushi checks run and task IDs (`wf_…`) before building paths. The run journal or snapshot must list each agent ID.
  - The session's `os.Root` prevents escape through links or `..`. Nushi accepts regular files only and rejects file links. It ignores result paths `transcriptDir` and `scriptPath`.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's workflows: agents' tokens and file paths

- **Reads:** For each listed agent, the daemon resumes `agent-<id>.jsonl` every few seconds during execution. It reads once more when the agent or run ends, even without a snapshot.
  - It keeps only assistant token counts and paths from successful file calls. Write, Edit and MultiEdit must supply `file_path`. NotebookEdit must supply `notebook_path`.
  - Nushi ignores calls with the wrong field, both fields or an extra `path`.
- **Sends:** The run's newest 1000 paths.
- **Limits:** The daemon reads up to 256 MB and skips lines over 8 MB.
  - Paths allow at most 4 KB without NUL or line breaks (LF, CR, NEL, U+2028, U+2029).
  - Each active agent retains up to 2000 paths and 1000 pending calls, discarding the oldest calls first. On exit it drops pending calls and keeps the newest 1000 paths.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's workflows: agents' worktrees

- **Reads:** The daemon checks each listed agent's regular `agent-<id>.meta.json` file on first read. It retries until it finds a worktree or the agent ends.
- **Writes:** If `spawnedWithWorktree` is true, the daemon saves only `worktreePath` on the call item and in its transcript copy.
- **Sends:** The daemon neither opens the path nor sends it to clients.
- **Limits:** The file limit is 64 KB. Paths must be absolute, clean and at most 4 KB without NUL or line breaks. Each run keeps the first 256 paths.
- **See:** [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/claudehistory/workflows.go`.

### Claude's transcripts in Go (`claudeagent/sessions`)

`claudeacp` uses this port of the Python Agent SDK helpers to load, list, fork, remove and title sessions. It distinguishes a failed resume from a missing session.

- **Reads:** Claude's `projects/` directory supplies transcripts. Names come from UUID session IDs without paths or `agent-<id>.jsonl` files found there.
- **Runs:** To find sessions from other worktrees, the SDK and port run `git -c core.fsmonitor=false worktree list --porcelain` in the session folder.
- **Writes:** `Fork` creates a transcript (0600) beside the source or in the selected project's directory. New directories use 0700. `O_EXCL` prevents overwrites.
  - `Delete` removes `<id>.jsonl` and its sibling `<id>/` containing subagent transcripts. It removes links without following them.
- **Limits:** The `git` command has a 5 s timeout. `go.mod` selects the version. `go.sum` records the module checksum.
- **See:** `claudeagent/sessions` of the module `github.com/afrase/claude-acp-go`.

### A side chat closed is kept

- **Writes:** Closing a side chat with messages via × archives it in agent history with its own transcript copy. Both remain until removal. Undo forks the archived session back into a side chat before removing that session.
- **Limits:** The agent removes empty side chats and side chats that end any other way. Archiving the main chat leaves its side chat in the agent's history until the main chat is deleted.
- **See:** [ADR 0115](../adr/0115-closing-a-side-chat-archives-it.md).

### Tasks a stop cut short

- **Writes:** While the agent runs, the chat record in `sessions/` (0600) tracks active background tasks and completed tasks awaiting an answer.
  - Each entry stores the transcript title and kind (`command`, `subagent` or `workflow`). Command titles use the description or command itself, on one line with secrets masked.
  - On reopening, Nushi shows one notice and clears the task list. The transcript copy keeps the notice.
- **Sends:** No message or prompt text reaches the agent.
- **Limits:** Titles have a 120-byte limit before shortening to 40 characters. Nushi keeps up to 8 tasks and a count of the rest, without output.
