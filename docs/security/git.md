# Git and worktrees

[Security notes](../security.md)

### Fetch for a pull request chat

Starting a pull request chat can run repository commands before any trust card appears.

- **Runs:** `git fetch` runs as you in the chat folder.
- **Reads:** Git honors the repository's transport settings.

  ```
  core.sshCommand
  remote.<name>.uploadpack
  credential.helper
  url.*.insteadOf
  ```

- **Not covered:** A downloaded folder's `.git/config` can run commands through these settings. ADR 0023 accepts this risk because clearing them would break per-repository SSH setups.
- **See:** [ADR 0023](../adr/0023-warn-before-a-folder-runs-code.md), `internal/git/`.

### How git runs

- **Runs:** Git runs as you in the client-specified folder. These defaults apply unless an operation below overrides them.

  ```
  core.fsmonitor            off
  --no-ext-diff
  --no-textconv
  core.hooksPath=/dev/null
  signature checks          off
  GIT_NO_LAZY_FETCH=1
  LC_MESSAGES=C
  --ignore-submodules=dirty
  ```

- **Limits:** `LC_MESSAGES=C` keeps messages in English for parsing. Panel status disables repository filter drivers.
- **Not covered:** Changes and new worktrees still run filters such as git-crypt and LFS. Staging, committing and pushing can run filters or hooks as you.
- **See:** `internal/git/run.go`, `internal/git/git.go`.

### A file's changed lines

The Files source preview automatically compares the visible file with HEAD through `GetDiff` with `path` (API 121).

- **Runs:** Opening the file, disk changes, turn completion and app commits trigger the comparison.
  - In the file's own `folder`, Nushi requests the Changes raw diff, numstat and untracked listing with filters enabled. It also runs `ls-files -z -- :(literal)<path>`.
- **Reads:** HEAD and working tree text for that file, up to 1 MB each.
- **Limits:** Paths that fail `filepath.IsLocal` return InvalidArgument.
  - Git stores a symlink's target path as text. Nushi returns `a link` without following it.
  - Untracked files, including ignored ones, return `not tracked`. Nushi never compares them against missing history.
- **See:** `internal/api/git.go`, `internal/git/changed.go`.

### The Files tree's dots

The Files pane automatically requests paths that differ from the selected base through `GetDiff` with `names` (API 123).

- **Runs:** The pane refreshes on opening, listing changes, turn completion and app commits.
  - `git diff --raw` compares the working tree with repository filters disabled (`noFilters`). `ls-files --others --exclude-standard` lists untracked files without reading their contents.
- **Sends:** Only paths and statuses. Nushi requests no file text.
- **See:** `internal/api/git.go`, `internal/git/run.go`.

### Blame

On the Mac, `GetBlame` (API 155) identifies the last commit for each line. The phone has no Files pane. Commit authors control the returned text.

- **Runs:** Blame stays on across restarts until you disable it. It runs automatically when a text file becomes visible, changes on disk or receives a chat commit. Hidden tabs, images and other nontext files never trigger it.
- **Reads:** One file as in `GetFile`. A path that fails `filepath.IsLocal` returns InvalidArgument. The folder's `os.Root` prevents escape through links or `..`.
- **Limits:** A symlink returns `a link`. Only regular text files within the change mark limits qualify (1 MiB and 10,000 lines).
- **Runs:** Git first checks whether it tracks the file and whether HEAD contains it.

  ```
  ls-files -z -- :(literal)<path>
  check-ignore -q                      (only when ls-files lists nothing)
  rev-parse --verify -q HEAD:./<path>
  ```

  - Untracked, ignored and never-committed files return a reason instead of blame. Otherwise Git receives the checked text on stdin.

  ```
  git blame --incremental --no-textconv --no-ignore-revs-file --contents - -- <path>
  ```

- **Limits:** `noFilters` disables repository filter drivers. Clearing `blame.ignoreRevsFile` prevents Git from opening a repository-selected file that could hide commits.
  - The operation allows 30 seconds and up to 16 MiB of output.
- **Sends:** Each line range includes commit ID, author name, author time and the first subject line. The response excludes email addresses and file text.
  - As in `GetGitHubCommits`, names allow 256 bytes and subjects 1 KiB. `internal/plaintext` removes control and format characters except zero-width joiners and non-joiners.
  - The app renders plain text in labels and tooltips without Markdown. Selecting a name uses ListCommits to open the commit in Changes. If the commit is missing, the app copies its ID to the clipboard.
- **See:** `internal/git/blame.go`, `internal/api/git.go`.

### Related worktrees: which paths count

Agents can supply paths and edit `.git/worktrees/*/gitdir`. Nushi checks each path before recording it.

