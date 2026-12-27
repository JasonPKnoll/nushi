# Nushi's design guide

Start with `app/lib/theme/`, `app/lib/controls/controls*.dart` and `app/lib/controls/widgets.dart`. The ADRs explain the decisions. Update this guide in the same commit as a UI rule change.

## Design checks

`make lint-dart` runs `tools/design-check`. For a deliberate exception, put `// design: <why>` on the same line or directly above it.

- Use shared controls for buttons, dialogs, tooltips and toasts. The check rejects Material buttons, raw `Tooltip(`, `AlertDialog(` outside `nushiDialog`, `SnackBar(` and `SnackBarAction(`. Use `showToast` for temporary messages.
- Use theme tokens for colours, corners and type sizes (ADR [0110](adr/0110-corners-come-from-the-theme.md)). Avoid `Color(0x…)`, `Colors.<name>` except `transparent`, and numeric `fontSize:` values. Use `Motion` or `Waits` for durations.
- Use `withKey` for tooltip shortcuts. Avoid brackets and manual spacing. Follow [Words](#words) for separators. The check reads Dart escapes, interpolations, multiline strings and adjacent literals. It treats invisible spaces and similar punctuation alike. It cannot combine strings joined with `+`.
- Use `BusyWords` for status text, `BusySpinner` for an icon and `Skeleton` for missing content. The check restricts raw `Spinner(` to `controls/` and `motion/`. Explain independent waits when `BusySpinner(` or `BusyWords(` shares a file with a `Button` that uses `runningLabel:`.
- Use `Tap` or `Pressable`. The check rejects `InkWell(`, `InkResponse(`, `ListTile(` and tap handlers on `GestureDetector(` (`onTap:`, `onTapUp:`, `onTapDown:`, `onDoubleTap:`). Right-click and drag handlers can use it. Keep `FocusableActionDetector(` and `PressWatch(` inside `controls_press.dart`. Existing exceptions say `// design: to move onto Tap`.
- Return the Future from `onTap:`, `onPressed:`, `onPick:` and `AppAction`’s `run:` (ADR [0153](adr/0153-every-press-shows-something.md)). Calls to `unawaited(` or `.ignore()` hide work and errors from the control. Mark exceptions that wait for user input, such as file pickers.

`tokens_test.dart` checks AA text contrast on each theme’s fills. Field hints need at least 3:1 contrast and must look distinct from typed values.

Add each new shared control to a gallery sheet in `app/test/gallery/sheets.dart`. Run `make gallery` to draw light and dark sheets in `app/build/gallery/`. Use `ShowLook` to force each state, including `busy:` in `busy_sheet.dart`. `gallery_test.dart` keeps goldens for buttons, small controls, fields, busy states and skeletons.

## Tokens

### Colours (`theme/tokens.dart`, ADR [0086](adr/0086-color-themes.md), [0111](adr/0111-surfaces-and-floating-panes.md))

Read `Tokens` through `NushiTheme.of(context).t`. Themes change token values and keep the same names.

Use fill to distinguish adjacent surfaces (ADR [0111](adr/0111-surfaces-and-floating-panes.md)).

| Token | Fills |
|---|---|
| `window` | window background and sidebar |
| `base` | main pane or phone screen |
| `raised` | cards (`cardBox`), segmented tracks, menus, dialogs and popovers (`floatBox`) |
| `lifted` | buttons, menu fields, keycaps, tooltips, toasts and meter tracks |
| `segment` | active choice in `Segmented` |
| `codeBlock` | code blocks, tool output and diffs |
| `selected` | selected list row |
| `hover`, `pressed` | pointer and press tints |
| `quote` | quoted text |
| `needsWash` | the phone's Needs you card, and a card that waits in its transcript: `base` half way to `needsSoft`, so a `needsSoft` count still shows on it |

Use `line` for internal dividers and the composer edge. Use `floatLine` for floating elements. Fields use `fieldBorder`, `fieldBorderHover`, `focus` with a caret and `crashed` for errors.

Draw focus rings inside the composer in command mode and inside the transcript in Vim mode. The composer uses `codeBlock` and `focus` at 3:1 or better (`command_mode.dart`, ADR [0148](adr/0148-a-message-starting-with-bang-runs-a-command.md)). The Vim ring is 2 points wide.

Keep text greys at least 6 L* apart (`tokens_test`). Set `textMuted` at AA and `textSecondary` halfway to `text`. Published colours leave less separation in both Tokyo Night sets, Catppuccin Latte and dark Solarized.

| Token | For |
|---|---|
| `text` | body text, a value, a title, an open row's label |
| `textSecondary` | a row's title at rest, a label beside a value, a tooltip's words, an icon button's icon |
| `textMuted` | meta and small print: an age, a count, a description under a row, an empty state |
| `hint` | Field example. Move `textMuted` toward the fill to 3.5:1. Use `hintOn(fill)` for other fills. |
| `faint` | a grey mark that stands back: the empty window's logo, a rail's dashes, the part of a meter that counts for nothing |
| `skeletonOn(surface)`, `skeletonBandOn(surface)` | Move the fill toward text by 8 L* in dark themes or 9 in light themes. Lighten the band by 14 or 12 L* respectively. Tests require at least 8.5 L* separation on `raised`, `base` and `window`. |
| `link` | `LinkText` only |
| `onAccent` | on the accent's fill |

Use `accent` for primary buttons and active switches, `accentPressed` during a press and `accentSoft` for selection. Use `accentInk` for text, icons and `focus` rings. The plain accent can be too dark on dark surfaces.

#### State and contrast

| State | `PhasePill` ink and fill | Chat mark |
|---|---|---|
| Working | `running` on `accentSoft` | Dot with an expanding ring |
| In background | `running` on `accentSoft` | Two dots (`BackgroundMark`) |
| Needs you or warning | `needs` on `needsSoft` | Larger dot with a soft ring |
| Done | `done` on `doneSoft` | Solid dot for an unseen result |
| Failure or destructive action | `crashed` on `crashedSoft` | |
| Idle | `idle` | Ring |

`ChatDot` and `PhaseDot` distinguish states by shape even with Reduce Motion. Every 3.9 seconds the background dots rotate twice, merge and separate. Keep them still in collapsed groups, in the background and with Reduce Motion. For sleeping chats, keep the dot slot empty. Use half-strength `textMuted` for the agent mark and italic title (`recededColor`, `recededTitle`). On the phone, keep a sleeping chat's project in full `textMuted` so it reads at 4.5:1. Show the moon only in the header. Use `textSecondary` on `raised` for states that require no action.

Only `lib/github` uses `githubGood` and `githubGoodSoft` for GitHub’s green indicators. They match `done` unless the theme uses yellow, as in Tokyo Night, Nord, Solarized, Gruvbox and One Dark. Elsewhere, keep `done` for completed tasks and added lines.

Terminal matches use `needsSoft`. Give the current hit a solid accent hue (`searchHitCurrent`) so it differs from the selection tint. xterm uses one `searchHitInk` for all matches. Adjust lightness to keep text at 4.5:1 on both fills and the fills at least 2:1 apart (`searchHitGap`). Settings warns when a custom theme cannot meet both targets.

Use `textSelection` throughout the app. Increase its strength over diff backgrounds (`diffTheme`) or use the published `DiffColors.textSelection`.

Use `shadow` for ordinary shadows and `floatShadow` for floating surfaces. Double the latter in dark themes. Use `scrim` behind a full-size image.

- Transcript colours include `userBand*`, `agentText`, `inlineCode`/`inlineCodeText`, `toolAccent`, `subagentTint`/`subagentAccent`, `findingsAccent` and `shine`/`shineBand`.
- Use `selectionBar*` for the transcript, file source and Markdown selection toolbar. `SelectionFloat` follows the selection during paint. It keeps its side and stops at the visible edge. `FloatClear` reserves space for Jump to latest and Find.
- Marks use `claude`, `ante`, `ompPlug`, `pi`, `pig`, `freehand`, `monogramText`, `gold` and `avatars`.
- Code uses `syntax` by `Capture`, `terminal` for ANSI and `diff`. On tinted backgrounds, `codeOn` adjusts lightness to preserve the original contrast up to 3:1 (`codeOnTintContrast`, ADR [0086](adr/0086-color-themes.md)). Keep the hue. Nushi removed `EditorInk` on 2026-11-27 after Find froze on a Mac. The current renderer no longer uses `InkedSelection`.

Give each new token a value in every built-in theme. Add it to `theme_file.dart` (ADR [0086](adr/0086-color-themes.md)).

### Type (`NushiTheme.ui`, `NushiTheme.code`, ADR [0114](adr/0114-app-and-code-fonts.md))

Use `theme.ui(color, size:, weight:)` for app text and `theme.code(color, size:)` for code. Defaults are IBM Plex Sans and JetBrains Mono respectively. Disable code ligatures. Avoid a local `TextStyle(fontSize: …)`.

| Size | For |
|---|---|
| 20 w600 | a Settings page's title |
| 15 w600 | a dialog's title (the theme's) |
| 14 | the transcript's prose (on 22), the chat header's title (semibold), a large control's label, the composer's text |
| 13 | body text and a control's label (`ControlSize.text`) |
| 12 | meta: a row's description, a muted line, a tooltip, a compact picker |
| 11.5 | small print: a group's name (semibold, `textMuted`), a count in a pill |
| 11 | a key hint (`keyHint`, code) |

