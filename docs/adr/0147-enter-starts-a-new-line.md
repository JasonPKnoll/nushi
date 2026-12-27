# 0147. Enter starts a new line

Status: accepted, 2026-11-22.

## Context
Enter sends in every box that sends to an agent or saves a reply (the composer, a reply box, the reply dialog, a subagent's box, a review comment), and ⇧⏎, ⌥⏎ or ⌃⏎ starts a line. Wanted: an option for people who press Enter for new lines, as Slack's "When writing a message, press Enter to: start a new line (⌘Enter to send)". While a turn runs, Enter queues and ⌘⏎ stops the turn and sends.

## Decision
- **One app preference**, `enterStartsLine` in `app.json`, off at first, a switch in Settings › General: "Enter starts a new line". On, Enter (alone or with ⇧, ⌥ or ⌃) starts a line and the command key with Enter sends (⌘⏎; Ctrl+Enter where Control is the command key), as does the Send button.
- **One rule for every box.** `isSendKey` in `composer_parts.dart` reads the preference, so every box that uses it changes together; no box decides the keys itself. The boxes that already send with ⌘⏎ only (a GitHub comment, a commit, a pull request's edit) are untouched.
- **While a turn runs, the ordinary send key keeps the ordinary meaning.** On, ⌘⏎ queues and ⇧⌘⏎ stops the turn and sends: the key that sends while the agent is idle never becomes the destructive one. Off, as before (⏎ queues, ⌘⏎ stops and sends, ⇧⌘⏎ starts a line).
- **A menu over the box takes plain Enter in both modes** (the commands' and files' list, the spelling menu): Enter picks, never sends nor starts a line.
- **The keys shown come from the rule** (`sendKeyLabel`, `sendNowKeyLabel`): Send's, Queue's and Stop and send's tooltips, the busy box's hint, a reply box's button; they change with the setting.
- **Only the buttons send from the phone composer** (amended 2026-12-27). Return starts a line even with a modifier held. The phone has no Enter setting. This keeps a line break from sending an unfinished draft or interrupting a turn.
- **An input method composing keeps its keys** (amended 2026-12-03): while a box's field has marked text, ⏎ (with any modifier), Esc, Tab, Space, Backspace and the arrows go to the input method, which commits, cancels or picks a candidate; no box, menu, pane or app key around the field acts on them (`composing.dart`'s `composingKey`, returning `skipRemainingHandlers`, as the framework's own text shortcuts do on the Mac). A key reaches Flutter's handlers before the input method on macOS and Linux, so without it ⏎ that confirms a candidate sent the message.

## Consequences
A new box that sends uses `EnterSends` or `enterKey` and follows the setting for free; a hint or tooltip naming its send key reads `sendKeyLabel` and rebuilds when `enterStartsLine` changes (as the composer and the reply box listen to it), or it shows the old key until something else rebuilds it. Undoing this is the preference and its row; the rule's off branch is the old behaviour.
