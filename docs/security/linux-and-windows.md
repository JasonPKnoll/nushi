# Linux and Windows

[Security notes](../security.md)

Nushi ships the Linux app and daemon. The [Windows app](../adr/0125-the-app-runs-on-windows.md) and [daemon](../adr/0124-the-daemon-builds-on-windows.md) build into a [per-user installer](updates-and-releases.md#the-windows-installer), still a preview.

## Linux

### The app's name on D-Bus

- **Runs:** GApplication claims `com.nushihq.Nushi` on your session bus for a single app instance. Setting `NUSHI_DATA` disables that claim.
- **Limits:** Another instance or any process of yours on the bus can bring the window forward. Activation exposes no actions and opens no files.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Opening addresses on Linux (`nushi/browser`, `openMail`)

- **Runs:** The runner uses GIO defaults. It avoids `xdg-open` and the `gio` command because either may be missing or open on another machine in a VM.
- **Limits:** `nushi/browser` accepts HTTP, HTTPS and file addresses. It uses the HTTPS handler even for files so file associations cannot execute them.
  - If that handler is missing or fails, the runner reports an error without trying another app.
  - `openMail` accepts only `mailto:` and uses the default `mailto:` handler.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### Links the Linux app opens

- **Runs:** Jira, GitHub, agent and account links and Ctrl-clicked terminal links use the [runner](#opening-addresses-on-linux-nushibrowser-openmail). HTTP and HTTPS go to the browser and mailto links to the mail app.
- **Limits:** These links bypass url_launcher and `xdg-open`.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Show in Folder, Open folder and Open as text on Linux

- **Sends:** Show in Folder sends a file URI to the owner of `org.freedesktop.FileManager1` on the [notification session bus](#notifications-on-linux).
  - If no owner exists, it opens the containing folder. Like Open folder, this passes the path to the default folder handler.
  - Open as text sends an absolute path to the `text/plain` handler regardless of file type.
- **Not covered:** Any process running as you can claim `org.freedesktop.FileManager1` and learn the path.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### Notifications on Linux

- **Sends:** The app contacts `org.freedesktop.Notifications` (GNOME Shell, KDE, dunst or mako) through `DBUS_SESSION_BUS_ADDRESS` or `$XDG_RUNTIME_DIR/bus`. It never starts a bus.
  - As on Mac, the summary names the agent and event. The service escapes this plain text. The body contains the chat title and any turn failure reason.
  - The badge broadcasts only the number of chats needing attention via `com.canonical.Unity.LauncherEntry.Update` for `com.nushihq.Nushi.desktop`.
- **Limits:** For `body-markup` services, the app escapes `&`, `<` and `>` so agent text cannot add styles, links or images.
  - If the first bus ping fails, the app sends nothing for that run.
  - Only the service's `ActionInvoked` for a notification Nushi posted can open its chat. The click's activation token raises the window.
- **Not covered:** The service and processes monitoring the bus (`dbus-monitor`) can see notification text. Histories such as dunst's and GNOME's can retain it until dismissal.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Pasting in the composer on Linux

- **Reads:** Ctrl+V requests local `file://` URIs from the clipboard owner without blocking the window. It ignores web links, remote files and invalid UTF-8 names.
  - Without clipboard text, the app requests a picture.
- **Limits:** The app checks the PNG signature before accepting unchanged bytes. For other formats gdk-pixbuf decodes the image and converts it to PNG.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### Apps the Linux runner starts

- **Runs:** External apps inherit the app environment without `NUSHI_*` or `NUSHID_*` variables. Mac `Launch Services` also excludes these variables.
- **Limits:** This prevents an editor or file manager from passing development data paths to later terminal sessions.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### How the Linux app starts and stops the daemon

- **Writes:** The app shares the daemon data folder for `app.json`, `app.log` and `themes/`. It uses `NUSHI_DATA`, `$XDG_DATA_HOME/nushi` or the fallback `~/.local/share/nushi`.
- **Runs:** If no daemon answers, the app starts its package's `lib/nushid -login` in a detached session without systemd.
  - The daemon inherits graphical session and SSH agent settings. The app strips `NUSHI_*` and `NUSHID_*` variables, then adds `NUSHID_DATA` and, during development, `NUSHI_DATA`.
- **Limits:** `-login` marks descriptors above stderr close-on-exec. The daemon holds them unused until exit. Agents and terminals inherit none.
  - Restart uses `SO_PEERCRED` on this folder's `nushid.sock` to identify the listener. The app sends SIGTERM only if `/proc/<pid>/comm` reports `nushid`.
  - The daemon stops if two checks 30 s apart find the package's `lib/nushid` missing from the installation under `nushi`. `nushid` rejects unknown arguments.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Start at login on Linux

- **Writes:** Start at login creates `$XDG_CONFIG_HOME/autostart/com.nushihq.Nushi.daemon.desktop` (0600). The desktop session runs the package's nushid through `Exec` with desktop entry quoting.
  - The app creates or removes the entry at startup and when `startup.startAtLogin` changes. As on Mac, a manual addition or removal since the last check updates the setting.
- **Not covered:** Other programs running as you can write the same entry.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### The daemon's data folder on Linux

- **Writes:** The daemon creates the data folder with mode 0700. An absolute `XDG_DATA_HOME` selects `$XDG_DATA_HOME/nushi`. Otherwise it uses `~/.local/share/nushi`.
- **Limits:** The daemon reads and clears `NUSHID_DATA` from the launcher before loading the login shell environment. A profile change to `XDG_DATA_HOME` cannot redirect it.
  - Agents and terminals inherit no `NUSHI_*` or `NUSHID_*` variables. Development runs must supply their own data path.
  - Changing `XDG_DATA_HOME` leaves the assistant's home at `~/.nushi/assistant`. When two default data folders share it, `~/.nushi/assistant.lock` keeps the second assistant in its old home or paused.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14.

### The login shell on Linux

Agents inherit the login shell environment, including secrets.

- **Reads:** The daemon checks your passwd shell through NSS with `getent passwd <uid>`, then `/etc/passwd`. Fallbacks are `$SHELL` and `/bin/sh` because Linux often lacks zsh.
- **Runs:** Before the socket answers, `getent` has 5 seconds. `procgroup.Bound` stops its children too. Mac uses the same limit for `/usr/bin/id -P`.
- **Limits:** Nushi discards even partial output on timeout or failure. It also uses `/bin/sh` when the chosen shell's `-c` syntax cannot run the login command.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md).

### Proxies on Linux

- **Reads:** Only environment settings apply. Login shell values override the daemon's initial environment as they do for agents.
- **Limits:** Each scheme uses HTTPS_PROXY or HTTP_PROXY, then ALL_PROXY if absent, with NO_PROXY exceptions. The daemon ignores gsettings and PAC files.
  - The relay connection accepts HTTP, socks5 and socks5h proxies. It rejects HTTPS proxies.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md).

### Keeping the machine awake on Linux

- **Runs:** While remote access is on, the daemon uses `PATH` to find `systemd-inhibit --what=idle:sleep --mode=block tail --pid=<its pid> -f /dev/null`.
- **Limits:** Both locks end with the daemon. The sleep lock prevents GNOME idle suspend because gsd-power ignores idle locks.
- **Not covered:** Closing the lid still suspends. Manual suspend may ask for an override. Without systemd or with a logind refusal, the daemon logs a warning and sleep remains possible.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md).

### Processes on Linux (`/proc`)

Linux exposes kernel process data through `/proc` where Mac uses sysctl. The daemon saves none of these readings.

- **Reads:** Process `stat` supplies parent, group, controlling terminal and start time. `/proc/stat` supplies boot time. These identify agent descendants, leftover server processes and terminal processes at hangup.
  - The daemon reads `cmdline` for agent descendants and foreground terminal programs without logging it.
  - The memory widget reads `smaps_rollup` for your processes only. The kernel restricts other users' data. Before kernel 4.14, Nushi uses the publicly readable `status` instead.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), `internal/procfs`.

### Sessions open elsewhere on Linux

- **Reads:** To detect Claude sessions open elsewhere, the daemon compares the recorded `procStart` and `pidDomain` with the process start time from `stat`, `/etc/machine-id` and `/proc/self/ns/pid`.
- **Writes:** Nushi stores none of these readings.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), [docs/facts/claude.md](../facts/claude.md), `internal/procfs`.