Use the nearest step, rounding ties down. The theme preview scales the same steps. Control labels use 13 w500, including `PillButton`, pill `MenuField`, `SendButton` and selection actions. Use semibold for open rows and selected segments.

Use 13 for editor code and 12 for transcript blocks and tool rows. On the phone, `phoneText` is 16 and bar text is 14. A phone screen's title is 17 w600. A chat's (`PhoneTitle`) is centred over its project and branch at 13 in `textSecondary`: one line in landscape, the title alone where the keyboard leaves a small screen little room. The assistant's names no folder. What the bar cuts is whole in ⋯. The chats' own, as the app's home, is 26 w600 with no line under it (`PhoneScreen.large`), and 17 again on a phone on its side.

### Spacing (`NushiTheme`, ADR [0072](adr/0072-the-chat-areas-spacing.md), [0111](adr/0111-surfaces-and-floating-panes.md))

| Constant | Value | Between |
|---|---|---|
| `windowPad` | 8 | the window's edge and the pane |
| `paneGap` | 8 | panes side by side |
| `gutter` | 24 | a side of the transcript, the composer, the chat header |
| `barGap` | 12 | controls in a bar |
| `groupGap` | 24 | groups of controls in a bar |
| `iconGap` | 2 | icon buttons, which carry their own padding |
| `menuPad` | 5 | a menu's edge and its rows |

Use 56 for `PaneHeader.height` and 44 for Changes. Use 36 for tool and shortcut rows and 34 for sidebar rows. Settings rows need at least 46. Menu rows use 30 and the composer row uses 32. Phone targets use 44 (`TouchTargets`).

Limit the transcript to 800 (`chatWidth`). The details panel takes 320 between the transcript and full-height side panes. When space runs short (ADR [0123](adr/0123-side-panes-right-of-the-rail.md)), `besideFit` and `placedPanes` apply these rules.

1. Hide details.
2. Narrow the widest side pane first. Respect minimum widths and discard temporary widths.
3. If several panes would overlap the transcript, hide the oldest first.
4. Allow only one pane to overlap. Keep the transcript, header and terminal at their minimum widths underneath.

### Corners (`NushiTheme`, ADR [0110](adr/0110-corners-come-from-the-theme.md))

Use these radii. For nested shapes, `NushiTheme.inner(outer, gap)` subtracts the gap from the outer radius to keep curves parallel.

| Token | Value | For |
|---|---|---|
| `tag` | 4 | a key hint, a branch's name, a loading bar, a checkbox |
| `control` | 8 | a compact control, an icon button, a row's hover and selected fill, a tool row, a code block, a diff, an image |
| `card` | 12 | a card, a settings group, a toast |
| `panel` | 14 | a pane, a menu, a dialog, a popover, a message's bubble, the composer |
| `pill` | 999 | round ends: chips, badges, counts, `PillButton`, `RoundButton`, a thin bar |

Avoid card corners on a single row. For names that users edit in place, use `InlineEdit` with `tag` corners and a `focus` border. Extend the border past the text so the name and row stay put. Mark other geometry, such as dots or scrollbars, with `// not a corner: <why>`.

### Control sizes (`theme/sizes.dart`, ADR [0122](adr/0122-control-sizes-by-place.md))

Set `ControlScale` on the container. Controls default to `regular`.

