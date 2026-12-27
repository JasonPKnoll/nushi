# Agents

Nushi runs your installed command-line tools (CLIs) through the [Agent Client Protocol](https://agentclientprotocol.com). Each uses its own login, settings and history ([ADR 0037](adr/0037-agents-you-set-up.md)). Only [Deshi](#deshi) comes with Nushi ([ADR 0173](adr/0173-an-agent-in-the-daemons-own-process.md)).

## Finding them

Open **Settings › Agents** to check the version and path of each CLI. If you see "Not installed", check your login shell's `PATH`. After you change it, click **Reload**.

| Agent | Command | Version or fallback |
| --- | --- | --- |
| [Claude](#claude) | `claude` | No Node required |
| [Codex](#codex) | `codex` | No Node required, even for an npm install |
| [Ante](#ante) | `ante` | 0.2.14 or later. Also checks `~/.ante/bin/ante`, on Windows with one of `PATHEXT`'s extensions (`ante.exe`). |
| [oh-my-pi](#oh-my-pi) | `omp` | Tested with 18.12.6 |
| [OpenCode](#opencode) | `opencode` | 2.0.0 or later. Version 1 (`opencode-ai`) won't work. |
| [Pi](#pi) | `pi` | 0.80.4 or later |
| [PiG](#pig) | `pig` | Supports 0.8.0 and 0.5.3 |
| [Freehand](#freehand) | `freehand` | 0.1.6 or later |
| [Antigravity](#antigravity) | `agy` | 1.5.25 or later. Also checks `~/.local/bin`, on Windows with one of `PATHEXT`'s extensions. |

Nushi runs each CLI for up to 10 seconds to check its version. It also checks Claude's login and whether Freehand supports `freehand acp`. These checks run with your full permissions. A CLI can write files just as it can when you start it yourself.

## Their environment

The daemon reads your interactive login shell's exported variables, including fish universal variables ([ADR 0048](adr/0048-agents-start-with-the-login-shells-environment.md)). Agents and commands such as `claude mcp` and `gh` use that environment regardless of how the daemon started. Nushi doesn't save or log the values.

**Settings › Agents** refreshes the environment if it's over a minute old. **Reload** refreshes it immediately. New agent processes inherit the changes. Running agents keep their original environment.

Nushi checks folder overrides each time it reads history, skills, trust settings or MCP servers. Examples include `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `ANTE_HOME`, `OPENCODE_CONFIG_DIR`, `PI_CODING_AGENT_DIR` and `FREEHAND_HOME`.

If a refresh fails, the bottom of the page explains why. Nushi uses the first available environment below.

1. The last successful read.
2. A plain login shell (`-l -c`), which skips `.zshrc` and interactive fish blocks.
3. The daemon's original environment.

Nushi sets `NUSHI_RESOLVING_ENVIRONMENT=1` during the read. Use it to skip terminal-only setup, for example `if not set -q NUSHI_RESOLVING_ENVIRONMENT; …` in fish.

## Each agent

Nushi shows only the controls each agent supports. See [MCP servers and skills](mcp-and-skills.md) for configuration. For terminal commands and limits on simultaneous sessions, see [Sessions started elsewhere](#sessions-started-elsewhere).

### Claude

Nushi runs Claude Code through `nushid claude-acp` ([ADR 0066](adr/0066-claude-through-nushis-go-agent.md)). Chats from the previous Node adapter still resume.

**Code review.** Nushi sets `CLAUDE_CODE_REPORT_FINDINGS` so `/code-review` findings appear in a card. JSON reviews also offer **Show JSON**. Expand a finding for details. Click `file:line` to open **Changes** at that line or the current file if it hasn't changed.

**Ultracode.** Include "ultracode" in a message for one turn of multi-agent workflows. To enable it for the chat, choose **⋯ › Ultracode** below the message box. It's off by default. When active, "Ultracode" appears beside the model.

Changing this setting reopens the session. A clock beside **⋯** means Nushi is waiting for a turn, background task or side chat to finish. The change takes effect before the next queued message.

### Codex

Nushi runs `nushid codex-acp` through [codex-acp-go](https://github.com/afrase/codex-acp-go), which connects directly to Codex's app-server. For npm installs, Nushi runs the native binary. See [ADR 0142](adr/0142-codex-through-nushis-go-agent.md) for the switch from `@agentclientprotocol/codex-acp` and [Codex facts](facts/codex.md#the-go-agent-codex-acp-gos-codexacp) for compatibility limits.

- In a terminal, run `codex login`.
- In a chat, choose **Sign in with ChatGPT** when you see **Codex isn't signed in**. Complete the login in your browser. The chat starts automatically. **Cancel** stops the login.
- For another provider, edit `config.toml` in `$CODEX_HOME` or `~/.codex`. Supply the key through your shell. See the [Fireworks example](user/codex-config.md).

For any ACP agent that offers browser login, Nushi uses the agent's own sign-in flow. Nushi never sees your password or prompts for an API key there ([ADR 0145](adr/0145-agents-sign-in-through-their-own-login.md)).

### Ante

The `nushid ante-acp` bridge runs `ante serve --stdio` per session ([ADR 0030](adr/0030-our-own-bridge-for-ante.md)). Ante uses `~/.ante` or `$ANTE_HOME` and your default model. For Ante 0.4, use Nushi 0.60 or later to avoid stalled MCP checks, blank errors and stalled `/compact` requests.

With Ante 0.3 or later, the model menu groups models by provider. Choosing another provider's model switches providers on your next message. Providers that need no key appear automatically. For others, use one of these methods.

- Export the key, such as `FIREWORKS_API_KEY`.
- Store it with `ante auth add <provider>`.
- Sign in with `ante auth login <provider>`.

The provider appears the next time you open a chat or choose a model. Restart Nushi after adding a provider to Ante's catalog.

Ante silently omits images that exceed the remaining context. Nushi reduces large images first, usually to JPEG at 1568 px or less. If the image still won't fit, Nushi warns you. Use `/compact` or start a new chat.

### oh-my-pi

Nushi runs `omp --mode acp`. The agent reads `~/.omp` and environment variables such as `FIREWORKS_API_KEY`. To choose the initial model, set `modelRoles` in `~/.omp/agent/config.yml`.

  ```yaml
  modelRoles:
    default: fireworks/deepseek-v4.1-flash
  ```

### OpenCode

Nushi runs `opencode acp`. OpenCode uses `~/.config/opencode` and `~/.local/share/opencode`. Run `opencode auth login` to sign in. **Settings › Agents** omits login status because OpenCode also starts with free models.

**Check the folder before you start.** OpenCode loads configuration, plugins and MCP servers from the folder and its parents without asking. Nushi lists them on the [trust card](adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md). OpenCode controls the model, effort, mode and `permissions`. The defaults rarely prompt you. Even `plan` mode runs shell commands. OpenCode can [read other chats](mcp-and-skills.md#nushis-tools) without asking.

The menu offers only `/compact`. OpenCode 2.2.6 runs other commands such as `/init`, `/review`, `/goal` and custom commands outside Nushi's view. You can type them manually, but the next message waits. If a command needs permission, no prompt appears. Press **Stop** to unblock the chat. After a daemon restart, the chat shows the model request and response.

OpenCode 2.4 runs subagents in the background. Expand a subagent's description for its steps and final reply. Nushi can't stop or message individual subagents. Background commands have no list and end when the agent stops or [the chat sleeps](adr/0032-idle-chats-sleep.md).

### Pi

[Pi](https://pi.dev) and PiG share a [bridge](adr/0078-pi-and-pig-share-a-bridge.md). **Pi runs tools without permission prompts.** Run `/trust` in a terminal Pi session before loading project settings, extensions and MCP servers.

Nushi runs `pi --mode rpc` through `nushid pi-acp`. Pi reads `~/.pi/agent` or `$PI_CODING_AGENT_DIR` and the trusted folder's `.pi` settings.

### PiG

Nushi runs [PiG](https://pi-in-go.dev) through `nushid pig-acp` using `pig --mode rpc` ([ADR 0039](adr/0039-our-own-bridge-for-pig.md)). It checks `pig version` because `pig --version` reports the upstream Pi version in 0.8.0.

**PiG runs tools without asking.** Run `/trust` in a terminal session to load the folder's `.pig` settings, extensions and MCP servers.

PiG reads `~/.pig` or `$PIG_HOME` and environment variables such as `FIREWORKS_API_KEY`. For new chats, set defaults in `~/.pig/agent/settings.json`.

  ```json
  { "defaultProvider": "fireworks", "defaultModel": "accounts/fireworks/models/deepseek-v4p1-flash", "defaultThinkingLevel": "low" }
  ```

### Freehand

Nushi runs [Freehand](https://github.com/microsoft/FreeHand) through `nushid freehand-acp`. Update with `freehand update` or `uv tool upgrade freehand-ai`. Sign in with `freehand login`. Freehand uses `~/.freehand` or `$FREEHAND_HOME`.

**Freehand has no sandbox or permission prompts.** Commands run with your permissions, including [calls that read other chats](mcp-and-skills.md#nushis-tools). Freehand has no project configuration. Trust the folder in a terminal session before Freehand loads project skills, `AGENTS.md` or `CLAUDE.md`.

Model and effort choices apply only to the session. They use the configured provider's `freehand models` output or the active connection's saved list.

Use `/compact` to summarize the chat. After the command, type what you want to keep. Nushi invokes Freehand's compaction, which keeps recent messages according to your settings. After a failed turn, it keeps only the last message so you can recover from an oversized request.

### Antigravity

Nushi runs Google's `agy acp` with `--disable-telemetry`. It sets `AGY_CLI_DISABLE_AUTO_UPDATE=true` unless you set that variable yourself. These options affect only that process. Nushi leaves settings in `~/.gemini` unchanged. See [Antigravity facts](facts/antigravity.md) for the tested versions and accounts.

When **Antigravity isn't signed in** appears, choose **Sign in with Google** or **Sign in with Gemini Enterprise**. Complete the login in your browser. You can also sign in through `agy` in a terminal.

For Gemini API access, set both values below. The key alone won't sign the chat in. Nushi offers no key button for this flow.

- Export `GEMINI_API_KEY` in your login shell.
- Set `"modelProvider": "gemini"` in `~/.gemini/antigravity-cli/settings.json`.

**Check the trust card before the first prompt.** Antigravity runs `hooks.json` commands and starts `mcp_config.json` servers without asking. Sources include `.agents`, `.agent`, `_agents`, `_agent` and plugins in `plugins` or `plugins.json` ([ADR 0031](adr/0031-warn-before-a-folder-runs-code-for-ante-and-omp.md)).

A new `agy acp` process can resume another chat's unfinished turn and run its folder hooks (agy issue 1872). Nushi delays startup, reopening and sign-in until 10 seconds after the active turn ends, up to 2 minutes. Stopping a chat just after a reply can take 10 seconds. A terminal `agy` can still resume a running turn ([ADR 0164](adr/0164-antigravity-chats-wait-before-agy-signs-in.md)).

Nushi restores your model, thinking level and mode (Default, Accept edits or Plan) when you reopen a chat. Permission prompts offer **Allow** and **Deny**. **Deny** ends the turn. **Other** adds a note to a question choice. Plan mode saves a file in Antigravity's folder. Subagents appear as single calls without individual steps and keep the turn open until they finish.

### Deshi

[Deshi](https://github.com/afrase/deshi) runs on macOS and Linux. **It runs shell commands with your permissions, without a sandbox or prompts.** Deshi reads the repository's `AGENTS.md` or, if absent, `CLAUDE.md`. It can use [Nushi's own tools](mcp-and-skills.md#nushis-tools) and ask you questions. It also uses [your MCP servers](mcp-and-skills.md#deshi), and a project's once you accept them on the trust card. Chats started before Nushi added these tools don't get them. [Skills](mcp-and-skills.md#skills-in-deshi) work in every chat. **A project's skills load without asking.**

#### Connect a model provider

1. Open **Settings › Model providers**.
2. Choose **OpenAI**, **Anthropic** or **Gateway or other server**. A gateway or other server, local ones included, must support Responses, Messages or Chat Completions. Enter its base URL in **Address**. A trailing `/v1` works. **An `http` address sends your key and chats without encryption.**
3. Paste your key for storage in the system key store. Alternatively, enter a login shell variable name under **More options › Variable**.
4. Click **Add**. Nushi requests the model list and shows **Connected** or the server error.
5. Pick a model before sending the first message. The menu groups models by connection.

Opening the page checks each provider once at no charge. Use **⋯** to check again, edit or delete a connection. Changing the scheme, host or port clears the stored key. To replace an OpenAI or Anthropic entry with a gateway, add the gateway first, then delete the old entry.

Nushi finds the API of each model with your first message. The chat says so when a model moves to another API. If replies lack thinking or effort has no effect, choose one under **More options › API**.

Under **More options › Models**, **Choose a model** sets the API, context and reply limits of a listed model. The choice appears once the provider has listed its models. Use **Add an id** for an unlisted model. The limits are in tokens and optional. Nushi checks LiteLLM proxy metadata for missing context sizes. Without a size, the chat has no context meter.

**Look up models on models.dev** fills in effort levels and sizes that a provider doesn't list. It downloads a public list and sends nothing about you or your models. Turn it off under the list of providers.

#### Gateway headers

Deshi sends the key as `Authorization: Bearer` or `X-Api-Key`, whichever the gateway takes.

Gateways can group requests by the chat ID in `X-Session-Id`. To use another header, edit the entry's `headers` in `~/.deshi/connections.json`. For example, use `"headers": {"X-Session-Id": "", "X-Conversation": "${DESHI_SESSION}"}`.

#### System prompt

A new chat reads Deshi's own text, Nushi's instructions and yours, in this order. **Settings › Model providers › Instructions** shows all three. Choose **Edit** beside **System prompt** to replace the first, up to 32,000 characters. `{folder}`, `{system}` and `{date}` are filled in when a chat begins. Keep Deshi's sentence about `<note>` tags. **Reset** or an empty text brings Deshi's own back. Existing chats keep the text they started with. The [settings file](chats.md) stores yours as `deshi.prompt`.

Deshi's default asks it to give brief progress updates, try another approach if one fails and say what it couldn't verify. Nushi's instructions explain how to show images, when to ask you a question and how to recognize messages from other chats.

#### Your instructions

Add up to 8,000 characters under **Settings › Model providers › Instructions**. New chats read them after Nushi's own instructions, which **Show** displays. Existing chats keep the text they started with. The [settings file](chats.md) stores them as `deshi.instructions`.

#### During a chat

- If the server goes offline, your model stays selected and its models remain available in the menu. The effort menu says when its levels are not confirmed for the model. A rejected level is reported and removed. A chat that stays with an API that new chats don't use may still offer it.
- For key, address or API errors, choose **Model providers…** beside the message. Deshi retries busy servers and broken connections with a countdown. Use **Continue** or **Try again** after a failure or interruption, including a restart.
- Messages sent during a turn join the next request. Long commands continue in the background with a **Stop** button.
- Use `/compact` with optional instructions or **Compact** on the Context card to summarize the chat. Deshi also does this automatically when context runs low.
- Start a message with `/name` to load a skill, for example `/proof the rye page`.
- When Deshi asks a question, answer on its card. A message takes the question back.
- Rewind to any of your messages or just after an agent step. You can undo a rewind. **Files stay as they are.**

## Sessions started elsewhere

In **New chat**, select an agent and press **→** ("Sessions →"). Choose a session and press **Enter**. **No folder** lists sessions across folders. Otherwise, the list covers the selected folder ([ADR 0035](adr/0035-open-sessions-started-elsewhere.md)).

The agent replays the session and continues its original history. Nushi keeps a copy of what you see from then on.

| Agent | Resume in a terminal | Concurrent use |
| --- | --- | --- |
| Claude | `claude --resume <session id>` | Nushi asks before both write. |
| Codex | `codex resume <session id>` | One writer |
| Ante | `ante --resume <session id>` | Nushi asks before both write. |
| oh-my-pi | `omp --resume <session id>` | One writer |
| OpenCode | `opencode --session <session id>` | No lock or warning. The list includes unmarked subagent sessions. |
| Pi | `pi --session <session id>` | Both can write without warning. |
| PiG | `pig --session <session id>` | Both can write without warning. |
| Freehand | `freehand --resume <session id>` | No session list in Nushi. Another process blocks access. |
| Antigravity | `agy --resume <session id>` | No lock or warning |
| Deshi | `deshi --resume <id> -p "…"` | Nushi identifies the active writer and waits to send your message. |

The Deshi command sends one prompt. Nushi offers no interactive terminal session for Deshi. Deshi shares chats and connections with its CLI in `~/.deshi` or `$DESHI_HOME`. You can also add providers with `deshi connect add`.

### Moving and deleting sessions

For the agents below, moving a chat with messages creates a separate session in the new folder. The original stays in place when its folder still exists.

- **Ante** copies the session if the original folder no longer exists, for example after worktree removal.
- **oh-my-pi** runs `omp --fork` without loading the project. Use the path omp expects, such as `/tmp/x` instead of `/private/tmp/x`. Avoid symlinks. Nushi can't delete omp history.
- **OpenCode** needs 2.4.5 or later to move a chat, even within one repository. Subagent sessions stay behind and the new cost starts at zero. **Delete** deletes the session.
- **Pi and PiG** use `pi --fork` and `pig --fork`. **Delete** moves the session file to the Trash.
- **Freehand** copies the whole session folder for moves, forks and side chats. You can't fork at a message. The copy keeps the conversation and original folder reference, including earlier `AGENTS.md` context. It loses earlier undo checkpoints.
