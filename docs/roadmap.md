# Roadmap

Track planned work in [GitHub issues](https://github.com/afrase/nushi/issues). Follow the [contribution rules](../AGENTS.md) and [issue conventions](agents/conventions.md#docs). For past decisions, see the [ADRs](adr/README.md) and [October 2026 archive](history/decisions-2026-10.md).

## Decisions to revisit

### Reviews and findings

- Keep Markdown parsing opt-in. If review bots publish threads or check annotations, read those directly.
- Should drafts and cards share one store? Changes keeps comments in `reviews.json` until Send to agent creates cards.
- Claude reports paths relative to the repository. Nushi resolves them from the chat folder. In a subfolder, a relative path can miss the file. An absolute worktree path outside the chat folder opens Files and loses the line in Changes.

### Agents

- [Sessions the agent removed](adr/0015-delete-takes-the-agents-history.md). A matching project folder can hide a change of `CLAUDE_CONFIG_DIR`. Check how Ante and omp report missing sessions. A message in the composer disappears with the chat.
- [Transcript merge](adr/0047-nushis-copy-of-transcripts.md). Manual replay checks covered Claude and the fake agent. OpenCode coverage only included reopening after a daemon restart. Check Codex, Ante, omp, Pi, PiG and Freehand. Test skill switches with real PiG, omp and Ante sessions.
- [OpenCode](facts/opencode.md). Version 2.2.6 runs commands other than `compact` unseen. Offer only `compact` through `opencode.Harness.HidesCommand` until commands run inside the prompt. Then restore all commands, including user commands.
- [Antigravity](adr/0164-antigravity-chats-wait-before-agy-signs-in.md). Remove the wait when agy stops resuming other processes' turns (issue 1872). A shared process runs every folder's hooks in every session. Settings › MCP and session search remain open.
- [Codex](adr/0142-codex-through-nushis-go-agent.md). The Go agent became the default without a replay comparison against codex-acp. Check the [known gaps](facts/codex.md), including expired logins and `thread/items/list` beyond page one. Address gaps in codex-acp-go first.

### Remote access

- Moving artifact pins from the Mac's `app.json` to the daemon would let the phone show them (ADR 0064).
- [Reset](adr/0159-revoke-and-reset-for-a-lost-phone.md). Once the relay stabilizes, consider a separate `paired:<id>` tag with `renotify` for each `paired` push. Later pushes could then no longer replace the alert. To distinguish a reset from an offline Mac, the old ID needs a signal the lost device cannot forge.
- After Revoke, a device beyond 30 days or the eight IDs the daemon monitors can remain listed without access. To unpair it after a restart, the daemon must remember which ID each device received. Today `told` lives only in memory.
- Remote access repeats its heading in Settings. Remove the duplicate when the widget switches to rows.

### Browser tabs on Windows

- [WebSockets](adr/0176-browser-tabs-in-webview2.md). WebView2's request filter never sees them, so a site's page in a tab can open one to this computer or the local network. Block them with a `declarativeNetRequest` extension, or Chromium's Local Network Access once WebView2's runtime has it.
- A site's page the user leaves for a local one can still send, for 2 s, a request with no `Origin` or `Referer` to that page's origin: WebView2 doesn't say which document sent a request ([ADR 0176](adr/0176-browser-tabs-in-webview2.md)). The same extension, or Local Network Access, would close it.
- Find in a page has no Windows script yet ([ADR 0143](adr/0143-a-page-finds-with-a-script-of-its-own.md)).

### Reports to reproduce

- If Reload duplicates a message again, check the app rendering. `reload_test.go` found one copy of each item.
- For missing Nerd Font icons in the Settings terminal preview, see `[controls]` in the archive.

### Assistant home

A few weeks after the next stable release, retire the [beta 3 migration](adr/0168-the-assistant-one-endless-chat.md). `MoveHome` moves `<data>/assistant/home` to `~/.nushi/assistant` once.

- Remove the migration code in `move.go`, `movestep.go`, `movecopy.go` and `movesettle.go`.
- Remove `homemove.json` and its references.
- Remove the old link only if it points to the assistant home.
- Keep `HomeFolder`, `makeNushiFolder`, the lock and the record check.
