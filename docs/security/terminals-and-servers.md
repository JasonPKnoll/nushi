# Terminals, code blocks and dev servers

[Security notes](../security.md)

### Agents' dev server tools

On the Mac, Claude, Codex, Freehand, OpenCode and Deshi can use `preview_list`, `preview_start`, `preview_stop` and `preview_logs`.

- **Runs:** Tools select a named [launch file](#launch-files) entry. They accept no command text. Names follow ADR 0095 (64 bytes maximum, no NUL).
- **Sends:** `preview_logs` returns plain text, up to 500 lines and 32 KB. Refusals use fixed text. Only the agent receives errors quoting files or output. Nushi never logs agent input.
- **Limits:**
  - The tools declare no annotations. Under normal permissions, Claude and Codex ask before each call.
  - The permission card resolves commands exactly as the daemon does. `Item.server_command` quotes each argument and escapes control and bidirectional characters.
  - The card uses raw input to identify the entry. The visible input masks names that resemble secrets.
  - `tools.Decode` matches argument keys exactly, like the app. The row and card show the value the daemon checked.
  - Nushi keeps an entry hash per request until you answer. Refusal or cancellation discards it.
  - The first approval for a chat and name binds the next start to that entry. A changed or missing entry causes one refusal.
  - An invalid name makes every start in that chat count as "no entry" for that approval. This includes a mask without the original name, as on Codex.
- **Not covered:**
  - Permanent approval or Bypass lets agents start any entry without asking. An agent can write launch files itself, just as with equivalent Bash access.
  - Freehand, OpenCode and Deshi start entries without a prompt, card or hash check. Deshi has no permission prompts ([ADR 0068](../adr/0068-an-agent-opens-a-preview.md), 2026-12-08 amendment).
  - An OpenCode rule asking about `bash` does not cover `execute`. A script can still start a repository command.
- **See:** [ADR 0100](../adr/0100-agents-run-dev-servers-and-their-logs-show.md), [ADR 0095](../adr/0095-dev-servers-come-from-launch-files.md), `internal/features/servers`.

### Starting a dev server

On the Mac, ▶ in Servers starts a repository command. Agents and update restarts can also start entries.

- **Reads:** The daemon reads the [launch file](#launch-files) entry and the login shell's environment, including secrets.
- **Runs:** The daemon runs the program directly as you, without a shell, in a separate terminal session.
  - It adds `FORCE_COLOR` and `TERM`, then applies the entry's `env`. The row and the starter resolve the program using the same effective `PATH`.
  - `CheckCwd` checks `cwd` again immediately before execution.
  - The daemon adds `PORT` unless the entry specifies `noPort`. In that case it skips port probes.
- **Limits:**
  - The row shows the command. Its tooltip shows the folder and `env`. The row flags `NODE_OPTIONS`, `PATH`, `DYLD_*` and `LD_*` because they can change what runs.
  - The daemon rejects empty variable names and names containing `=` or NUL. An embedded equals sign could otherwise hide an override.
  - `StartServer` accepts a chat, entry name or position, and the hash from the row. It accepts no command.
  - The hash covers the command, arguments, `cwd`, `env`, port and `noPort`. If an agent or user changes the entry, refresh the list before starting it.
  - All five server RPCs, including `StopAllServers`, require the local socket (`macOnly`). Paired devices cannot list or start servers through those calls.
  - A port counts as free only if neither 127.0.0.1 nor ::1 accepts a connection.
- **Not covered:** Any listener on the port can signal readiness. Nushi does not check process ownership. An agent's `show` already opens any loopback page (ADR 0100).
- **See:** [ADR 0098](../adr/0098-the-daemon-runs-a-folders-dev-servers.md), [ADR 0100](../adr/0100-agents-run-dev-servers-and-their-logs-show.md), `internal/features/servers`.

### Dev servers started again after an update's restart

A Mac update can restart running servers without asking again (issue 71). Running servers still prevent automatic idle restarts (ADR 0056).

- **Writes:** On shutdown during an update request, the daemon writes `servers-kept.json` in the data folder (0600).
  - Each record contains the folder, chat, entry hash and name. Unnamed entries use file and position.
  - Records exclude commands, environments and output. Logs contain counts and kinds only.
- **Reads:** At startup, the next daemon reads and removes the file. It accepts at most 256 KiB and timestamps within 2 minutes either side of startup.
- **Runs:** Restarts follow the same checks as ▶, including `CheckCwd`, program resolution and port checks. They open no tabs. Prior approval also covers an unchanged entry an agent started.
- **Limits:**
  - The app requests restart while the update bar shows. This covers Restart now and Restart daemon. The request expires 15 seconds after the last renewal.
  - Without an update request, ordinary restarts and logout write nothing. Crashes and app deletion also leave no new record.
  - An unarchived chat must still use the folder. The daemon prefers the original chat, then the first eligible chat in that folder.
  - The hash must match. `trust.Service.Check` must return no card for that agent. Unknown agents and failed checks count as untrusted.
  - The row explains a changed entry or trust failure.
- **Not covered:** Logout or shutdown during an update request looks like Restart now. The same 2-minute limit applies.
- **See:** [ADR 0098](../adr/0098-the-daemon-runs-a-folders-dev-servers.md), [ADR 0056](../adr/0056-the-daemon-restarts-itself-when-idle.md), `internal/features/servers`.

### Launch files

Reading `.agents/launch.json` and `.claude/launch.json` never executes a command, opens a preview or sends data.

- **Reads:** Nushi parses regular files into typed entries through the folder's `os.Root`. If a worktree has neither file, Nushi checks the main checkout through its own `os.Root`.
- **Limits:**
  - Each file can contain up to 1 MiB.
  - `cwd` must resolve to a directory inside the folder. Nushi checks this during parsing and again with `CheckCwd` immediately before execution. On Windows a `cwd` from a drive's root without a drive (`\x` or `/x`) is refused: it names a folder at a drive's root, outside the project, not one in it.
  - Browser-style IDNA and numeric IPv4 handling normalize the `url` host. Full-width localhost cannot bypass the bare-origin rule.
  - Nushi reads only two booleans from `"nushi"`, `noPort` and `noTab`.
  - Names outside this pattern work only by row index.

    ```
    ^[A-Za-z0-9][A-Za-z0-9:_.-]{0,63}$
    ```

  - Errors use fixed text without file contents. Syntax errors report only line and column.
- **See:** [ADR 0095](../adr/0095-dev-servers-come-from-launch-files.md), `internal/launchfile`.

### What a terminal's output can do

Terminal output can come from untrusted sources such as SSH hosts, curl or remote logs.

- **Sends:** Nushi ignores title queries (CSI 20/21 t) and clipboard reads (OSC 52 `?`). Output receives no readable reply.
- **Writes:** A focused terminal accepts OSC 52 clipboard writes for tmux and nvim yank.
- **Limits:** The server logs drawer has no clipboard access (ADR 0100).
- **See:** [ADR 0022](../adr/0022-the-daemon-owns-terminals.md), [ADR 0100](../adr/0100-agents-run-dev-servers-and-their-logs-show.md), `app/lib/terminals/terminal_session.dart`.

### Running a code block

On the Mac, ▷ runs the shell block you click. Check the command first. Output can contain secrets.

- **Runs:** Only your click sends the block you see to your login shell in the chat folder or worktree. Nushi strips a leading `$ ` or `% ` prompt. Shell history, aliases and functions apply.
- **Reads:** The app reads OSC 133 markers in terminal output to locate the start and end of the result.
- **Sends:** When a run ends on its own, the composer shows a card with the command, exit status and line count. Select ✕ to discard it.
  - Only sending a message shares the command and up to the last 400 lines (32 KB). The output follows your text without masking.
  - The message uses bare `<bash-input>`, `<bash-stdout>`, `<bash-stderr>` and `<bash-exit-code>` tags (ADR 0084 amendment).
  - Running commands and commands stopped with ✕ or ⌃C (exit 130) send nothing.
- **Limits:**
  - Nushi hides ▷ for bidirectional overrides or control characters except tabs and newlines. These can reorder text or simulate keys such as ⏎, ⌃C, ⌃U or Escape.
  - Tabs and multiline blocks use bracketed paste. Bash receives lines individually.
  - Nushi reuses the last tab for the block or the panel tab only at a shell prompt. Otherwise it creates a hidden tab.
  - Nushi never reuses a `!` terminal. It lacks a shell prompt and can hide a running SSH session or REPL.
- **Not covered:** Programs can forge OSC 133 markers. The app may report completion early or capture the wrong output range.
- **See:** [ADR 0084](../adr/0084-a-code-block-runs-in-your-terminal.md).

### A command's terminal

In the desktop composer, send a message beginning with `!` or select Run to execute a command. Agents cannot trigger this action. Phone and side chat composers omit command mode.

- **Runs:** `OpenTerminal` with `command` (API 143) starts `<shell> -l -c <command>` in a new PTY in the chat folder or worktree.
  - Windows uses the default profile's shell with `-Command`, `/d /s /c` or `-c`. PowerShell is the fallback.
  - Commands run as you without sandboxing or agent permission checks. The environment excludes `NUSHI_*` and `NUSHID_*` from the daemon but includes login shell secrets.
  - These settings disable pagers so commands such as `git log` print in full and exit.

| Variable | Value |
| --- | --- |
| `PAGER` | `cat` |
| `GIT_PAGER` | `cat` |
| `MANPAGER` | `cat` |
| `SYSTEMD_PAGER` | empty |

- **Sends:** The app tracks output and sends it unmasked in bare tags only with your next message. It includes up to the last 400 lines (32 KB). Stopping with ✕ or ⌃C (exit 130) sends nothing.
- **Limits:**
  - Nushi rejects spaces alone, invalid UTF-8 and commands over 65,536 bytes.
  - To prevent hidden keystrokes, Nushi rejects control characters except tabs and newlines, as Claude Code does for `!`.
  - Like ▷, it rejects Unicode `Bidi_Control` characters, including the Arabic letter mark U+061C, to prevent misleading text order.
  - Logs record only whether a terminal has a command. The session ends with the command.
  - Daemon restart waits for the command. After restart a plain shell replaces it. Nushi never reruns it automatically.
  - The app closes finished terminals unless you opened one from its card or saw its tab in the open panel.
  - ✕ removes the card and sends ⌃C to a terminal you saw. For an unseen terminal it disconnects the terminal and kills remaining processes after a short grace period.
  - This prevents programs that ignore ⌃C, such as less, SSH or a REPL, from continuing unseen.
- **Not covered:** Any token holder or paired device can open a command terminal. These clients already have interactive terminal access (ADR 0022).
- **See:** [ADR 0148](../adr/0148-a-message-starting-with-bang-runs-a-command.md), [ADR 0022](../adr/0022-the-daemon-owns-terminals.md).

### Command cards in the transcript

The transcript renders `!` command tags as cards. Output can imitate those tags.

- **Not covered:** A crafted file printed with `cat` can include closing tags, a blank line and another command's opening tags.
  - Your message can then show a second card for a command you never ran (`! rm -rf ~`).
  - Nothing executes. The agent receives the same bytes regardless of rendering, as with Claude Code's `!`.
- **See:** [ADR 0148](../adr/0148-a-message-starting-with-bang-runs-a-command.md).

### Launch file watcher

- **Reads:** `internal/launchwatch` checks size, time and inode to signal changes. The Servers menu reads file contents separately.
- **Limits:**
  - The watcher covers both files, their parent directories and the project folder for the last eight folders listed in Servers.
  - macOS uses kqueue vnode events on `O_EVTONLY` handles. Linux uses inotify. Windows has no watcher.
- **See:** [ADR 0095](../adr/0095-dev-servers-come-from-launch-files.md), `internal/launchwatch`.

### Stopping dev servers and the process record

On the Mac, the daemon records processes for cleanup after a crash. Matching both PID and start time protects unrelated processes that reuse a PID.

- **Writes:** While servers run, `processes.json` in the data folder (0600) records process IDs, groups and start times.
  - The record also covers processes a normal agent stop would end. The daemon samples them at agent startup and every minute.
  - This includes the agent process group and all descendants for agents that stop by signal (OpenCode).
- **Runs:** The daemon sends SIGTERM to the foreground group, disconnects the terminal and ends remaining processes it observed there. This includes children that left the session with `setsid`.
  - After a crash, the next daemon stops matching server and agent processes. It applies the same checks to legacy `servers.json` records.
- **Not covered:** Claude and Ante background commands with separate groups survive normal stops and stay outside the record (ADRs 0032, 0130). New processes since the last sample can also escape cleanup.
- **See:** [ADR 0098](../adr/0098-the-daemon-runs-a-folders-dev-servers.md), [ADR 0032](../adr/0032-idle-chats-sleep.md), [ADR 0130](../adr/0130-claudes-task-status-ends-a-background-command.md), `internal/features/servers`.

### Dev server output and logs

Mac server output can contain secrets and escape sequences. The daemon keeps it only in memory.

- **Sends:** `WatchServerLog` streams to the local app only (`macOnly`).
- **Limits:**
  - Running servers use terminal scrollback. For 5 finished servers per folder, the daemon retains the last 256 KB of raw output per server.
  - Each row also has up to 200 lines of plain text (32 KB).
  - The read-only drawer ignores links and escape actions against the app. It has no clipboard access (ADR 0100).
- **Writes:** Logs include only IDs, PIDs and counts. They exclude names, commands and output.
  - Because refusal messages quote entries, only the refusal kind reaches the log (`StartError`, `tools.Logged`).
- **See:** [ADR 0098](../adr/0098-the-daemon-runs-a-folders-dev-servers.md), [ADR 0100](../adr/0100-agents-run-dev-servers-and-their-logs-show.md), `internal/features/servers`.
