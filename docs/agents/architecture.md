# Architecture

See [`AGENTS.md`](../../AGENTS.md) for project rules.

## The parts

- The Go daemon `nushid` (`cmd/nushid`) owns chats, worktrees and terminals. It survives app restarts. External agents use the Agent Client Protocol (`github.com/afrase/acp-go`). Deshi runs inside the daemon (ADR 0173).
- The Flutter desktop app (`app/`) uses Connect RPC over a Unix socket with a client token. See `proto/nushi/v1/nushi.proto`.
- The phone runs the Flutter web build (`app/lib/phone_main.dart`, `app/lib/phone/`). The relay (`cmd/nushi-relay`, `relay/`) serves it and carries Noise traffic (`noiseconn/`). The daemon sends Web Push notifications.

## Layering

Declare interfaces in the feature that uses them (`internal/features/<name>`). `Start` in `internal/daemon` connects implementations using the caller’s `Leaves`. These cover shell and CLI access, processes, network, relay and keychain. Production uses `cmd/nushid/leaves.go`. End-to-end tests use `daemon/daemontest` fakes with the same startup path.

Each `Harness` implements the interfaces it needs from `features/chats/harness.go` without importing chats (ADR 0077). `updates.go` translates ACP updates and harness data into `model.AgentEvent` values. `applyLocked` in `apply.go` applies them to the chat.

depguard in `.golangci.yml` enforces two boundaries outside tests.

- Features cannot import agent packages, `knownagents`, `*trust` or `*skills`.
- Only `internal/api`, `knownagents`, `internal/daemon`, `internal/e2e`, `cmd/nushid` and `tools/claude-record` can import features.

Name packages for their purpose, such as `store`, `git`, `githubapi` or `keychain`. Avoid `adapters/`, `lib/`, `ports/` and `utils`. Keep reusable libraries outside `internal/`.

### Platform code

