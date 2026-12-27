# Trust cards and what a folder brings

[Security notes](../security.md)

### opencode: what a folder loads

OpenCode keeps no trust record and runs project code without asking. Nushi's card is the only warning.

- **Runs:** Opening a folder immediately imports plugins into the OpenCode process and starts local MCP servers. Agents can use every tool unless a rule restricts them.
- **Writes:** Listing agents runs `opencode --version`, which creates missing OpenCode folders in your home.
- **See:** [ADR 0031](../adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md) and its amendment, [`internal/opencodetrust`](../../internal/opencodetrust).

### opencode trust card: what it shows

- **Reads:** Before startup, the card checks the chat folder and every ancestor through `/`, even above the repository. It checks both the supplied and resolved paths for these entries.

```
opencode.json
opencode.jsonc
.opencode/opencode.json
.opencode/opencode.jsonc
.opencode/  plugins, tools, agents, modes, commands, skills
.claude/skills
.agents/skills
```

- **Limits:** The scan skips your home configuration, the OpenCode configuration folder and `AGENTS.md`. The card shows full files within the [scan limits](files.md#a-folders-files-for-the-trust-card).
- **See:** [ADR 0031](../adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md), [`internal/opencodetrust`](../../internal/opencodetrust).

### opencode trust card: the summary above a config

The summary identifies what each configuration imports, starts, runs or permits without asking.

- **Runs:** OpenCode imports the provider package and installs it from npm if missing.
- **Sends:** Provider requests include your key. The summary shows the destination and only the names of key variables and extra headers.
- **Reads:** The summary lists references OpenCode clones or reads. For settings substitutions, it names `{file:…}` paths and `{env:…}` variables without reading their contents.
- **See:** [`internal/opencodetrust`](../../internal/opencodetrust).

### opencode trust card: links

- **Reads:** Nushi reads only regular files and writes nothing. It resolves links by checking path components wherever they lead, without opening files through the links.
- **Limits:**
  - The card identifies links and asks every time unless both ends qualify as skills.
  - The target must already appear under its own path with its own hash. OpenCode must load it only as a skill.
  - For example, Link for Claude… links `.claude/skills` entries to `.agents/skills` entries.
  - Nushi remembers the link text and resolved path. A different destination requires another decision.
  - Links to configurations such as `opencode.json`, `.opencode` itself, plugins, agents or commands always require a decision. OpenCode can load them as more than skills.
- **See:** [`internal/opencodetrust`](../../internal/opencodetrust).

### opencode trust card: what it names but does not read

- **Reads:** The card lists external references such as plugin paths, server scripts and `{file:…}` without reading their targets.
- **Limits:** For a plugin path inside the configuration folder, Nushi checks metadata through `os.Root`. It opens no target file and cannot reach outside the folder.
- **Not covered:** Changing a file that the card only names does not trigger another prompt. OpenCode refuses a file at that plugin path but would import a directory in its place. The card explains this distinction.
- **See:** [`internal/opencodetrust`](../../internal/opencodetrust).

### Antigravity: what a folder loads

Over ACP, agy neither asks for trust nor enforces a trust record. Nushi's card is the only warning.

- **Runs:** At the first prompt, agy runs commands from `.agents/hooks.json` (observed on 1.5.25) and starts servers from `.agents/mcp_config.json`.
  - It also checks `.agent`, `_agents` and `_agent`.
  - Each location can supply plugin hooks through `plugins` or directories that `plugins.json` names directly or inherits.
- **See:** [ADR 0031](../adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md) and its amendment, [`internal/antigravitytrust`](../../internal/antigravitytrust), [Antigravity facts](../facts/antigravity.md).

### Antigravity trust card: what it shows

Before startup, the card checks all four locations from the repository root through the chat folder, skipping the home folder.

- **Reads:** Nushi only reads regular files through `internal/folderfiles`. The card shows the following files within the scan limits.

```
hooks.json
mcp_config.json
plugins/        everything in it
plugins.json    and the folders and files it names inside the repository
```

- **Limits:** The card accepts comments and trailing commas in `plugins.json`, as agy 1.5.26 does. It recognizes only these keys.

```
top level   entries, inherits, exclude
an entry    path, include_only, includeOnly, exclude
```

In each case below, the card marks the entry unread, explains why and asks every time.

- A key repeats within an object, differs in case (`ENTRIES` or `Path`) or falls outside the list. Version 1.5.26 accepted any case, used the last duplicate and ignored unknown keys.
- The root is not an object, or `entries` or `inherits` contains something other than a list of objects or null. A nontext `path` also fails.
- The file fails JSON parsing even with comments, exceeds 256 KiB or takes the scan past 32 distinct plugin files per location. The count includes the initial file. Version 1.5.26 loaded plugins in all three cases.
- A path is empty or points outside the repository, including absolute paths, `../` and `~/` that escape it. Tests saw no external plugins load.
- A link leads to a location or file.
- An inherited entry or `inherits` path has no match, or any candidate escapes the repository, even if another resolves inside.

For inherited paths, agy 1.5.26 tried the location's parent folder and then the repository root. Other versions may differ. The card shows every existing match in those folders, the inherited file's folder and the parent of its dot-folder.

- **Not covered:**
  - The card omits instructions (`AGENTS.md`, `GEMINI.md` and rules), skills and `skills.json`.
  - It ignores `exclude`, `include_only` and `includeOnly` values. These only restrict loading, so the card may show extra plugins.
  - Future agy versions could change the meaning of known keys.
- **See:** [`internal/antigravitytrust`](../../internal/antigravitytrust).

### Pi and PiG

- **Runs:** Pi and PiG run every tool call without asking.
- **Reads:** Both read `AGENTS.md` and `CLAUDE.md` regardless of trust. Each loads its own `.pi` or `.pig` settings only after you trust the folder in that agent.
- **Limits:** The bridge rejects Pi versions below `Min`, the first version with the trust check.
- **Writes:** The bridge moves a session file to trash only if it found the session ID in the header.
- **See:** [ADR 0039](../adr/0039-our-own-bridge-for-pig.md), [ADR 0078](../adr/0078-pi-and-pig-share-a-bridge.md).

### Reading PiG's version

The bridge and Agents page check PiG's version. They isolate the second command in case PiG treats it as a prompt.

- **Runs:** Both run `pig --version`. They run `pig version` only if the first command reports Pi 1.6.0 or later, the format PiG 0.8.0 uses.
- **Limits:** Each command has empty stdin and a 10 s timeout. Tests observed no writes.
- **Limits:** Only these variables reach `pig version`.

```
PATH
HOME
PIG_HOME
PIG_CODING_AGENT_DIR
```

- **Limits:** `HOME`, `PIG_HOME` and `PIG_CODING_AGENT_DIR` each point to an empty temporary folder. The process runs in that `HOME`.
  - This keeps your model keys, settings, sessions, folders and `AGENTS.md` out of the version check. Nushi removes the temporary folders afterward.
- **See:** [ADR 0039](../adr/0039-our-own-bridge-for-pig.md), [ADR 0078](../adr/0078-pi-and-pig-share-a-bridge.md). Stdin empty since 2026-11-26.

### Freehand

- **Runs:** Freehand runs every `bash` command with your permissions, without a sandbox or permission prompt.
- **Reads:**
  - Freehand loads no project configuration, hooks or project MCP servers. It reads `AGENTS.md`, `CLAUDE.md` and project skills only after you trust the folder in terminal `freehand`.
  - Nushi checks `projects` in `$FREEHAND_HOME/config.json` for trust. It lists skills from `$FREEHAND_HOME/skills`, `.freehand/skills` and `.agents/skills` without following linked project roots.
- **Limits:** `freehand acp` never grants trust itself, so Nushi's card stays empty.
- **See:** [`internal/freehand`](../../internal/freehand), [`internal/freehandskills`](../../internal/freehandskills), [Freehand facts](../facts/freehand.md).

### Deshi

A project's `.mcp.json` can name programs to run and servers to contact. Deshi uses none of them until you accept the card. Planted instructions can still cause commands to run.

- **Runs:** Deshi executes every model command without a sandbox or permission prompt.
  - Accepted servers run as you when the model first calls them, or when a check asks them ([Deshi's MCP servers](mcp-and-skills.md#deshis-mcp-servers)).
  - If the file has servers, one `git config` run of up to 5 s finds the repository's main checkout.
- **Reads:** The nearest `.mcp.json` from the chat folder up to the repository root, or only the chat folder's outside a repository. The library follows no link to it out of the repository.
  - The card shows each command line or address exactly, even a token typed there. Hiding part of a command could hide what it does.
  - For environment values and headers it shows only names, and the names of variables taken from your environment. If an entry names its own sign-in address, the card shows that too. Unusable entries don't appear.
  - From the repository root through the chat folder, Deshi sends each `AGENTS.md` or fallback `CLAUDE.md` to the model without asking.
  - Deshi also tells the model the name and description of each skill in the project's `.agents/skills` and `.claude/skills` without asking. The model reads a skill's text when it uses it. The card doesn't show skills.
  - Nothing in a skill runs by itself, but the model may do what it says ([Deshi's skills](mcp-and-skills.md#deshis-skills)).
- **Writes:** "Start with them" stores a hash of every entry in the data folder's list of trusted folders. Any changed, added or removed server asks again. Your own on/off switch doesn't. "Start without them" stores nothing.
  - Trust covers subfolders and the repository's worktrees where the file has the same entries.
  - Adding, editing or removing a server in Settings keeps a trusted folder trusted if no other entry changed meanwhile.
- **Limits:** Every message checks trust again. Without it, chats started by `chat_new`, a schedule or a fork still start, but leave the project's servers out.
  - A chat on a pull request's head starts without servers that nobody trusted. If a fork's head has the entries you trusted, the card asks on every start, because their files are the fork's.
  - Deshi reads instruction files of up to 32 KB each and 64 KB total. It follows no links to them outside the repository. Skills can come through such links.
- **Not covered:** The hash covers entries, not the scripts they start. A changed script in the folder runs without a new card.
  - The library asks for trust just before it reads the file. A file replaced between those two steps counts as trusted until the next message.
- **See:** [`internal/deshi/trust_unix.go`](../../internal/deshi/trust_unix.go), [ADR 0173](../adr/0173-an-agent-in-the-daemons-own-process.md), [Deshi facts](../facts/deshi.md), [Deshi in the daemon](running-agents.md#deshi-in-the-daemon).

### Ante

Ante applies project settings over yours after filtering settings that would grant more access.

- **Reads:** The card and Skills page share one search up the folder tree for the nearest `.ante/settings.json`. They follow linked `.ante` folders as Ante does and skip your `$ANTE_HOME` and `~/.ante`.
- **Limits:** The card shows the full file, including settings under a linked `.ante`. It never remembers trust for that link.
- **See:** [ADR 0031](../adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md), [`internal/antetrust`](../../internal/antetrust), [`internal/ante`](../../internal/ante)'s `ProjectSettings`.

### omp

- **Runs:** omp runs project extensions, hooks, tools, command modules and LSP servers without asking.
  - A debug adapter can start a program once you approve `debug`. That command runs through bash, which asks first.
- **Reads:** The card shows full debug adapter configurations, including `dap.json`, its `.yaml` and `.yml` variants and dot-prefixed forms.
- **Not covered:** omp writes without asking.
- **See:** [ADR 0031](../adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md), debug adapter configs on the card since 2026-12-02. [`internal/omptrust`](../../internal/omptrust).

### Codex

Nushi's Go agent tells Codex to trust each session's working directory. Nushi's card is the only warning.

- **Runs:** Codex automatically loads folder rules and `.codex/config.toml`, including MCP servers, command environments, sandbox settings and plugins.
- **Reads:** Nushi reads the Codex trust record without changing it.
- **Limits:** Nushi skips links. It hashes all files on the card and checks the hash again on "Start anyway".
- **Writes:** Codex saves each thread's shell environment, including secrets, in `$CODEX_HOME/shell_snapshots/<thread>.sh` (0644).
- **See:** [ADR 0029](../adr/0029-warn-before-a-folder-runs-code-for-codex.md). The codex-acp adapter also trusted each working directory. [`internal/codextrust`](../../internal/codextrust).

### Claude trust card

Before Claude starts, the card checks the folder for settings that could run code.

- **Reads:** Nushi reads `~/.claude.json` without changing it. On Windows it looks a folder up there as Claude spells it, with forward slashes (`C:/work/app`).
- **Writes:** Nushi records "Start anyway" in `trusted.json`.
- **Limits:**
  - Trust for home or `/` covers only that folder. It never extends from home to `~/.claude`.
  - The card lists string settings with credential helper suffixes (`…Helper`, `…AuthRefresh`, `…CredentialExport`). It matches case like Claude so a differently cased duplicate hides nothing.
  - The card shows raw front matter for skills with hooks and flags unreadable `.mcp.json` files.
  - Nushi checks pull request chats again in the new worktree before startup. A fork head ignores earlier trust. "Start anyway" covers only the commit on the card.
- **See:** [ADR 0023](../adr/0023-warn-before-a-folder-runs-code.md) and its amendment, [`internal/claudetrust`](../../internal/claudetrust).

### The trust question on the phone

New chat on the phone asks in a dialog of its own before a folder's code runs. The dialog comes where Start chat was pressed.

- **Limits:**
  - The answers that start ignore a finger for 350 ms after the dialog comes, so a second tap on Start chat approves nothing. Cancel, keys and screen readers are never held.
  - The question and its answer belong to the start that asked. After you leave the screen, a late folder check asks, trusts and starts nothing, and another New chat never shows it.
  - The dialog shows every command whole and scrolls to the last.
- **Not covered:** Leaving after the phone sent the start doesn't undo it. The chat is created but not opened.
- **See:** `app/lib/phone/trust_dialog.dart`, `StartFor` in `app/lib/agents/trust_ask.dart`.

### Ante bridge

- **Runs:** `nushid ante-acp` runs `ante serve --stdio`. The bridge uses `ante catalog` and `ante auth list --json` to list available providers.
- **Reads:** The bridge limits its inputs to catalog results, authentication metadata, session `meta.json` and subagent event logs.
  - Authentication metadata identifies stored credentials, their providers and which provider key variables have values. The bridge never reads credential values.
  - The bridge matches catalog warnings without storing or logging them because they can quote `catalog.json`.
- **Limits:**
  - Opening a session, setting an option or sending a prompt refreshes both commands at most once every 5 s.
  - A log must be a regular file of at most 64 MB with an Ante-format ID. For cancelled calls, only the session's own subagents qualify.
  - The bridge shows logs as tool output.
- **Writes:** The bridge removes session folders only for IDs in Ante's format.
- **See:** [ADR 0151](../adr/0151-antes-other-providers-in-its-model-menu.md), [ADR 0031](../adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md).

### Ante prompt images

- **Writes:** The bridge saves prompt images in a private temporary folder and removes it on exit.
- **Limits:**
  - `internal/imagefit` scales large images with Go decoders for PNG, JPEG, GIF and WebP. If decoding fails, the bridge passes the original image unchanged.
  - The decoder skips images above 36 megapixels according to the header. At that limit, 8-bit RGBA needs 144 MB and a 16-bit PNG needs twice as much.
- **See:** [`internal/imagefit`](../../internal/imagefit).

### Old text of a write

- **Reads:** The Ante and Pi bridges read the previous text for a write diff.
- **Limits:** They accept only regular files up to 1 MB and follow no links.
- **See:** [`internal/toolcall`](../../internal/toolcall).
