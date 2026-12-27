# Remote access, the relay and the phone

[Security notes](../security.md)

### Whoever serves the web app

Use the phone app only from a relay you run. A paired phone has full client access. Whoever serves the app can supply code that steals its device key.

- **Limits:** A relay with `-origin` supplies trusted code. HTTPS is mandatory except for localhost and loopback addresses.
  - The host enters the CSP and origin check directly. Use an IP address, localhost or a hostname with letters, digits and hyphens in each label.
- **Not covered:** The relay operator, anyone controlling the Pi or anyone with a certificate for its name can replace app code.
  - Anyone who can publish or replace release assets can also replace the app. The relay archive includes the app and the same release supplies its SHA-256.
- **See:** [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md), [ADR 0113](../adr/0113-the-relay-has-the-web-app-built-in.md), `relay/web.go`.

### Cloudflare in front of the project's relay

Cloudflare began terminating TLS on 2026-10-27 for the project relay at `nushi.example.com`.

- **Not covered:** Cloudflare and anyone controlling that account can serve malicious code that steals the device key, just like the host.
- **Limits:** Rocket Loader once rewrote the page script. The CSP's Trusted Types policy blocked the loader. Tailscale on the phone would keep TLS on the Pi.
- **See:** [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md).

### The phone's device key

Any script on the app origin can steal the key and run code as you on the Mac until you revoke access.

- **Writes:** The phone stores the raw X25519 key beside the pairing in IndexedDB.
- **Limits:** Use a dedicated origin without third-party code. Another service on the same origin shares IndexedDB. Use Revoke on the Mac to end access.

| Relay CSP | Rule | Reason |
| --- | --- | --- |
| Default | `default-src 'none'` | Block other sources |
| Scripts, images, fonts and connections | Same origin, including its WebSocket for connections | Keep app resources local to the origin |
| Connections and images | Also the origin's own `blob:` URLs | The app reads selected files and photos through these URLs. |
| Scripts | `wasm-unsafe-eval` | CanvasKit |
| Styles | `unsafe-inline` | Flutter engine |
| Trusted Types | Required for scripts | Safari 26+ |

- **See:** [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md), reviewed by subagents on 2026-10-27. `relay/web.go`.

### Static files on the relay

Clients that request large files without reading them can occupy connections.

- **Limits:** Static responses share the per-address and per-/48 connection limits and a write deadline.
  - When all plain connections fill, the relay frees a slot from the busiest /48.
- **Not covered:** Static files have no separate bandwidth limit.
- **See:** [ADR 0033](../adr/0033-the-relay-is-a-dumb-pipe.md) (2026-11-21), `relay/web.go`.

### The service worker's cache

A compromised file in the phone's cache could survive a server repair.

- **Limits:** The service worker installs, retains and serves only responses from its own server that match the build's SHA-256 values.
  - The build embeds hashes in `sw.js`. Fallback font hashes come from fonts.lock.
  - Every file carries `Cache-Control: no-transform`. Proxies that honor it avoid rewrites that would break installation.
- **Not covered:** Hashes cannot establish whether the server itself serves trustworthy code. After a compromise, remove the app from the Home Screen. Forget alone is insufficient.
- **See:** [remote.md](../remote.md), [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md).

### The pairing link and QR code

Anyone who sees the QR code during its 5 minutes of validity needs only the six-digit code to pair without a token.

- **Sends:** The one-time secret travels in the link fragment through the QR code, clipboard or AirDrop.
  - The iOS Camera opens the link in Safari. The fragment stays on the phone.
  - Universal Clipboard shares copied links with your other Apple devices.
- **Limits:** The app removes the fragment after reading it. The link works once and still requires the six-digit code.
- **See:** [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md), [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md).

### Scanning a QR code in the web app

- **Reads:** A tap starts the camera. The stream ends when you leave the screen.
- **Runs:** The page or `qr_worker.js` decodes and discards each frame. The decoder only computes locally.
  - Nushi includes jsQR 1.4.0 unchanged from the npm registry archive after checking SHA-512.
- **Limits:** The relay's Permissions-Policy allows camera access only for its own origin.
- **See:** [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md).

### Approving a pairing on the Mac

The Mac app offers Allow or Deny for every pairing it sees, regardless of who started it. Closing the app removes that prompt.

- **Writes:** Without the app's Allow (ConfirmPairing's `here`), Remote sets `Device.unconfirmed`. The log records the device ID without its name.
- **Limits:**
  - The row chip and pairing dialog flag the device until you select It's mine. The app also notifies you once per run regardless of notification settings.
  - Every pairing sends a push to other devices. A later push can replace it because the phone uses one tag.
  - Reset excludes flagged devices from both the retained list and the list for pairing again.
- **Not covered:** The flag can reveal an unattended pairing through Nushi. A determined attacker can bypass it.
  - Any token holder can enable remote access. They can start and approve pairing before you answer. This includes an agent in permissive mode ([ADR 0024](../adr/0024-the-agent-can-read-the-token.md)).
  - Code running as you can set `here`, mark a device known or quit the app.
