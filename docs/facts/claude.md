# Claude facts

## Go agent

Nushi switched to `nushid claude-acp` on 2026-11-04 ([ADR 0066](../adr/0066-claude-through-nushis-go-agent.md)). The repo pins `github.com/afrase/claude-acp-go` v0.9.5. The user supplies Claude Code through `CLAUDE_CODE_EXECUTABLE`. Check the startup log for the CLI version.

The original compatibility tests replayed 33 runs of `claude-agent-acp` 0.94.0. The 2026-11-25 recordings cover 39 runs of the Go agent with Claude Code 2.1.331. These tests used the real CLI with a fake Messages API and temporary homes. See `internal/features/chats/testdata/claude-parity` and `internal/features/chats/testdata/claude-adapter-load`. Later observations name the CLI version where it matters.

### Process and sign-in

The agent starts one `claude` process per session. Piped stdout selects noninteractive mode without `-p`. Chat sessions use stream JSON in both directions, partial messages, user message replay and `--setting-sources=user,project,local`. They never use `--bare`.

`--session-id` matches the ACP ID so `claude --resume` can open the same transcript. The agent removes `CLAUDECODE` and `NODE_OPTIONS` and sets `CLAUDE_CODE_ENTRYPOINT=sdk-cli` and `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS=1`. The CLI, hooks and stdio MCP servers normally share the agent's process group. Bash commands lead separate groups.

On Windows, Claude Code 2.1.317 returned valid JSON from `claude auth status --json` even when signed out. It exited 1 with `"loggedIn": false`. `claude.SignedIn` reads the answer regardless of exit status.

## History and session identity

Claude derives the project directory from the resolved working path in NFC. Each UTF-16 unit outside ASCII letters and digits becomes `-`. Paths longer than 200 characters use a truncated name with a base-36 hash. `CLAUDE_CONFIG_DIR` moves the projects directory.

Claude creates a transcript only after a message. The default `cleanupPeriodDays` is 30. The project directory and `memory/` can survive transcript deletion.

- An early CLI exit during resume can mean a startup failure. The Go agent returns `-32002` only if it cannot find the transcript in that case. `claudehistory.Local.HistoryGone` also checks that it can read the history directory before concluding the file is gone.
- Wait for Claude to exit before deletion. In tests, closing an open session after deletion recreated a roughly 700-byte stub.
- Two processes can write the same transcript. A terminal resume saw both turns, but the open chat missed the terminal's turn. A listing across all directories also missed sessions that a directory-specific query found.
- After the trust prompt, the CLI writes `$CLAUDE_CONFIG_DIR/sessions/<pid>.json`. Match `pidDomain` and process start time as well as the PID. On Linux, a clock adjustment can shift `procStart`. The 2.1.325 Windows bundle uses `procStartFt` instead. The Windows format came from source inspection only.

### What replay restores

`session/load` resumes with `--resume=<id>`. The reader follows the last message's chain and restores parallel tool results from side branches. Claude assigns UUIDs to user messages. Model messages and tool calls keep their API IDs. Replay omits usage, permission prompts, questions and some local output. Nushi reapplies the chat's model and effort (ADR 0060).

Nushi hides `[Request interrupted by user]` and `[Request interrupted by user for tool use]` because the chat already shows Stopped. History search also skips command output and skills that Claude invoked itself. In 2.1.331, an automatic skill had a `<command-name>` without a leading slash.

Claude Code 2.1.310 captured the Git branch at session creation, even before the first prompt. After a rename, Claude once tried to push the old branch. Nushi sends the rename notice before the user's text. Claude stores both blocks in one message. Nushi removes the notice on replay.

### Move, rewind and take back

[Move](../adr/0014-moving-a-chat-forks-it.md) finds the source transcript across project directories and writes a fork in the requested directory. [Rewind](../adr/0020-rewind-through-a-vendor-fork.md) uses `_meta.jetbrains.air.fork = {version: 1, messageId}`. It keeps the last record of that message, even on another branch or before compaction.