### Spell check on Linux

- **Runs:** The app loads enchant (`libenchant-2.so.2`) from the system library path and runs its providers in-process.
- **Reads:** Providers read your dictionaries. Checked words stay in the process.
- **Writes:** Opening a dictionary at startup creates an empty `$XDG_CONFIG_HOME/enchant/` folder (0700) if missing. `$XDG_CONFIG_HOME` defaults to `~/.config`.
  - Learn Spelling adds words to `<language>.dic` there. Other enchant apps share this list. Ignore lasts only in session memory.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Font lists on Linux

- **Runs:** Settings › Terminal and Settings › Appearance use only these fontconfig commands from the app's `PATH`. The first lists monospaced families and the second lists all families.

  ```
  fc-list :spacing=mono family
  fc-list : family
  ```

- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), [ADR 0114](../adr/0114-app-and-code-fonts.md).

## Windows

### The daemon's data folder and its DACL (`ownDataFolder`)

Windows uses a protected discretionary access control list (DACL) in place of Unix mode 0700. Otherwise a folder such as `C:\nd` could inherit Authenticated Users' Modify access and expose the daemon token.

- **Writes:** The daemon uses `%LOCALAPPDATA%\Nushi`, falls back to `AppData\Local` under home or accepts `NUSHI_DATA`. Only you and SYSTEM receive full access. The folder inherits nothing. Files, including the token and socket, inherit its DACL.
- **Limits:** At startup the daemon opens the folder itself, rejecting links and junctions to avoid changing a target's permissions. It prevents replacement by holding the handle without delete sharing through the DACL update.
  - Startup fails for another account's folder, an unknown owner or a failed DACL update. An elevated administrator can use a folder that belongs to Administrators.
  - Volumes without access lists can lack owner information. The same owner check applies to entries.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### Entries planted in the Windows data folder