| Size | Height | Label | Ends | Icon | Narrowest | Where |
|---|---|---|---|---|---|---|
| `compact` | 26 | 13 | 10 | 14 | — | the details panel, a list's or table's row, a menu's row, a one-line toast, a narrow bar |
| `regular` | 30 | 13 | 12 | 14 | — | bars, cards, settings rows, forms and all text fields |
| `large` | 34 | 14 | 16 | 15 | 80 | a dialog's actions (`nushiDialog` sets it), a view's main call to action |
| `touch` | 48 | 16 | 16 | 18 | its row's width | the phone's full-width button (`PhoneButton`) |

`Button`, `MenuButton`, `SplitButton`, `SendButton`, filled `MenuField`, `Segmented` and `LineSlider` follow the scale. Set `ControlScale.compact` on dense containers. Corners scale with height (`ControlSize.radiusFor`).

Fixed heights include composer pills and round buttons (32), tool pills (24), `IconTap` (26 or 32 in headers) and `WideButton` (38).

### Motion (`motion.dart`, ADR [0102](adr/0102-loops-run-on-a-pulse-only-in-front.md))

| `Motion.` | Value | For |
|---|---|---|
| `quick` | 120 ms | a crossfade of text or colour, a button swapping |
| `standard` | 200 ms | size: opening, folding, bars sliding |
| `enter` | 240 ms | coming in: panes, a toast |
| `exit` | 160 ms | going (two-thirds of coming in) |
| `settle` | curve | entering and moving |
| `size` | curve | heights and widths |
| `leave` | curve | leaving |

`Waits.` defines delays in `motion.dart`. Reduce Motion leaves these delays intact.

| Token | Delay | Purpose |
|---|---|---|
| `loading` | 150 ms | Show loading feedback |
| `typing` | 250 ms | Wait for a pause in typing |
| `slow` | 300 ms | Report work with no visible effect |
| `handover` | 600 ms maximum | Keep previous content while the replacement loads |
| `refreshShown` | 600 ms minimum | Show that a manual refresh ran |
| `save` | 500 ms | Save a draft |

`tools/design-check` flags `Duration(milliseconds: …)` outside `motion.dart` and the theme, including in controls. Explain custom timings such as polling intervals with `// design: <why>`.

Apply input immediately. Reverse motion from its current position on a second press. Exits finish faster than entries. Under `reduceMotion`, skip movement and resizing but keep press tints. Run loops on `pulseClock` at 20 Hz only in the foreground. Stop repainting at rest. Lay the transcript out once at its final width and animate the transform.

Use one clock per fold (`Disclosure`). Keep the header fixed and clip content as the bottom edge moves. Everything below follows that edge. Reserve equal height for a header action and its summary. At the end of a list, `HoldEnd` keeps the empty space until the next upward scroll.

## Components

Use shared controls from `controls.dart` (ADR [0049](adr/0049-controls-look-like-controls.md)). Plain text cannot act as a control. Give controls a pointer, keyboard focus and feedback on Enter, Space or pointer press. Set the `Pressable` `role` for screen readers. Buttons are the default. `LinkText` is a link and `Toggle` is a switch. Avoid manual `Semantics(button:)`. Omit `onTap` or `onPressed` to disable a control.

Show mouse presses immediately. In a scrolling list, wait `Waits.pressInScroll` (70 ms) for touch input or show feedback on earlier release. A scroll should leave no press tint.

### Press feedback

Show the effect of a press within `Waits.loading` (ADR [0153](adr/0153-every-press-shows-something.md)). Open views immediately with available data. Otherwise, show work on the control or use a toast if the control disappears.

- Return the Future (`() => cleanUp(…)`). Avoid `unawaited(…)`. Until completion, ignore repeated presses and retain focus, size and the pressed tint (`ControlLook.running`).
- After `Waits.loading`, `ControlLook.busy` keeps the content in the layout but replaces it visually with a `Spinner`. Use label ink and announce Busy. A `Pressable` without its own indicator (`ownBusy`) fades to half strength. Only the top route shows feedback. Uncaught errors produce failure toasts.
- Share a `guard:` key (`Running`) across controls for one action. For a shared lock on several buttons, keep a `Runner` in the view. Return `runner.run(…)` from each button.
- Use `runAction` (`run_action.dart`) for shortcuts, the palette and menus. Return the Future from `AppAction`’s `run`. `AppAction.guard` identifies the action and chat. Use the same key for related controls.
- After `Waits.slow`, show a spinner toast unless a dialog or other visible effect explains the wait. Use sentence case for `running:` text, such as "Archiving the chat…". Omit it when the action supplies its own feedback. Missing feedback triggers a debug assertion. Release builds use the action label.

### Buttons

Use one `primary` action per group. Other actions use `secondary` on `lifted` or `quiet` beside a filled button. Use `destructive` for data loss, `danger` for red on a soft fill beside Done and `lit` for an active toggle.

Reserve space with `roomFor` for changing labels. Keep the widest button column across rows, including rows without buttons. Retain full padding around the spinner. Split unused space between both ends of the label. Drop the shortcut `hint` first if space runs short. Use `icon` for a leading symbol and `menu` for ▾.

A distinct `runningLabel` such as "Saving…" appears immediately after a small spinner. If it matches `label`, keep the label and add the spinner after `Waits.loading`. An explicit `running` controls timing. Combine it with `held` to retain the pressed appearance when work outlasts the call.

### Control reference

