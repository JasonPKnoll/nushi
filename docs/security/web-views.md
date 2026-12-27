# Web views, previews and diagrams

[Security notes](../security.md)

### Browser tabs: what a tab loads

A Mac browser tab uses WKWebView, a Windows tab WebView2 (see [Browser tabs on Windows](#browser-tabs-on-windows-what-a-tab-loads)). Sites can run scripts and use the network.

- **Runs:** `browserNavigation` allows HTTP, HTTPS and `about:blank` in the main frame, subject to the local network rules below. Links, redirects and `location` changes load in the tab.
- **Limits:** All frames reject `file:` requests. A typed file address opens a preview through the daemon's file watch, as in Files.
  - Subframes can load other sites, `data:` and `about:srcdoc`. The main frame rejects other schemes such as `zoommtg:`.
  - `mailto:` opens Mail only within a second of a pointer press in a web view. Keys do not count because page scripts see Space and Return while you type.
  - The address field ignores nonaddresses without sending searches. Nushi registers no script message handlers, JavaScript channels or console handler.
  - Nushi disables `javaScriptCanOpenWindowsAutomatically`. Targeted links reuse the tab.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `Browser.swift`.

### Browser tabs: the local-network block

WebKit lacks a built-in private network check. Nushi adds rules to keep remote sites from reaching this Mac and local devices. They do not apply in Safari.

- **Limits:** Before the first load, `localNetworkRules` in `browser_local.dart` and `LocalNetwork` in `Browser.swift` install content rules. Failure blocks all loads.
  - Rules cover frames, scripts, images, fetch, XHR and WebSockets, including addresses with usernames or trailing dots.
  - Local top-level pages, including dev servers, and sites you allow retain full network access. Tabs discard outdated compilation results so removing a site takes effect.
  - These addresses count as local.

  ```
  localhost, *.localhost, 127.0.0.0/8, [::1]   loopback
  0.0.0.0/8, [::]                               reach this Mac
  10.0.0.0/8
  172.16.0.0/12
  192.168.0.0/16
  100.64.0.0/10                                 carrier-grade NAT, where a VPN mesh such as Tailscale puts its devices
  169.254.0.0/16                                a cloud's metadata server among them
  fc00::/7
  fe80::/10
  [::ffff:…]
  *.local
  ```

#### Probe results

On 2026-11-06, a probe used `http://public.example/` and loopback servers that logged requests.

- The rules blocked image requests to `127.0.0.1`, `localhost`, `localhost.`, `app.localhost` and `[::1]`, including requests with usernames.
- They blocked fetch, XHR, frames and WebSockets to localhost. Both an allowed site and a page at `127.0.0.1` could make all these requests.
- Typing localhost worked. A script's `location` change also passed the content rules, so Nushi checks navigation separately.

- **Not covered:** The probe omitted subresource redirects to local addresses. Apple says WebKit checks redirect targets. Worker and service worker requests and their top-level URL matching remain untested.
  - Public names can resolve locally (`127.0.0.1.nip.io`, `localtest.me` or DNS rebinding). WebRTC ICE and STUN also fall outside the rules.
  - Dev servers should check `Host` and `Origin`.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: sites let through to the local network

- **Writes:** `app.json` stores hostnames in `localNetworkSites`, each with its own `unless-top-url` pattern.
- **Limits:** In ⋯, Local network access adds or removes the current host. Local pages always show Allowed. Hosts the rules cannot represent always show Blocked.
  - Manage allowed sites… lists removable hosts and asks before clearing all. It also accepts typed addresses through `addressOf` and `siteToAllow` in `allowed_sites.dart`.
  - Local addresses need no entry. Unsupported hosts fail validation. No other action adds sites.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: a site's page navigating to a local address

WebKit treats a main-frame destination as its own top page. Content rules alone would let remote sites navigate to local addresses.

- **Limits:** `browserNavigation` blocks such links, forms, redirects and scripted `location` or `history` changes. The pane explains the refusal.
  - Exceptions cover addresses you type, links you open from chats and the specific history item for Back, Forward or Reload.
  - Each exception lasts one second and requires the same address and navigation kind (`NavigationSource`). Back or Forward without an item requests nothing.
  - `CommitWatch` in `Browser.swift` records each main-frame `WKNavigationType`. `historyItem` identifies the target. A concurrent script receives no blanket permission.
  - Nushi checks the last committed page, ignoring pending typed addresses. For redirects it checks the redirecting address, even if a local page originally opened that site.
  - WebKit exposes redirects through the private `_isRedirect` flag. When unavailable, Nushi applies the stricter rule for the visible page and pending load.
  - A probe checked navigation kinds and redirect flags for typed addresses, redirects, Back, Reload and scripted `location` changes.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `Browser.swift`.

### Browser tabs: the address bar

WebKit reports the destination as soon as navigation starts. A page could otherwise leave its form visible under a different site's address while a request stalls.

- **Limits:** `PageAddress` uses the visible page. `CommitWatch` in `Browser.swift` forwards navigation delegate calls to the plugin and reports commits. Tabs without a watch load nothing.
  - Between commits, the address can change only within the visible page's origin.
  - Tabs reject typed and linked addresses containing usernames. The bar and error headings omit usernames.
  - Outside keyboard focus, the bar emphasizes the host and truncates long hosts from the left to preserve the ending.
  - Plain HTTP pages show "Not secure" (`notSecure`) except on this Mac, including `*.localhost`. Titles and addresses show control and bidirectional marks visibly.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: plain http

- **Limits:** `NSAllowsArbitraryLoadsInWebContent` in `Info.plist` exempts all web views from App Transport Security. Without it, a probe failed to load `example.com` over HTTP with error -1022.
  - Apple already exempts localhost, IP addresses, unqualified names and `.local` names.
  - File and diagram previews keep the main frame on the file or mermaid.html. Only subresources gain HTTP access there.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: certificates, sign-in prompts, downloads and permissions

- **Limits:** Nushi leaves `setOnSSlAuthError` unset. WebKit rejects untrusted certificates without an override. The pane shows the failing address, certificate warning and WebKit reason.
  - A probe observed error -1202 for expired and self-signed certificates.
  - Default Basic authentication fails. Nushi declares neither camera nor microphone access to macOS and refuses both requests.
- **Not covered:** The plugin lacks downloads. An unsupported response should stop loading, but the probe did not test this or WebKit's default location handling.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: logins and stored site data

- **Writes:** The plugin uses WebKit's default persistent store, separate from Safari. Tabs share each site's cookies, logins and storage. The probe observed WebKit blocked third-party cookies across sites.
- **Limits:** File previews share storage but neither send nor retain cookies.
  - In ⋯, Clear browsing data warns about signing out and asks for confirmation. `BrowserData` in `Browser.swift` clears `WKWebsiteDataStore.allWebsiteDataTypes` for every site and reloads the visible tab.
  - This clears cookies, local and session storage, IndexedDB, caches, service workers and file preview storage. Safari and the in-memory diagram store remain intact.
- **Not covered:** Nushi has no private window.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `Browser.swift`.

### Browser tabs: Save screenshot

- **Reads:** WebKit's `takeSnapshot` captures only the visible page area.
- **Writes:** Save screenshot writes a PNG only where you choose in the save panel.
- **See:** `Browser.swift`.

### Links clicked in a chat

A link from an agent or tool can select which browser profile and logins a page uses. The app checks for misleading link text before opening.

- **Runs:** Open local links in built-in browser defaults to on in Settings › General. Local HTTP and HTTPS links then use Nushi's browser store and logins.
  - Other sites and addresses with usernames use the default browser. Only HTTP and HTTPS reach browsers. `mailto:` uses the platform or phone page's mail handler.
- **Reads:** File links use only the chat preview through FindChatFiles and `WatchChatFile`. This includes absolute and relative paths and `~/` under the daemon's home.
  - `file:` accepts an empty host, `localhost` or `~`. Files can lie anywhere. Opening HTML runs the page under the preview rules below. Missing files produce a toast.
- **Limits:** Hover shows the full scheme, host and port. Only the path can shorten. Dart's `Uri` percent-escapes non-ASCII hosts to expose lookalikes.
  - The tooltip flags omitted usernames. For example, `https://bank.example@evil.example` shows evil.example.
  - Remote `file:` hosts and unsupported schemes such as `sandbox:`, `attachment:`, `javascript:` and app schemes trigger a toast without opening anything.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `app/lib/markdown/link_target.dart`.

### Page previews on the Mac

WKWebView opens HTML, SVG and PDF previews with scripts and network access. A downloaded page might sit in your home folder, so its location matters.

- **Reads:** The daemon watch checks for a regular file. The web view then reads it directly from disk.
  - Inside the chat folder or its worktree, previews can read files within that root.
  - Outside those roots, `pageRoot` allows the page's folder only if chat tools wrote it (`chatWrote`). Otherwise only the page loads. Use the default browser for neighboring images and styles.
  - `pagePlace` loads a link pointing outside as its target alone. WebKit checks resolved paths for links the page requests.
- **Limits:** WebKit defaults apply with no script message handlers and no cookies. The `file:` origin keeps `localStorage` and IndexedDB separate from websites.
  - Closing loads `about:blank` to stop the page.
- **Not covered:** The preview policy assumes "we can trust what the agent writes and it's the user's responsibility". Further restrictions remain open. No ADR covers this policy.
- **See:** `Browser.swift`.

### Page previews: no cookies

WebKit treats requests and frames from a `file:` page as first party. Without a cookie rule, a preview could use logins from the shared browser store.

- **Limits:** `CookielessLoads` waits for `PreviewCookies` in `Browser.swift` to install `block-cookies`. Failure blocks loading. Closing a waiting preview cancels the load.
  - In a 2026-11-06 probe, a `file:` frame received a site's cookie after another view signed in. An HTTPS page embedding that site received none. The cookie rule also blocked the file frame's cookie.
- **See:** `Browser.swift`.

### Page previews: leaving the page

The main frame stays on its file. Only one navigation per user action can leave the preview.

- **Limits:** The window event monitor observes pointer presses and releases, Return, Enter and Space inside web views. Flutter misses these events and the plugin lacks WebKit's navigation type.
  - The action permits one navigation within a second. Ordinary typing and held-key repeats grant nothing. Nushi drops unsolicited refreshes and scripted `location` changes.
  - HTTP, HTTPS and file destinations use the default HTTPS browser. This keeps linked `.command` files out of Terminal. Mailto links open Mail.
- **See:** `Browser.swift`.

### The show tool: opening a file

An agent can open a Mac preview without a click. A page can then run scripts.

- **Reads:** `filewatch.Place`, `filewatch.Artifact` and `filewatch.Check` check the path and preview type anywhere without reading file contents. They follow links and require a regular file.
- **Limits:** Paths allow 4096 bytes without NUL. Refusals use fixed text because `tools.Service` logs errors. The reply contains no file data.
  - The `show` event and row input carry the path to the app. Both use `WatchChatFile` to recheck it. The card and row mark control and bidirectional characters.
- **Not covered:** The harness controls permission. Nushi declares no annotations or allow rule. Bypass permissions and "don't ask again" permit silent opening. Freehand, OpenCode and Deshi never ask.
- **See:** [ADR 0068](../adr/0068-an-agent-opens-a-preview.md).

### The show tool: opening a local address (`url`)

- **Limits:** Instead of a path, `show` accepts an HTTP or HTTPS `url` on this Mac's loopback only (localhost, `*.localhost`, 127.0.0.0/8 or `[::1]`).
  - `launchfile.LoopbackURL` parses hosts like a browser. It rejects usernames, spaces, controls and backslashes.
- **Sends:** The daemon sends the parsed address in `show_url`. A browser tab opens it under the same rules as a typed address.
- **See:** [ADR 0100](../adr/0100-agents-run-dev-servers-and-their-logs-show.md), [ADR 0068](../adr/0068-an-agent-opens-a-preview.md).

### Which call is a show call

Nushi must recognize its tools to include the file or server command in a permission prompt.

- **Limits:** Each harness uses `ToolReader` to identify calls. A harness without a reader normally receives no Nushi tools.
  - `MCPInCode` covers calls inside ordinary commands, including Freehand's `bash` and OpenCode's Code Mode scripts.
  - Deshi runs inside the daemon and reports the server and tool directly. A `knownagents` test checks that other supported harnesses recognize show calls.
- **See:** [ADR 0068](../adr/0068-an-agent-opens-a-preview.md).

### Browser tabs on Windows: what a tab loads

A Windows browser tab is a WebView2 the runner makes for it (`browser_tab.cpp`). WebView2 decides a navigation or a request before the runner's handler returns, so the runner keeps the tab's rules itself: `browser_rules.cpp` is the port of `browser_local.dart` and `browser_navigation.dart`.

- **Runs:** The main frame loads HTTP, HTTPS and `about:blank`, subject to the local network rules. Links, redirects and `location` changes load in the tab. Frames load anything but `file:` and, from a site's page, a local address.
- **Sends:** WebView2's SmartScreen is left on, its default (`IsReputationCheckingRequired`): it checks the addresses a tab loads with Microsoft's service and warns of a site reported for phishing or malware.
- **Limits:** Dart tells the runner the sites let through (`sites`) before the first load and whenever they change; a tab whose sites the runner couldn't take loads nothing. The runner's `open` takes only a web page or a blank one.
  - `mailto:` opens the mail app only when WebView2 reports `IsUserInitiated`, a link with a target too. Unlike the Mac's press, a key counts.
  - A window a page opens loads in the tab only when the user started it, as the page's own navigation (`location.assign` in its main frame), which the tab's rules judge as any of the page's; Nushi drops the rest. The host's `Navigate` would be a typed address to Chromium: the probe saw it sent with the other site's `SameSite=Strict` cookie, where the page's own load sends the `Lax` one alone.
  - Web messages and host objects cannot reach the app, and Nushi saves and fills no passwords.
  - Find in a page isn't on Windows yet.
  - Without the WebView2 runtime, with one too old to show a worker's requests (`ICoreWebView2_22`), or when a handler the block needs (requests, navigations, frames, commits, new windows) didn't register, the tab is the placeholder that opens the page in the default browser.
- **See:** [ADR 0176](../adr/0176-browser-tabs-in-webview2.md), `browser_tab.cpp`, `browser_page_windows.dart`.

### Browser tabs on Windows: the local-network block

WebView2 has no content rules, and its runtime (159) has no Local Network Access check yet.

- **Limits:** The runner filters every request WebView2 shows it, of any kind (`COREWEBVIEW2_WEB_RESOURCE_REQUEST_SOURCE_KINDS_ALL`: documents, frames, workers and service workers). It answers 403 to one for a local address, as the Mac's list has them, unless the page on screen and the load in flight are local or let through, and so is the request's sender (`browser_requests.cpp`).
  - WebView2 doesn't say which document sent a request, and the page on screen isn't always it: a site's page the user leaves for a local one sends its pagehide's requests after the local page has committed. A request's sender is its `Origin`, else its `Referer`, which a page can leave out but not point elsewhere; a site's frame or worker in a local page is refused.
  - A request that names no sender goes from a document, never from a shared or service worker. For 2 s after a site's page left the tab for a local one, it goes only to the local page's own origin.
  - The runner refuses unreadable addresses. For local requests, if WebView2 fails to check or read `Origin` or `Referer`, the runner refuses the request even on a local page.
  - A site's page navigating to a local address is cancelled, as on the Mac (`NavigationSource`). The user's ask is `open` (a typed address or a chat's link) or `step` (Back, Forward or Reload), whose history item is named by Chromium's DevTools protocol (`Page.getNavigationHistory`). Each lasts one second and needs the same address and navigation kind. WebView2 says whether a load is a redirect (`IsRedirected`).
  - The error page WebView2 shows reloads itself unasked; Nushi cancels that reload rather than say it was blocked.

#### Probe results

On 2026-12-27, a probe app built from the runner's files ran WebView2 159 with `public.example` mapped to `127.0.0.1` and loopback servers that logged requests; after a review, a second one mapped `site.example` and `other.example`, and logged each request's headers.

- From the site's page, fetch, XHR to `[::1]`, images to `localhost`, a user name's address, `localhost.` and `app.localhost`, a frame, a worker's fetch, `EventSource` and `sendBeacon` reached no server. A script's `location`, a redirect, `history.forward()` to a local page and a window opened with a click to a local address were each refused and said.
- When the user left the site's page for a local one, its pagehide's `sendBeacon`, its CORS preflight, its `keepalive` fetches with and without a Referer and its shared worker's fetches reached no server in three runs of three. A review's probe had seen them reach `127.0.0.1` before the sender check. A pagehide that worked 1.5 s before sending got nothing out.
- A site let through, a page at `127.0.0.1` and Back and Forward to a local history item reached them. After the site's page, the local page's own requests, a `no-referrer` local page's, and a local shared worker's and service worker's did too.

- **Not covered:** WebSockets pass neither the request filter nor DevTools' `Network.setBlockedURLs`: a site's page can open one to this computer or the local network (the probe's did). Dev servers should check `Origin` (`docs/roadmap.md`).
  - A site's page the user leaves for a local one can send, in those 2 s, a request that names no sender to the local page's own origin (the probe's `no-referrer` fetch did). A site's frame in a local page that sends no Referer is judged by the page on screen.
  - A `no-referrer` local page's requests to another local origin, in its first 2 s after a site's page, are refused.
  - Public names can resolve locally, as on the Mac. WebRTC falls outside the filter.
- **See:** [ADR 0176](../adr/0176-browser-tabs-in-webview2.md), `browser_tab.cpp`, `browser_rules.cpp`, `browser_requests.cpp`, `app/windows/runner/test`.

### Browser tabs on Windows: certificates, sign-in prompts, downloads and permissions

- **Limits:** The runner cancels a certificate WebView2 doesn't trust (`ServerCertificateErrorDetected`), with no way past it; the pane says why from WebView2's status (the probe's self-signed certificate gave `CERTIFICATE_IS_INVALID`). It cancels client certificate requests, Basic authentication prompts (the page shows the server's answer), downloads, Save as, other apps' schemes and screen capture, and denies every permission.
  - The address bar keeps the visible page's address until another page commits (`PageAddress`, from `ContentLoading`). Downloads and blocked redirects leave the original address in place.
  - While Nushi explains a failed load, it hides the native window. If changing the allowed sites fails, it closes the view to stop pages using stale permissions.
  - WebView2 loads plain HTTP without an exception. The bar marks it "Not secure" as on the Mac.
- **See:** [ADR 0176](../adr/0176-browser-tabs-in-webview2.md), `browser_tab_limits.cpp`.

### Browser tabs on Windows: logins, stored site data and Save screenshot

- **Writes:** Tabs use a kept WebView2 profile of their own, `browser`, in `%LOCALAPPDATA%\Nushi.WebView2` (beside the previews' in-private `pages`), apart from Edge's. Tabs share each site's cookies, logins and storage.
- **Limits:** In ⋯, Clear browsing data clears the whole `browser` profile (`ClearBrowsingDataAll`: cookies, storage, caches, service workers, its history) through a hidden web view of it, whether or not a tab is open. The previews' in-private data is kept only while one is open.
  - Save screenshot is WebView2's `CapturePreview` of the visible page, written as PNG only where you choose.
- **Not covered:** Nushi leaves third-party cookies at WebView2's default; the probe didn't check whether it blocks them across sites, as WebKit did.
- **See:** [ADR 0176](../adr/0176-browser-tabs-in-webview2.md), `browser_tab_calls.cpp`.

### Pages on Windows: the folder served as a site

Windows gives previews an HTTPS origin. WebView2's folder mapping would hand a page's script any file under the folder, such as `.env` or `.git/config` through `fetch`, so the runner serves the folder itself.

- **Reads:** The root is the chat folder or, for an external file the chat wrote, that file's folder. Other external pages open in the default browser.
- **Sends:** Scripts have network access as on the Mac, where previews use `file:`.
- **Limits:** Each folder maps to `https://p<hash>.nushi.example/` using the first 64 bits of its SHA-256. The reserved `.example` host requires no network connection.
  - `web_files.cpp` answers every request for the host in `WebResourceRequested`, frames' and workers' too. None reaches the network. A host the view served before gets a 404.
  - Each listed type goes only to its kind of request: pages and PDFs to documents, then styles, scripts, pictures, media, fonts and `vtt` tracks. Fetch, XHR and other kinds get a 403.
  - JSON, text, WebAssembly and unlisted types are never served. Nor is a name that is `..` or holds `:`, a separator or a wildcard.
  - After following links, the file must remain under the resolved root, matching its path exactly. Case-sensitive directories can contain separate folders named `Site` and `site`.
  - The file must be regular and retain its own name's type. A link or a short `~1` name can't change its type.
  - Responses carry `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`.
- **Not covered:** Scripts of the folder run in the page, which sees what they define, as on the Mac.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md), [ADR 0179](../adr/0179-windows-previews-limits-as-on-the-mac.md), `web_files.cpp`.

### Pages on Windows: no cookies

A preview's documents get an opaque origin. A page then keeps no cookies or storage and can't read the folder's other pages through a frame.

- **Limits:** Each preview document carries `Content-Security-Policy: sandbox allow-scripts allow-forms allow-popups allow-modals allow-top-navigation-by-user-activation`, without `allow-same-origin`. Its frames, remote ones too, inherit the sandbox.
  - `document.cookie`, `localStorage`, IndexedDB, workers and service workers throw. Nothing the runner serves sets a cookie.
  - Every remote request is third party to the opaque page. The InPrivate profile neither sends nor stores unpartitioned third-party cookies.
  - Module scripts, fonts and styles carry `Access-Control-Allow-Origin: *`, as the opaque page needs CORS for them. Fetch and XHR stay refused. Pictures and media carry none, so a script can't read them through a canvas.
  - In a 2026-12-27 probe, a cookie put in the jar and the cookies a remote picture, script and frame set never reached the remote server.
- **Not covered:** A remote site's partitioned (CHIPS) cookie comes back to it within the same document. A reload or another preview starts without it. The Mac's rule blocks even those.
  - The diagram views keep an HTTPS origin for Nushi's own page, which sets no cookies.
  - A remote frame's origin is opaque too, so the runner can't tell it from the page. It can load the folder's served files and, through CORS, read its modules' exports and its styles' rules. On the Mac a remote frame can't load `file:` at all.
  - Other markup that asks for CORS fails: `crossorigin` pictures and media, subtitle tracks and SVG `<use>` of another file.
- **See:** [ADR 0179](../adr/0179-windows-previews-limits-as-on-the-mac.md), [WebView2 facts](../facts/webview2.md), `web_files.cpp`.

### Pages on Windows: WebView2 and its profile

The Windows runner uses WebView2, the Edge runtime, for file previews, Mermaid diagrams in files and transcripts, and browser tabs (whose profile is [their own](#browser-tabs-on-windows-logins-stored-site-data-and-save-screenshot)).

- **Writes:** The `pages` profile uses `%LOCALAPPDATA%\Nushi.WebView2` beside Nushi's data folder. Chromium adds cache permissions that the daemon rejects inside its own folder.
- **Limits:** Previews and diagrams use InPrivate mode without browser sign-ins. Their site data expires when the last such view closes. Without `ICoreWebView2Environment10`, Nushi uses the default browser.
  - Previews and diagrams require `ICoreWebView2_22`. If WebView2 cannot register every handler and filter every frame for a preview, Nushi offers to open the file in the default browser.
  - Diagram views load only the bundled `mermaid.html` and pinned `mermaid.min.js`, served from the assets folder as previews' folders are.
  - The build downloads a pinned WebView2 SDK from NuGet and checks SHA-256 before use.
- **Not covered:** InPrivate prevents disk persistence only. While any view remains open, the `pages` profile keeps what the diagram views store. Previews keep no cookies, as [above](#pages-on-windows-no-cookies).
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Pages on Windows: leaving the page

The main frame stays on its file. As on the Mac, only one navigation or window per pointer press can leave the preview.

- **Reads:** While a preview is open, a low-level mouse hook (`WH_MOUSE_LL`) on a thread of its own sees every mouse event on the desktop. `web_presses.cpp` keeps only the latest button press: its time, point and window's process.
- **Limits:** Nushi cancels other navigations. It opens one in the default browser only when WebView2 reports `IsUserInitiated` and an untaken press is there.
  - A press counts for 1 second, counted again from its release. Presses `SendInput` made count, as remote-control and assistive tools make them, unless a process of lower integrity made them.
  - The press must hit the view's own windows inside its bounds, or a window of WebView2's browser process outside the app, such as its context menu.
  - Leaving takes the press, so one click opens one tab. A later press anywhere replaces it. If Windows refuses the hook, nothing leaves.
  - Local paths and `file:` destinations must stay inside the folder. Nushi rejects hosts and UNC paths because SMB could send your NTLM credentials. Mail links use the mail app.
  - Nushi cancels downloads and denies all permissions, including camera, microphone, location and notifications. Web messages and host objects cannot reach the app.
- **Not covered:** Keys never count, so Enter on a focused link doesn't leave. The Mac counts Return, Enter and Space.
  - A program of yours that sends input can make a press count. It could open the browser itself anyway.
  - Windows removes a hook that's late without notice. The thread runs at time-critical priority, but if it happens, the next click opens nothing and sets the hook again.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md), [ADR 0179](../adr/0179-windows-previews-limits-as-on-the-mac.md), `web_presses.cpp`.

### Page previews on the phone

- **Runs:** `frame.html` runs preview scripts with network access under its own content security policy.
- **Limits:** Both the relay response and iframe apply `sandbox allow-scripts`. The isolated origin cannot reach the app, IndexedDB or device key. The app ignores posted messages.
  - Only the app can embed the page (`frame-ancestors 'self'` and `X-Frame-Options: SAMEORIGIN`). The app uses `frame-src 'self'`.
  - WebKit gives `srcdoc` and `blob:` frames the app's CSP, which prevents inline scripts. The separate frame avoids that restriction.
- **Not covered:** The phone shares the Mac policy, "we can trust what the agent writes and it's the user's responsibility". No ADR covers further restrictions yet.
- **See:** [Page previews on the Mac](#page-previews-on-the-mac).

### Mermaid diagrams

A hostile diagram can try to run scripts, open links or consume CPU.

- **Runs:** mermaid.js uses strict mode with plain labels and no links or clicks. The hidden view accepts only Nushi's page and pinned script. Parse errors appear as plain text.
- **Limits:** On Mac, one hidden WKWebView renders transcript blocks sequentially with a 10 s timeout per block. `Diagrams.swift` uses a separate in-memory store.
  - On timeout, Nushi discards the view and uses WebKit's private `_webProcessIdentifier` to stop its WebContent process.
  - `WebKitDiagram` file previews block cookies. Only closing permits `about:blank` to stop the preview.
  - On Windows, one hidden WebView2 allows 10 s per diagram, including all page calls. A timeout closes the view and the next diagram uses a fresh one.
  - The phone uses the preview sandbox. The relay supplies `Cross-Origin-Resource-Policy: cross-origin` only for the diagram script.
- **Not covered:** Without `_webProcessIdentifier`, Nushi cannot stop the Mac process directly. WebView2 controls Windows renderer shutdown. A busy process may continue until Mermaid reaches its own limits.
- **See:** [ADR 0057](../adr/0057-mermaid-diagrams.md), `Diagrams.swift`.

### Pages on Linux

Linux uses placeholders for previews and browser tabs. Pages never run inside Nushi.

- **Runs:** The runner (`nushi/browser`) uses GIO's HTTPS handler, never `xdg-open`. Only HTTP, HTTPS and file URLs qualify, so file types cannot select another application.
- **Limits:** Opening requires the placeholder button, Open in browser, the address bar button or Return, a show row's Open or a chat link.
  - Agent `show` calls and server starts never open pages automatically. A preview uses only the path the daemon watch checked. Chat web links allow only HTTP and HTTPS.
  - The show row uses the agent's original argument rather than the daemon's checked address. Open appears only for HTTP or HTTPS without a username, as on Mac.
- **Not covered:** The default browser uses your own profile, cookies, logins and browser policies. Nushi adds no cookie block, chat folder restriction for `file:` pages or local network block.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Find in a page

On the Mac, ⌘F in an HTML preview or browser tab can reveal matching text to the page while highlights remain visible.

- **Runs:** `PageFind` in `app/macos/Runner/PageFind.swift` runs `PageFind.js` in `WKContentWorld.defaultClient`. Page scripts cannot access its variables.
- **Reads:** The script searches visible text. Only the match count and current index return to Nushi. Nushi sends nothing over the network.
- **Limits:** The script takes query and colors as arguments. It checks colors for `rgba()` syntax before using them in an adopted stylesheet.
  - The CSS Custom Highlight API marks matches without changing the DOM or selection or firing search events.
  - WebKit can retain the page's copy of the highlight registry after removal in another world. On Esc or a new query, Nushi empties ranges before removing highlights.
  - Nushi avoids `WKWebView.find` and the private `_findString:options:maxCount:`. Both can expose matches through selection (`selectionchange`, `getSelection()`), reveal `hidden="until-found"` text (`beforematch`) and change window focus.
- **Not covered:** Page scripts can inspect `nushi-find` and `nushi-find-now` ranges in `CSS.highlights` to read matching text and identify the current result.
  - The page can inspect stylesheet colors and observe scrolling to a match.
- **See:** [ADR 0143](../adr/0143-a-page-finds-with-a-script-of-its-own.md), `app/macos/Runner/PageFind.swift`.