A planted `agents` folder could run code as you. A planted `nushid.sock` could receive the app token. A parent DACL cannot override every explicit or protected entry, and owners can change permissions.

- **Reads:** After securing the folder, the daemon checks every entry, including links and junctions themselves.
- **Limits:** A foreign owner, protected DACL or access control entry (ACE) granting access beyond you and SYSTEM stops startup. The error names the entry. Removing it clears that obstacle.
- **Writes:** A successful scan creates `entries-checked`. If the folder remains private and the marker passes ownership checks, startup skips rescanning because other accounts could not add entries.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### The assistant's home on Windows (`%USERPROFILE%\.nushi`)

The assistant lives in `%USERPROFILE%\.nushi\assistant` alongside agent folders, separate from `%LOCALAPPDATA%`.

- **Writes:** `ownDataFolder` applies the same checks to `%USERPROFILE%\.nushi`. Only you and SYSTEM have access. The folder inherits nothing and receives `entries-checked` after a successful scan.
- **Limits:** A foreign owner, link or junction at `.nushi` leaves the home in place. The chat explains why.
  - If an antivirus or indexer holds a file open, Nushi tries the rename three times over about a second. It retries at the next startup.
  - No link remains at the old location because beta 2 never ran on Windows.
- **Not covered:** A roaming profile can carry `.nushi` and the assistant home to other machines while the data folder stays local. This Windows behavior remains untested.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/where_windows.go`, `cmd/nushid/dataaccess_windows.go`.

### Windows Terminal fragments under `%ProgramData%` (`readMachineFragment`)

Windows Terminal accepts profiles from machine fragments without these checks. Users can create files and folders in `C:\ProgramData`, so another account could influence your shell.

- **Reads:** Nushi holds handles through the entire read. It checks `%ProgramData%`, `Microsoft`, `Windows Terminal`, `Fragments`, the source folder and the file.
- **Limits:** Every owner must be SYSTEM, Administrators or TrustedInstaller. Your own ownership cannot establish who else could write the parent folder.
  - Nushi opens directories directly without delete sharing to prevent replacement. It rejects links and junctions.
  - Below `%ProgramData%`, no other account may add files or folders, write, remove, rename, take ownership or change access.
  - At `%ProgramData%` itself, checks cover removal, renaming and changes to existing entries. Creation alone cannot replace an existing folder.
  - Nushi opens the fragment once without following links. It requires a single hard link so another account cannot substitute a link to an administrator's file.
  - No other account may write, remove, take ownership or change file access. `GetFinalPathNameByHandle` must match the expected path under the resolved `%ProgramData%`.
  - Unknown ACE types and NULL DACLs count as unrestricted access.
- **Not covered:** Real installer ACLs remain unverified. A subfolder that lets Users create files fails these checks.
- **See:** [ADR 0132](../adr/0132-terminals-on-windows-run-on-conpty.md).

### Terminals on Windows (ConPTY)

- **Runs:** ConPTY starts Windows Terminal's default profile as you with the same registry environment as agents, independent of the daemon environment.
- **Reads:** Each terminal reads `settings.json` from the installed, preview or unpackaged Windows Terminal. A profile's explicit command there takes precedence over fragments.
  - Under `Microsoft\Windows Terminal\Fragments`, Nushi checks `%LOCALAPPDATA%` before `%ProgramData%`. The first matching profile wins. Only regular files up to 4 MiB qualify.
- **Limits:** Nushi logs and skips failed fragments. Without a usable command it tries PowerShell 7, then Windows PowerShell.
  - Under a lock, the daemon temporarily enables Ctrl+C during startup so the child accepts it while the daemon continues to ignore it afterward.
  - Closing the pseudo-console ends attached processes. Nushi kills the program if it survives the grace period.
- **Not covered:** Writers of accepted profiles and fragments choose your shell. Detached programs and processes with separate windows can survive closure, as on Unix.
- **See:** [ADR 0132](../adr/0132-terminals-on-windows-run-on-conpty.md).

### A terminal's command line on Windows

- **Runs:** Nushi expands `%NAME%` using the daemon environment. It splits arguments under C runtime rules (`DecomposeCommandLine`) and finds the executable on the terminal's Path.
  - Go rebuilds the command with `ComposeCommandLine`. The usual `batchfile` checks apply.
- **Not covered:** Windows Terminal passes the original line intact. Programs with different quoting rules can interpret the rebuilt line differently, especially cmd.exe `/c` with nested quotes.
- **See:** [ADR 0132](../adr/0132-terminals-on-windows-run-on-conpty.md).

### Batch files on Windows (`batchfile`)

cmd.exe parses batch arguments again. A `"`, `&` or `%` could end a quoted argument, start another command or expand a variable.