Taking back a stopped prompt changes the active conversation in place. Tests used Claude Code 2.1.339 on 2026-12-09. The request `rewind_conversation` has no published schema in those notes. The agent checks for `rewind_replaces_restart_v1` in `initialize`.

- Ask `_session/takeBack` immediately after the cancelled response. The agent tries once. A pending subagent report can start another turn immediately. Retrying after `turn_running` could remove that report too.
- A successful rewind removes the prompt, partial reply and tool results from future model input. **File changes remain on disk.** A background subagent continued and reported into the revised conversation. The test did not cover background commands or workflows.
- Claude keeps the old records on a separate branch. A `last-prompt` record with `rewound`, `leafUuid` and `cutUuid` selects the new end. Resume and whole-session forks follow it. If the only prompt disappeared, `nothing_to_fork` tells Nushi to start a new session.
- For an unsent or dropped prompt, the agent can return `takenBack` without a rewind. This protects the preceding prompt. An unfamiliar response produces `kept` with `unknownReply`. Check the logged response keys before assuming what Claude removed.
- A title request can already contain the removed text. Taking back the prompt does not regenerate the title.

## Turns, permissions and commands

The Go agent tracks a prompt by its echoed UUID and the corresponding top-level `result`. Claude can combine queued prompts in `user_message_uuids`. An unrelated task result cannot finish the waiting prompt.

In 63 prompts with model calls across 38 recorded scenarios, background subagents never delayed the Go agent's answer. The retired adapter waited for them. Steering can still delay the answer. A `priority: "now"` message can interrupt streaming and produce two results. The agent waits for the result that covers the new message.

An idle event without a result after the turn starts means `no_result`. After cancellation, the agent waits for the next result or idle event, with a 30 s limit. A disconnect during a tool call can leave the transcript without a tool result.

### Tool updates and user input

A tool call can start with a generic title and empty `rawInput`. Later updates supply the input, title, locations and output. Each content update replaces the previous content. An edit diff can contain only the changed snippet. A metadata-only update can carry `_meta.claudeCode.toolResponse`.

- In Manual mode, a permission request refers to the preceding call. A suggested command rule can cover the exact command. If the suggestions also change mode, the agent omits the permanent choice because its label cannot explain that change.
- `AskUserQuestion` requires `elicitation.form`. Read `question_N` and `question_N_custom` in wire order. For one choice, extra text becomes `annotations` with `notes`. For multiple choices it becomes another answer. With no selection the text stands alone. An empty acceptance means "no answer".
- A question's form carries its `toolCallId`. An MCP server's form has none (claude-acp-go v0.9.5). An option's `preview` arrives unchanged in `_meta["_claude/askUserQuestionOption"].preview`. Claude Code 2.1.358 limits previews to one-choice questions and describes them as "rendered as markdown in a monospace box" (2026-12-25). Preserve lines and character widths, with or without a fence.
- Claude loads deferred MCP tools through `ToolSearch`. A `mcp__<server>__<tool>` call can receive its entire input in one later update. A 142 KB result on 2.1.312 became a file and a preview. The threshold remains unknown. `markdown_view` displays tags such as `<persisted-output>` literally so Markdown cannot hide the result.
- An informational notice can lack `messageId`. `claude.Harness.Notice` keeps it separate from the preceding message. In a 2.1.312 refusal test, Claude omitted the stopped text from history and retried under a new ID. Nushi folds its own copy as `stopped_by_safeguards` and excludes it from fork targets.
- A second refusal triggered a session-wide model switch. `PostModelSwitch` arrived before `model_refusal_fallback`. The new model can be absent from `initialize`. In that case the agent reports its ID without effort or fast options.

### Commands, plans and titles

Claude can return a successful result for a command it refuses in headless mode. On 2.1.314 it discarded the arguments too. An unknown command can reach the model as text. Use the advertised commands for the menu.