- **See:** [ADR 0159](../adr/0159-revoke-and-reset-for-a-lost-phone.md), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md), `internal/api/remote.go`.

### A paired phone

Anyone holding a paired phone has full access to chats, permissions, terminals, MCP and adapters.

- **Limits:** The handshake authenticates the device, so the remote API skips the token check. The channel refuses SetRemote, StartPairing, ConfirmPairing, RevokeDevice and other `macOnly` calls.
- **Not covered:** A phone can read the token through a terminal and make those calls locally, including pairing another device.
- **See:** [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md), `internal/api/api.go` (`macOnly`).

### Pasting into a message

- **Reads:** Tapping **+ › Paste** asks the browser for clipboard items. Nushi reads plain text or, when the item has no text, a PNG. On browsers with only text access it asks for text. Opening **+** alone does not request the clipboard. With the phone’s own Paste menu, the browser inserts plain text directly and Nushi receives files from the paste event.
- **Writes:** Text replaces the selection or goes at the cursor. Pictures use the same attachment limits as picked files. Both stay in the draft until you send it.
- **See:** `app/lib/phone/paste.dart`, `app/lib/phone/paste_web.dart`.

### Checking spelling on the phone

- **Reads:** The browser edits the draft in a plain text area. Nushi enables spelling there and in other multiline fields that allow autocorrection. The pairing link has autocorrection and spelling turned off.
- **Limits:** The browser and keyboard control how they process the draft. Check their settings if you want to avoid online spelling services. Nushi makes no spelling request to the daemon or a dictionary service.
- **See:** `app/lib/composer/browser_field_web.dart`, `app/lib/phone/keyboard_web.dart`, [ADR 0083](../adr/0083-spell-check-is-the-macs-own.md).

### Sending a message from the phone

Return starts a new line in the composer. This prevents an accidental key press from sending an unfinished draft or interrupting a turn.

- **Sends:** The composer submits a draft with `SendPrompt` only when you press **Send**, **Queue**, **Send instead** or **Stop and send**. Both ■ and **+ › Stop and keep draft** request `CancelTurn` without submitting the draft.
- **See:** [ADR 0147](../adr/0147-enter-starts-a-new-line.md), `app/lib/composer/composer.dart`.

### Where a chat was read on the phone

Opening a chat left scrolled up can read part of its history without a tap, to show the same line again.

- **Reads:** One `GetChatItems` for that chat, through the item last at the top. Only when the chat's ordinary snapshot lacks that item.
- **Limits:** One request per opening. It isn't retried after a failure, a lost link or an answer without the item. The chat then opens at its latest.
  - It's the only automatic history request of such an opening. The usual one near the top of the list waits until you scroll up, pull at the top, go to a pin or a match, or tap the earlier items, even when what loaded is shorter than the screen.
  - The daemon returns 2,000 items at most, plus its usual reach back for a subagent's call. The phone drops an answer without the item.
  - The place is an item ID, an offset and a count. The phone holds it in memory only and writes nothing new to IndexedDB. A reload forgets it.
- **Not covered:** The call shows a paired phone nothing it couldn't already read by scrolling up.
- **See:** [ADR 0154](../adr/0154-a-transcripts-place-kept-as-an-anchor.md), `app/lib/transcript/transcript_anchor.dart`, `app/lib/daemon/daemon_pages.dart`.

### The Noise key (`remote-key.json`)

The Noise key authenticates the Mac to the phone. Anyone with the key can impersonate the Mac.

- **Writes:** The Mac stores `remote-key.json` with mode 0600.
- **Not covered:** Any process running as you can read it. Paired devices can also read it through `GetFile` or a terminal.
- **See:** [ADR 0033](../adr/0033-the-relay-is-a-dumb-pipe.md), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md). Reviewed in milestone V and on 2026-11-04. `internal/store/remote.go`.

### Revoke

Revoke unpairs one device. Other phones need time to switch to the new rendezvous ID.

- **Writes:** The daemon generates a Noise key and stores the new ID in `Remote.id`.
- **Limits:** For 30 days the old ID answers with the old key only for devices still due to move.
  - Apps from before 2026-11-04 must update first. Sending the new ID in `Remote.rendezvous` would move them with the old key.
- **Not covered:**
  - A revoked phone with a copy of `remote-key.json` can impersonate the Mac to phones still using the old ID.
  - Revoke preserves the VAPID key in `vapid.json`. Pairing again also preserves it because phones reuse their subscriptions.
  - A revoked phone with copies of `vapid.json` and `devices.json` can still send pushes to other phones. Revoke and reset replaces both keys.
- **See:** [ADR 0033](../adr/0033-the-relay-is-a-dumb-pipe.md), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md), `internal/features/remote/remote.go`.