| Control | Use | Alternative or limit |
|---|---|---|
| `Button` | Actions. Reserve space for both labels and the spinner. On the phone `wrap` allows three lines and `whole` as many as the label takes: use `whole` where the label says what is allowed. | `LinkText` for navigation |
| `MenuButton` | Action with choices ("Start work ▾") | `MenuField` for a value |
| `SplitButton` | Action with a method menu ("Squash and merge"). Replace only the label while busy. | |
| `SendButton` | Send actions. For a side chat, use `SplitButton` with `sendSplit`, a second menu row or a right-click menu (`send_where.dart`). | Use a quiet `Button` with an arrow beside the primary merge action (ADR [0137](adr/0137-the-pull-request-tab-follows-githubs-page.md)). |
| `WideButton` | Full row on a window or pane. Its `KeyCap` yields to the label (`GivesWay`). | Keep outside cards and bars. |
| `MenuField` | Pick a value on `lifted`. Use `compact` in headers and rows or `pill` in the composer. For `waiting`, replace ▾ with a clock in `accentInk`. Mark the menu row Queued (`MenuEntry.pillTone`, ADR 0060). | `MenuButton` for actions |
| `Segmented` | Short choices, chat tabs (`roomy`), Settings and JSON, or form values. Use `onCard` on cards and dialogs. For `waits`, mute the label and add a `needs` icon that explains the wait. Keep the segment clickable. `busy` replaces the icon with a spinner. | `PlainTabs` for related views (ADR [0071](adr/0071-one-look-for-tabs.md)) |
| `PlainTabs` (`plain_tabs.dart`), `InboxTabs` on the phone (`phone/inbox_parts.dart`) | Views of one subject, such as pull request sections or history filters. Files use `PaneTabs`. | `Segmented` for form values |
| `AgentTabs` (`agent_tabs.dart`) | Installed agents (`Agent.path`) in daemon order. Give each a mark, name and focus stop. Use w500 widths on `raised`, with `text` on `segment` for the selection. Enter and Space select. | Move overflow into More. Keep the selected agent visible. A choice from More takes the last slot until another menu choice. Truncate the name before hiding More. |
| `PathBar` (`path_bar.dart`) | Folder picker below the title. Use a filled `MenuField` with recent folders and Choose folder…. Show the last folder in `text` w500 and parents in `textSecondary`. Collapse the middle first, then the root. | `ScopeBar` gives the path two thirds of the row. Put search below it in narrow panes. For chats use `FolderButton`. |
| `IconTap` | Clear icon action with a tooltip. Use `held` for a persistent tint, `lit` for an active toggle and `danger` for Stop. `.working` changes a spinner to ✕ on hover. `.line` draws a `LineIcon` (ADR [0072](adr/0072-the-chat-areas-spacing.md)). | Use `padding: IconTap.header` in headers. Share `serverGuard` across server Stop buttons. Use `Button` when the action needs words. |
| `MenuIcon` | Menu opener. `heldOpen` keeps the tint while open. | |
| `LinkText` | Navigation in text. Use `roomFor` to keep the width fixed. Keep busy feedback at the start. | `Button` for Mac actions, `PhoneLink` for inline phone actions |
| `PillLink` | Link on `accentSoft` in `accentInk` | |
| `PillButton` | Card or composer action. Use `small` in tool rows, `on` for an open view and `done` for a completed one-time action. Reserve space for the check. | Use `Button` in dialogs and bars. |
| `RoundButton` | Card icon such as `plain` for + or `primary` for Send. Replace the glyph when busy. | |
| `Tap` | Rows and tabs with hover, `selected` or `fill`. Keep the pressed tint and ignore repeat presses during work. Use `PhoneRow` with `radius: 0` for full-width phone rows in `phone/ui.dart`. | No ripple or spinner |
| `Pressable` | Base for new shared controls in `controls*.dart`. Handles focus, hover, tooltips and asynchronous presses (`running`, `busy`, `guard`, `ownBusy`). | Reuse existing controls in views. |
| `PhoneIcon`, `PhoneButton` (`phone/ui.dart`) | 44-square icon or full-width `Button` at `ControlSize.touch` with `primary` or `destructive` styling | `IconTap` and `Button` on Mac |
| `Swatch`, `DragGrip`, `KeyCap`, `keyHint`, `LineSlider` | Colour, drag handle, key label, shortcut and slider respectively. Show the grip on card hover in `CardList`. Use `DragTitle` on `CardShell` and widgets. | |
| `KeyCapButton` (`controls_keys.dart`) | Editable shortcut. `KeyCapLook` supports `key`, `chosen`, `none` ("None") and `listening` ("Press keys…"). Use `ring` for focus or listening. Omit `onTap` for fixed keys. | `KeyCap` beside actions |
| `Toggle` | Solid `accent` track when on. Use `Toggle.offTrack` at half muted strength when off. Keep the knob in `onAccent`. | Avoid Material `Switch`. |
| `SettingsSwitch` | On/off setting backed by `Toggle`. Use `run` for a call. | |
| `nushiDialog` (`widgets.dart`) | Dialog with 460-wide content and large actions at the right. Set `width` for forms. `onClose` adds ×. `tight` lets the title scroll with the rest, for a phone with little height. | Avoid a local `AlertDialog`. |
| `confirm` | Yes or no. With `destructive`, focus Cancel. | |
| `askText` (`ask_text.dart`) | One text field and an optional note. `check` keeps the dialog open on error. | |
| `cardBox`, `floatBox`, `framed` (`theme.dart`) | Card, floating surface and image frame respectively | Avoid outlines on ordinary boxes. |
| `PhasePill`, `NeedsYou`, `StatePill`/`ItemStatePill` | Chat state, pending answer and pull request state respectively | Keep colour on the pill. |
| `NotePill` | Short state text. `NoteTone` supports quiet, accent, done, needs, crashed and `githubGood`. Use `solid` with `onAccent` for **From** on message bubbles (ADR [0170](adr/0170-agents-start-chats-and-message-other-chats.md)). `body` sets height 24. | `onTap` adds a button action. Use `trailing` for a destination and `icon` for a leading mark. |
| `ColorChip`, `GitHubLinkChip`, `JumpChip`, `FileChip`, `SideChip` | Chat colour, GitHub link, transcript navigation, file and side chat respectively | Centre Jump over the visible transcript (`ClearOfPanes`). Place it at bottom right on the phone. While a phone's chat waits on an answer, put it beside the turn's status under the transcript (`Transcript.foot`), never over the prompt's buttons. |
| `Menu`, `MenuEntry` (`menu.dart`) | Choices from a control or right-click. Use `detail`, `shortcut`, `checked`, `danger` or `submenu`. A `heading` separates groups. A `note` explains rows. Its `detail` wraps under it. | Add a filter above ten choices. Accept digits even in numbered menus. |
| `tooltip()`, `withKey()` | Set `tooltip:` on `Pressable`, `Tap` or `IconTap`. Otherwise use `tooltip(context, words, child)`. Add keys with `withKey('Forward', '⌘]')`. | Avoid raw `Tooltip(` and "(⌘K)". |
| `showToast`, `showFailure` (`toast.dart`) | Temporary messages. `showError`, `tryOrShow`, `runAndSay` and `Runner` in `widgets.dart` use these helpers. | Avoid `SnackBar(` or `SnackBarAction(`. |
| `Skeleton`, `Shimmer` (`skeleton.dart`) | Placeholders for content. Use `Skeleton.line` for text and `Skeleton.block` for other shapes. Set `on:` to the underlying surface (default `raised`). | Use a spinner for a control’s own work. |
| `Notice`, `TopBar` | Problems above existing content on `needsSoft` or persistent status below the header (ADR 0128). A bar moves the view down. | Keep bars clear of the header and content. |
| `SettingsPage`, `SettingsGroup`, `SettingsRow` (`settings_rows.dart`) | Page title, optional `about` line and groups of settings (ADR [0087](adr/0087-settings-is-a-modal.md)). Limit the column to 740 and modal to 1020. Align rows and editor with `SettingsPage.edge`. | One title per page |