- **Runs:** Nushi avoids Go quoting for `.cmd` and `.bat` files in `procgroup.Own`, `agentproc.Start` and each Claude process its agent starts.
- **Limits:** A recognized npm shim must route every line forwarding `%*` to Node and one script under the shim folder.
  - Nushi runs that script directly with `node.exe` beside the shim or the first one on an absolute Path entry. It skips cmd.exe.
  - For pnpm, shim directories precede existing `NODE_PATH` entries.
  - Other batch files require paths and arguments free of control characters and `"%!^&|<>()`. Nushi explains any refusal.
- **See:** [ADR 0126](../adr/0126-agents-on-windows-start-with-the-registrys-environment.md).

### No programs from the current folder (`NoDefaultCurrentDirectoryInExePath`)

- **Writes:** The daemon sets `NoDefaultCurrentDirectoryInExePath=1` at startup. `batchfile.Environ` passes it to every command and agent.
- **Limits:** This prevents CreateProcess and cmd.exe from searching the current folder for bare program names. For agents, that folder can be an untrusted project.
- **See:** [ADR 0126](../adr/0126-agents-on-windows-start-with-the-registrys-environment.md).

### Agents' environment on Windows

- **Reads:** Nushi queries system and user `Environment` registry keys with query rights only. These supply the environment that a login shell provides on Unix.
- **Limits:** Values stay in memory and never enter logs. Program lookup uses `PATHEXT` extensions and only absolute Path directories.
- **See:** [ADR 0126](../adr/0126-agents-on-windows-start-with-the-registrys-environment.md).

