# 0179. Windows previews' limits, as on the Mac

Status: accepted, 2026-12-27. Amends [0134](0134-the-apps-capabilities-on-windows.md), whose differences from the Mac's preview it closes.

## Context
ADR 0134 put a file's preview in WebView2 with three differences from the Mac's (`docs/security/web-views.md`): the page's script could read any file under its root, served as an https origin; cookies were kept for the `pages` profile while any web view was open; and one click could let several navigations out. WebView2 has no switch for any of them. `SetVirtualHostNameToFolderMapping` serves any file to any request of the host, a script's `fetch` and XHR too, and its requests never reach `WebResourceRequested`.

## Decision
- **The runner serves a page's folder itself** (`web_files.cpp`), on the same host (`p<hash>.nushi.example`), in place of the folder mapping. A `WebResourceRequested` filter for the host, of every resource context and every source kind (frames' and workers' requests too), answers each request from the folder; none goes to the network, and a host the view served before keeps its filter, so any request for it gets a 404.
- **A file is served only by a type it knows, to the kind of request that type is for.** Its name's extension gives the type: pages (`html`, `htm`, `xhtml`, `svg`) and PDFs to documents, `svg` to images too, styles to stylesheets, scripts (`js`, `mjs`) to scripts, pictures to images, audio and video to media, fonts to fonts, `vtt` to text tracks (which WebView2 reports as media). Fetch, XHR, event sources, beacons, manifests and the rest get a 403, and nothing a script reads as data (JSON, text, WebAssembly) nor a file of any other type is served at all. A `file:` page on the Mac loads its pictures, styles and scripts the same way and can't fetch its neighbours either.
- **Only a plain name inside the folder.** A path's names, `%`-escapes decoded, may not be `.` or `..`, hold a separator, `:` (a stream), a wildcard or a control character, or end in a dot or a space. The file is opened under the folder's own final path (`\\?\`, so `CON` names a file, not a device), must be a regular file, and once links are followed must still be inside the folder and have its own name's type: a link, or a short name (`DATA~1.PNG`), can't give another file a type it hasn't.
- **Each response is the file's bytes, a range of them if asked** (one `bytes=` range, for media), through a stream over the handle that was checked, with `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`.
- The diagram pane and the transcript's renderer are served the same way: `mermaid.html` is a document and `mermaid.min.js` a script.

## Consequences
- A page that fetches its own data (a JSON or CSV file beside it) gets nothing in the app; Open in browser shows it working.
- A page's script still runs the folder's other scripts and sees what they define, as on the Mac.

## Alternatives considered
- The folder mapping with `COREWEBVIEW2_HOST_RESOURCE_ACCESS_KIND_DENY_CORS`, as before: it keeps other origins out, but the page's own fetch is same-origin.
- No network for the page, or serving the page alone: pages with pictures and styles beside them would break, where the Mac shows them.
- A custom scheme (`CoreWebView2CustomSchemeRegistration`): registered when the environment is made, for every web view of it, with the same serving to write; an https host keeps the page a secure context, as pages expect.
