# Remote access and the phone

Run [a relay](#the-relay) to use Nushi from your phone. **A paired phone has the same access as the desktop app.** It can run commands and read files on your computer.

## Remote access

Open **Settings › Remote access**. Enter your relay's address (`wss://…`) and enable remote access. Remote access is off by default.

The daemon connects outward. It opens no listening port on your Mac. It uses the login shell's `HTTPS_PROXY` first, then the system proxy or PAC file. It doesn't support WPAD, NTLM or Kerberos.

On Mac, `caffeinate` prevents idle sleep while remote access is on. Closing the lid on battery still puts the Mac to sleep.

Noise encrypts traffic end to end between the daemon and phone ([threat model](adr/0034-noise-between-phone-and-daemon.md)). **Trust the relay host and any proxy that terminates TLS.** Either can change the web app your phone downloads and steal its key.

### Check paired devices

Each device row shows the pairing time and notification status. Use **Send a test notification** to check delivery.

"Not paired from this Mac" means another client with the token confirmed the pairing without **Allow** on this Mac. Check the device name and time. Choose **It's mine** only if you recognize it. Otherwise, [revoke it and reset the keys](#if-a-phone-is-lost-or-stolen).

The pairing dialog also flags this case. The Mac alerts you once per app run. Other paired devices receive "New device paired: …". A later notification can replace that alert. Code running on the Mac can hide the warning ([ADR 0159](adr/0159-revoke-and-reset-for-a-lost-phone.md)).

## The phone

Your relay serves Nushi as a [web app](adr/0054-the-phone-is-a-web-app-with-web-push.md). You can also use a desktop browser. Chrome on Mac supports notifications.

### Pairing an iPhone

Use iOS 16.4 or later. **Pair in the Home Screen app.** It has separate storage from Safari and only it receives notifications.

1. In Safari, open `https://<your relay>/`.
2. Tap **Share › Add to Home Screen**.
3. Open Nushi from the Home Screen.
4. On the Mac, choose **Settings › Remote access › Pair a phone**.
5. In Nushi on the phone, name the device.
6. Tap **Scan QR code**. Allow camera access. Scan the code on the Mac.
7. Compare the six-digit codes. On the Mac, choose **Allow** only if they match. Otherwise, choose **Deny**.
8. For alerts, enable **Settings › Notifications** on the phone. Tap **Allow** when iOS asks.

To pair without scanning, choose **Copy link** on the Mac. If the iPhone Camera opened Safari, use **Copy link** there instead. Paste the link into **Pairing link** in the Home Screen app. Tap **Pair**. Compare the codes as in step 7.

To disconnect, choose **Settings › Forget this Mac** on the phone. This removes its key and pairing locally. Revoke the device on the Mac too.

### Using it

The [assistant](assistant.md) appears first when enabled. While a chat waits for you, **Needs you** follows. Tap a chat there to see what it asks and answer. Below, **Recent** lists every other chat, last active first, and **Pinned** lists the pinned ones in the order you set on the computer.

The chat bar names the project and branch under the title. In a chat you can answer prompts and stop a turn with ■. When **Stop and send** appears, use **+ › Stop and keep draft** to stop without sending.

The message box uses your browser’s text selection and spelling controls. It shows Markdown as plain text while you type.

Press Return to start a new line. Tap **Send** to send your message. While the agent works, what you write can wait its turn (**Queue**) or interrupt it (**Stop and send**). Tap a queued message to edit it, **Send now** to interrupt with it or × to remove it.

- Tap **+ › Paste** to insert copied text at the cursor, replace a selection or attach a screenshot. Your browser may ask you to confirm. You can also touch and hold the message box for the phone’s own Paste menu.
- Before the first message, dismiss the keyboard to see the folder and worktree choices below the box.
- While the keyboard is open, tap **+** to change the model, access or other agent options. They also move there when space is tight.
- Tap the magnifying glass to find a chat by title, agent, project or path, such as `work/seeds`. It searches the listed chats on the phone, not their messages. **Recent** and **Pinned** each show how many matched.
- The bar at the bottom shows whether your computer is connected. Tap it for **Settings**, or tap **New chat**.
- Scroll up for older messages. Tap **↓** for the latest. A chat left scrolled up opens at the same line, or a little off it once the screen's width has changed and the text wraps anew. It opens at the latest instead when it needs you, when that part was rewound, or when it's further up than one request for older messages reaches (about 2,000 items). While the agent needs you it's amber, beside **Waiting for you**. Scrolling keeps the keyboard open. Tap the transcript to dismiss it.
- Open **⋯** for the full title, folder, branch, model and chat actions, including **Stop** for background work. The assistant lacks **Rename**, **Fork**, **Pin** and **Archive**.
- For an expired chat, choose **New chat here**. The old chat stays read-only. Use the computer for moves that require folder approval.
- Tap **Preview** on a tool row or **Artifacts** in the chat bar. HTML and Mermaid open in a sandbox without neighboring files. Use the Mac for PDFs.

#### Notifications

Tap a notification to open its chat. Alerts identify the agent and event, such as "Claude finished", "Codex needs you" or "Claude has a question". An agent crash or exit during a turn counts as a failure.

A workflow sends one alert when it finishes, fails or stops. A newer completion replaces the previous one, including a turn that ends after a workflow.

Nushi skips alerts for the open chat and for turns stopped manually, by sleep or by archiving. Assistant alerts use "Assistant" in place of the agent name. A scheduled reply of only `<nushi-quiet/>` sends no alert on either device.

#### Connection and updates

"Reconnecting…" means the app keeps trying. After a few attempts it shows a possible cause, the last response time and **Try again**. While you search chats with little room above the keyboard, it says only "Not connected".

The phone uses its cache after the first visit. Choose **Reload** when you see "Nushi was updated". Updating the relay changes the minimum daemon version its web app expects (ADR 0004).

If you see "Open Nushi on your Mac to update its daemon", use the Mac app to update it. The phone still works, but newer calls may fail until then.

### If a phone is lost or stolen

**On the Mac, open Settings › Remote access.** Click **Revoke** beside the phone. Nothing changes until you choose an action ([ADR 0159](adr/0159-revoke-and-reset-for-a-lost-phone.md)).

| Situation | Action |
| --- | --- |
| The device is lost, stolen, unfamiliar or possibly in someone else's hands | **Revoke and reset** replaces the remote access and notification keys. The phone could have copied both. |
| You still have the device or erased it and have no reason to suspect misuse | **Revoke** changes the daemon's relay ID and key. Connected phones switch immediately. Others switch at their next connection. |
| You already used plain **Revoke** for a lost device or don't recognize a device that stayed paired | Choose **Start over › Reset…** to replace the keys and unpair every device. |

For phone apps from before 2026-11-04, choose **Reload** when the update appears to complete the relay switch.

Away from the Mac, you can't revoke or reset through Nushi. Erase the phone with Find My or Google's Find My Device. This removes local keys but can't invalidate copies. Reset on the Mac when you return. A sleeping or powered-off Mac answers no requests.

#### After a reset

The dialog lists devices that need pairing again. Only confirmed devices connected at reset time and paired before the lost phone can stay paired. Check the final list. Someone with terminal access and the token could have arranged to keep another device paired.

- **Devices to pair again.** Before typing anything, tap **Settings › Forget this Mac** on each device. Until then, someone with the old keys could impersonate the Mac and send notifications. [Pair again](#pairing-an-iphone). The Mac lists these devices until they pair again or 30 days pass.
- **Devices that stayed paired.** Close and reopen Nushi on each device before enabling notifications again. The old connection still uses the old subscription. If the Mac still lists a device as needing attention, use **Forget this Mac** and pair again.
- **Other access.** Replace and revoke credentials the phone could read, including GitHub and Jira tokens and SSH keys. Signing out leaves copied tokens valid. Check login items, shell startup files, terminals, chats and other running processes.

An interrupted reset blocks new pairings. Click **Finish** or **Reset…** beside **Start over**. Restarting the daemon also completes the reset.

### If the app's code may have been changed

The service worker checks cached files against the build's SHA-256 hashes. It can't tell whether the server supplied a trustworthy build.

1. If the release files themselves were wrong, publish a corrected release.
2. [Reinstall the relay manually](#updating-a-relay-from-a-release) from a release tarball and its `.sha256`. **Don't use `nushi-relay -update` for a suspect binary.**
3. If the service uses `-web <folder>`, remove that option. Keep `-origin`. Remove the old web folder so the relay serves its embedded app.
4. Restart the relay.
5. Purge the proxy cache. Cloudflare can retain hashed files for a year.
6. Revoke every phone on the Mac.
7. Remove Nushi from each Home Screen to clear its storage. In desktop browsers, clear the site's data. Don't rely on **Forget this Mac** in a suspect app.
8. Install the web app again. Pair each device again.

## The relay

Nushi runs no relay for you. The `nushi-relay` binary pairs two WebSocket connections by ID and forwards their messages. Only the daemon with the corresponding key can listen on that ID.

The relay keeps no accounts or message history and logs only startup. It can see addresses, IDs, timing and sizes ([ADR 0033](adr/0033-the-relay-is-a-dumb-pipe.md)).

### Building and running it

Releases include the phone app ([ADR 0113](adr/0113-the-relay-has-the-web-app-built-in.md)). For a source build, choose `make relay-web` to include it or `make relay` for forwarding alone.

```sh
make relay                                   # bin/nushi-relay, no cgo
bin/nushi-relay -addr 127.0.0.1:8080         # plain ws://, e.g. behind a reverse proxy
bin/nushi-relay -host relay.example.com      # wss:// on :443 with a Let's Encrypt certificate
bin/nushi-relay -h                           # the caps: message size, rate, idle time, connections
make relay-web                               # the same with the phone's web app built in, as a release's
bin/nushi-relay -addr 127.0.0.1:8090 -origin https://relay.example.com
```

Use `wss://`. Company proxies often block plain `ws://` upgrades, and iOS normally refuses them.

| Option | Purpose |
| --- | --- |
| `-origin` | Serve the app at the browser's public scheme, host and port. Accept WebSockets only from pages at that origin. Without an origin the relay only forwards messages. |
| `-web <folder>` | Serve a test build from disk. `make web` writes `app/build/web`. With `-host`, the default origin for this mode is `https://<host>`. |
| `-ip-header` | Behind an HTTPS proxy, use its client address header. Set `-origin` to the proxy's public address. See [The client's address](#the-clients-address). |

### Behind a Cloudflare tunnel

The project's Raspberry Pi uses a named tunnel with `cloudflared`. Cloudflare terminates TLS.

```sh
nushi-relay -addr 127.0.0.1:8090 -ip-header CF-Connecting-IP \
  -origin https://nushi.example.com -plain-per-ip 32
```

Set the Mac's relay to `wss://nushi.example.com`. Both ends ping within Cloudflare's roughly 100-second idle limit.

The web app requests dozens of files at once. The example raises `-plain-per-ip` to 32. The default `-plain-per-net` limit is 64 per IPv6 /48 or individual IPv4 address. It can't fall below the per-address limit.

Tailscale Funnel also worked in testing, at about 0.1–0.3 MB/s with several seconds per connection.

### On a VPS

1. [Install a release manually](#updating-a-relay-from-a-release) on a Linux host. Alternatively, build with `GOOS=linux GOARCH=amd64 make relay-web` and copy the binary.
2. Point a DNS name at the host.
3. Open port 443.
4. Run the relay as a service.

```ini
# /etc/systemd/system/nushi-relay.service
[Service]
ExecStart=/usr/local/bin/nushi-relay -host relay.example.com -origin https://relay.example.com -cert-cache /var/lib/nushi-relay
AmbientCapabilities=CAP_NET_BIND_SERVICE
DynamicUser=yes
StateDirectory=nushi-relay
Restart=always
[Install]
WantedBy=multi-user.target
```

The certificate cache is the service's only disk write. Without `-cert-cache`, every restart requests a new Let's Encrypt certificate and risks rate limits.

### On Fly.io

Use a release binary. A plain `go build` omits the web app and refuses `-origin`.

1. In an empty folder, download `nushi-relay-X.Y.Z-linux-amd64.tar.gz` and its `.sha256` from [Releases](https://github.com/afrase/nushi/releases).
2. Check and unpack with `sha256sum -c nushi-relay-X.Y.Z-linux-amd64.tar.gz.sha256 && tar -xzf nushi-relay-X.Y.Z-linux-amd64.tar.gz`.
3. Add the Dockerfile and `fly.toml` below.
4. Run `fly launch --no-deploy`.
5. Run `fly deploy`. For updates, unpack the newer release and repeat this step.

```dockerfile
FROM scratch
COPY nushi-relay /nushi-relay
# -origin: the app's own address. 172.16.0.0/12: where Fly's proxy has been seen connecting from (below).
CMD ["/nushi-relay", "-addr", ":8080", "-origin", "https://my-nushi-relay.fly.dev", "-ip-header", "Fly-Client-IP", "-trusted-proxy", "172.16.0.0/12", "-plain-per-ip", "32"]
```

```toml
# fly.toml
app = "my-nushi-relay"
[[services]]
  internal_port = 8080
  protocol = "tcp"
  [[services.ports]]
    port = 443
    handlers = ["tls", "http"]
```

Fly terminates TLS here. Its edge can see relay metadata, log requests and serve the web app's code. As with Cloudflare, `-plain-per-ip 32` allows concurrent file requests.

**Check the proxy range before relying on it.** Fly doesn't document its proxy address. The example uses 172.16.0.0/12 based on community reports of 172.16.x.x. Run `ss -tn` in a debug image while a phone connects.

- If the range excludes the proxy, all clients share its rate and address limits, including `-listen-per-ip`.
- If it's too broad, any peer in range with access to port 8080 can claim another address. Fly's private IPv6 network lies outside the example range.

To terminate TLS at the relay, omit the port handlers. Run `-host` with `-cert-cache` on a volume. Copy `/etc/ssl/certs/ca-certificates.crt` into the image for Let's Encrypt requests.

### The client's address

Set `-ip-header` to a header the proxy controls, such as `Fly-Client-IP` or `CF-Connecting-IP`. **Never trust a header the proxy forwards unchanged from the client.**

- For a replacement header, nginx can set `X-Real-IP $remote_addr`.
- For an appended header, use `X-Forwarded-For` with `$proxy_add_x_forwarded_for` or HAProxy's `option forwardfor`. The relay reads the last entry by default. For a chain, set `-ip-hops` to the number of proxies that append.

By default, the relay trusts only loopback peers. `-trusted-proxy` replaces that list with comma-separated addresses or CIDRs. Include `127.0.0.1,::1` if a local proxy also connects. Other peers count under their own addresses. Restrict access to the proxy, for example with `-addr 127.0.0.1:8090` for a local proxy.

### Updating a relay from a release

Update the relay alongside the Mac app. Each release includes `nushi-relay-X.Y.Z-linux-arm64.tar.gz` and a `linux-amd64` build with the web app ([ADR 0113](adr/0113-the-relay-has-the-web-app-built-in.md)).

**Updates require trust in the release publisher.** GitHub serves the tarball and `.sha256` over TLS from the same unsigned release. The checksum detects download errors but doesn't authenticate the publisher. The service runs with limited permissions, but the next `sudo nushi-relay -update` runs the installed binary as root. That binary also supplies the app that holds your phone's key ([ADR 0054](adr/0054-the-phone-is-a-web-app-with-web-push.md)).

The relay updates only on request. Don't schedule unattended updates while releases lack signatures ([ADR 0149](adr/0149-the-relay-updates-itself-when-asked.md)).

#### Update a running service

For a root-owned installation in `/usr/local/bin`, run this on the relay host.

```sh
sudo nushi-relay -update -restart-unit nushi-relay
```

The updater checks the latest stable release of `afrase/nushi`. If it's newer, the updater downloads the matching archive and verifies its checksum and Linux architecture without running the binary. It preserves ownership and permissions when replacing the executable. The service then restarts. An equal or older version changes nothing.

- Without root, the command stops before downloading. Without `-restart-unit`, restart the service yourself after installation.
- Failures return exit code 1 and leave the installed relay intact, except when the restart fails. **If restart fails, the new binary is already installed.** Restart the service manually. Repeating the update won't restart it.
- Source builds (`make relay-web`) lack a release version to compare. Use the manual procedure.

#### Install manually

Use this for first installs, recovery or older relays that report `flag provided but not defined: -update`. Download the archive and matching checksum for your architecture. These commands use arm64.

```sh
sha256sum -c nushi-relay-X.Y.Z-linux-arm64.tar.gz.sha256   # its .sha256, from the same release
tar -xzf nushi-relay-X.Y.Z-linux-arm64.tar.gz && sudo install nushi-relay /usr/local/bin/
nushi-relay -version                   # then restart its service
```

For installations before 0.30.0, remove `-web <folder>` from the service. Keep `-origin`. Remove the old web folder. Restart the service.