- Nushi handles `/plan` locally. It selects Plan mode and sends any following text, even when already in Plan mode. `/plan open` and `/plan share` only select the mode.
- Nushi sets `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` unless the user's environment already defines it. Task updates send the entire plan, sometimes twice. `planLocked` adds a card only when the list changes.
- `CLAUDE_CODE_REPORT_FINDINGS=1` lets `/code-review` use `ReportFindings` for up to 32 findings. Read the final input. The completion text can contain only the count. An ordinary review prompt can return prose.
- In 2.1.310, Ultracode required workflow support. Changing effort without `ultracode` could clear the session setting. The keyword in a human prompt could also enable workflows for that turn alone.
- Nushi's `!` command sends `<bash-input>`, output and `<bash-exit-code>` with the next message (ADR 0148). The 2.1.327 terminal handler could start a separate turn through `respondToBashCommands`. That observation came from source.
- In 2.1.346, a local command's synthetic output preceded its echo. The result repeated it. Compaction could replay it again with a new message ID but the same UUID. After v0.9.1 the agent suppresses duplicates. On reload, Nushi's copy supplies the output.
- Since v0.9.3, local commands do not trigger `generate_session_title`. A skill that calls the model counts. The fake API returned `{title: null}`. Nushi uses the first eligible prompt line until a title arrives.

## Context and compaction

The Context widget uses `get_context_usage`. It can run during a turn without adding a message. The old `/context` approach added 5–7k tokens per request and could influence the title.

- A summary on 2.1.331 made no token-counting requests. The first full query made 32 or 33 calls to `POST /v1/messages/count_tokens`. A later query made two. Summary counts are estimates and omit `messages`.
- Identify the conversation by `id: "messages"`. Several categories have `kind: "used"`. One live full response on 2026-11-27 also omitted the conversation. Nushi adds an empty row so the app can supply the count from usage. The cause remains unknown.
- The result's `modelUsage` covers the session and can include earlier models. A local command can return zero usage. Session cost in USD can change across processes.

### Why the meter changes size

On 2026-12-02, Opus 5.5 on 2.1.334 reported a model window of 1,000,000 throughout the test. The window in `get_context_usage` changed with the conversation. Version 2.1.331 returned 1,000,000 each time.

| Event on 2.1.334 | Window |
| --- | --- |
| Before the first model call | 1,000,000 |
| After the first call | 400,000 with a threshold of 367,000 |
| After a 380k request | 791,874 |
| After `/compact` | 400,000 |

The source was `experiment`. Signed-in accounts can differ. Since v0.8.3 the meter uses the context answer at startup, on model changes, before prompts and when the widget requests it.

### Changing the window with `/autocompact`

Tests used Claude Code 2.1.346 on 2026-12-14. `/autocompact` without an argument reports the current setting. The command runs locally.

- Use `auto` or at least 100k tokens. Examples include `300k`, `1m` and `200000`. A number below 1000 means thousands. Claude caps the effective size at the model limit.
- Percentages and `off` fail. Disable compaction through `autoCompactEnabled: false` or `DISABLE_AUTO_COMPACT=1`. Check `isAutoCompactEnabled`. The source `auto` alone does not mean disabled.
- The command writes `modelSettings` in the user's `settings.json`. Selecting `auto` keeps the key. A project or local override can still win. `CLAUDE_CODE_AUTO_COMPACT_WINDOW` takes precedence. The tests leave the file contents under that override uncertain.
- Query context again after the command. The process already knows the new size, but the command sends no usage update. Another running process did not detect the file change.

### What survives compaction

A reload starts at the latest summary. Nushi shows Compacted here and supplies older messages from its copy (ADR 0047). The summary can omit the prompt in progress because Claude preserves it separately.

On 2026-12-22, Claude Code 2.1.354 identified those messages by UUID in `compact_boundary` under `compactMetadata`. Version v0.9.5 follows `preservedMessages` and `preservedSegment` on load and remaps the IDs on fork.

## Background work

