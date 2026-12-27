# Glossary

Add new UI terms here first. Use the same names in code and docs. The last columns give code references and decision records (ADRs).

## Chats and agents

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Agent** | The program that runs a chat. Nushi includes Deshi (ADR 0173). Other agents use your CLI and its login, settings and history. | `features/agents`, proto `Agent` | 0037 |
| **Model provider** | Deshi's model server and its key. Other agents manage their own providers. | `connections/`, proto `Connection`, `deshi.Host` | 0173 |
| **API** (of a model) | How a model server is asked: **Responses**, **Messages** or **Chat Completions**. **Automatic** finds the one that works. In code they are `responses`, `messages`, `chat` and empty. | proto `Connection.api`, `TypedModel.api` | 0173 |
| **Harness** | The program that controls permissions and keeps session history. The UI calls it an agent. | `chats.Harness`, `claude.Harness`… | 0007, 0008, 0077 |
| **Adapter** | A retired npm implementation of ACP for Claude or Codex. | proto `Agent.adapter` (reserved) | 0037, 0066, 0142 |
| **Bridge** | Nushi’s translator between ACP and an agent's own protocol. | `internal/ante`, `internal/pi` | 0030, 0039, 0078 |
| **Go agent** | Nushi’s ACP implementation for `claude` or `codex`. The Go agents run without Node. | `claudeacp`, `nushid claude-acp`, `codexacp`, `nushid codex-acp` | 0066, 0142 |
| **ACP** | Agent Client Protocol. The daemon uses it to communicate with agents. | `github.com/afrase/acp-go` | 0041 |
| **Chat** | A session plus the title, folder, worktree and picks Nushi keeps. | `model.ChatRecord`, `model.Chat`, proto `Chat` | 0008 |
| **Session** | The conversation the agent saves. Move or Rewind can give the same chat a new session. | `SessionID`, `AgentSession`, ACP `session/*` | 0008 |
| **Session started elsewhere** | A session you start in a terminal and open from **New chat › Sessions**. | `ListAgentSessions`, `OpenAgentSession`, `FoundSession` | 0035 |
| **Turn** | One message and the work the agent does in response. Stop ends the turn. | `ChatStatus.busy`, `CancelTurn` | 0044 |
| **Turn's end** | The outcome that drives notifications, pushes and receipts. The daemon distinguishes done, failed and stopped. | `model.TurnEnd`, `ChatStatus.ended`, `ChatState.ended` | 0054 |
| **Message** | Text, file mentions, attachments or images you send. | `model.Message`, `SendPrompt`, `UserMessage` | |
| **Prompt** | ACP’s term for a message. In the UI, reserve prompt for "permission prompt". | `SendPrompt` | |
| **Item** | Code term for a transcript entry. In prose, name the entry type. | `model.Item`, `ItemKind` | 0026 |
| **Tool call** | An action the agent requests. Its **tool row** shows progress, duration and output. | `ToolCall`, `ToolCallView`, `CallTime` | |
| **Run** | Consecutive tool rows under one summary. Timing spans the first start to the last finish. | `RunView`, `RunLine`, `runTime` | |
| **Thought** | Agent reasoning shown as "Thinking…" or "Thought for 12s". | `Thought`, `ThoughtLine` | |
| **Plan** | The agent’s checklist. Nushi pins the latest unfinished plan above the composer. | `Plan`, `PlanEntry`, `plan_view.dart`, `PinnedPlan`, pref `planCollapsed` | 0135 |
| **Notice** | A transcript entry about a turn or session event, such as "Stopped by safeguards" or "Compacted here". | `Notice`, `AgentNotice` | |
| **Permission prompt** | A request from the agent to use a tool. Only you can answer it. | `Permission` item, `PermissionCard`, `AnswerPermission` | 0007 |
| **Question** | A form from the agent. The **pick bar** shows your selection. An option can include a **preview** (`Option.preview`). | `QuestionCard`, `Field`, `PickBar`, `AnswerQuestion` | 0009 |
| **Needs you** | A pending permission prompt, question or failed pull request check that triggers Ask to fix. "Needs you ↓" applies only to prompts and questions. | `waiting` (`ChatStatus`, `ChatPhase`), `needsYou`, `WaitingCard` | 0138 |
| **Recent** | On the phone, every chat that doesn't need you, last active first. Its other view is Pinned. | `Inbox.recent`, `InboxTab` | |
| **Chat states** | Labels for chat activity and availability. Workflows and autonomous turns count as working. | `ChatPhase`, `phaseWord` | |
| **Done** | A turn finished or failed while the chat was out of view. Opening the chat clears the mark. Agents see it as `unread` in `chats_list`. | `ChatRecord.Done`, proto `Chat.done`, `ChatState.done`, `ChatPhase.done` | |
| **Subagent** | A helper the agent starts. Its work time excludes waits. Ante can stop helpers only with the turn. | `Subagent`, `Item.Agent`, `SubagentPane` | 0044 |
| **Message to a subagent** | A message the parent agent passes to a helper. | `model.ToSubagent`, `Item.ToSubagentName`, `Draft.toSubagent` | |
| **Background task** | A subagent, command or workflow that continues after its turn. | `ChatStatus.background`, `StopTask` | 0044, 0127 |
| **Workflow** | A Claude script that runs subagents in phases. After an hour without changes, a workflow counts as stalled even if it still runs. | `model.Workflow`, `ChatStatus.workflows`, `WorkflowCard` | 0127 |
| **Workflow pane** | A view of a workflow’s phases, agents and steps. | `WorkflowPane`, `GetWorkflow`, `GetWorkflowAgent` | 0127 |
| **Phase** | A workflow stage. "Review 5/7" means five agents finished. Skipped phases show "not reached". | `WorkflowPhase`, `Workflow.planned` | 0127, 0141 |
| **Background command** | A command the agent leaves running, including Claude’s Monitor watch. | `BackgroundCommand`, `Item.TaskID`, `BackgroundCommandPane` | |
| **Queue** | Messages awaiting delivery. Steering delivers a queued message during the current turn. While Deshi waits for an answer, **Send instead** takes its question back. | `QueuedMessage`, `ChatQueue`, `SendPrompt.queue`, `Unqueue`, `QueuePills` | |
| **Message from a chat** | A separate turn from `chat_send` or `chat_new`. **From** names the sender. **Started by** names the creator. | `Item.FromChat`, `Chat.StartedBy`, `chats.PromptFrom`, `features/otherchats` | 0170 |
| **Stop and send** | Stop the current turn and start another with your message. Queue can steer a running turn instead. | `SendPrompt.now` | |
| **Side chat** | A fork beside the original chat. Hiding it keeps it active. Closing it archives any conversation. Archiving the original keeps it. | `ForkChat`, `CloseSideChat`, `KeepSideChat`, `RestoreSideChat`, `ChatRecord.Side` | 0027, 0067, 0115 |
| **Fork** | A separate conversation through a chosen reply or the latest message. Both chats share files and start with the same picks. | `ForkAsChat`, `Item.forkable` | 0067 |
| **Pinned message** | An agent reply you bookmark across desktop and phone. | `ChatRecord.Pins`, `MessagePin`, `PinMessage` | 0085 |
| **Pins rail** | Navigation for **Session start** and pinned replies. The longest dash marks your position. | `Rail`, `message_pins.dart` | 0085 |
| **Rewind** | Return to just before your message and restore it to the composer. Files stay unchanged. Deshi also supports individual steps and **Undo**. | `RewindChat`, `Item.ForkAt`, `Rewindable` | 0020 |
| **Sleep** | Stop the agent while keeping the chat. The default idle interval is 30 minutes. | `SleepChat`, `ChatStatus.asleep` | 0032 |
| **Wake** | Resume a sleeping session without sending a message. | `WakeChat` | 0032 |
| **Archive** | Stop the agent and keep the chat read-only at the end of the list. **Unarchive** reopens it. Agents can do both with `chats_archive`. | `ArchiveChat`, `ChatRecord.Archived`, `ArchiveBy`, `BringBack` | 0174 |
| **Reload** | Restart the agent in its session to apply changes to MCP servers. Deshi applies them with the next message. | `ReloadChat` | |
| **Move** | Continue the chat in another folder or worktree. The agent forks its session there. | `MoveChat`, `moveChat`, `MoveHereButton`, `moveOffer`, `MoveChatHere` | 0014, 0150 |
| **Delete** | Remove a chat and its agent history where supported. Worktree and branch removal require separate choices. Agents can delete with `chats_delete`, which leaves both. | `PlanDeleteChat`, `DeleteChat`, `DeleteBy` | 0015, 0174 |
| **Expired** | A chat whose agent removed its session. A saved transcript remains read-only. | `session_gone`, `RemovedChat` | 0015, 0047 |
| **Transcript** | The conversation as Nushi shows it, including messages, tool calls, subagents and plans. | `transcript.dart`, `items.dart` | 0026 |
| **Earlier messages** | Transcript entries before the **recent part** that loads first. | `ChatState.older`, `Daemon.loadOlder`, `GetChatItems` | 0026 |
| **Vim mode** | [Transcript navigation and selection](chats.md#vim-mode-in-the-transcript) in Normal, Visual and Visual line modes. | `TranscriptVim`, `vimBindings`, `vim.bindings` | 0157 |
| **Markdown**, **As shown** (a copy) | Markdown keeps markup. As shown copies visible text with tabs between cells. Replies always quote Markdown. | `CopyForm`, `copySelectionAs`, `selectedMarkdown` | 0161 |
| **Nushi's copy** | A read-only transcript that preserves messages the agent no longer replays. See [History](chats.md#history). | `internal/transcripts`, `TranscriptCopy` | 0047 |
| **Mode** | The agent’s permission mode, such as Auto or Plan. This is the only permission control. | `ConfigOption` category `mode`, `ChatRecord.Mode` | 0007 |
| **Model**, **Effort** | Model selects what the agent runs. Effort controls how much reasoning it uses. | `ConfigOption` categories `model`, `thought_level` | 0060 |
| **Picks** | Options Nushi restores per chat and remembers per agent for new chats. | `ChatRecord.Picks` | 0060 |
| **Queued change** | An option that takes effect before the next queued message. | `ConfigOption.pending`, `chat.pending` | 0060 |
| **Ultracode** | Claude Code’s standing multi-agent workflows for a chat. Off by default. | `ChatRecord.Ultracode`, `ultracodeID` | |
| **Fast** | Claude’s fast mode in the agent options menu. | `ConfigOption` id `fast` | |
| **Slash command** | A `/` command from the agent or Nushi. The app handles `/copy` and the daemon handles Claude’s `/plan`. | `Command`, `ChatCommands`, `TerminalCommands` | 0075, 0088 |
| **Context** | What occupies the agent’s context window. The Context widget shows the breakdown. | `GetContextUsage`, `ContextUsage` | 0017 |
| **Auto-compact at** | Claude’s per-model window for automatic summaries. The widget sends `/autocompact`. | `AutoCompact`, `AutoCompactRow`, `auto_compact.dart` | 0092 |
| **Findings** | The transcript card with results from `/code-review`. | `Findings`, `Finding`, `FindingsCard` | |
| **Trust card** | A list of hooks, MCP servers and extensions a folder can run. | `features/trust`, `CheckFolder`, `TrustCard` | 0023, 0029, 0031 |
| **Branch note** | A tag on the next message after a rename or switch, such as `<nushi-branch-renamed from="…" to="…"/>`. | `branchNote`, `branch_switched` | 0016 |
| **Nushi's tools** | MCP tools for Jira, [previews](chats.md#what-agents-can-open-and-run) and [other chats](chats.md#what-agents-can-read-across-chats). `chats_activity` requires the assistant. | `internal/tools`, `features/otherchats`, `nushid tools-mcp` | 0043, 0068, 0100, 0158, 0170, 0174 |

## The app's parts

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Daemon** | The background helper `nushid` runs agents, terminals and checks. It continues after the app quits. | `cmd/nushid`, `Nushi Daemon.app` | 0002, 0036 |
| **Restart daemon** | Restart the helper. An older version restarts automatically when idle. | `RestartWhenIdle`, `features/restart` | 0056 |
| **Sidebar** | The left column for projects, chats, integrations and settings. | `sidebar.dart`, `sidebarHidden` | 0080 |
| **Project** | A folder and its chats, including the repository’s worktrees. Also a scope for MCP servers and skills. | `sidebarGroups`, `sidebarProjects`, `sidebarChats` | 0112 |
| **Project rail** | An optional column of tiles that filters chats by project. | `ProjectRail`, `sidebarProject`, `shownProject` | 0112 |
| **Tile** | A project's icon. A custom image, emoji or two-character mark overrides the repository icon or initials. | `ProjectTile`, `TileLook`, `projectTiles`, `internal/projecticon` | 0112 |
| **Title buttons** | The fixed sidebar, Back and Forward buttons beside the window controls. | `TitleButtons`, `SidebarButton`, `sidebar_button.dart` | 0118 |
| **Back and Forward** | Navigation across chats, Jira and GitHub. Browser tabs keep separate histories. | `Visits`, `Daemon.goBack`, `goForward` | 0119 |
| **Type to write** | Typing goes to the composer when no other text field has focus. | `typeIntoBox`, `type_to_box.dart`, `Draft.typed`, `openMenus` | 0121 |
| **Peek** | A temporary sidebar over the chat. | `SidebarBeside`, `sidebar_beside.dart`, `Sidebar.floating` | 0118 |
| **Arrange menu** | Sidebar controls for grouping, sorting, row details, sections and projects. | `ArrangeButton`, `arrangeSidebar` | 0089 |
| **Project's sort** | A project-specific override of the sidebar order. | `ProjectSort`, `sidebar.projectSorts` | 0120 |
| **Section** | A custom group of chats below Pinned. The Mac stores its name and order locally. | `Section`, `sidebarSections`, `sidebar_sections.dart` | 0089 |
| **Pinned** | Chats above the project lists. The daemon shares pin order with the phone. | `ChatRecord.Pin`, `PinChats`, `PinnedSection` | 0064 |
| **Chat color** | A shared label. Each theme supplies its color. | `ChatRecord.Color`, `ChatColor`, `Tokens.avatars` | |
| **Theme** | A palette with light and dark sets. The phone uses Nushi’s palette. | `ColorTheme`, `ThemeFiles` | 0086 |
| **App font**, **Code font** | Desktop fonts for interface text and code. Terminals use separate settings. | `appFont`, `codeFont`, `FontsGroup` | 0114 |
| **Folder** | Where a chat's agent works. A chat with No folder gets a scratch folder of its own. | `ChatRecord.Folder`, `ChatRecord.Scratch` | |
| **Worktree** | A separate Git checkout. [Removal](chats.md#worktrees) can lose changed, untracked or ignored files and commits without a branch. Each risky action requires explicit selection. | `Worktree`, `GitWorktree`, `WorktreeLoss.needsForce` | 0016, 0063 |
| **Related worktree** | Another checkout the agent, subagent or workflow uses. Comments on its [read-only diff](chats.md#identify-related-worktrees) go to the chat’s agent. | `RelatedWorktree`, `GetRelatedWorktrees` | 0081 |
| **Branch** | The current Git branch in the chat’s folder. | `RenameBranch`, `SwitchBranch`, `GitBranch` | 0016 |
| **Local branch** | A branch in your clone. Git keeps it while a worktree uses it. Deleting it can lose commits missing from its base. | `deleteBranch`, `forceBranch`, `DeleteChatBranch` | 0016, 0063 |
| **Chat header** | The top row with the chat title, agent, model, tabs and controls. | `ChatHeader` | |
| **Bars** | Persistent notices below the header. They move content down. A toast floats above it. | `TopBar`, `BarsRow`, `TopBars` | 0128 |
| **Tabs** | The header control for Chat, Changes and Pull request when available. | `chat_keys.dart`, `Segmented` | 0071, 0111 |
| **Composer** | The area below the transcript for writing a message, choosing options and controlling a turn. "The box" means its text field. | `Composer`, `isSendKey`, pref `enterStartsLine` | 0147 |
| **Spell check** | Desktop spelling suggestions on macOS, Linux and Windows. The phone uses its browser's checker. | `SpellCheck`, `Speller`, `checkSpelling` | 0083, 0134 |
| **Draft** | Unsent text, attachments and reply cards. Nushi also saves subagent messages, comments and inline review drafts. | `Draft`, `Drafts`, `drafts.json`, `commentDraft` | 0062, 0027 |
| **Reply card** | A quote attached to a message, such as a review thread or failed check. GitHub cards include the configured request and identify the quote as data. | `ReplyCards`, `QuoteBlock`, `CardAsk`, `cardAsks` | 0059 |
| **Side pane** | A column for a side chat, files, a subagent or browser tabs. | `SidePane`, `chat_panes.dart` | 0123 |
| **Details panel** | The fixed-width column of widgets between the transcript and side panes. It hides when the panes need space. | `details_panel.dart`, `DetailsPanel.width` | 0092, 0111, 0123 |
| **Widget** | A movable part of the details panel, such as Context or Background tasks. | `PanelWidget`, `panel_widgets.dart`, `collapsedWidgets`, `widgetOrder` | 0092, 0111 |
| **Card** | A box in a flow or list. In the details panel, use **widget**. | `cards.dart`, `CardShell`, `CardList` (`card_list.dart`) | 0009 |
| **Artifact** | A file an agent creates for viewing, including files from workflows. The app keeps artifact pins per chat. Claude Code calls these files Outputs. | `artifacts_widget.dart`, `FileRows`, the phone's `ArtifactsScreen` | |
| **File viewer** | A file’s live source or rendered preview. | `FileView`, `ShownFile`, `WatchChatFile` | 0057, 0123 |
| **Path line** | The path above the viewer, beside the `</>` source switch. | `PathLine`, `SourceButton`, `preview_path.dart` | 0106 |
| **Outline** | A rail of Markdown headings beside the preview. The long dash marks the current section. | `OutlinedMarkdown`, `markdown_outline.dart`, `Rail` | 0106 |
| **Unsaved changes** | File edits that exist only in the viewer. Call unsent messages drafts. | `FileEdit`, `ChatState.edits`, `WriteChatFile` | 0096 |
| **Change marks** | Source marks for additions (green), edits (blue) and deletions (red). See [Previews and artifacts](chats.md#previews-and-artifacts). | `LineBase`, `ChangeMark`, `TreeDots`, `GetDiff` | 0131 |
| **Blame** | Line authorship and age from `git blame`. "Not committed" marks new work. | `FileBlame`, `BlameCell`, `filesBlame` | |
| **Files pane** | A side pane with file tabs, a viewer and a tree. Hiding it keeps the tabs. | `FilesPane`, `files_split.dart` | 0090, 0123 |
| **File tree** | The filterable list of files and folders on the right of the Files pane. | `FilesTree`, `FolderTree`, `WatchChatFolder`, `internal/folderlist` | 0090 |
| **File tab** | An open file in the Files pane. | `ChatState.files`, `FileTabs` | 0070 |
| **Preview tabs** | Temporary file tabs in italics. The next file replaces the current preview unless you keep it. | `previewTabs`, `FileTabs.provisional`, `DoubleClicks` | 0070 |
| **Browser pane** | The side pane that holds browser tabs, the browser bar and Servers menu. | `BrowserPane`, `ChatState.browser` (`BrowserTabs`) | 0094 |
| **Browser tab** | A web page inside Nushi. In docs, **your browser** means the system default browser. | `BrowserTab`, `BrowserTabs` | 0094 |
| **Local network access** | Permission for a page to reach this Mac or the local network. Nushi blocks access unless the page is local or you allow the site. | `localNetworkSites`, `browser_local.dart`, `LocalNetwork` | 0094 |
| **Allowed sites** | Sites you grant local network access in browser tabs. This permission does not let agents control pages. | `localNetworkSites`, `AllowedSites` (`allowed_sites.dart`) | 0094 |
| **Dev server** | A server from a launch file, shared across chats in one folder. **Not answering** means no response in 180 seconds. | `launchfile.Entry`, `servers.Service`, `DevServer` | 0095, 0098 |
| **Servers menu** | Controls for running and stopping dev servers. **Add server** drafts a request for the agent. | `ServersButton`, `servers_menu.dart`, `DevServers` | 0098 |
| **Logs drawer** | Live, read-only server output below a browser tab. | `ServerLogsDrawer`, `WatchServerLog` | 0100 |
| **Launch file** | A project’s dev server definitions in `.agents/launch.json` or `.claude/launch.json`. For duplicate names, `.agents` wins. | `internal/launchfile` | 0095 |
| **Changes** | The tab for reviewing diffs, staging, committing and pushing. | `changes_view.dart`, `GetDiff`, `StageHunks`, `PushBranch` | 0012, 0019, 0079 |
| **Side by side, unified** | Side by side puts the old version on the left. Unified puts deletions above insertions. | `diffUnified`, `SideBySideDiff`, `UnifiedDiff` | 0107 |
| **Commit box** | The area under Uncommitted for staged changes, the commit message and Commit. | `CommitBox`, `StageCheck`, `StageFiles`, `CommitStaged` | 0079 |
| **Terminal** | A shell the daemon runs in a tab below a chat (⌃\`). | `Terminal`, `features/terminals`, `terminal_panel.dart` | 0022 |
| **Run** (a code block's) | Run a shell block in the chat’s terminal. Its latest output and exit code appear below the block. | `CodeRuns`, `CodeRun`, `RunnableBlock`, `ShellMarks` | 0084 |
| **File card** | An attachment in the composer. A **file chip** represents it after sending. | `FileCard`, `FileChip`, `Draft.files` | 0091 |
| **Output card** | Terminal output for your next message. A `!` command adds the card immediately. A code block must finish first. | `OutputCard`, `Draft.outputs`, `RunOutput` | 0084, 0148 |
| **Command mode** | Desktop composer mode that runs text after a leading `!` in a terminal. | `commandMode`, `command_mode.dart`, `runBoxCommand`, `CommandMark` | 0148 |
| **Status card** | The sidebar footer with today’s spend and Nushi’s memory use. | `StatusBar`, `TodaySpend` | 0111, 0136 |
| **Pane** | The main surface on the window background. A side pane is a column within it. | `Pane`, `PaneHeader`, `NushiTheme.windowPad`, `paneGap` | 0111 |
| **Palette** | A picker for chats and actions (⌘K or ⇧⌘P). | `palette.dart`, `AppAction` | |
| **Open file** | A search for files the viewer can open in the chat’s folder (⌘P). | `open_file.dart`, `FindChatFiles` | |
| **Find** | Search within the focused view. Chat and terminal searches start with the newest matches. | `Find`, `FindOrder`, `FindBar` | 0082, 0096, 0143 |
| **Settings** | A dialog over the current view (⌘,). | `SettingsSection`, `settings_modal.dart` | 0053, 0087 |
| **View in the chat's place** | Jira or GitHub beside the sidebar. Esc returns to the chat. | `Place`, `Daemon.go`, `back` | 0053 |
| **Toast** | A temporary message above the main content. The update toast stays in the lower right. | `showToast`, `ToastHost`, `UpdateToast` | 0061, 0128 |
| **Bar** | A strip for a connection, startup or daemon update notice. | `NoticeBar`, `DaemonUpdateBar`, `ConnectionBar`, `BarSlide` | |
| **Jump chip** | The ↓ button that returns to the latest message. "Needs you ↓" indicates a request below the current position. | `JumpChip` | |
| **Notifications** | System alerts for requests, completed turns and failures, from the Mac, the Linux desktop or Windows (its toasts, not the app's own **Toast**). The Dock badge, the app icon's on Linux and the taskbar's on Windows, counts chats that need you. | `alerts.dart` | 0178 |

## Review and GitHub

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Review comment** | A line comment in Changes for the agent or side chat. It stays local until you send it. | `ReviewComment`, `SentComments` | |
| **Send to agent** | Prepare reply cards from GitHub comments, threads or failed checks. You decide when to send. | `SendToAgent`, `toAgent` | 0059 |
| **Ask to fix** | A notice when checks first fail. It prepares cards without sending them. | `ChecksFailedBar`, `ChecksWatch` | 0138 |
| **Fix checks**, **Address** | Actions that prepare cards for failed checks and review threads, respectively. | `checkReplies`, `threadReplies` | 0059 |
| **Re-run failed** | Ask GitHub to repeat failed jobs. The label also names cancelled jobs when applicable. | `RerunGitHubChecks` | |
| **Overview** | The first pull request tab, with merge status, description, comments and commit trail. | `PullOverview` | 0137 |
| **Comments** (a pull request's) | Reviews and comments in Overview, newest first. Each review groups its threads. | `PullComments`, `PullThread`, `commentItems` | 0137 |
| **Commit trail** | The newest and oldest commits below Comments. "N additional commits by …" opens Commits. | `CommitTrail`, `PullCommits` | 0137 |
| **Side column** | Read-only activity, reviewers, assignees, labels and participants in Overview. | `PullSide` | 0137 |
| **GitHub view** | The inbox and selected item in place of the chat (⌘G). | `github_view.dart` | 0046 |
| **Inbox** | GitHub cards for Review requested, My pull requests and Assigned issues. | `ListGitHubInbox`, `github_inbox.dart` | 0046 |
| **Item** (GitHub) | A pull request or an issue in the inbox. | `GitHubItem`, `GitHubRef` | |
| **Pull request card** | A live transcript summary after a tool opens or merges a pull request. Leaving the chat removes it. | `LivePullCard`, `livePullOf`, `ChatPull.live` | 0117 |
| **Link chip** | An issue or pull request URL shown as state, `owner/repo#n` and title. A **hover card** adds details. | `GitHubLinkChip`, `GitHubCard`, `GetGitHubItems` | 0117 |
| **Start work** | Create a worktree chat for an issue or pull request. A Jira link starts as an unsent draft. | `StartChatRequest`, `new_chat_issue.dart`, `putIssueLink` | |
| **Pull request** (a chat's) | A chat can link up to 10 pull requests. The **primary** one started the chat or was the first you linked. | `FindChatPull`, `LinkChatPull`, `ChatRecord.Pulls` | 0059, 0117 |
| **Reactions** | GitHub emoji responses to descriptions and comments. | `Reactions`, `ReactGitHub` | 0137 |
| **Viewed** | A GitHub review mark for one file. "Changed since last view" flags later edits. | `PullViewed`, `ViewedBox`, `SetGitHubViewed` | 0137 |
| **Pull request tab** | The chat tab for Overview, Commits, Checks and Files changed. | `PullTab`, `GitHubPullPane` | 0059, 0137 |
| **Merge status card** | The Overview card for merge blockers and available actions. | `MergeCard`, `mergeHead`, `todo` | 0069, 0137 |
| **Segment** | One part of the merge status card. Checks, Comments and Approvals each have a segment. | `SegmentRow`, `segmentsOf` | 0137 |
| **Finding** (a review bot's) | A Markdown item under a configured heading such as "Must address" in a bot’s latest message. Items on a thread’s lines join that thread. | `readFindings`, `ReviewFinding` | |
| **Findings from review bots** | An optional GitHub setting that selects which bots and headings supply findings for the merge status card. | `githubFindings`, `FindingsGroup` | |
| **PR widget** (Pull request widget) | One **row** per pull request in the details panel, with a **CI badge** and actions. | `pull_widget.dart`, `PullRow`, `ChecksBadge` | 0059, 0117 |
| **Merge button** | The available merge method, auto-merge or queue action on the merge status card. The widget uses **Merge…**. | `MergeButtons`, `mergeView`, `MergeBlocks` | 0069 |
| **Clean up…** | Optional worktree removal, branch deletion and chat archiving after merge or closure. The dialog lists potential losses. | `showCleanUp`, `CleanUpJob` | 0063 |
| **Restore branch** | Recreate a deleted GitHub branch at the head of the pull request. | `RestoreGitHubBranch` | 0063 |
| **Review thread** | A GitHub line comment and its replies. | `GitHubThread` | |
| **Your review** | Your inline comments on a pull request. **Submit review** sends them with a comment, approval or request for changes. | `GitHubDraft`, `SubmitGitHubReview` | |
| **Check** | A pull request CI result. A failed check opens its annotations and job log. | `GitHubCheck`, `GetGitHubJobLog` | |

## The phone and the relay

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Remote access** | An optional daemon connection to your relay so a phone can reach it. Off by default. | `features/remote`, `Remote` | 0033, 0034 |
| **Relay** | Your server for the phone’s web app and Noise traffic. It stores no chat data. | `cmd/nushi-relay`, `relay/` | 0033, 0054 |
| **The phone** | Nushi’s web client on the phone’s Home Screen. | `lib/phone/`, `phone_main.dart` | 0054 |
| **Pairing** | Adding a device with a QR code or link, a six-digit code and confirmation on the Mac. | `StartPairing`, `ConfirmPairing`, `Pairing` | 0034, 0054 |
| **Pairing link** | The link inside the QR code. You can paste it on the phone instead of scanning. | | 0054 |
| **Device** | A paired client you can revoke or send a test notification. | `Device`, `RevokeDevice` | 0034 |
| **Remote access reset** | Key replacement after a manual reset or an unreadable key file. An unreadable key leaves no paired devices. | `RemoteReset`, `Remote.was_reset` | 0034, 0159 |
| **Revoke and reset** | [Lost-device recovery](remote.md#if-a-phone-is-lost-or-stolen) that replaces remote access and notification keys. Only confirmed devices connected at reset time and paired before the lost device can stay paired. | `ResetRemote`, `Service.Reset` | 0159 |
| **Paired from somewhere else** | A pairing without **Allow** on this Mac. The device says "Not paired from this Mac" until you confirm **It's mine**. | `Device.unconfirmed`, `MarkDeviceKnown`, `PairingAlerts` | 0159 |
| **Start over** | Replace the keys and require every device to pair again. | `ResetRemote` (no `lost`) | 0159 |
| **Forget this Mac** | Delete the pairing and device key on the phone. | `UnpairThisDevice` | |
| **Notification** (phone) | A Web Push from the daemon describing the event. | `internal/webpush`, `features/remote/push.go` | 0054 |
| **Noise** | The protocol that encrypts traffic end to end between phone and daemon. | `noiseconn`, `packages/noise` | 0034 |

## Settings and integrations

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Data folder** | Storage for the socket, token, state, transcripts and logs. Defaults to `~/Library/Application Support/Nushi` on Mac. Linux uses `$XDG_DATA_HOME/nushi` or `~/.local/share/nushi`. | `NUSHI_DATA`, `AppInstall.dataFolder` | 0101, 0104 |
| **Settings file** | `User/settings.json` holds nondefault preferences and comments. It excludes saved state, secrets and grants. | `internal/usersettings`, `app/lib/gen/settings_list.dart` | 0166 |
| **JSON view** | The settings editor. **Problems** lists errors. **Changed on disk** signals conflicting edits. | `SettingsJsonToggle`, `SettingsJsonView` | 0166 |
| **Default settings** | A read-only tab with descriptions, default values and keyboard bindings you can copy. | `defaultSettingsText`, `SettingInfo`, `keyDefaultsLines` | 0166 |
| **Changed** (a setting) | A preference whose value differs from its default. | `SettingMarks`, `settingChanged` | 0166 |
| **Suggestions** (settings.json) | Unused keys or possible values at the cursor. ⌃Space (⌘I on Mac) opens the list. | `JsonCompletions`, `settingChoices` | 0166 |
| **Start at login** | A system login item that starts the daemon. The preference is `startup.startAtLogin`. | `login_item.dart`, `login_item_sync.dart` | 0036, 0104, 0180 |
| **Logs** | `nushid.log` and `app.log` in Settings › Logs & advanced. | `internal/logs` | 0038 |
| **Usage** | Turns, tokens, spend and account limits since the first retained turn. Subscription spend estimates API cost. | `features/usage`, `GetUsage` | 0136 |
| **Shell environment** | Login shell variables that agents inherit at startup. Settings › Agents can refresh them. | `internal/shellenv`, `ShellEnv` | 0048 |
| **MCP server** | A server that supplies agent tools. [Scope and switches](mcp-and-skills.md#choose-an-agent-and-scope) vary by agent. | `McpServer`, `McpShape`, `features/mcp` | 0021, 0050, 0058 |
| **Scope** | Where a server or skill applies. **This assistant only** means project scope in the assistant’s home (`.mcp.json`). | `McpServer.scope` | 0021 |
| **Skill** | A folder with a `SKILL.md` file that an agent can load. | `Skill`, `features/skills`, `*skills` packages | 0051, 0052 |
| **Shared** | Skills in `.agents/skills` or `~/.agents/skills` that several agents can read. | `SkillAgent`, `LinkSkill` | 0052 |
| **Plugin** | A Claude Code extension with skills, commands, agents or MCP servers. | `Plugin`, `SetPluginOn` | 0051 |
| **Updates** | The daemon’s check for newer releases. | `features/updates`, `UpdateCheck` | 0061 |
| **Update** | Install a release through Homebrew. | `InstallUpdate`, `internal/homebrew` | 0109 |
| **Beta version** | A GitHub prerelease such as 0.29.0-beta.1. The `nushi@beta` cask tracks these releases. | `updates.Service.Beta`, `homebrew.BetaCask`, `tools/cask.sh` | 0108 |
| **Chosen key** | A shortcut override in `keyboard.shortcuts`, including no key. | `shortcutKeys`, `Cmd.id` | 0146 |
| **Second keys** | Alternate shortcuts for tabs and the palette. They require the default primary binding and an unassigned alternate key. | `Cmd.aliasOf`, `aliasBound` | 0146 |
| **Fixed** (keys) | Shortcuts you cannot reassign. Vim mode changes which shortcuts you can edit. See [Keys](chats.md#keys). | `fixedReason`, `_fixed` | 0146 |
| **Jira site** | A Jira Cloud site with your email and an API token in the keychain. | `JiraSite`, `internal/jiracloud` | 0042 |
| **Task list** | The Jira view (⌘J) groups open issues by status or shows a sprint, saved search or JQL result. | `jira_tasks.dart`, `JiraSearch`, `JiraBoard` | 0042 |
| **Move** (Jira) | Change an issue’s status within its workflow. | `TransitionJiraIssue`, `JiraTransition` | |
| **GitHub host** | A GitHub or Enterprise host that uses your gh login or a token you save in the keychain. | `GitHubHost`, `internal/githubapi` | 0045 |

## The assistant

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Assistant** | One continuous chat with file-based memory and schedules. You choose the agent. | `features/assistant`, `model.Assistant`, `ChatRecord.Assistant` | 0168 |
| **Home** | The assistant’s working folder, `~/.nushi/assistant`. With `NUSHI_DATA` it uses `<data>/assistant/home`. Git history lives in `<data>/assistant/history.git`. | `assistant.HomeFolder`, `MoveHome`, `internal/gitstore` | 0168 |
| **Roll** | A fresh session within the same idle assistant chat. Earlier sessions remain available. | `chats.Service.Roll`, `RollFirst`, `rollPending` | 0168 |
| **Schedule** | A prompt and its timing in `schedules/`. The **sheet** edits the [schedule](assistant.md#schedules). | `internal/schedulefile`, `model.Schedule`, `ScheduleSheet` | 0168 |
| **Quiet run** | A scheduled reply containing only `<nushi-quiet/>`. The row says "stayed quiet". Nothing appears in the chat, `chat/` or notifications. | `Item.Quiet`, `OutcomeQuiet`, `ScheduledEnd.Quiet` | 0168 |
| **Memory consolidation** | A hidden nightly session that updates memory and the journal. [Consolidation rules](assistant.md#memory-consolidation) follow `---` in `schedules/dream.md`. | `assistant/dream.go`, `schedule/dream.go`, `chats.Service.RunHidden` | 0168 |
| **Missed run** | A run outside its 10-minute allowance or schedule window. Consolidation and schedules with `late: run` can run late automatically. | `model.OutcomeMissed`, `MissedRunOffer` | 0168 |
| **Undo last consolidation** | Reverse the latest consolidation outside `chat/`. Conflicts preserve current files and save earlier versions under `restored/<date>-<the end of its id>/`. See [Restore](assistant.md#memory-and-undo). | `UndoDream`, `RestoreAssistantFile` | 0168 |
| **Note** | A document in the assistant’s `notes/` folder. Today lists recent notes. | `ListAssistantNotes`, `NotesWatch` | 0168 |
| **To do** | The assistant’s [task list](assistant.md#to-do) in `TODO.md`. Project chats can add tasks through `todo_add`. | `assistant/todo.go`, `TodoEntry`, `TodoList`, `TodoWatch` | 0168 |
| **Item** (To do) | One task with a **title** and **notes**. Its row opens in place. | `todoItem`, `TodoEntry`, `todo_row.dart`, `TodoDetail` | 0168 |
| **Notes of an item** | Editable Markdown in `todo/<date>-<words>.md`. Quoted chat text stays read-only. Separate documents live in `notes/`. | `note:`, `ChangeTodo`, `TodoEntry.body` | 0168 |
| **Focus chat** | A fresh session for one task. Its result returns to the main chat as a notice and hidden tag. | `OpenTodoFocus`, `ChatRecord.Todo`, `assistant/focus.go` | 0168 |
| **Offer** | One of up to three actions after a reply. Selecting one sends its `<offer>` text as your message. | `OfferRow`, `options.json`, `assistant.offers` | 0168 |

## Synonyms and old names

Use the term after the arrow.

- preview → **file viewer** in the **Files pane** (ADR 0123). Keep **Preview** for the tool action.
- preview tab → **file tab**.
- status bar → **status card** (ADR 0111).
- side question → **side chat**.
- card (in the details panel) → **widget**. Older ADR titles keep their original wording.
- details pane → **details panel**. Use panel for details and terminals. Use pane for a side pane.
- PR → **pull request** in the UI and docs. Commit messages can use PR.
- Show rows and Edit as JSON → **Settings** and **JSON** for the segments. Keep **Edit as JSON** for broken files and the MCP form.
- prompt (your message) → **message**. Prompt stays for ACP and "permission prompt".
- prompt box, message box → **composer**. Use "the box" for its text field.
- session, for a chat → **chat**. Session is the agent's.
- unseen → **done** (the chat state's word).
- waiting → **needs you**.
- relay, for a message to a subagent → **message to a subagent**. Relay is the server only.
- shell, for a background command → **background command**. Shell is a terminal's.
- inline, split → **unified**, **side by side** for diffs.
- steer → **Stop and send** for the action that interrupts a turn. **Queue** can steer a message into the running turn.
- transition (Jira's API) → **move** in the UI.
- dream, Dream now, Last dream → **memory consolidation**, **Consolidate now**, **Last consolidation** (2026-12-21). Keep dream in code, stored keys, API names (`ListDreams`, `UndoDream`) and paths (`schedules/dream.md`, `dreams.json`). History also keeps "Before dream" and "Dream YYYY-MM-DD".
- unpair → **Forget this Mac** on the phone, **Revoke** on the Mac.
- Open in Finder → **Show in Finder** (it reveals the file).
- Open in the browser, for a GitHub item → **Open on GitHub**.
- omp → **oh-my-pi** in the UI. Use `omp` for the command.
- opencode → **OpenCode** in the UI. Use `opencode` for the command.
- FreeHand (its repository's spelling) → **Freehand** in the UI. Use `freehand` for the command.
- deshi → **Deshi** in the UI. The library and command use `deshi`. A **model provider** in the UI is a connection in code and on disk.
- agy → **Antigravity** in the UI (Google's Antigravity CLI). Use `agy` for the command.
- Nushi Next → **Nushi** (ADR 0018).
- group, for tool rows → **run**.
- To do (the Pull request tab's list), status lights, Your move → the **merge status card** and its **segments** (ADR 0137).
- Activity (Pull request tab) → **Overview** and its **Comments**. Files → **Files changed**.
- Merge control → **merge status card** and its **merge button**.
- Review… → **Submit review**.
- built-in browser → **browser tab**. Keep **Open local links in built-in browser** for the setting.

## Renames to do

Keep each proto field’s number and type when you rename it. Record the old name in its comment (ADR 0004 amendment).

- The file viewer still uses `PreviewEntry`, `PreviewFile`, `PreviewBody`, `preview.dart`, `preview_path.dart` and `preview_marks.dart`. The phone keeps the word preview.
- Merge blockers still use `TodoItem`, `todo`, `pull_todo_items.dart` and `pull_lights.dart` (`Mood`, `PullSection`). Reserve **To do** for the assistant’s list. Its Dart types are `TodoEntry`, `TodoList` and `TodoWatch`.
