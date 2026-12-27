# 0181. Nushi installs nothing for an agent on Windows

Status: accepted, 2026-12-27. Builds on [0037](0037-agents-you-set-up.md)'s note of 2026-12-07 (no agent has an adapter) and [0124](0124-the-daemon-builds-on-windows.md) (the daemon on Windows).

## Context
Issue #56 lists "no safe sandbox for adapter installs" among what is left of the Windows port. Until 2026-12-07 Settings › Agents' Set up installed an agent's ACP adapter (Claude's, then Codex's codex-acp) from Nushi's own lockfile with `npm ci` into `<data>/agents`, under a sandbox that let npm write in that folder alone: `sandbox-exec` on the Mac, bubblewrap on Linux. Windows had none, so the install was refused there (`installing with npm on windows: no sandbox`, `errors.ErrUnsupported`), and Codex couldn't be set up. Since [0142](0142-codex-through-nushis-go-agent.md)'s amendment of 2026-12-07, Claude and Codex run through Nushi's Go agents, no agent has an adapter, and the installer, its sandboxes and Set up are gone on every OS. Every agent is the user's own CLI, found on PATH (on Windows with the registry's environment, [0126](0126-agents-on-windows-start-with-the-registrys-environment.md)) and installed by the user, by npm, winget or the vendor's own installer.

So the item names nothing that runs now. What is left to decide is what Windows gets should Nushi install anything for an agent again.

## Decision
- **Nothing is installed for an agent on Windows**, as on the Mac and Linux: agents are found, not fetched, and an agent that isn't found is shown as not installed, with no button that installs it. `<data>/agents` is never made there.
- **No sandbox is built ahead of an installer.** Of the two Windows has without new tools, neither is sound enough for npm to be called one:
  - A write-restricted token (`CreateRestrictedToken` with `WRITE_RESTRICTED`, Chromium's way), with the install folder granted to its restricting SID, would keep writes in that folder, as the Mac's and Linux's sandboxes did; but it would deny npm's cache and temp folders and the user's registry keys too, unless each were granted as well, and it was never run with npm; and it limits writes only, so a package's install script still reads the user's files and keys and reaches the network, as under the old sandboxes.
  - An AppContainer reads less, and limits the network more: with `internetClient`, which reaching the npm registry needs, it reaches public hosts only, while loopback (Nushi's own listeners, a dev server) stays closed to it unless it is exempted, and a host on the LAN or an intranet needs `privateNetworkClientServer`. That would keep a package's install scripts from local services, which neither the old sandboxes nor a write-restricted token did; but it also fails for a registry or proxy on a private network unless that capability is given too, which opens the LAN again. And it needs the install folder, node and its own install granted to the container's SID: a lasting change to the user's folders' access lists, and a node under the user's profile, nvm's or Volta's, isn't readable by `ALL APPLICATION PACKAGES`.
- **Should an installer come back on Windows**, it runs as the user's explicit choice: it names what it runs and where it writes before it starts, and says plainly that a package's install scripts run as the user, with what the user can read, write and reach, as any `npm install` in a terminal does. A restriction is added only once one is found that keeps npm's writes in one folder and is tested with npm on Windows; it is then said for what it limits, not called a sandbox for what it doesn't. This follows Nushi's way: options and warnings, few enforced flows.

## Consequences
- #56's item comes down to which agent CLIs work on Windows, which is each CLI's own support there, recorded in `docs/facts/` as each is tried; none was tried for this decision.
- The security notes say no agent is installed on Windows either ([`running-agents.md`](../security/running-agents.md#no-agent-installed-by-nushi)).
- No code changes: the refusal went with the installer on 2026-12-07.

## Alternatives considered
- A write-restricted token or an AppContainer now, as above: code with no caller, and for npm neither is shown to work or to keep its install scripts from what matters. Should an installer come back, an AppContainer's network limit is the point in its favour to weigh first.
- Installing with no warning, as a terminal's `npm install` does: the user wouldn't see that a button runs a package's scripts as them.
- npm's `--ignore-scripts`: a package whose install script fetches or builds its native part doesn't work without it.