A completed Bash or Workflow call can mean that the task just started. Follow `_meta.claudeCode.task` on the original call. A foreground command also produced task events after about 3 s on 2.1.331. Check `is_backgrounded` before showing a background row.

| Action | Observed result |
| --- | --- |
| Cancel the parent turn | The Go agent sets `perTaskStopAffordance` so background work can continue. |
| Cancel a child session | `session/cancel` stops that subagent and withdraws its questions. The parent can continue. |
| Stop a command or workflow | `_session/stopTask` sends `stop_task` without a model call. Wait for status updates. |
| Close the session | On 2.1.334, Claude killed active tasks on shutdown. Resume did not restart them. |

### Commands and monitors

An unknown or finished task can return success from `stop_task` without any events. For a running task, tests on 2.1.331 showed `killed` followed by `stopped`. At idle, the model learned of the stop on the next prompt. During a turn, the notification could arrive after the foreground tool result.

Normal completion or failure can trigger Claude's own `task-notification` turn. Killing a process group externally produced `failed`. Claude's own stop produced `killed`. The status has no separate exit code. Read the summary or output file for the number.

On Windows (Windows 11, 2026-12-08, Claude Code's own background commands seen in a session) the output file is `<tmp>\claude\<project>\<session>\tasks\<id>.output`, written with the drive and backslashes: `<tmp>` is the temp folder (`%TEMP%`, as Node's `os.tmpdir` reads it) unless `CLAUDE_CODE_TMPDIR` is set, and its folder there is `claude`, with no uid, Node having no `process.getuid` on Windows.

A server once logged shutdown messages after `[killed]`. Commands can also print that line themselves. Nushi prefers task status (ADR 0130). If status is missing, it waits for the file to stop growing and checks for a matching live command where possible. A Monitor on 2.1.334 supplied no file. Its events could each start a turn.

On 2026-12-02, closing 2.1.334 killed a command, a Monitor and a subagent. The transcript omitted the termination events. Resume reported unfinished tasks without starting a turn. A notification already in the transcript could instead precede "No response requested." and the next prompt.

### Subagents

With `clientCapabilities.subagents`, the child session ID is the `agentId`. The Agent call stays on the parent. The child's `parentToolUseId` identifies that call. An idle child can lack a stop reason. A report can arrive as plain text without `SubagentHandback`.

- `SendMessage` can restart a finished agent with the same task ID and a new run ID. Its steps can still refer to the original Agent call.
- A foreground result can include `resolvedModel` even when the input omitted the model. Background totals arrive later in `task_notification`. Since v0.6.0 the Go agent attaches tokens, duration and tool count to the Agent call.
- Nested transcripts sit beside the others in `<id>/subagents/`. Use `toolUseId` and `parentAgentId` from `.meta.json`. The parent subagent receives its child's completion. Replay checks user messages, `queued_command` attachments and pending `queue-operation` records, including those of subagents.

### Workflow resume

The 2.1.331 recordings covered resume both before and after `session/load`. `Workflow({scriptPath, resumeFromRunId, args})` reused the run ID with a new task ID and tool call. A completed helper came from cache. A helper with changed arguments ran again.

- `<session>/subagents/workflows/<runId>/journal.jsonl` records starts and results by key. The test recorded no resume marker, despite what the 2.1.325 source suggested. An interrupted start can lack a result.
- `<session>/workflows/<runId>.json` can still describe the killed task until the new task finishes. Match `taskId` before using the snapshot. `claudehistory` uses the last assistant message for live token estimates and snapshot totals after completion. Neither source supplied cost.
- A completed workflow can start a notification turn. Its `runId` identifies the task in that event. A stopped workflow triggered no turn. Source inspection found no headless pause request on 2.1.331. The tests did not cover pause.

## Worktrees

Tests used temporary repositories without remotes. The session and workflow recordings used 2.1.331 on 2026-11-25 and 2026-11-26. The isolated subagent tests used 2.1.314 on 2026-11-02.

### Session directory and transcript location

