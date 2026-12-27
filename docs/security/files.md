# Files and folders

[Security notes](../security.md)

### Files someone else chose

A repository, skill author, model or background shell can choose a file that stalls the daemon or exhausts memory.

- **Reads:** `internal/regularfile` handles repository settings, skills, files named by models, trust records and Claude's background output.
  - The daemon reads background output only at this path.
  ```
  <tmp>/claude-<uid>/<project>/<session>/tasks/<id>.output
  ```
  - `<tmp>` uses the daemon's `$CLAUDE_CODE_TMPDIR` or defaults to `/tmp`.
  - On Windows it is `<tmp>\claude\<project>\<session>\tasks\<id>.output`, `<tmp>` being the user's temp folder (`TEMP`, else `TMP`, as Node reads it). Node has no uid there.
  - Windows' names are matched with ASCII letters' case ignored and every other character as it is. That's stricter than NTFS, which folds other letters' case too (`É` is `é`), so a path that differs only in such a letter's case is refused, not read.
- **Limits:**
  - The daemon checks for a regular file before opening it and again on the open handle.
  - It never waits on a FIFO or opens a device. It follows links only where the agent does.
  - Full reads fail if the file grows beyond its limit. The daemon never decodes a truncated Codex `config.toml`.

| File | Read limit |
| --- | --- |
| Agent settings, including Codex | 64 MiB |
| `SKILL.md` | 4 MiB |
| Previous text of a write | 1 MB |
| Preview | 5 MB |
| Background output | Last 64 KiB |
| `.git` file and worktree record for the trust key | 64 KiB |

- **See:** [`internal/regularfile`](../../internal/regularfile/regularfile.go).

### A folder's files for the trust card

- **Reads:** For Codex, Ante, omp and OpenCode, one scan reads each file in full to calculate its hash.
- **Limits:**
  - The scan stops at 4,096 entries (files, folders and links) or 64 MiB total.
  - If either limit prevents a complete scan, the last row reports unread files. Nushi cannot remember the folder and asks every time.
  - For files over 256 KiB, the card keeps the name and hash without the text.
- **See:** [`internal/folderfiles`](../../internal/folderfiles/folderfiles.go).

### A project's icon

The Mac sidebar can show an image from a repository. The repository controls the contents.

- **Reads:** The client supplies only an absolute folder path. The daemon tries `.png` then `.jpg` at each location in order.
  ```
  icon
  logo
  .github/icon
  .github/logo
  assets/icon
  assets/logo
  docs/images/logo
  build/icon
  src-tauri/icons/icon
  public/icon
  public/logo
  public/favicon
  static/favicon
  web/favicon
  app/web/favicon
  ```
  - Next it checks PNGs in `Assets.xcassets/AppIcon.appiconset` at the root, under `macos/Runner` or under `app/macos/Runner`.
  - It examines at most 64 names per set.
- **Sends:** The app receives image bytes and the type from the signature, regardless of extension.
- **Limits:**
  - `os.Root` confines reads to the folder. `internal/regularfile` checks for a regular file and rejects a final symlink, FIFO or device.
  - `Lstat` must identify each icon set as a directory. The daemon opens it without blocking.
  - The daemon skips files over 256 KiB. It accepts only PNG or JPEG signatures. ICO and SVG fail this check. SVG can contain scripts and links.
  - `internal/imagesize` reads the header without decoding the image. Each side must measure 32 to 1,024 pixels. The longer side cannot exceed 1.5 times the shorter side.
  - Flutter decodes and scales the image for the tile. If decoding fails, the app shows the project initials.
  - The app requests each folder once and caches the result only in memory until exit. Nushi logs no image data.
  - Only the app knows the sidebar projects. The daemon accepts any folder, as `ListFiles` and `GetFile` already do locally.
  - `api.serve` restricts this `macOnly` call to the local socket.
- **Not covered:** Intermediate links and links substituted after the check can still resolve within the root.
- **See:** [ADR 0112](../adr/0112-project-tiles.md), `GetProjectIcon`, [`internal/projecticon`](../../internal/projecticon/projecticon.go), [`internal/imagesize`](../../internal/imagesize/imagesize.go).

### Editing in the preview

The Mac app saves through the daemon. A rename could otherwise bypass read-only permissions or replace another user's file.

- **Writes:** Only `WriteChatFile` writes the edited file. The app keeps unsaved text off disk.
- **Sends:** The watch reports each file's SHA-256, editability and read-only status. After a save, each chat holding the file includes its path in the next agent prompt. Pending paths stay in memory.
- **Limits:**
  - The preview can edit any file `WatchChatFile` can read if it passes the checks below. Each save locates the open file again with `filewatch.Place`.
  - `filesave.resolve` follows links to the target. Subsequent operations use `os.Root` in the target folder.
  - An existing file must be regular, have one hard link and match the SHA-256 the app last read.
  - The daemon user must own the file and have the write bit.
  - On Windows, `GetFileInformationByHandle` supplies the link count. The open handle's security descriptor must name the user or, for an elevated administrator, Administrators. The read-only attribute must be clear.
  - The size limit is 1 MiB before and after the save.
  - `must_not_exist` requires an absent file. The daemon creates no folders.
  - If a check fails, the daemon refuses the save or returns Stale with the current bytes. Neither outcome changes the file.
  - `atomicfile.ReplaceIn` writes a sibling file and renames it over the target. It preserves permission bits. New files get 0644.
  - Windows preserves the access list. If inheritance would change it, creation uses the original list through the folder handle. This covers explicit lists and files moved into the folder.
  - If Windows cannot apply that list at creation, the save fails. The same rule protects agent settings.
  - Replacement loses the inode and extended attributes. Windows copies only the access list. It drops alternate streams (including download zone marks), hidden and system attributes, and mandatory integrity labels.
  - One lock serializes saves because several APFS paths can name the same file.
  - `api.serve` permits `macOnly` calls only on the local socket. Server construction determines access, so new transports deny access by default.