Declare native interfaces beside their callers, for example `speller.dart`, `alerts.dart` and `web_views.dart`. Keep platform channels and `dart:ffi` in `<capability>_macos.dart`, `<capability>_linux.dart` or `<capability>_windows.dart`. See [native import rules](../development.md#dart-and-protocol-checks) for `tools/native-edge`, `webview_flutter_wkwebview`, `dbus` and `url_launcher` (ADRs 0097 and 0104).

`main.dart` sets `Native` once with `linuxNative()`, `windowsNative()` or `macosNative()`. Tests substitute fakes.

| Daemon file | Scope |
|---|---|
| `foo_darwin.go` | macOS commands, sysctl and cgo |
| `foo_linux.go` | Linux without cgo (ADR 0101, `make lint-linux`) |
| `foo_unix.go` | Shared Unix calls with `//go:build unix` |
| `foo_windows.go` | Windows without cgo (ADR 0124, `make lint-windows`) |
| `foo_other.go` | Other platforms. Return `errors.ErrUnsupported` or a safe empty result. |

## Repository map

`cmd/nushid` contains startup (`leaves.go`) and dispatch (`subcommands.go`). Bridges use `ante-acp`, `pi-acp`, `pig-acp` and `freehand-acp`. Go agents use `claude-acp` and `codex-acp`. Chat tools use `tools-mcp`. The daemon also accepts `-login` and `-version`.

`internal/api` holds Connect handlers and `api.Version`. Generated clients and types live in `internal/gen` and `app/lib/gen`. `internal/e2e` tests the API with `daemontest`.

### Features in `internal/features/`

| Area | Packages |
|---|---|
| Sessions, turns, queue, worktrees and subagents | `chats` |
| Discovery, folder trust and extensions | `agents`, `trust`, `mcp`, `skills` |
| Assistant home, session rolls and consolidation (`dream.go`) | `assistant` (ADR 0168) |
| Schedule slots and run records | `schedule` |
| Pairing, devices and notifications | `remote`, including `push.go` |
| Integrations and chat tools | `jira`, `github`, `preview` (`show`, ADR 0068), `otherchats` (agents read, message and change other chats, ADRs 0158, 0170 and 0174) |
| Local services | `terminals`, `memory`, `servers` (ADR 0098) |
| Idle restart and releases | `restart` (ADR 0056), `updates` |
| Turn cost and account limits | `usage` (ADR 0136) |

### Agents and libraries

- `internal/knownagents` registers agents, feature implementations and capabilities (`capabilities.go`). `agentproc` handles processes and ACP connections. `toolcall` handles tools. `acptest` supplies fakes.
- Agent packages include `internal/claude`, `codex`, `omp`, `opencode`, `freehand`, `antigravity` and `ante`. The `pi` bridge uses `pi.Flavor` for Pi and PiG. `deshi` maps `github.com/afrase/deshi` events directly to chat events.
- Folder and skill support lives in `*trust`, `*skills` and `skillfile`. MCP integrations include `claudemcp`, `antemcp`, `codexmcp`, `deshimcp`, `freehandmcp` and `pigmcp`. `claudehistory` reads Claude sessions.
- Fix the Claude and Codex Go agents in their [library repositories](../development.md). `github.com/afrase/claude-acp-go` contains `claudeagent`, `claudeacp`, `sessions` and `claudetest` (`fakeapi`, `cmd/claude-tee`, `cmd/mcp-echo`, ADR 0066). `github.com/afrase/codex-acp-go` contains `codexacp`, `appserver`, `appserver/appservertest` and live tests (ADR 0142).

### Shared packages in `internal/`

| Task | Packages |
|---|---|
| State, preferences and events | `model`, `store` (legacy `settings.json`), `usersettings` (`User/settings.json`), `events`, `logs` |
| SQLite queries and migrations | `database` (`nushi.db` via `modernc.org/sqlite`, ADR 0136) |
| Transcripts, search and text export | `transcripts`, `textfind`, `chattext` (`chat_read` and assistant day files) |
| Assistant history, schedules and time | `gitstore`, `schedulefile` (`when`), `localzone` (`/etc/localtime` or Windows `time.Local`) |
| Integrations and formatting | `jiracloud`, `adf`, `githubapi`, `mdwrite`, `mcpserver`, `tools` (ADR 0043), `webpush` |
| File and launch configuration | `filewatch`, `launchwatch`, `launchfile`, `jsonsettings`, `folderfiles`, `folderlist` |
| File safety and paths | `atomicfile`, `filelock`, `filesave`, `regularfile`, `realpath`, `openflag`, `fileurl` (a path's `file:` URL and back) |
| Processes and resources | `procgroup`, `batchfile`, `procfs` (Linux `/proc`), `footprint`, `sysproxy` |
| Crash recovery | `proctree` tracks child processes and reads `Record` entries in `processes.json` at startup |
| Commands and output | `git`, `terminal`, `shellenv`, `ansi`, `tty`, `capped` |
| Credentials, masking and text limits | `keychain`, `secrets`, `plaintext` |
| Images | `imagesize`, `imagefit`, `projecticon` |
| Updates | `homebrew` (ADR 0109), `relayupdate` (`-update`, ADR 0149) |

### Dart packages

`packages/` contains streaming `markdown`, `noise` and `daemon_transport` (`remote_transport.dart` for the relay, `uds_transport.dart` for local sockets). `find` provides `Query` and incremental `Search` over a `Haystack` (ADR 0152). `diff_view` is a sibling pub package.

`sumi` separates the web-compatible document model (`package:sumi/core.dart`), widget (`package:sumi/sumi.dart`) and test kit (`package:sumi/testing.dart`).

### Tools and docs

| Area in `tools/` | Entry points |
|---|---|
| [Lint](../development.md#lint) | `lint`, `design-check`, `native-edge`, `flutter-ui`, `dartcheck`, `go-rules` |
| [CI](../development.md#ci) | `check`, `ci-changes.sh`, `test-shards`, `stress`, `twins` |
| Fixtures and comparisons | `claude-record`, `fakemodel`, `golden-diff` |
| Packaging | `webbuild`, `mermaid`, `icongen`, `check-bundle.sh`, `package-linux.sh`, `package-windows.sh`, `linux-channels.sh`, `linux-smoke.sh`, `windows-installer-smoke.ps1`, `release.sh`, `cask.sh` |

See [documentation conventions](conventions.md#docs) for `docs/`. Edit `wiki/` here. `.github/workflows/wiki.yml` publishes it from `main`. `make screenshots` uses invented data in `app/test/screenshots/` to generate `images/`. `.github/workflows/site.yml` publishes `site/` with `docs/images` and `docs/brand`. Leave `history/` frozen.

## The app's files

Put each view, part and state model in its feature folder under `app/lib/`. Examples include `chat.dart` in `chats/` and `dev_servers.dart` in `browser/`. Keep each `part` beside its library. Filenames must be unique across `app/lib/`. Avoid generic `widgets`, `state` and `common` folders. `app/test/` uses its own layout.

| Folder | Holds |
|---|---|
| (root) | `main`, `phone_main` and `flutter_ui` (the tools look for them there), `run_state`, `app_log` |
| `theme` | tokens and palettes only (`tools/design-check` exempts `theme/`) |
| `controls` | `controls` and its parts, menus, tabs, toasts, `widgets.dart`, `folder_button`, the shared `Find` and `FindBar` (`transcript_find`), `card_list`, `kept_scrolls`, what the Jira and GitHub lists share (`picked_list`, `start_work_row`) |
| `motion` | motion, the spinner, slides, `paced`, `drawn` |
| `text` | `plain_text`, `clock`, `fnv`, `text_width`, `path_name`, `live_text`, `line_counts` |
| `keys` | `keys`, `key_choice`, `key_rules`, `chat_keys`, `composing`, the `vim_*` bindings |
| `actions` | `acts`, `app_actions`, `palette` (⌘K), `run_action` |
| `native` | `Native` and its sets, `conventions`, desktop, window drag, back swipe, file mode |
| `daemon` | `Daemon` and its parts, `errors`, the banner and update bar, `restart_daemon` (Restart and its ask), `app_install*`, `login_item*` |
| `window` | panes, beside, top notices, `place`, `visits`, `where_you_were`, `nothing_open`, `logo` |
| `chats` | `ChatState`, the chat view, area, header, details panel, new chat, fork, rewind, side chat, sign-in, open session, status |
| `transcript` | items, tool calls, cards, findings, plan, folds, anchors, selection, the rail, the jump chip |
| `transcript/vim` | Vim mode: cursor, motions, table, flat text |
| `transcript/questions` | the question card |
| `composer` | the box, drafts, queue, replies, attachments, clipboard files, `!` mode and ▷ runs, pickers |
| `images` | `images`, `image_ref`, `chat_images`, `svg_image` |
| `spelling` | spell check and the speller for each platform |
| `tasks` | subagents, background tasks, workflows |
| `changes` | the Changes view, diffs, review, the commit box, `commits` |
| `worktrees` | the worktree widget, the branch menu and dialogs, clean-up |
| `files` | the Files pane, its tree, tabs, kept places, edit bars, the line and mark bases |
| `editor` | the source view, sumi and re_editor, syntax, blame, change marks, finds, `merge_lines` |
| `preview` | the preview, its entry, sniff, text, find, marks, path, CSV |
| `markdown` | `markdown`, `markdown_outline`, `mermaid*` |
| `web` | `web_views*`, `web_page*`, `web_find*`, `outside_page`, `diagram_page*` |
| `browser` | the browser pane and tabs, allowed sites, dev servers, server logs |
| `terminals` | the terminal panel, screen, tabs, select, find |
| `sidebar` | the sidebar, arrangement, pins, sort, the status card, the sidebar button |
| `projects` | project tiles, the rail, icons |
| `github` | the view, inbox, issues, comments, settings, Send to agent, `comment_box` |
| `github/pulls` | every `pull_*`, `github_pull`, `chat_pull`, `checks_watch`, `pulls_chip` |
| `jira` | the Jira view, settings and issue chats |
| `agents` | the agents list, mark, words, trust card |
| `agents/mcp` | the MCP page |
| `agents/skills` | the Skills page |
| `settings` | `settings.dart` (`app.json`), the modal and nav, General, Appearance, Terminal, Updates, fonts, themes, history, logs, remote, kept-file notices |
| `settings/shortcuts` | the Keyboard shortcuts page |
| `connections` | Settings › Model providers: Deshi's model servers, their checks and their form |
| `alerts` | notifications for each platform and their settings |
| `usage` | the usage page |
| `assistant` | the assistant (ADR 0168): its state and schedules (`assistant.dart`), its place (`assistant_area.dart`) and pages |
| `phone` | the phone's web app |

When two folders fit, use the prefix. Put `pull_*` in `github/pulls`, `github_*` in `github`, `settings_*` in `settings` and `transcript_vim_*` in `transcript/vim`.

### Shared state and controls

- `daemon.dart` holds `Daemon` state. Its parts implement operations as extensions. Use `chats` for lists and `chatOf` for ID lookups. Only the latter includes `assistantChat`.
- `theme/tokens.dart` defines colours. `theme/sizes.dart` supplies `ControlSize` and `ControlScale`. See [design](../design.md) for `controls.dart`, `Tap`, `Segmented`, `plain_tabs.dart` and `line_icons.dart`. `widgets.dart` exports `Runner`, `revealRow`, `errorText` and `showToast`.
- `app_actions.dart` registers actions. `acts.dart` defines `Act` and root bindings. `keys.dart` handles platform shortcuts (`Cmd`) and terminal routing. `chat_keys.dart` handles chats.
- `key_choice.dart` resolves `keyboard.shortcuts` or legacy `app.json` values. `keys_in_file.dart` supplies defaults and problems. `key_rules.dart` validates shortcuts. Start at `settings_shortcuts.dart` for the UI.
- `sidebar_view.dart` arranges chats. `project_tile.dart` and `project_rail.dart` draw project navigation (ADR 0112).
- `motion.dart` handles Reduce Motion. `spinner.dart` uses `pulseClock` and stays still in tests. `slides.dart` animates bars and panes.

### Native code

Keep capabilities beside their feature. Reserve `native/` for shared capabilities, `conventions.dart`, `native.dart` and platform sets.

- `native_macos.dart` selects Mac implementations, including WKWebView hosts.
- `native_linux.dart` uses the GTK runner and channels in `app/linux/runner`.
- `native_windows.dart` uses FFI and system programs. The WebView2 host lives in `app/windows` under `runner/web_views.cpp` (ADRs 0125 and 0134).
- Widgets shared with the phone must use the top-level getters `conventions`, `webEmbedded`, `headersMoveWindow` and `speller` for platform differences.
