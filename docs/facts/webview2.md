# WebView2 facts

What Nushi's Windows web views (`app/windows/runner/web_views.cpp`, `web_files.cpp`) depend on, as seen when they were built against the versions named below. Read it before changing that code.

## Serving a folder and cookies (runtime 159.0.4402.78, SDK 1.0.4258.31, Windows 11, 2026-12-27)

Seen in a probe of Nushi's own: a window of its own with an in-private controller in a `pages` profile, as the app makes one, serving a test folder through `ServedFolder`, and an HTTPS server on loopback that set `SameSite=None; Secure` cookies, plain and `Partitioned`, and logged each request's `Cookie` header. The page reported what it saw by its own script; nothing was clicked or typed.

- Microsoft documents that [the original request filter](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2#addwebresourcerequestedfilter) only covers the main frame and same-origin frames. Sandboxed frames have distinct opaque origins. [ICoreWebView2_22](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2_22) covers all frames.
- By WebView2's documentation: a host mapped with `SetVirtualHostNameToFolderMapping` raises no `WebResourceRequested`; the network stack adds cookies after `WebResourceRequested` runs; `WebResourceResponseReceived` is read-only; and no profile setting blocks cookies.
- `WebResourceRequested`, with a filter of every context and source kind, was raised for the main frame's and frames' navigations (`DOCUMENT`), stylesheets (`STYLESHEET`), pictures (`IMAGE`), fonts (`FONT`), classic and module scripts (`SCRIPT`), and both `fetch` and XHR, each reported as `XML_HTTP_REQUEST`. A dedicated worker's script, a service worker's and the favicon came as `OTHER`.
- A response set in it may carry `Content-Security-Policy: sandbox …`, and it holds: without `allow-same-origin` the document's `origin` is `null`; `document.cookie`, `localStorage`, `indexedDB.open`, `new Worker` and `navigator.serviceWorker.register` threw `SecurityError`; a remote site's frame reported `null` too, and the parent couldn't read a frame of the folder's own page. Edge's PDF viewer showed a PDF served this way, sandboxed or not.
- In-private: a `SameSite=None; Secure` cookie added to the jar through the cookie manager was never sent to its site from a remote picture, script or frame of a preview, sandboxed or not, and none of the plain cookies those responses set was kept. The same profile not in-private sent the added cookie and kept every one.
- Partitioned cookies were kept and sent in-private. From a sandboxed document they came back only within that document: the same page loaded again sent none on its first requests. From a document with an https origin they came back within it as well.

## Windowed hosting (the same runtime and probe)

- Under the parent window, the controller's own window (`Chrome_WidgetWin_0`) belonged to the app's process. Below it, `Chrome_WidgetWin_1` and the deepest, `Chrome_RenderWidgetHostHWND`, belonged to the browser process (`get_BrowserProcessId`), and `Intermediate D3D Window` to a third process. So the mouse messages of a press on the page go to the browser process's window, never the app's.
- The app's process could set a low-level mouse hook (`SetWindowsHookExW(WH_MOUSE_LL)`), and a thread holding one started and stopped in under 30 ms. Whether a real press reaches it was not seen: that needs a real click.