- **Runs:** Automatic and client requests use `worktree list`, `rev-parse`, `merge-base` and `rev-list` without hooks or filters.
- **Limits:** `git worktree list` must include the path. At that location, `rev-parse` must match the chat's `--git-common-dir` and the worktree root by real path. Failed rechecks mark records removed.
  - Tool paths can be absolute, relative to the chat or main repository, or start with `~/`. Matching uses Git's existing list and the daemon's home without extra reads.
  - Subagents, workflows and the chat agent's commands each have a 64-record limit. Empty removed records count only on return. Each scan logs refusals once per kind without paths.
  - Nushi checks commit object IDs, including the stored base for present worktrees. Paths never enter chat `Roots`. Branch names never reach a shell.
- **Reads:** A regular `.meta.json` of up to 64 KB identifies the owner of a listed worktree.
  - To detect path reuse (issue #118), lstat checks the modification time of each recorded worktree's `.git` file without reading contents or following links.
- **Writes:** No repository changes, ref updates or removals.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), `internal/features/chats/related.go`, `internal/features/chats/related_look.go`, `internal/features/chats/related_main.go`.

### Related worktrees: a workflow's subagents

- **Reads:** Nushi attributes listed worktrees to workflow subagents through [written file paths](chats-and-transcripts.md#claudes-workflows-files-an-agent-wrote) and [worktrees in `.meta.json`](chats-and-transcripts.md#claudes-workflows-agents-worktrees).
- **Writes:** The Workflow item stores both sources. The worktree record includes the run ID.
- **Limits:** Normal chat worktree checks apply. Each scan resolves each distinct folder through links once for real-path comparison. It opens no files and runs no extra Git commands.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), its amendment of 2026-11-26, [ADR 0127](../adr/0127-claudes-workflows-show-in-the-chat.md), `internal/features/chats/related_workflow.go`.

### Related worktrees: whether a written file counts

Nushi checks candidate file paths without running Git.

- **Reads:** It resolves the chat folder and each distinct parent folder of written files through symlinks. For missing folders, resolution uses the nearest existing ancestor.
  - An `lstat` search walks upward to the first `.git`. Only a regular `.git` file opens, without following links, for up to 4 KB of `gitdir:` data.
- **Limits:** The resolved `gitdir:` target must lie under `worktrees/` in the common Git directory. Nushi uses the last scan or, before that, the chat's own `.git` under the same rules.
  - The chat folder must lie outside the candidate worktree, including its root.
  - Memory holds up to 4,096 positive or negative results. Changes to the chat folder, repository or Git worktree list invalidate them.
  - Repeated scans reuse results. A new write triggers another parent check unless the folder already belongs to a linked worktree.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), `internal/features/chats/related_gate.go`.

### Related worktrees: stats and diffs

- **Runs:** `GetRelatedWorktreeStats` runs automatically for recorded paths only. Like `git.Status`, it disables repository filters for existing worktrees. Removed worktrees use commits alone.
  - `GetDiff` runs filter drivers. The first request requires a click. Events and turn completion never trigger it.
- **Limits:** During a run, reopening the tab reuses the diff. After relaunch, showing that chat's Changes view reads the previously selected diff once. New or removed worktrees never qualify.
- **Not covered:** The worktree normally shares the chat folder's filters. `config.worktree` with `extensions.worktreeConfig` can add drivers.
  - Conditional `includeIf` rules for `onbranch:`, `gitdir:` or `worktree:` can also add drivers. Writers of these settings can already change shared configuration.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), its amendment of 2026-12-02, `internal/api/git.go`.

### Other worktrees in Changes

- **Reads:** Other worktrees in Changes reuses the Branch menu's `git worktree list` through `ListBranches` without another command.
- **Runs:** Selecting a worktree runs `GetFolderStatus` and `GetDiff` there against the default branch. The diff runs that worktree's filters.
- **Limits:** Only a click triggers the read. Events, turn completion and relaunch never repeat it. The selection expires on exit. This view cannot stage, commit or discard.
- **Sends:** Review comments enter the current chat composer with the path and branch in backticks on the first line. Only sending the message shares them.
- **Not covered:** The selected folder may belong to another chat. The current agent can still edit it on request.
  - A forged `.git/worktrees/*/gitdir` can list an external folder. Anyone able to write that record can also edit shared `config`.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), its amendments of 2026-12-11 and 2026-12-22, `app/lib/changes/worktree_menu.dart`, `ChangeSpan.ofOther`, `reviewToBox`.

### Related worktrees: how the app shows them

- **Limits:** The app strips control and bidirectional characters from agent-supplied branches and diff file names. It shows plain text and never stages, commits or discards there.
  - Invalid UTF-8 in paths or branches could break the protobuf `Events` stream. Nushi omits those worktrees, including on record load, and logs no invalid bytes.
- **Sends:** Review comments enter the chat composer with the worktree path and branch in backticks on the first line.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md).

