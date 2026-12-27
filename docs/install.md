# Installing Nushi

Nushi runs on Macs with Apple silicon and macOS 13 or later. It also runs [on Linux](#on-linux), and as a preview [on Windows](#on-windows).

The relay is the small server that connects your phone to Nushi. You can run it anywhere. See [Remote access](remote.md).

## With Homebrew

The afrase Homebrew tap provides Nushi for Mac ([ADR 0055](adr/0055-releases-and-the-homebrew-cask.md)). Choose **one** command. The last command deletes Nushi's data.

```sh
brew install --cask afrase/tap/nushi
brew upgrade --cask nushi              # a newer release
brew uninstall --cask nushi            # the app; chats' data stays
brew uninstall --zap --cask nushi      # the app and Nushi's data
```

Both uninstall commands keep the assistant's memory in its home folder, `~/.nushi/assistant`. The assistant can use that memory if you reinstall Nushi. The `--zap` option deletes the home's history and state along with the data folder. If you no longer need the assistant's memory, you can delete `~/.nushi` by hand.

Nushi signs releases with its own certificate. Apple doesn't issue that certificate or notarize the releases. The cask clears the macOS quarantine flag, so Gatekeeper lets you open Nushi the first time. You rely on the tap in place of that check.

The certificate lets macOS recognize Nushi across updates. This preserves your permissions for App Management and access to Downloads, Documents and Desktop. Earlier versions each looked like a new program to macOS ([ADR 0055](adr/0055-releases-and-the-homebrew-cask.md)). The first version with this signature asks once more. After that, macOS asks again only if Nushi replaces the certificate.

## Without Homebrew

1. Download `Nushi-X.Y.Z.zip` and its `.sha256` file from [Releases](https://github.com/afrase/nushi/releases).
2. Check the download with `shasum -a 256 -c Nushi-X.Y.Z.zip.sha256`.
3. Unzip the file.
4. Move Nushi.app to Applications.
5. Open Nushi. macOS blocks Nushi the first time you open it.
6. Open **System Settings › Privacy & Security**.
7. Click **Open Anyway**.

## On Linux

Nushi runs on x86_64 and arm64 Linux ([ADR 0104](adr/0104-the-app-runs-on-linux.md)). You need GTK 3 and glibc 2.34 or later. Ubuntu 22.04, Debian 12, Fedora 35, RHEL 9 and later versions meet the glibc requirement.

Some features need additional software.

| Feature | What you need |
| --- | --- |
| Jira or GitHub token storage | A Secret Service keyring such as GNOME Keyring, KWallet or KeePassXC |
| Emoji | An emoji font such as Noto Color Emoji |
| Spelling | enchant 2 and a Hunspell dictionary |

Download `nushi-X.Y.Z-linux-amd64.tar.gz` (or `-arm64`) and its `.sha256` file from [Releases](https://github.com/afrase/nushi/releases). Run these commands for your version and architecture.

```sh
sha256sum -c nushi-X.Y.Z-linux-amd64.tar.gz.sha256
tar -xzf nushi-X.Y.Z-linux-amd64.tar.gz
nushi/install.sh
```

Open Nushi from your applications menu. The `install.sh` script installs Nushi in `~/.local/opt/nushi` without root access. The menu entry and icons go under `$XDG_DATA_HOME` if it names an absolute path. Otherwise they go under `~/.local/share`.

To upgrade, install the newer release over the old one with the same steps. To uninstall, run `~/.local/opt/nushi/install.sh --uninstall`. This also deletes the Start at login entry. You keep the data folder and the assistant's home, `~/.nushi/assistant`.

### Linux desktop and shortcuts

Nushi uses your desktop's title bar. **Start at login** adds an autostart entry so your desktop session starts Nushi when you log in.

Use Ctrl wherever Mac shortcuts show ⌘. The command palette and tooltips show the Linux shortcuts.

| Action | Shortcut |
| --- | --- |
| Open the command palette | Ctrl+K |
| Start a chat | Ctrl+N |
| Quit | Ctrl+Q |
| Copy or paste in a terminal | Ctrl+Shift+C or Ctrl+Shift+V |
| Select all in a terminal | Ctrl+Shift+A |

In a terminal, Ctrl with a letter goes to the shell.

For HTML or PDF previews and browser tabs, click **Open in …** to open the page in your default browser. For diagrams, Nushi shows the source.

On Ubuntu, the Firefox and Chromium snaps can't read hidden folders in your home folder. They can open a page in a project. They can't open a scratch chat's page because Nushi keeps it in the data folder.

## On Windows

Nushi for Windows is a preview: notifications and Start at login don't work yet ([issue 56](https://github.com/afrase/nushi/issues/56)). It needs 64-bit Windows 10 version 1809 or later, or Windows 11, with the WebView2 runtime that Windows includes ([ADR 0177](adr/0177-the-windows-installer.md)).

Download `nushi-X.Y.Z-windows-amd64-setup.exe` and its `.sha256` file from [Releases](https://github.com/afrase/nushi/releases). In PowerShell, compare `(Get-FileHash nushi-X.Y.Z-windows-amd64-setup.exe).Hash` with the first word of the `.sha256` file. The installer isn't signed, so SmartScreen may warn: click **More info**, then **Run anyway**.

The installer needs no admin rights. It installs Nushi for you alone in `%LOCALAPPDATA%\Programs\Nushi` and adds Nushi to the Start menu. To upgrade, run the newer installer. If Nushi is open, the installer asks you to quit it first; it stops the daemon itself.

Setup uses only that folder. If it already contains files from a manual install, move them aside first. If the uninstaller cannot run `nushid.exe`, run the installer again to repair it, then retry.

To uninstall, choose Nushi in **Settings › Apps › Installed apps**, then **Uninstall**. You keep the data folder, `%LOCALAPPDATA%\Nushi`, and the assistant's home, `%USERPROFILE%\.nushi\assistant`.

## Updates

Nushi's background service (the daemon) checks GitHub for the latest release at startup and every 2 hours. It uses no token ([ADR 0061](adr/0061-the-daemon-checks-for-a-newer-release.md)).

When an update arrives, a card appears in the bottom right corner above other controls, including the message box. For example, it might say "Nushi 0.1.17 is available."

- For a Homebrew installation, click **Update**. **Release notes** opens the release page.
- On Linux or a Mac without a Homebrew installation of Nushi, click **Download** to open the release page.
- To hide the card until the next release, click **×**. During a Homebrew update, the card hides this button so you can see the result.

### Homebrew updates

The daemon runs `brew update`, then `brew upgrade --cask nushi` ([ADR 0109](adr/0109-update-runs-homebrew.md)). The update continues even if `brew update` can't fetch another tap.

The button shows a spinner followed by "Updating…". The card says "Installing Nushi 0.1.17." until Homebrew closes the app and opens the new version.

If the update fails, the card shows the reason. The end of Homebrew's output appears in `nushid.log`.

| What you see | What to do |
| --- | --- |
| "Homebrew doesn't have 0.1.17 yet" | The release is available, but the cask isn't ready. Wait a few minutes. Click **Retry**. |
| macOS refused the update | Allow Nushi Daemon in **System Settings › Privacy & Security › App Management**. |
| "Nushi 0.1.17 is installed. Quit Nushi and open it again." | Homebrew couldn't close the app. Quit Nushi. Open it again. |

To run the command in a terminal, click **Copy** beside the error. You can also click **Retry** or **Release notes**.

### Check for updates

Open **Settings › General › Updates** to disable automatic checks or check the version. The Nushi row shows the app version. Click **Check now**. The button shows the wait, then the row shows the result, such as "Last checked just now, up to date".

If the daemon still runs an older release, the row shows both versions, for example "App 0.69.0, daemon 0.68.0". It explains that the daemon updates when chats are idle. **Restart now** replaces **Check now**.

You can also choose **Check for updates** from the command palette. The result appears at the top of the window for a few seconds. Click **×** to close it sooner.

### Beta versions

You can try a beta such as 0.29.0-beta.1 before the release ([ADR 0108](adr/0108-beta-versions.md)). The beta cask installs betas and any newer releases. To switch, choose one command below. Nushi has no setting for this.

```sh
brew uninstall --cask nushi && brew install --cask afrase/tap/nushi@beta   # follow betas; chats' data stays
brew uninstall --cask nushi@beta && brew install --cask afrase/tap/nushi   # back to releases only
```

With the beta cask, Nushi announces newer betas like other updates. **Update** runs `brew update`, then `brew upgrade --cask nushi@beta`.

Without Homebrew, including on Linux, install a beta from its [release page](https://github.com/afrase/nushi/releases). Nushi offers **Download** for newer betas too. The latest release can still read your chats and settings after you use a beta.

## Upgrading

The upgrade closes the app and opens the new version. The daemon keeps your chats running. Nushi restores your open chat or your page in GitHub or Jira. It also restores your Settings page and your Back and Forward history.

The daemon restarts automatically when all of these conditions hold.

- No chat has a turn in progress or waits for your answer.
- No agent works on its own.
- No subagent, background command, Claude Monitor watch or workflow is running.
- No agent is about to answer a background task that just finished on its own. The answer starts a few seconds later. The daemon waits up to 30 seconds for it to start.
- The queue is empty.
- No terminal is running a command.
- No dev server is running.

Until then, a separate row below the header says "Nushi will update its daemon when the chats are idle". It lists what prevents the restart and links to the chats. It names the first background task, for example "in background: Watch the build". The row covers no other controls. To restart sooner, click **Restart now**.

### After the daemon restarts

If you restart during an update, Nushi can [restart eligible dev servers](security/terminals-and-servers.md#dev-servers-started-again-after-an-updates-restart) without asking again.

Each chat resumes with your next message. Until then, the chat shows its previous context, cost and last turn time. When you reopen a chat, any open side chat returns beside it.

Terminals at a prompt close. Their tabs keep their names and folders. When you view a tab, a new shell starts below a notice that the earlier output is gone.

### If the daemon is too old

The app requires a minimum API version ([ADR 0004](adr/0004-connect-over-unix-socket.md)). A daemon more than about a week of releases behind the app can fall below that minimum.

In that case, the window shows "The daemon is older than this app" in place of the usual bar and workspace. The screen names the chats that delay the restart. Menus, shortcuts and the command palette can't affect the hidden chats. Only **Restart daemon** and Quit work.

The daemon still restarts automatically when work stops. To restart sooner, click **Restart daemon**. Nushi asks for confirmation if the restart would stop anything.

### Jira and GitHub access

macOS may ask once more for permission to use a Jira token or a GitHub token you pasted in an earlier version. Click **Allow…**. Enter your macOS login password ([Jira](jira.md)). Later upgrades don't ask. This doesn't affect gh's own login.

## Uninstalling

On Linux, run `~/.local/opt/nushi/install.sh --uninstall`. On Windows, see [On Windows](#on-windows). The following instructions apply to Macs.

Uninstalling Nushi closes the app and deletes its Start at login item. The daemon stops within about a minute after you delete the app. This also applies if you drag the app to the Trash.

By default, your data stays in `~/Library/Application Support/Nushi`. **The `--zap` option deletes this data**, including the following items.

- Nushi's copies of all chat transcripts
- Settings, trust answers, remote access keys and paired devices
- Logs and app preferences

You can still resume chats in a terminal. The agents keep their own histories in `~/.claude`, `~/.codex`, `~/.ante`, `~/.omp`, `~/.local/share/opencode`, `~/.pi`, `~/.pig` and `~/.gemini`.

The keychain keeps "Nushi Jira token" and "Nushi GitHub token". To clear these entries, delete the sites in Settings before you uninstall Nushi. You can also delete the items in Keychain Access.

## The daemon

The Flutter app shows the window. The daemon (`nushid`, written in Go) runs your agents.

On Mac, the app includes `nushid` in `Contents/Helpers/Nushi Daemon.app`, an app that runs only in the background. On Linux, the daemon is in `lib/nushid`.

Nushi starts the daemon if necessary and leaves it running when you quit ([ADR 0013](adr/0013-app-starts-its-daemon.md), [ADR 0036](adr/0036-the-daemon-is-a-background-helper-app.md)). **Settings › General › Startup and updates › Start at login** also starts the daemon at login.

If you delete the app, the daemon stops within about a minute. If an upgrade or `make install` replaces the app, the daemon keeps running until it restarts.

**Settings › Logs & advanced** shows the app version and the running daemon version. The helper app's `nushid -version` reports the same version information.

## Data and logs

The daemon keeps its socket, token and log in the data folder.

- On Mac, the folder is `~/Library/Application Support/Nushi/`.
- On Linux, it's `~/.local/share/nushi/` or `$XDG_DATA_HOME/nushi`.

Open **Settings › Logs & advanced** to find the logs or enable debug messages. You can also set `NUSHI_LOG=debug`.

- The daemon rotates `nushid.log` at 10 MB and keeps two older copies. To find one chat's entries, run `grep 'chat=<id>' nushid.log`.
- The app writes to `app.log` when the daemon doesn't answer. If the daemon fails to start or stop before it can write its own log, check this file. On Mac, it includes the exit code and output from `open`.

[ADR 0038](adr/0038-logs-you-can-debug-from.md) explains what Nushi logs and what it never logs. For other files and why Nushi writes them, see [What Nushi changes outside its data folder](user/outside-the-data-folder.md).