## Patterns

### Dialogs and pickers

Use `nushiDialog` with a direct title such as "Delete this chat?". Put Cancel first and the main action last on the right. Focus the `primary` action unless it can lose data. For destructive actions, use `confirm(destructive: true)`, name the action ("Delete") and focus Cancel. Show "… would be lost" in `crashed` for both Delete and Clean up.

Give management lists × and Done. Measure both views of a switching dialog before showing one. Keep actions in place. Esc cancels. `actsNow` (`app_actions.dart`) checks the top route and blocks unrelated shortcuts and menu actions except Quit and system items.

Open one picker at a time (`picker.dart`). Its shortcut closes it. Another picker replaces it. Use `PickBox` (`palette.dart`) for the field and lazy list. Keep the highlighted row visible with ↑↓. Enter or a click selects it. Esc closes the picker. Use `pickKey` for separate filters and `matchesWords` for word matching.

### Menus and toasts

Leave `Menu.gap` (4) below or above the opener (`above`), including a custom `MenuAnchor`. Leave 8 above `aboveOf`. Open context menus at the pointer and submenus to the side. Capture `PressPlace` when the menu opens. Return the Future from `onPick` through `runAction`. For `row` or `controls` actions, use `guard:` or close the menu before starting work.

Use `ToastHost` above dialogs and Settings. Centre a desktop toast over the visible transcript or view, 8 below headers and bars. Limit width to 420 and keep 8 clear at the edges. Use `lifted` with a hairline and `floatShadows`. Phone toasts span the bottom, or end over a bar that has a `ToastAnchor` on top (New chat's), so none covers its button. A failure of a screen's own that can be long is a `ToastCard` in the screen (`StartFailure`).

- Give each toast a close button. Use a compact primary `Button` for actions. A notice lasts 4 seconds. `replace` replaces the current notice.
- `SlowToast` shows a `leading` spinner after `Waits.slow` until completion. Hide it behind a picker or dialog the call opened. Closing it dismisses only the notice.
- `showFailure` takes priority for 8 seconds. Use `crashedSoft` and a `crashed` icon. Ordinary notices cannot replace a failure.
- Keep the update card 16 from the bottom and right. Raise it over bottom controls with `UnderCard`. Keep its left edge fixed. Reserve space for × while Homebrew installs. Dismissal lasts until a newer release.

### Turns

A message of the user's is a bubble of `userBand` at the column's right with `panel` corners, 640 at most (ADR [0076](adr/0076-messages-as-bubbles-with-actions-on-hover.md)). On the phone it takes 90% of the column at most, and its bottom right corner is `tag`. The agent's words take the column's whole width on `base`.

On the phone `SpeakerLine` names the agent once a turn, above its first entry after a message: mark, name at 13 w600 in `textSecondary`, then the time at 12 in `textMuted`. Leave the time out when none was seen. A label (`isColumnLabel`) already heads its turn, so no name follows one. Notices keep their own icon and never carry the name.

### The phone's message box

`PhoneBox` is the composer's card on the phone, as wide as the transcript's column, its edge `focus` while it has the keyboard. The rest of its look is the Mac's.

- Keep + and what sends or stops apart at the ends of the text, each in a `TouchTargets.size` slot centred on the last line. Show Send faint until there is something to send. Show Stop in its place while a turn runs. When **Stop and send** appears, move Stop to **+ › Stop and keep draft** so the field has more room and only one Stop shows.
- Write out what a draft can do while a turn runs: **Queue** (or **Send instead**) on the accent, **Stop and send** beside it. They go under the text at `ControlSize.touch`, one over another where the labels don't fit. A box with room for both and a word or two of the text (a phone on its side) has them beside it, by their measured widths.
- Wrap buttons that can come under a finger meant for others in `Settled` (`controls/settled.dart`): the box's, the queue's rows, the draft's cards, a prompt's answers. It watches where they are on the page, so whatever moved them (a card gone, the keyboard) counts, but not the finger's own scroll. They ignore a finger for `Settled.wait` after the last move, with Reduce Motion too, so the second of two taps never does another thing. Key each button by what it does, so a press held as they change does what was pressed or nothing. Buttons that come to a page already there, and can be under a finger as they do, start deaf (`came: true`): a waiting prompt's or question's that wasn't there as the chat's screen first showed it (`OpenedAsks`), whether said live or found after a lost connection. One the chat opened with takes a tap at once. Put one `Settled` around all the buttons that can take each other's place, there before they come: one that comes with its button doesn't know that another was there.
- Use [one visible browser text area](adr/0175-the-phone-edits-plain-text.md) for the draft. Keep the card, focus ring and controls in Flutter. Match its type, padding and colors. The browser draws the plain text, caret, selection and spelling marks together.
- Keep the same field as buttons come and go. A tap inside the box keeps the keyboard.
- Hints are short: "Message Claude" when idle, "Queue a message" during a turn.
- Share what's between the title and the keyboard with the chat (`PhoneRoom`): at least a line of the chat always shows, and a tap on it puts the keyboard away. The composer takes under three quarters of it, or under two thirds where there's little (below 260 at the text's own size). The commands and files may take more while they show.
- The text and its buttons come first in that share. The text grows to about a third of the height, six lines at most, then scrolls. It has one line at the least. Use the browser's line breaks and limit the field's height so the keyboard can finish composing a word through a resize.
- What's over the text scrolls in the rest (`ScrollsOver`), its end by the box: queued messages over the box, the draft's cards in it. With little room both are in one strip over the box.
- Where not even a row of that fits over the box with a line of the chat and "Waiting for you" (a phone on its side, its keyboard up, in the largest text), it's behind a button by the + with how many there are (`FoldedOver`), which opens and closes it.
- Show the folder and worktree row for a new chat only while the keyboard is closed. A partial transcript can omit every user message, so check for earlier pages before showing the row.
- The agent's options are under the box. When the keyboard is open or space is tight, move them to +. Each opens the same menu there. Long menus scroll above the keyboard. Send still opens the models when none is picked.
- With little room large text on **Stop and send** and **Queue** is as large as fits one line. Never cut a label.
- Queued messages are rows as wide as the box with **Send now** in words where it fits. Past two and a half rows they scroll.
- A card on the draft always shows its ×, as a phone has no pointer (`Removable`). The × has `TouchTargets.size` of the card to itself, at its end. The rest of the card opens what it holds, to its edge. A narrow picture is as wide as a finger's target.

### The phone's groups

New chat and Settings are `PhoneGroup`s (`phone/groups.dart`): rows on one `raised` card with `panel` corners, hairlines between them, their heading over it. On a phone's side they stay `PhoneGroup.widest` wide in the middle.

- Pick one of a group's rows with `PhoneChoice`: a mark, the label, its detail under it, both whole. The picked row has the `selected` fill and a check. Keep the check's room on the others.
- On New chat, run dividers the full width of the choices. Align the bottom bar's contents with both edges of the Agent and Folder cards using `PhoneGroup.margin`.
- New chat has the agents first, then the folders. It opens on the last used of each. Up to four agents all show. Of more, show three in their order, the one it opened on among them, then how many more there are, so another folder is in reach without a scroll. Asked for, they all show and stay. Show five folders with their paths, then how many more there are, No folder and a field for another path. The folders in sight always include the one it opened on.
- **Start chat** stays under the lists and over the keyboard (`StartBar`), with what it would start in words, as the picked rows may be out of sight. That is the agent "in" the folder's path, on one line. A path too long for it keeps its end after `…/`, and a screen reader has all of it. What it says is what starts: the agent stays the one shown until it's tapped or the computer's agents change, and then a press on its way starts nothing. On a phone's side both are on one line.
- Why a start failed shows over the lists, above Start chat (`StartFailure`). It scrolls in the room there is with its × beside it, and goes with the next start or the screen. It takes no other toast along.
- What a folder runs is asked in a `TrustDialog`. It comes where Start chat was, so its ways on start deaf to a finger (`Settled`). Cancel doesn't. What runs scrolls over the buttons with its thumb in sight (`ThumbScroll`), or with the buttons at its end where there's little room.
- Settings has what it's paired with first, a long value under its label and whole (the key is there to compare). Notifications is a group of its own. Forget is apart at the end, in red.
- New chat is a screen, not a sheet: the browser's back follows screens (`PhoneHistory`).

### Transcript cards

Use one level of cards without outlines (ADR [0111](adr/0111-surfaces-and-floating-panes.md)). Tool rows use `raised` with `control` corners. Show expanded output on `codeBlock`. Use `cardBox`, an amber mark and `NeedsYou` for permissions, questions and trust. Give the main answer a solid fill.

- Put numbered choices on `lifted`. Use `accentSoft` with an accent chip for the selection. Mute alternatives only for single choices. Use checkboxes for multiple choices. Keep check marks on answers when users reopen the card.
- A click selects without sending. Show the quoted answer below the field in `PickBar` on `lifted` with a reply arrow, "With note" `NotePill` when applicable and ×. Reserve space beside Send or above it on narrow cards (`PickFoot`).
- On the phone a waiting card is `needsWash` with `panel` corners (`waitingBox`), its mark and title in `needs`. The pill's words go to screen readers only. Question options are `base` rows with descriptions in `textSecondary`. Permission options stack at `ControlSize.touch`, each the card's width, in the agent's order. One question's Skip and Send share the foot (`PhoneFoot`), under the pick or "Nothing picked yet". With several questions Skip stays by the title, as it skips them all, and each tab (`QuestionTabs`) is `TouchTargets.size` both ways at least with its title whole. On check boxes a keyboard's place is a focus ring, shown once ↑, ↓ or Space is pressed and gone at a touch. ↑ and ↓ bring the option they go to in sight, a tap scrolls nothing. Only picks are selected to a screen reader.
- Show an option's preview on `base` with its muted name above (`OptionsAndPreview`). Place it beside the options from 560 wide, below them otherwise. Give all of a question's previews the same height so the card stays still.
- Use `subagentTint` for `SubagentLine` and `WorkflowCard`, `accentSoft` with an open pane and `crashedSoft` after failure (ADR [0127](adr/0127-claudes-workflows-show-in-the-chat.md)). Show the name, state, count, tokens and time once. Use a check for success. Wrap status below the name when narrow.
- The chevron opens the description and `WorkflowPhases` in place. Use `paneIcon` for the separate pane (ADR [0139](adr/0139-the-workflow-card-says-each-thing-once-and-opens-in-place.md)). `TaskMark` reserves its space for Stop on hover.
- Use `dot` for running agents, phases and worktrees without state text. Use `stalled` in `needs` with "no activity" for a stalled run. Removed worktrees use `muted` in `textMuted` and keep their final shape (`worktreeMark`, ADR [0081](adr/0081-related-worktrees.md)).
- List future phases last (ADR [0141](adr/0141-a-workflow-shows-its-plan.md)). Use the `planned` ring (`StepRing`), a regular `textSecondary` title and "planned" in place of a count. After completion use "not reached". Omit the chevron if there is nothing to expand.

Jump to latest shows ↓ on hover or focus. While work runs, use `Logo(turning:)` on `pulseClock` in `running` at 0.8 of the face with rings at least 1.5 thick. The amber Needs you pill takes priority.

### Vim mode

Keep `VimCue` (`transcript_vim_view.dart`, ADR [0157](adr/0157-vim-keys-in-the-transcript.md)) at bottom left, clear of Jump. Put an accent `NotePill` on `lifted` with a soft shadow. Reserve the width of "Visual line" in all modes. In Visual mode, show the bound Reply and Side chat keys with `keyHint`. Omit partial hints and hide both below 400 points.

Pending input such as a count, `g` or `f` replaces hints in 12-point code. Flash `needs` for an ineffective press. For a count during a question, show "Click the question to answer". Use a one-character cursor in `text` at 40% or a 2-point `focus` ring around a file chip. Scroll the cursor with the text below floating controls.

### Empty states and time

Use one `textMuted` phrase without a final period. Examples include "None" (`SettingsGroup.empty`), "No chats", "Nothing matches" and "No inline comments: select lines in Files to add some". Keep periods on errors and explanations. Offer the main action at large size in an empty view.

Use 12-point tabular figures in `textMuted` for durations ("12s", "1m 04s"). Keep time on one line at the end. Shorten the title first. Subagents and workflows append time after a comma in the state colour. Use `LiveText` with `secondClock` (`clock.dart`) for elapsed time or `minuteClock` for age. Update only live, visible entries.

### Headers and side panes

Use a 56-point header with no fill and a hairline below. Set titles at 14 semibold on the gutter. Use 32-square icons 12 from the edge, `barGap` between controls and `groupGap` between groups. Inset hover and active fills by 2 for icons at least 28 wide. Move the terminal, Files, browser and details buttons into ⋯ together. Empty header space drags the window (ADR [0080](adr/0080-no-title-bar.md)).

Align Files and browser headers with the chat header (ADR [0123](adr/0123-side-panes-right-of-the-rail.md)). Keep `PaneEndButtons` 8 from the right. Put the path or address below. Use 32-point boxes for file actions. Put options in ⋯ with checks before shortcuts. Share preferences with View and the palette (`view_options.dart`). In narrow panes, shorten the caption, hide it and then shorten the name (`PaneTitle`). Drop optional controls before clipping buttons. Show an icon, a line such as "Open files appear here" and a muted instruction in an empty pane.

### Loading and refresh

Reserve space from the first frame. For late content use `EaseSize` and `Enter`. Keep existing content until the replacement is ready. After `Waits.loading` dim it to half strength. Fade it out before fading the replacement in within `standard`. Show cached details immediately while refreshing.

Use one `Shimmer` around the group of `Skeleton` shapes (ADR [0167](adr/0167-content-on-its-way-shows-its-shape.md)). Match row heights, padding and count. Use two placeholders for MCP and five for the sidebar when counts are unknown. Reserve space during `Waits.loading`. Announce Loading to screen readers. Align shimmer bands across the window on `pulseClock` and `Shine.period`. Keep them still at rest, in goldens and with Reduce Motion.

`tools/design-check` rejects `BusyWords('')` and solitary `BusySpinner` or `PhoneSpinner` placeholders. Keep standalone `LoadingText` or `BusyWords.later` only for existing exceptions in ADR 0167. Use spinners for controls and refreshes (ADR [0153](adr/0153-every-press-shows-something.md)). Keep existing content during refresh.

Use one moving cue per wait. Keep loading text still beside a shimmer. If a button shows progress, keep the status line still. If the status line shows progress, keep Refresh still. Test with `expectOneSpinner` (`app/test/one_spinner.dart`).

For progress text, use a small spinner in the text colour with `BusyWords` (`loading.dart`). Use `busy` for `NotePill` or `PickBox` and `loadingEntry` for a menu. For a short read in an empty dialog, reserve space with `BusyWords.later` and `ShowLater`. Static states such as "Not checked" and "Off" need no spinner.

### Settings

Put labels on the left (13, `text`) and controls on the right. Keep descriptions to one line (12, `textMuted`). Use `descriptionLines` for external text and `note` for independent information. Separate rows with hairlines. Move single rows into adjacent groups and put group actions beside the title. Use `Segmented` for two values and `Button` for actions. Open long editable text in a dialog. Show Edited and Reset after changes.

#### Accounts and providers

Use `AccountRow` (`account_rows.dart`) for GitHub and Jira. Show the icon, account name and `NotePill` status. Put token details and Remove in ⋯.

Use `ProviderRow` for model providers. Show the mark, name, address and model count. Pair status words with a dot (`done` with `textSecondary`, `needs` or `crashed`). Use a ring while status is unknown. Keep the previous label and height during automatic checks. Below 460, place status under the name. Include the server error and recovery action.

Start Add with `ProviderChoice` rows under the group title. Replace Add with Cancel. Ask only for required fields. Expand More options when an optional field has a value. Under Models, let the user pick a listed model and type only the id of an unlisted one. `ModelRow` (`model_settings.dart`) goes from one line to two and three as the room shrinks.

Use `PromptBox` (`prompt_box.dart`) for text that agents read. Keep the box in place between Show and Edit so that the text doesn't move.

#### Keyboard shortcuts

Use a 36-point row (`shortcut_row.dart`). Put the name on the left and `ShortcutField` (`shortcut_field.dart`) on the right. Its `KeyCapButton` uses unscaled code at 12, width at least 46 and height 24 or more for larger text. Use `lifted` by default, `accentSoft` and `accentInk` for a chosen key and a `fieldBorder` outline for "None".

- Clicking the row starts listening. Grow "Press keys…" to the left. The cap is the only focus stop for assignment. Show its ring for keyboard focus (`:focus-visible`) or listening. Fixed keys take no hover, focus or pointer.
- Align caps to the widest slot in each group. Reserve slots for Reset and No key. Show Reset for changes. Show No key on hover or focus and keep it reachable by Tab.
- Show active second keys after "Also" in muted `keyHint` text. Wrap them below the name if necessary. Allow two lines for conflicts (`needs`), refusals (`crashed`), unused keys (`needs`) or notes (`textMuted`). Move Take it and Cancel below if necessary.
- Keep search and Reset all in `SettingsPage.head`. Esc clears the search. Show "Nothing matches" for no results.

#### MCP servers

Use `NotePill` for status. At 600 or wider, keep the server on one line. Below 600, keep the name intact and shorten the transport and address first. Put status below and align the switch and ⋯ to the right. Below 300, separate status and switch. Keep row height stable across states.

Group agents under `McpAgent` (`mcp_agent.dart`). Use a 40-point `Tap` with `TurnChevron`, an 18-point mark and 15 semibold name. Separate agents with `line`. After the first check, show a muted count, then failures, then requests for action. Show "Folder not trusted" once. Drop the count first. Combine overflow under a pill such as "2 more" with the first hidden tone and a tooltip (`McpSummaryRow`, `mcp_summary.dart`).

Keep problems visible during folding. Use `Disclosure` with `HoldEnd.hold` and save the choice in `mcpFolded`. For one agent, keep the header without a chevron or folding.

#### Preferences and JSON

Use `SettingsRow.setting` or `SettingsGroup.setting` with `SettingMarks` (`setting_mark.dart`, ADR 0166). Reserve label space for an accent **Changed** pill when the effective value differs from the default. Reserve a `MenuIcon` slot before the control. Show it on hover, focus or while open. Right-click must offer the same menu even when the slot cannot fit. Include Reset setting, Show in settings.json, Copy setting ID and Copy setting as JSON. For unreadable files, show `SettingsBrokenNotice` with a repair action.

Keep `SettingsJsonToggle` at the top right, 8 before Close. Mark unsaved edits with `needs`. If the daemon stops responding, keep JSON visible with `waits` and explain why on press. Replace its warning with `busy` during restart. Reserve room with `SettingsCorner` and `CornerRoom`. Move actions below the title when necessary. Keep the title, actions and `head` fixed above the scrolling list. Draw a hairline when rows scroll underneath.

Clear navigation selection in JSON view. Use `SettingsJsonView` with `SettingsPage` and `fill`. Align the editor and Save with the rows. Below 380, move ⌘S to the tooltip. Put Unsaved or Not made yet in `titleNote`. Use `PlainTabs` for the file and Default settings. Put Your editor and Show in Finder under Open in…. Make Save primary for pending changes.

Reuse `SettingsJsonEditor` on `codeBlock` with Find and Go to line. Show `EditBar` (`edit_bar.dart`) for disk conflicts with Compare, Overwrite file and Discard my edits. Pair each problem with an icon and label. Use `crashed` for Error, `needs` for Warning and `textMuted` for Hint.

#### Suggestions at the caret

Use `JsonCompletionFloat` (ADR [0166](adr/0166-settings-in-one-json-file.md)) with `floatBox`, `menuPad` and 26-point `Tap` rows. Use code at 12 in `text`. Highlight typed letters in `accentInk` w600. Drop muted details first. Use `accentSoft` for the selection. Show its description below a divider in `textSecondary` at 12, up to three lines.

Align names with the caret below the current line. Open above if space is tight and there is more room above. Keep that side while filtering. Stay 8 inside the window. Limit width to 430 and scroll after 12 rows. Keep focus in the editor. Show "No suggestions" in a muted box at half width.

### Pull requests

Follow ADR [0137](adr/0137-the-pull-request-tab-follows-githubs-page.md). Scroll the 20 w600 title, Merge status, Submit review, `PlainTabs` with counts and content together. When the title leaves view, fade in a 44-point overlay with state, `#n`, title and the same actions. Keep actions aligned. Centre the page within 1160 (`pullPad`). Move the 270-wide side column below the main column under 1000.

Merge is the only primary action. Open one segment list at a time. Use the first letter of the login (`PersonMark`) instead of fetching an image. Limit label colours to dots.

### Input and focus

Drag a `Resizable` edge only during a primary press. Stop on release, even outside the view. Ignore two-finger scrolling and other buttons (ADR [0080](adr/0080-no-title-bar.md)).

Use `hover` and `pressed` over the fill. Lighten a hovered primary button. Use `focusRing` for a 2-point keyboard ring in `focus`. On an accent fill, draw it outside with a 2-point `onAccent` edge (`accentFocusRing`). Active toggles use `lit` or `held` without changing shape. Use `IconTap(lit:)` when the state must stand out.

`Tap` uses hover tint for focus. When a list takes focus as one unit (`FileList`), switch the selected row from `selected` to `accentSoft`. A focused pane (`DiffKeys`) uses an inset 2-point ring. Reserve its space even without focus.

Disable controls at 45% opacity (`_faded`), including `PillLink`. Remove the hand pointer and focus. Grey the `IconTap` glyph instead. Use `line` for disabled field borders.

### Words

Use sentence case and the [glossary](glossary.md) (`docs/glossary.md`). Separate phrases with a comma, a new line or a change in emphasis. Avoid middle dots, dashes and bullets as separators. Explain punctuation that represents data with `// design: <why>`. Separate adjacent counts clearly ("+48 −12, changes requested").

- Pair "Plan" in `text` with "2 of 4 done" in `textMuted`. If both parts use muted text, use semibold then regular weight.
- Distinguish duplicate projects with the shortest unique parent path. Place it before the name in the sidebar and after it in Usage. Keep the differing folder and ending when shortening paths (`me/cubby`, `~/kiln`, `north/work/cubby`, `tenants-east/…/cubby`). Keep the project name intact.
- For duplicate file tabs, use a muted folder prefix (`site/plan.md`, `PathName`). If fewer than four prefix characters fit, put the folder in the tooltip only.

## House rules

- Use a chip, icon or fill instead of a coloured stripe on cards, rows or groups (ADR [0111](adr/0111-surfaces-and-floating-panes.md)). Use `ColorChip` for chat colours and `quote` for quotations.
- In the editor gutter, draw `ChangeMark` between line numbers and text at 3 points (ADR [0131](adr/0131-change-marks-in-a-files-source.md)). Use `done` for additions, `accentInk` for changes and a `crashed` wedge for deletions. On the left, separate Blame runs with `line` and use `textMuted` (`blame_gutter.dart`).
- Follow sumi B.8.2 for folds. Show `›` and the `…` chip on folded lines in `accentInk` on `accentSoft`. Show `⌄` on hover for open ranges. Keep chevrons fixed. Use the hand and range tint without tooltips, focus or button semantics. Keyboard shortcuts are ⌥⌘[ and ⌥⌘] (Ctrl+- and Ctrl+= on Linux and Windows).
- Use solid red for a server’s Stop (`IconTap(danger:)`). The composer keeps a neutral square in a circle. Replace the square with a spinner until `ChatState.stopping` clears (ADR [0111](adr/0111-surfaces-and-floating-panes.md)). Share `stopButton` for task and subagent controls until the agent confirms completion.
- Show freshness on GitHub and Jira pages with `updatedText` and `Freshness` (`freshness.dart`, ADR [0046](adr/0046-the-github-inbox-and-polling.md)). Use "Updated 2m ago" and append ", refreshing" with a spinner during refresh. Show "Couldn't refresh, as of 3m ago" in `crashed` on failure. Below 1000, show "Couldn't refresh" and move the time to the tooltip.
- Keep toggles in place (ADRs [0111](adr/0111-surfaces-and-floating-panes.md) and [0118](adr/0118-title-buttons-stay-put.md)). Only a side pane moves header buttons left (ADR [0123](adr/0123-side-panes-right-of-the-rail.md)). Expand cards above the composer upward. Keep their controls at the bottom (ADR [0135](adr/0135-the-plan-pinned-over-the-composer.md)).
- Use published colours and variants for named themes. Only Nushi-specific roles can select other palette steps (ADR [0086](adr/0086-color-themes.md)).
- Limit settings text to a label and one line below it.
- Tooltips use `textSecondary` on `lifted`. Show only the control’s own shortcut with `withKey`, an en space and `tooltipKey`. Leave related shortcuts to the menu bar and palette.
- Check Claude desktop behaviour in the app or screenshots before reproducing it (ADR [0094](adr/0094-browser-tabs-for-local-web-servers.md)).
- Prefer options and warnings over enforced workflows.

## Known inconsistencies

None open. Record new inconsistencies here until the fix lands.