### Related worktrees: asking GitHub whether a branch merged

After removal, Git may still show unmerged commits. Nushi checks whether GitHub merged a pull request from that branch.

- **Sends:** The daemon uses your token only for an authorized GitHub host among the chat folder's remotes. REST `pulls?head=` carries the escaped branch as a query value (issue #83).
- **Limits:** One query per worktree normally suffices. Nushi keeps the answer. For open requests, retries start after 5 minutes and double to a maximum of one hour.
  - Each scan allows 8 queries. An error pauses checks for 5 minutes. Only the error enters the log.
- **Not covered:** An agent chooses which repository branch names to query. It could already query them through `gh`.
- **See:** [ADR 0081](../adr/0081-related-worktrees.md), `internal/features/chats/related_pulls.go`.

### A worktree the agent entered

`WorksIn` offers Move chat here after Claude enters a worktree.

- **Reads:** Nushi takes paths from successful main-agent EnterWorktree and ExitWorktree results (`_meta.claudeCode.toolResponse`), independent of model text.
- **Limits:** Claude asks before entering paths outside `.claude/worktrees/` ([Claude facts](../facts/claude.md)). Nushi requires absolute, valid UTF-8 paths because replacement bytes could change the destination.
  - Recording the item triggers no Git check, path traversal, execution or write there.
- **Runs:** Selecting Move chat here applies the usual `Move` checks for an absolute directory path.
- **Writes:** The move records the worktree. Nushi never removes worktrees it did not create.
- **See:** [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md), `internal/features/chats/worksin.go`, `internal/features/chats/move.go`.

### Push

On the Mac, selecting Push invokes `PushBranch` for the branch the app showed. The pre-push hook runs as you without a trust card.

- **Runs:** Git uses the login shell environment with `GIT_TERMINAL_PROMPT=0`. Only `CommitStaged` and `PushBranch` enable repository hooks.

  ```
  git push --no-follow-tags --no-recurse-submodules [--set-upstream] -- <remote> refs/heads/<branch>:refs/heads/<branch>
  ```

- **Reads:** One `git config --get-regexp` reads `branch.<name>.pushRemote`, `remote.pushDefault` and push refspecs. Your credential helper or SSH agent handles authentication. Nushi reads no credentials.
- **Sends:** Git pushes only the current branch. A separate configured push remote takes precedence over the upstream remote.
  - Otherwise the upstream must have the same branch name on a repository remote. Nushi refuses local or differently named upstreams.
  - Without an upstream or explicit push remote, Nushi selects the sole remote or `origin` and sets the upstream. Multiple remotes without `origin` require manual selection outside Nushi.
- **Limits:** Nushi refuses detached HEAD, a checkout that no longer matches `branch` or a destination with its own `remote.<name>.push` refspecs.
  - The app asks before pushing the default branch. The request must include `to_default`. Nushi uses the remote's last fetched `HEAD`, falling back to `main` or `master`.
  - The explicit refspec omits `+`. Nushi never forces a push and overrides `push.followTags` and `push.recurseSubmodules`.
  - Request cancellation or a 15-minute timeout stops Git and its children.
- **Sends:** On failure, the app receives the last 4 KiB as plain text with known secret formats masked. Logs omit output and use fixed refusal text without branch or remote names.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/push.go`, `internal/api/git.go`.

### Commit

- **Runs:** Selecting Commit in Changes on the Mac calls `CommitStaged`. It runs `git commit -F -` in the login shell environment.
  - Pre-commit hooks and signing (`commit.gpgsign` and `gpg.program`) run as you without a trust card, including repository settings. Only `core.fsmonitor` stays off.
- **Reads:** Your message can contain up to 64 KiB. Nushi never logs it.
- **Limits:** Changes to the index or HEAD since the app read them prevent the commit. So do staged files outside the folder. After 5 minutes Nushi stops Git and its children.
- **Sends:** The app receives the last 4 KiB of failure output as plain text. Logs omit it because hooks such as commitlint can echo the message in `input:`.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/staging.go`, `internal/api/git.go`.

### A commit message written by the agent

On the Mac, Draft with the agent calls `WriteCommitMessage`. The reply fills the message field without committing.

- **Sends:** The agent's provider receives the staged diff. Nushi masks known secret formats, limits the diff to 64 KiB and encloses it in random delimiters.
  - Deshi sends the chat and diff in one question without a fork, a command or a new history entry.
  - Claude and Codex use a temporary read-only fork.
- **Writes:** Since 2026-11-25 the chat record tracks each temporary fork from creation through removal. If Nushi crashes, reopening the chat removes the abandoned fork.
- **Limits:** The fork refuses permission requests and ends at the first tool call. A tool your rules already allow can still start. The request times out after 2 minutes.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/features/chats/commit_message.go`, `internal/deshi/fork_unix.go`, [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md).

### Stage files

- **Runs:** Selecting files to stage or unstage in Changes on the Mac calls `StageFiles`. It runs `git add -A` or `git reset -q` with literal paths on stdin.
- **Limits:** Nushi checks that each path lies inside the folder. The [normal Git settings](#how-git-runs) apply, including filters for `git add`.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/staging.go`.