| Operation | Working directory and history |
| --- | --- |
| `EnterWorktree` by name | Claude creates and locks `<cwd>/.claude/worktrees/<name>` on `worktree-<name>`. The transcript moves. |
| `EnterWorktree` by path | Claude enters an existing worktree without locking it. The transcript moves. |
| `ExitWorktree` | Claude restores the original directory, moves the transcript back and clears `worktree-state`. |
| `git worktree add` and `cd` in the main chat | Later Bash calls use the new directory. The transcript stays in the original project directory. |
| Fork into a worktree | The fork starts in the requested directory without the parent's relocation records or lock ownership. |

`EnterWorktree` kept the same session ID. ACP exposed the move through `_meta.claudeCode.toolResponse` with `worktreePath` and `worktreeBranch`. The transcript recorded `relocated` and `worktree-state`. Neither a changed `cwd` nor `gitBranch` alone proves relocation.

- An external path required one-time permission even when settings allowed the tool. Approval did not guarantee success. Claude refused a switch outside its managed directory from an active worktree session.
- Claude refused to remove a worktree it did not own. For a new worktree with uncommitted files, removal failed without `discard_changes: true`. The error produced no separate permission prompt.
- A combined Bash command containing Git failed Claude's isolation check. The same commands ran separately.
- A close could leave a lock with the old PID. A reload from the original directory resumed inside the worktree while it existed.
- When the worktree disappeared mid-session, Bash failed until `ExitWorktree` with `keep` restored the original directory. After removal and pruning while closed, reload used the original directory without warning. Claude continued writing to the transcript under the former worktree's project directory.

### Subagents and workflow helpers

Isolated subagents used `agent-<id>` under `.claude/worktrees/`. Sequential workflow helpers used `<runId>-<n>`. Both locked their worktrees while running. Claude removed unchanged worktrees and branches before the next prompt. Committed or uncommitted changes left the worktree and branch intact and unlocked.

A subagent's `.meta.json` recorded `worktreePath`, `worktreeBranch` and `spawnedWithWorktree`. After cleanup, `worktreeCleanlyRemoved` replaced those fields. A workflow helper's `.meta.json` could still name a deleted path. It omitted the branch and cleanup flag. The journal and snapshot identified the helper without its path.

A helper or subagent that created a worktree through Bash had no isolation metadata or lock. Its `cd` lasted one call. Check command input and absolute file paths in the helper transcript. The Go agent on v0.8.1 did not forward helper tool calls over ACP.

These tests did not establish behavior with remotes, custom worktree settings, parallel helper numbering or interrupted and resumed isolated helpers.

## MCP servers, skills and plugins

The scope tests used Claude Code 2.1.309–2.1.312 in October 2026. Server status and settings can depend on both the working directory and the main checkout.

### MCP scope and approval

| Scope | Source |
| --- | --- |
| User | `mcpServers` in `~/.claude.json` or `$CLAUDE_CONFIG_DIR/.claude.json` |
| Local | `projects[<project>].mcpServers` in the same file. Worktrees use the main checkout. |
| Project | `.mcp.json` in the working directory or an ancestor |

On Windows, Claude Code 2.1.317 spelled each `projects` key with forward slashes (`C:/work/app`), for trust (`hasTrustDialogAccepted`) and local servers alike. `claude.ConfigKey` gives a project's key in that form.

`claude mcp list` starts servers. Stored configurations and `claude mcp get` can expose environment and header values. A chat loads its servers at startup or reload. A project server marked Pending approval in the CLI connected in a headless test without a separate approval prompt.

- `enabledMcpjsonServers` in local settings needed terminal trust. `disabledMcpjsonServers` excludes project-file servers. `deniedMcpServers` applies across scopes. `disableClaudeAiConnectors` covers all connectors.
- `mcp_toggle` writes `projects[<project>].disabledMcpServers` in `.claude.json` even for a user server. The same key in a settings file had no effect. Enabling a server can return a connection error after the setting changes.
- With `--bare`, control requests on 2.1.310 ran without login, a model call, `SessionStart` or the project `apiKeyHelper`. The process recognized user and local servers. It missed plugin servers and signed-in connectors. The tests did not cover a live connector login.
- The 2.1.339 help documents `-` for stdin in `claude mcp add-json`. Inside a Claude Code session the command refuses stdin because the permission prompt cannot show the server. `claude mcp login` needs a terminal.