### Revoke and reset (`ResetRemote`)

Use Revoke and reset on the Mac for a lost or stolen phone. Start over retains no devices.

- **Writes:** The daemon replaces the Noise, listen and VAPID keys. It first writes `remote-key.json` with an unfinished marker. The log records counts.
- **Limits:**
  - If the first write fails, nothing changes. Later failures leave the marker, which blocks pairing until another call or daemon restart completes the reset.
  - Startup completes the reset before push reads `vapid.json`. Pairing cannot use either old key.
  - Reset keeps only unflagged devices that paired before the lost phone and still have a connection they opened. It unpairs all others.
  - The daemon sends retained devices the new ID on that channel and removes their stored push subscriptions.
  - Only retained devices can use the previous ID and key. The daemon immediately drops all earlier IDs.
  - The completion screen lists retained devices. Flagged devices never appear there or in the list for pairing again.
- **Not covered:**
  - A lost device can impersonate the Mac at the old ID and push to old subscriptions until affected phones forget the Mac.
  - On each phone that needs pairing again, select Forget this Mac before typing anything.
  - A dead channel can appear connected until the relay's 90-second idle timeout. A channel can also close before the new ID arrives.
  - In either case, a retained phone faces the same risks as after Revoke. Settings marks it as awaiting migration until it connects at the new ID.
  - The push service still accepts old signatures for a retained phone until its next connection removes the old subscription. Reopen Nushi there before enabling notifications.
  - A token holder can change flags and manipulate pairing dates. Pairing the same key again normally preserves its first date.
  - A lost phone could add another device, revoke itself and pair again to appear newer than that device.
  - A thief with the token can call ResetRemote or RevokeDevice to disconnect your devices.
- **See:** [ADR 0159](../adr/0159-revoke-and-reset-for-a-lost-phone.md), `internal/features/remote/reset.go`, `internal/features/remote/remote.go`, `internal/api/remote.go`.

### Web Push: the VAPID key and subscriptions

The daemon signs pushes with the VAPID key. Anyone with copies of the private key and subscription details can send pushes.

- **Writes:** The daemon stores the private key in `vapid.json` (0600) and never logs it. Each device record in `devices.json` holds its subscription endpoint and keys.
- **Limits:**
  - Clients receive only the on/off state. Only the device's own channel can set its subscription or view. Only the Mac sends tests.
  - Revoke, Revoke and reset, and HTTP 404/410 responses remove subscriptions from the daemon.
- **Not covered:** The push service still accepts old signatures until the device unsubscribes through Forget this Mac or a retained device reconnects.
  - Revoke and reset replaces the VAPID key ([ADR 0159](../adr/0159-revoke-and-reset-for-a-lost-phone.md)).
- **See:** [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md), `internal/features/remote/push.go`.

### Web Push: sending a push

- **Sends:** The daemon uses the Mac proxy and HTTPS on port 443 for Apple, Google, Mozilla and Microsoft push services.
  - It requires a plain hostname without an IP literal, zone or explicit port. It never follows redirects.
  - Chat pushes include the title, kind, agent and chat ID without chat content. Assistant pushes use "Assistant" in place of the agent name.
  - If a scheduled assistant run returns only `<nushi-quiet/>`, neither the phone nor the Mac receives a notice (ADR 0168).
  - A `paired` push goes to other devices. Its title includes the new device name. Its topic uses a hash based on the device ID.
- **Writes:** Failure logs omit endpoints. The daemon logs only the response status.
- **Not covered:** The third-party service sees this metadata in clear text.

| Field | What it reveals |
| --- | --- |
| `Topic` | A one-way hash links pushes by chat ID and kind. Finished and failed turns share a topic. |
| `Urgency` and `TTL` | Distinguish prompts and questions from completed turns |
| VAPID `sub` | Relay host |
| Time | Send time |
| Padded size | Payload size after padding |

- **See:** [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md), `internal/webpush/webpush.go`.

### The proxy's PAC file

The Mac proxy settings can name a PAC script. Nushi asks macOS to run it to select a proxy.

- **Reads:** Nushi fetches the PAC file directly.
- **Runs:** `osascript` passes the script to CFNetwork's `CFNetworkCopyProxiesForAutoConfigurationScript`.
  - On first use, `launchd` started `CFNetworkAgent` as root. During a slow evaluation, that process consumed the CPU while `osascript` waited.
  - Its plist disables the JavaScriptCore JIT. This finding comes from reading the plist without testing the JIT.
- **Limits:** The script sees only `scheme://host:port/`. `TestPAC` checks that the path and query containing the rendezvous ID stay private.
  - Fetch and evaluation each have a 10 s timeout.
- **See:** [ADR 0033](../adr/0033-the-relay-is-a-dumb-pipe.md), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md), `internal/sysproxy/pac_darwin.go`, `/System/Library/LaunchDaemons/com.apple.cfnetwork.cfnetworkagent.plist`.
