# The daemon, its socket and token

Any client with the token can call these APIs. A [paired phone](remote-and-phone.md#a-paired-phone) can run a shell as you, even though its channel rejects local-only calls.

[Security notes](../security.md)

### The client token

- **Writes:** The daemon stores the token beside the socket. The file mode is 0600 and the folder mode is 0700.
- **Limits:** The daemon replaces empty or short tokens.
- **Not covered:** Any process running as you can read the token, including an agent.
- **See:** [ADR 0024](../adr/0024-the-agent-can-read-the-token.md).

### The data folder lock

Only one daemon can use a data folder at a time.

- **Writes:** The daemon locks `nushid.lock` exclusively with flock or, on Windows, `LockFileEx`.
- **Limits:**
  - The daemon takes the lock after checking the folder, before it reads or creates the token. It holds the lock until exit.
  - A second daemon waits 5 s and stops without writing a token or taking the socket.
- **Not covered:** Another process running as you can take the lock first and block startup.
- **See:** `cmd/nushid/main.go` (`lockDataFolder`), `internal/filelock/`.

### Terminals

- **Runs:** Any client can open a shell as you in any folder.
- **Writes:** The daemon writes the entire `terminals.json` file in the data folder with mode 0600.
  - Each tab stores only its chat, ID, user-supplied name and folder. Chat records already contain the paths.
  - On Linux the daemon reads the shell's `/proc/<pid>/cwd` at shutdown.
  - The daemon moves malformed files to `terminals.json.unreadable-<time>`. It leaves unreadable files untouched until restart. It overwrites neither (ADR 0010, 2026-11-22 amendment).
- **Limits:**
  - After restart, a restored tab launches a fresh shell only when a client attaches or types.
  - Closing a terminal kills processes that use it as their controlling terminal.
  - The daemon keeps the last 1 MB of output and the latest clear position only in memory until the terminal closes.
  - Any client with write access can set that position, a single number, with `ClearTerminal` (API 159).
- **See:** [ADR 0022](../adr/0022-the-daemon-owns-terminals.md), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md) for paired devices, [ADR 0027](../adr/0027-what-lives-only-in-memory.md)'s amendment, `internal/api/terminals.go`.

### Listing and reading any folder (`ListFiles`, `GetFile`)

- **Reads:** Clients can list any folder by absolute path and read regular files inside it.
- **Limits:**
  - `ListFiles` returns up to 20,000 names.
  - `GetFile` reads up to 1 MB. It never follows links outside the folder.

### Uploads (`SendPrompt`'s `uploads`)

A device can send whole files with a message. Nushi never runs uploads.

- **Writes:** After the chat accepts the message, Nushi saves each file in `uploads/<chat>/<random>/` under the data folder with mode 0600.
  - Nushi keeps the last path component and strips control characters and bidi marks. The app makes bidi marks visible in file names.
  - A refused message leaves no files.
- **Sends:** The app receives the file name on refusal or failure. The log receives only the `api.loggable` reason (size limit or system error).
- **Limits:**
  - Each file can contain up to 8 MB.
  - Each message can include up to 10 files.
  - Above 100 MB per chat, Nushi removes the oldest eligible files first.
  - Nushi protects files in queued messages and the current upload batch, even if they exceed the limit.
  - A fork or retained side chat first creates hard links to referenced files in its own folder. If hard links fail, Nushi reads and copies the files.
  - Removing a chat removes its uploads.
- **See:** `internal/features/chats/uploads.go`, `internal/api/logs.go` (`loggable`).

### Watching a chat's file (`WatchChatFile`)

Clients can watch regular files anywhere the daemon user can read them. This call follows links.

- **Reads:** `filewatch.Place` accepts absolute paths, paths relative to the chat folder (including `..`) and paths from `~/`.
- **Limits:**
  - The daemon reads at most 5 MB. It never opens a FIFO or device.
  - `FindChatFiles` automatically checks paths in messages with stat. It opens no files or folders.
  - On Windows, that check accepts only drive-letter paths or the chat folder's own share, regardless of spelling. Checking another share can trigger authentication.
  - The daemon polls once per second while the file is open. On Mac and Linux, polling also requires a visible window.
- **Not covered:** Windows follows links from local drives to other machines' shares. Naming such a repository link in a message can trigger authentication if checkout enabled links. Git for Windows disables links by default.

### The Files pane (`WatchChatFolder`)

Clients can list folders within a chat folder or worktree.

- **Reads:** `os.Root` gives access to entry names, types, sizes and times in one folder.
- **Runs:** `git check-ignore` on entry names with hooks and fsmonitor disabled. Git runs again only after a change.
- **Sends:** The daemon sends stat results for the folder and each entry.
- **Limits:**
  - Each call returns at most 500 entries.
  - `folderlist.Clean` requires a relative path of at most 4096 bytes. It rejects `..`, `.git` and NUL.
  - The pane shows external, looping and dangling links without following them.
  - The daemon never lists `.git` or enters it through a link.
  - The daemon polls once per second while the folder is open. On Mac and Linux, polling also requires a visible window.
- **See:** `internal/folderlist/folderlist.go`.

### Process memory (`GetMemory`)

- **Reads:** Clients can request memory sizes only, for any process tree.
- **See:** `internal/api/memory.go`.

### Log lines (`Log`)

- **Writes:** The daemon escapes client text so one log entry cannot imitate another.
- **Limits:**
  - Messages can contain up to 2 KB.
  - Stacks can contain up to 16 KB.
  - Each call accepts up to 16 attributes.
- **See:** `internal/api/logs.go`.

### Mentioned and attached files

- **Sends:** Nushi sends the agent a `file://` link for each mention or attachment, including paths outside the folder. The agent's own rules govern file reads.
  - On Windows the link includes the server name for a network share. Pi and Ante keep that name when converting the link back to a path, including shares on `localhost`.
- **See:** [ADR 0091](../adr/0091-attached-files-go-as-links.md).

### Bytes that aren't valid UTF-8

Git paths, branches, subjects and file contents can contain arbitrary bytes. An agent can choose these bytes. Invalid UTF-8 in a proto3 string would end the client's `Events` stream.

- **Sends:** `api.mended` replaces invalid bytes in strings in every response and stream message.
- **Limits:** Replacement could identify the wrong file or branch. The daemon omits invalid paths and branches that clients use for reads from these results.
  - `GetDiff`, `ListFiles` and `ListBranches`
  - Item paths and diffs
  - A chat's `Worktree` (`git.Worktrees.Found` skips it)
- **See:** `internal/api/utf8.go`, `internal/git/branches.go` (`Worktrees.Found`).

### The launch helper (`start-daemon`)

- **Runs:** The launch agent's `start-daemon` script calls only `open` on the helper.
- **Writes:** `Start at login` controls the Login Items entry.
  - At launch and on settings changes, the installed app registers or unregisters the item according to `startup.startAtLogin`. A manual edit or a copied file with `true` can add the item.
  - A newer change in Login Items takes precedence. The app updates the file at launch or when Settings › General appears.
- **Limits:**
  - The app signature seals the script as a resource. launchd does not pin its hash.
  - Development builds and runs with a separate data folder (`NUSHI_DATA`) leave the item alone.
- **See:** [ADR 0036](../adr/0036-the-daemon-is-a-background-helper-app.md), `app/macos/Daemon/start-daemon`.