### Settings precedence

On 2026-10-29, tests with linked worktrees and subdirectories found this order for skill overrides, highest priority first. `claude.SettingsFiles` reads these files. Nushi edits only the first.

1. The main checkout's `.claude/settings.local.json`.
2. The working directory's `.claude/settings.local.json` if different.
3. The working directory's `.claude/settings.json`.
4. The user's settings.

In a subdirectory, the root's shared `settings.json` did not apply. An MCP rejection in any applicable file excluded that server.

- Claude 2.1.310 used `$CLAUDE_CONFIG_DIR/skills/<name>/SKILL.md` or the default `~/.claude/skills`. It searched `.claude/skills` up to the repository root. Outside Git it also checked ancestors. The directory supplied the name, even with a different front matter name.
- Claude did not discover `.agents/skills` directly. It followed links from `.claude/skills` to shared skills, including linked roots that Nushi's listing refuses (ADR 0052). `--add-dir` added skills. `permissions.additionalDirectories` did not.
- `get_skills_dialog` excludes commands and omitted built-in skills in these tests. `skillOverrides` accepts `on`, `name-only`, `user-invocable-only` and `off`. `disable-model-invocation: true` locks a skill to user invocation. Plugin skills follow the plugin.
- `claude plugin list --json` can include installations from other projects. Interpret `enabled` relative to the current directory. Without `--scope`, disabling a plugin once modified shared project settings. Version 2.1.334 also listed built-ins without `installPath`.

## Claude desktop's launch.json

Nushi reads `.claude/launch.json` through `internal/launchfile` (ADR 0095). The comparison uses the desktop 4.23118.0 bundle and [desktop documentation](https://code.claude.com/docs/en/desktop) as of 2026-11-06. Examples live in `internal/launchfile/testdata/docs`. CLI support remains unverified.

- Only the selected directory supplies the file. Both parsers accept comments and trailing commas. Desktop can salvage valid entries after a syntax error. Nushi rejects the file.
- `configurations` holds the entries. Desktop ignores unknown keys, including the `"nushi"` object in 18.35363.2. Nushi ignores `autoVerify`. Desktop matches the first name without regard to case.
- Desktop starts `runtimeExecutable` directly with `runtimeArgs`, then `program` and `args`. Without an executable it uses Node for a program. A URL alone attaches to an existing server.
- `${workspaceFolder}` and `${workspaceRoot}` expand in commands, arguments and `cwd`. They stay literal in `env` and `url`. Nushi checks that the directory exists inside the project at read time and again through `CheckCwd` before launch.
- Keep secrets out of this shared file. Nushi accepts only string environment values and rejects empty names or names containing `=` or NUL.

### URL and port selection

HTTP and HTTPS URLs cannot contain credentials. A local URL must be a bare origin and agree with any explicit port. Desktop recognizes `localhost`, `*.localhost`, `127.0.0.1`, `0.0.0.0` and `::1` after browser normalization. Desktop accepts `:0` in a URL. Nushi refuses it.

An explicit `port` wins, followed by the local URL's port, command detection and finally 3000 for a command. A remote attachment can have no port. Numeric zero, `""`, `false` and `null` leave the entry port unset. The string `"0"` fails. Nushi also checks inferred ports against 1–65535.

Desktop checks `env.PORT` before command flags such as `--port` and `-p`. An invalid environment value can stop detection. Desktop also searches command text for a port or localhost address.

`autoPort` requires a boolean. When absent, Desktop checks package scripts for a fixed port. Nushi defaults to automatic selection. A script with a fixed port can therefore start somewhere else. Nushi shares servers by folder across chats (ADR 0098).