### Stage change blocks

Selecting a change block in Changes on the Mac calls `StageHunks`. Only one index entry changes. The working tree stays intact.

- **Reads:** The app supplies line numbers without a patch. The daemon reads HEAD, working tree text and the index entry. A mismatch with the app's view stops staging.
- **Runs:** The daemon combines lines from HEAD and the working tree. It runs `git hash-object -w --path`, then `git update-index --cacheinfo` with the original mode.
- **Limits:** The daemon rechecks HEAD and the entry immediately before `update-index`.
  - Files with clean filters require whole-file staging. So do files whose blocks cannot reproduce the exact index blob, including staged line endings. This preserves existing staged changes.
- **Not covered:** An agent can still commit between the final check and the write.
- **See:** [ADR 0079](../adr/0079-stage-and-commit-from-changes.md), `internal/git/hunks.go`, `internal/git/blocks.go`.

### What Nushi writes and reads in a repository

- **Writes:** Git and worktree operations use these locations without following links.

  ```
  .worktrees/
  info/exclude
  what Stage and Commit write (see their entries)
  ```

- **Reads:** Repository file reads accept regular files up to 1 MB. Claude settings and `.mcp.json` allow up to 64 MiB.
- **Limits:** Nushi rejects bases and commits beginning with `-`.
- **See:** `internal/git/read.go`, `internal/git/worktree.go`.

### Switching a folder's branch

- **Runs:** When you select a local branch, Nushi runs `git switch --no-guess`. Creating one uses `git switch -c` from HEAD. Both can run smudge filters, as new worktrees do.
- **Limits:** Nushi checks Git's branch naming rules first. It never guesses a remote branch.

- **See:** `internal/git/branches.go` for switching and `internal/git/checkout.go` for the trust root.

### Renaming a worktree's branch

- **Runs:** Nushi renames only a worktree branch it created. The separator in `git branch -m --` keeps an old name such as `-f` from becoming an option.
- **Limits:** The new name must meet Git's rules and avoid existing local and remote branch names.
- **See:** `internal/git/branches.go`.

### Removing a chat's worktree and branch

Pull request cleanup can remove uncommitted work and ignored files. The daemon rechecks potential losses before forced cleanup and stops if they exceed what the dialog showed.

- **Runs:** `RemoveChatWorktree` uses `git worktree remove --force` only on an explicit force request. The app first lists uncommitted files and warns about ignored files.
- **Limits:** No removal during a turn or while another unarchived chat uses the worktree.
  - Even with force, removal cannot lose more detached HEAD commits than the request specifies. `Delete` applies the same limit.
  - `DeleteChatBranch` uses `branch -D` only when no worktree holds the branch. The separator in `branch -D --` protects the name.
  - Commits missing from the base require force. The app skips the prompt only if the merged pull request head contains them all. Otherwise the dialog lists them first.
- **Writes:** Logs identify the action without names.
- **See:** [ADR 0063](../adr/0063-clean-up-after-a-pull-request.md), `internal/api/cleanup.go`, `internal/features/chats/cleanup.go`.

### A pull request's branch and checks on GitHub

- **Sends:** Each operation uses your GitHub token.
  - `DeleteGitHubBranch` removes `refs/heads/<head>` from the head repository only for merged or closed pull requests. The ref must still match the pull request head commit. The default branch never qualifies.
  - `RestoreGitHubBranch` recreates the branch at that commit.
  - `RerunGitHubChecks` reruns failed jobs in the runs associated with failed pull request checks.
- **Writes:** Logs record the action without names.
- **See:** [ADR 0063](../adr/0063-clean-up-after-a-pull-request.md), `internal/api/cleanup.go`.

### Moving a chat

The folder and worktree pickers treat a chat with earlier pages still to load as an existing conversation. This keeps the move confirmation in place even if the latest page contains only agent activity.

- **Writes:** Only the Go agent's fork writes the new session to [Claude's projects folder](running-agents.md#claudes-transcripts). The move leaves the repository unchanged.
- **Reads:** Nushi compares the destination branch with its push remote's last fetched ref without network access.
- **Limits:** For chats with messages, Nushi marks the branch as pushed in the chat record so it can find the pull request. This requires a remote copy and excludes the remote's default branch.
- **See:** [ADR 0014](../adr/0014-moving-a-chat-forks-it.md), [ADR 0150](../adr/0150-a-chat-keeps-one-folder-and-offers-the-move.md), `internal/features/chats/move.go`, `internal/git/push.go`.
