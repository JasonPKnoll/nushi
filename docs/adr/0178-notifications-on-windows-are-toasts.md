# 0178. Notifications on Windows are toasts

Status: accepted, 2026-12-27. Amends [0125](0125-the-app-runs-on-windows.md) (the app on Windows, its notifications off) and [0134](0134-the-apps-capabilities-on-windows.md) (the app's capabilities on Windows).

## Context
On the Mac and Linux, a chat's prompt, its question and its turn's end notify, a click opens the chat, and the app's icon counts the chats that need you (ADR 0097, 0104). On Windows, `WindowsAlertCenter` did nothing (ADR 0125). Windows's notifications are toasts (`Windows.UI.Notifications`), and a toast names the app that sent it by its AppUserModelID. A packaged app has one from its package; an app without a package, as `nushi.exe` is, has none until it registers one, and Windows shows no toast from an id it doesn't know.

## Decision
- **Identity**: the runner sets `com.nushihq.Nushi` (the Linux app's id) on its process with `SetCurrentProcessExplicitAppUserModelID`, before its window is made, and registers it at every start under the user's `Software\Classes\AppUserModelId\com.nushihq.Nushi`: `DisplayName` Nushi and `IconUri` the `app_icon.png` beside `nushi.exe` (the icon's art at 256, `make icons`), so a moved or updated app registers where it is now. A run with `NUSHI_DATA` set has an id of its own, `com.nushihq.Nushi.data` and the 64-bit FNV-1a of the folder as `NUSHI_DATA` spells it in 16 hex digits, named `Nushi (<folder's name>)`: a development run's toasts are never the installed app's. A Start menu shortcut to Nushi carries the same id (`System.AppUserModel.ID`), or Windows shows the running window as another app than the shortcut pinned to the taskbar.
- **Toasts**: a host in the runner (`windows/runner/alerts.cpp`, on the `nushi/alerts` channel, as the Mac's), not a plugin, through the Windows Runtime's ABI by WRL, as `web_views.cpp` drives WebView2. The app writes each toast's XML (`toast_xml.dart`): ToastGeneric's title, then the body's first line and the rest, every text escaped and stripped of what XML can't hold (a control character left out, half a surrogate pair replaced), the title cut at 200 characters and the body at 600; silent (`<audio silent="true"/>`) unless Sound is on. A toast's tag is its id and its group its chat, each cut and hashed past Windows's 64 characters, so a toast posted with the same id takes the place of the one before, a withdraw takes back the toasts in the history with the tags it names, and a chat's clear its group. Windows asks no permission: whether it shows Nushi's toasts is the notifier's setting, denied when the user, a policy or Windows turned them off, and Open Notifications… opens Settings' Notifications page (`ms-settings:notifications`, through Explorer). Toasts show while Nushi is in front too, for another chat, as on the Mac.

## Consequences
- Nushi's taskbar button goes by its id, not by `nushi.exe`'s path: a `nushi.exe` pinned to the taskbar before this is a button apart from the running window's.
- The registry keeps the registration after Nushi is removed, unless its uninstaller takes it away.
- A chat's prompt, question and turn's end, and a device paired without this PC's Allow, notify on Windows as on the Mac. A toast left in the notification centre keeps its chat's title and failure until it's dismissed, the chat is opened or deleted while Nushi runs, or the needs-you is answered.

## Alternatives considered
- A Start menu shortcut carrying the id, which older Windows needed for toasts from an app without a package: the registry's key alone, with no shortcut, is how the Windows App SDK and the Windows Community Toolkit register an app without a package, and the app works where nothing installed it.
- An id of the executable's path, as the Windows Community Toolkit makes for an app without one: a shortcut made by an installer couldn't carry it.
- `flutter_local_notifications`, which has a Windows implementation: it registers one on every platform, and its Mac one would take `UNUserNotificationCenter`'s delegate from `Alerts.swift` (as ADR 0134 kept WebView2's plugin out of the Linux build).
- `local_notifier`, on the WinToast library: it makes a Start menu shortcut of its own to carry the id.
- C++/WinRT: its errors are exceptions, which the runner (built as Flutter makes it, `_HAS_EXCEPTIONS=0`) would catch around every call; WRL's HRESULTs are what `web_views.cpp` checks already.