### Commands bound to a job object

The daemon tracks descendants so cancellation can stop an entire command group. Tracking is best effort.

- **Runs:** The first `procgroup.Bound` command or agent start puts the daemon in a job object. The job includes subsequent children by default.
  - Its only limit, `JOB_OBJECT_LIMIT_BREAKAWAY_OK`, permits `CREATE_BREAKAWAY_FROM_JOB`. Otherwise Windows would deny those starts.
- **Reads:** The completion port reports process creation and exit. Each new process handle uses `SYNCHRONIZE`, `PROCESS_TERMINATE` and `PROCESS_QUERY_LIMITED_INFORMATION`.
  - Holding the handle prevents PID reuse. Parent PID and start time identify the group. Each direct child of the daemon starts a group.
  - On each exit or kill, Nushi checks held handles for missed exits and closes handles for finished processes.
- **Limits:** Cancellation stops the group, including descendants whose parents exited first and processes the port reports later. Normal command or daemon exit alone kills nothing.
  - Stopping opencode stops its group the same way and waits for it to exit ([opencode's process](running-agents.md#opencodes-process)).
  - Unix helpers can escape with `setsid`. On Windows they need `CREATE_BREAKAWAY_FROM_JOB`.
- **Not covered:** The port can lose creation messages. Nushi cannot track or cancel those processes and their descendants, or processes that break away.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### A cancel without a job

- **Runs:** If Windows refuses the job object, cancellation uses `taskkill /T /F /PID <pid>` through `%SystemRoot%\System32\taskkill.exe` without searching `PATH`.
- **Limits:** This ends the command and descendants with intact parent chains. The daemon holds the command handle throughout to prevent PID reuse. After command exit it kills nothing.
- **Not covered:** Descendants whose parents exited earlier can survive.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### Programs a bridge pipes, and the Ante MCP check

- **Runs:** acp-go assigns each agent a job that ends its processes on close. Programs connected through `agentproc.Pipe`, such as Pi and Ante's host, share the bridge job.
- **Limits:** Stopping the bridge ends its program and descendants. If the bridge stops the program itself, only that program ends. `CREATE_BREAKAWAY_FROM_JOB` permits escape.
  - The daemon assigns a separate job to the Ante MCP check host. Host exit ends remaining children. Without a job, stopping the host ends only that process.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### A terminal's program and a dev server's stop on Windows

- **Reads:** `NtQuerySystemInformation` lists processes without opening them. `proctree` reads command lines with query rights only through `NtQueryInformationProcess`.
- **Runs:** To stop a dev server, the daemon sends Ctrl+C in its terminal. It uses `TerminateProcess` on remaining descendants only if their start times still match.
- **Limits:** `GetProcessTimes` and termination use the same handle to protect processes that reuse a PID.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### The memory card on Windows

- **Reads:** One `NtQuerySystemInformation` call in `proctree` returns PIDs, parent PIDs and start times without opening processes.
  - `GetProcessMemoryInfo` reads each process's private bytes with `PROCESS_QUERY_LIMITED_INFORMATION` alone.
- **Limits:** Inaccessible processes, including protected processes and some services, count as 0.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### The daemon's log and console on Windows

- **Writes:** The daemon opens `nushid.log` with read, write and delete sharing so it can rotate the open log.
  - The file inherits the data folder ACL. Windows has no mode bits. Standard output and error use duplicate handles.
- **Runs:** Without a console (as when the app starts it), the daemon restarts itself with `CREATE_NO_WINDOW` and exits.
  - The new process keeps the arguments and environment, then clears the added `NUSHID_NO_WINDOW` flag. Children share its windowless console.
- **Limits:** The first process calls `ownDataFolder` to create and secure the folder with a DACL before opening the log for the next process's stderr.
  - If the check fails, it starts nothing and reports the error on its own stderr. The app copies up to about 4 KB into `app.log`.
- **Not covered:** Any process of yours can rename or delete the open log, as on Unix.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### Sessions open elsewhere, and Ante's lock, on Windows

- **Reads:** For Claude, the daemon checks only process liveness (`OpenProcess` with query rights) and start time (`GetProcessTimes` against `procStartFt`). It compares `os.Hostname` with `pidDomain`.
  - For Codex and omp, it reads the first byte of the session's `.lock` file with read, write and delete sharing. An exclusive `LockFileEx` lock blocks the read.
- **Limits:** Access denial counts as a live process with unknown start time. A file open without sharing counts as held.
  - The probe misses shared locks and takes no lock itself. The agent can still lock, write or remove the file.
  - Ante uses `LockFileEx` on its settings `.lock` file.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md), [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), [docs/facts/claude.md](../facts/claude.md).

### Opening files without following links on Windows

- **Limits:** `openflag.NoFollow` uses CreateFile's `FILE_FLAG_OPEN_REPARSE_POINT` to open the link or junction itself. On Windows the subsequent stat rejects it. On Unix the open fails.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### Proxies on Windows

With auto-detect on, anyone who answers `wpad` on your network can choose the daemon's proxy.

- **Reads:** HTTPS_PROXY, HTTP_PROXY and NO_PROXY from the environment. The daemon ignores ALL_PROXY. Without an environment proxy, it reads Settings › Network › Proxy through WinHTTP's `WinHttpGetIEProxyConfigForCurrentUser`.
- **Runs:** WinHTTP downloads the setup script directly and runs it in its service. It never offers your Windows logon to the script server.
- **Sends:** A GET for the configured script or the one WPAD finds. “Automatically detect settings” queries DHCP then DNS for `wpad`, at most every 5 minutes while neither answers.
  - The script gets only `scheme://host:port/` for each destination. It can relay that information through calls such as `dnsResolve`.
- **Limits:** WinHTTP returns PROXY and HTTPS entries. The daemon ignores subsequent DIRECT entries and script SOCKS entries.
  - If detection finds no script, all hosts use the static list for 5 minutes.
  - Script failure or a lookup over 30 seconds triggers a 30-second fallback. No new lookup starts until the previous one ends.
  - The static list honors exceptions and treats `socks=` as SOCKS5. Loopback bypasses the proxy unless exceptions include `<-loopback>`.
- **Not covered:** A WPAD proxy sees destination hosts. TLS protects traffic to GitHub, Jira and the relay.
- **See:** [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), `internal/sysproxy`.

### Keeping the machine awake on Windows

- **Runs:** A daemon thread holds `SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)` to prevent idle sleep until remote access or the daemon stops. It starts no program.
- **Not covered:** Closing the lid or choosing Sleep can still put Windows to sleep.
- **See:** [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), `cmd/nushid/keepawake_windows.go`.

### How the Windows app starts and stops the daemon

- **Writes:** The app stores `app.json`, `app.log` and `themes/` in the daemon's data folder (`%LOCALAPPDATA%\Nushi` or `NUSHI_DATA`).
- **Runs:** If no daemon answers, the app starts a detached `nushid.exe` beside `nushi.exe`, never from `PATH`.
  - It copies startup errors from stderr into `app.log`. It removes all `NUSHI_*` and `NUSHID_*` variables from the inherited environment, then adds `NUSHID_DATA`.
  - `nushi.exe -login` starts only that `nushid.exe`, detached and with no window, then exits (ADR 0180, for Start at login). The daemon gets the session's environment as Windows gives it, as Linux's autostart entry does.
- **Limits:** The app stops the daemon only through its stop event. The daemon creates `Local\nushid-<pid>-stop` in the session namespace with the default DACL (your processes only). It ignores a preexisting event.
  - The app gets the PID from Ping over the socket and requests only permission to set the event. The daemon handles it like SIGTERM. Paired devices get no PID.
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### The installer's stop (`nushid -stop-for-setup`)

The installer runs it before it replaces or removes an install, whose running programs Windows won't let it change.

- **Runs:** It lists your processes named `nushid.exe` or `nushi.exe` and keeps those whose full image path is in the given folder. It opens them only to read that path and wait.
  - It sets each daemon's stop event, the same one the app sets, then waits for every `nushid.exe` there to exit.
- **Limits:** It stops nothing while that folder's `nushi.exe` runs, since the app would start its daemon again. The installer asks you to quit Nushi.
  - It waits 30 s at most, then names what still runs. It never ends a process by force.
  - Processes of other users can't be opened, so it passes over them.
- **See:** `cmd/nushid/stopforsetup_windows.go`, [ADR 0177](../adr/0177-the-windows-installer.md).

### Start at login on Windows

Start at login adds an entry to your Run key, which Windows runs as you each time you log in. Anything running as you can change it or the program it names.

- **Writes:** Start at login sets `Nushi daemon` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` to `"<folder>\nushi.exe" -login`, the app's own path quoted whole, and deletes it when turned off.
  - The app writes or deletes it at startup and when `startup.startAtLogin` changes. As on Mac and Linux, a deletion by hand since the last check updates the setting.
  - It only replaces or deletes a command with `-login` alone that names this executable (even if renamed) or another `nushi.exe`. It leaves other values alone.
  - The entire quoted command must fit [Windows’ 260-character limit](https://learn.microsoft.com/en-us/windows/win32/setupapi/run-and-runonce-registry-keys). The switch reports a path that’s too long or a name already in use.
  - An entry naming another copy's `nushi.exe` that's still there counts as on, and keeps starting that copy at login until you turn the switch off, or off and on in the copy you want.
- **Reads:** It reads the same name under `Explorer\StartupApproved\Run`, where Startup apps keeps an entry turned off, and never writes there.
- **Runs:** At login, `nushi.exe -login` starts only the `nushid.exe` in its own folder, never from `PATH`. See [How the Windows app starts and stops the daemon](#how-the-windows-app-starts-and-stops-the-daemon).
  - Open Startup apps runs `explorer.exe ms-settings:startupapps` from `%SystemRoot%`.
- **Not covered:** A copy of Nushi in a folder another account can write lets that account choose what runs at your login.
  - The [uninstaller](updates-and-releases.md#the-windows-installer) removes the entry when it starts this copy. Deleting the app by hand leaves it behind. Windows tries the same path at every login, so turn off Start at login before removing a manual copy.
- **See:** [ADR 0180](../adr/0180-start-at-login-on-windows-is-a-run-key-value.md).

### Programs and pages the Windows app opens

- **Runs:** The app starts each program separately with its own environment minus Nushi variables. It uses full paths under `%SystemRoot%` for these system programs and never searches `PATH` for them.

    ```
    explorer.exe
    notepad.exe
    System32\reg.exe
    ```

- **Limits:** The app accepts only http, https and file page addresses.
  - It looks up your `https` browser through `AssocQueryStringW` and passes the address as one argument. This keeps a file URL from starting the file type's handler.
  - Explorer passes `mailto:` addresses to your mail app and opens folders by path.
  - Open as text uses the `.txt` handler or Notepad for any file.
  - Show in Explorer selects the file through shell32's `SHOpenFolderAndSelectItems` in-process with the full path.
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Pasting on Windows

- **Reads:** Ctrl+V uses user32 in-process to read file paths from Explorer (`CF_HDROP`). If the clipboard lacks text, Nushi reads a PNG or converts a bitmap (`CF_DIB`) to PNG.
- **Writes:** Nothing to the clipboard.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Spell check on Windows

- **Runs:** Only Windows `ISpellChecker` receives the words through COM in-process. Its providers read your dictionaries.
- **Writes:** Add to dictionary saves the word in the Windows user dictionary for your language. All apps that use Windows spell check read it.

  ```
  %APPDATA%\Microsoft\Spelling\<language>\default.dic
  ```

- **Limits:** Ignore lasts for the session.
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Font menus on Windows

- **Runs:** `reg query` reads only names from the registry lists of installed fonts.
- **Limits:** Menus keep only possible font family names.
- **See:** [ADR 0114](../adr/0114-app-and-code-fonts.md), [ADR 0125](../adr/0125-the-app-runs-on-windows.md).

### The Windows app's AppUserModelID

- **Writes:** At every start, the runner sets `DisplayName` and `IconUri` under `HKCU\Software\Classes\AppUserModelId\com.nushihq.Nushi`. `IconUri` names `app_icon.png` beside `nushi.exe`.
  - With `NUSHI_DATA` set, the id is `com.nushihq.Nushi.data` and 16 hex digits of the folder's FNV-1a hash.
- **Limits:** The id is set on the process before its window exists.
- **Not covered:** Any program of yours can change these values, so toasts could show another name or icon. The [uninstaller](updates-and-releases.md#the-windows-installer) removes this copy's registrations. Deleting the app by hand leaves them behind.
  - Any program of yours can also show toasts under this id, with Nushi's name and icon and with content Nushi's own never carry: images, buttons, or a link to open. Windows ties the id to no signature, as the Mac ties notifications to the signed app.
- **See:** [ADR 0178](../adr/0178-notifications-on-windows-are-toasts.md), `app/windows/runner/app_identity.cpp`.

### Notifications on Windows

- **Reads:** After the first chat list, the runner reads toast tags and groups for Nushi's AppUserModelID. Only tags go to the app.
- **Sends:** The runner hands each toast to Windows in-process through `Windows.UI.Notifications`. As on the Mac, the title names the agent and event. The body holds the chat's title and any failure.
- **Limits:** The app writes the toast's XML and escapes every text, so agent text can't add images, buttons, sounds or another launch.
  - It leaves out control characters, caps the title at 200 characters and the body at 600.
  - A retained chat tag can clear an old notification. It cannot open a chat or answer a prompt.
  - Open Notifications… starts Explorer with `ms-settings:notifications`.
- **Not covered:** Windows keeps toasts in the notification centre, and may show them on the lock screen if your settings allow it.
- **See:** [ADR 0178](../adr/0178-notifications-on-windows-are-toasts.md), `app/windows/runner/alerts.cpp`, `app/lib/alerts/toast_xml.dart`.

### Clicks on Windows toasts

- **Writes:** At every start, the runner sets `CustomActivator` under the app's [AppUserModelID](#the-windows-apps-appusermodelid) key. For the installed id, it also sets this key's default to the quoted path of `nushi.exe`.

  ```
  HKCU\Software\Classes\CLSID\{6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93}\LocalServer32
  ```

- **Runs:** On a click while Nushi isn't running, Windows starts that `nushi.exe` through COM. A `NUSHI_DATA` run registers no `LocalServer32`, so nothing starts.
  - COM adds `-Embedding` to the command line, which the app ignores. The working folder is the one COM chooses, not `nushi.exe`'s, and the daemon the app starts inherits it.
- **Limits:** The class only takes a toast's `launch`, a chat's id. It opens that chat or Settings › Remote access and brings the window up. Arguments over 256 characters are dropped.
  - Nushi registers the class only while it runs.
- **Not covered:** Any program of yours can send the class a click, or point `LocalServer32` at another program for Windows to start on a click.
- **See:** [ADR 0178](../adr/0178-notifications-on-windows-are-toasts.md), `app/windows/runner/toast_clicks.cpp`, `app/windows/runner/app_identity.cpp`.

### Not on Windows yet

- **Limits:** For differences between Mac and Windows previews, see [Web views](web-views.md#pages-on-windows-no-cookies).
  - Browser tabs show in the app but have no Find in a page, and a site's page in one can still open a WebSocket to the local network, among the block's gaps ([Web views](web-views.md#browser-tabs-on-windows-the-local-network-block)).
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md), [ADR 0176](../adr/0176-browser-tabs-in-webview2.md).