- **Not covered:**
  - Paired devices cannot call this API directly. They can still run commands as you through agents or terminals (ADR 0034).
  - Windows checks ownership and links on one handle. `atomicfile.accessOf` opens the path again for the access list. Unix reads the mode from the checked handle.
  - An account with permission to remove and add files can substitute a file between opens. Its permissive list could apply to saved text. A substituted link could leave inherited permissions.
- **See:** [ADR 0096](../adr/0096-editing-in-the-preview.md), [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), [ADR 0034](../adr/0034-noise-between-phone-and-daemon.md), [`internal/filewatch`](../../internal/filewatch/filewatch.go), [`internal/filesave`](../../internal/filesave/filesave.go), [`internal/atomicfile`](../../internal/atomicfile/atomicfile.go).

### Empty scratch folders

- **Writes:** The daemon removes only empty scratch folders it created. It recreates them with mode 0700 before an agent or shell starts there.
- **Limits:**
  - The daemon derives `<scratch>/<chat id>` from the chat ID, never the recorded folder. User-selected folders stay outside `<scratch>`.
  - `lstat` must identify a real directory directly under `<data>/scratch`. The daemon skips links.
  - `os.Remove` refuses even a single `.DS_Store`. Cleanup never uses `RemoveAll`, recurses or removes a link target.
  - Archiving permits removal only after the agent stops and while the chat stays idle. Another chat using the folder prevents removal.
  - At startup the daemon checks stored chat IDs and folders. It removes orphaned folders and archived chats' own folders only if no other chat uses them.
  - If the daemon cannot read chats, it removes nothing. The startup summary logs the count of retained orphan folders without names.
- **See:** [ADR 0067](../adr/0067-forking-a-chat-makes-a-new-chat.md), its 2026-12-03 amendment, [`internal/features/chats/scratch.go`](../../internal/features/chats/scratch.go).

### A tile's own image

Change tile… › Choose image… opens the system file panel. This is the only user-selected file the app reads directly.

- **Reads:** The app reads the selected file once. It never reuses the original path.
- **Writes:** Only Save writes a complete copy to `tiles/` in the data folder.
  - The name uses 32 random hex digits and the format extension. File mode is 0600 and folder mode is 0700.
  - `projectTiles` in `app.json` stores only the copy's name. Replacement, removal, Reset and Remove from sidebar remove the copy.
- **Sends:** Nothing reaches the daemon, agents or network.
- **Limits:**
  - The app requires a regular file. It checks the 16 MB limit before and after reading.
  - `imageKind` in `images.dart` checks bytes regardless of name. It accepts the full PNG signature, JPEG, GIF (87a or 89a) and WebP. It excludes SVG.
  - The same check determines which prompt images pass unchanged.
  - Flutter must decode the image. The dialog explains refusals.
  - The app ignores malformed names in `app.json`. Stored names cannot cause reads or removals outside `tiles/`.
- **See:** [ADR 0112](../adr/0112-project-tiles.md), [`tile_images.dart`](../../app/lib/projects/tile_images.dart), [`images.dart`](../../app/lib/images/images.dart).

### A tile image's memory

A compressed image can expand into a large bitmap.

- **Limits:**
  - The app sizes the shorter side to the tile in screen pixels. It decodes stills at that size.
  - The engine decodes animated frames at full size, one at a time. It scales each frame and releases the original.
  - Before decoding any frame, the app rejects animations whose header exceeds the 4K pixel count (3840 × 2160).
  - The app holds file bytes only during decoding and playback under the pointer.
- **See:** [ADR 0112](../adr/0112-project-tiles.md), [`tile_images.dart`](../../app/lib/projects/tile_images.dart).

### A tile image's framing and trim

Framing and trimming retain the same file and pixel limits.

- **Limits:**
  - `projectTiles` stores `TileCrop` beside the name. It records the center and a zoom up to 8.
  - For stills, the app decodes the shorter side at up to 8 times the tile side. It keeps only the framed square at tile size.
  - The Change tile… framing control decodes the first frame once. Its shorter side measures at most three times the control's side in pixels (672 at scale 2).
  - `TileTrim` stores two frame numbers. Playback decodes and discards earlier frames individually.
  - The dialog scans animated frames once in order. It keeps the current frame and about 24 thumbnails at strip height.
  - Closing the dialog releases the framing image and file bytes (up to 16 MB).
- **See:** [ADR 0112](../adr/0112-project-tiles.md), [`tile_images.dart`](../../app/lib/projects/tile_images.dart).
