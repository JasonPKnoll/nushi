import 'dart:async' show FutureOr;

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/services.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/rewind.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/keys/composing.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/keys/vim_chat_keys.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/tool_parts.dart' show isAsk;

/// Whether a message to [chat] is sent in place of an answer: Deshi waits
/// for one ([isAsk]), and the daemon takes its question back for a message.
/// Not with messages queued already, as another chat's, behind which it
/// goes. A question of any other agent stays, and the message is queued.
bool takesQuestionBack(ChatState chat) =>
    chat.waiting &&
    chat.queue.isEmpty &&
    chat.items.any(
      (q) =>
          q.status == 'pending' &&
          q.questionCall.isNotEmpty &&
          chat.items.any((it) => it.id == q.questionCall && isAsk(it)),
    );

/// Stops the chat's running turn, or the agent's own work. If the agent
/// hasn't answered a turn's message yet, the daemon takes it back too, for
/// the composer, which is
/// locked until it's there. The chat is [ChatState.stopping] from the
/// press until its turn has ended, or the cancel failed (its error shown);
/// a press while the cancel is asked does nothing, and one after it, the
/// turn still winding down, asks again.
Future<void> stopTurn(
  BuildContext context,
  ChatState chat,
  Daemon daemon,
) async {
  if (!chat.canStop || (_cancelling[chat] ?? false) || chat.rewinding.value) {
    return;
  }
  _cancelling[chat] = true;
  chat.stopping = true;
  Future<void> stop() async {
    final r = await daemon.client.cancelTurn(
      CancelTurnRequest(chatId: chat.id, takeBack: true),
    );
    if (r.hasMessage()) chat.takeBack.value = r.message;
  }

  var failed = false;
  await tryOrShow(context, () async {
    try {
      await (chat.started != null && unanswered(chat)
          ? whileRewinding(chat, stop)
          : stop());
    } on Object {
      failed = true;
      rethrow;
    }
  });
  _cancelling[chat] = null;
  if (failed || !chat.canStop) chat.stopping = false;
}

/// The chats whose turn's cancel is being asked now.
final _cancelling = Expando<bool>('cancelling');

/// What the empty box says now: [idle] while the chat is; else what a send
/// does, shorter on a phone ([touch]), whose buttons say the rest.
String boxHint(
  ChatState chat, {
  required String idle,
  required bool locked,
  required bool touch,
}) => locked
    ? rewindHint(chat)
    : !chat.busy
    ? idle
    : takesQuestionBack(chat)
    ? (touch
          ? 'Send instead of an answer'
          : '$sendKeyLabel takes the question back and sends')
    : touch
    ? 'Queue a message'
    : '$sendKeyLabel queues it, $sendNowKeyLabel stops '
          '${chat.agentName} and sends';

/// What the locked box says ([ChatState.rewinding]), for a rewind or a Stop
/// taking the message back.
String rewindHint(ChatState chat) =>
    chat.stopping ? 'Taking your message back…' : 'Rewinding…';

/// Stop's button in the prompt box: [child] in a small round area that
/// tints under the pointer, as it was before the redesign (asked
/// 2026-11-11: "the old one was fine").
Widget boxButton(
  String tooltip,
  FutureOr<void> Function() onPressed,
  Widget child,
) => Tap(
  tooltip: tooltip,
  onTap: onPressed,
  radius: NushiTheme.pill,
  child: SizedBox.square(dimension: 28, child: Center(child: child)),
);

/// Stop: a filled square in a circle, like a media player's; while
/// [stopping] (ADR 0153), the same circle at the same size with a spinner
/// in the square's ink turning inside it, so it reads as the same button,
/// working.
Widget stopIcon(Color color, {bool stopping = false}) => Container(
  width: 16,
  height: 16,
  alignment: Alignment.center,
  decoration: BoxDecoration(
    shape: BoxShape.circle,
    border: Border.all(color: color, width: 1.5),
  ),
  child: stopping
      ? BusySpinner(size: 8, color: color)
      : Container(width: 6, height: 6, color: color),
);

/// Enter in a box that sends (the composer, a reply, the reply dialog, a
/// subagent's box, a review comment; the keypad's Enter too), one
/// rule for all of them, which Settings › General's "Enter starts a new
/// line" ([enterStartsLine], ADR 0147) changes for all of them at once.
/// Off (at first): Enter sends, alone or with ⌘ (the usual "send" on a
/// Mac, as ⌘⏎ posts from GitHub's comment box); with ⇧, ⌥ or ⌃ it starts a
/// line. On: Enter starts a line, alone or with ⇧, ⌥ or ⌃, and sends only
/// with ⌘ held, as GitHub's comment box and Slack's "start a new line"
/// have it. Nushi writes that line itself ([startLine]) and keeps the key
/// from the field, so there is one way for all and never two lines: left
/// to macOS's text input, a Flutter field starts one for ⇧ and ⌥ but types
/// a space for ⌃ (seen in a release build). Where Control is the command
/// key (Linux), Ctrl+Enter is ⌘⏎.
bool isSendKey(KeyEvent e) =>
    _isEnter(e) && (enterLines ? cmdPressed() : !_lineModifier);

/// Whether [e] is Enter that starts a line ([isSendKey]): with ⇧, ⌥ or ⌃
/// (not the command key), or, with "Enter starts a new line" on, without
/// the command key.
bool isLineKey(KeyEvent e) => _isEnter(e) && !isSendKey(e);

/// Whether Enter, sending from the composer while a turn runs, stops the
/// turn and sends now rather than queueing: ⌘ held, or ⇧⌘ with "Enter
/// starts a new line" on, where ⌘⏎ alone queues (ADR 0147).
bool sendNowHeld() =>
    cmdPressed() && (!enterLines || HardwareKeyboard.instance.isShiftPressed);

/// Enter in a menu open over a box that sends (the spelling menu): plain
/// Enter (or ⌘⏎) picks, in both modes of [isSendKey]; with ⇧, ⌥ or ⌃ it
/// isn't the menu's.
bool isPickKey(KeyEvent e) => _isEnter(e) && !_lineModifier;

/// Whether "Enter starts a new line" applies: its pref ([enterStartsLine]),
/// never on the phone (the web build).
bool get enterLines => !kIsWeb && enterStartsLine.value;

/// The key that sends, as the platform writes it ([isSendKey]): ⏎, or ⌘⏎
/// with "Enter starts a new line" on; what queues while a turn runs.
String get sendKeyLabel => enterLines ? cmdEnterLabel : enterLabel;

/// The key that stops the turn and sends now ([sendNowHeld]): ⌘⏎, or ⇧⌘⏎
/// with "Enter starts a new line" on.
String get sendNowKeyLabel => enterLines
    ? keyLabel(const Cmd(LogicalKeyboardKey.enter, shift: true))
    : cmdEnterLabel;

bool _isEnter(KeyEvent e) =>
    e is! KeyUpEvent &&
    (e.logicalKey == LogicalKeyboardKey.enter ||
        e.logicalKey == LogicalKeyboardKey.numpadEnter);

bool get _lineModifier {
  final k = HardwareKeyboard.instance;
  return k.isShiftPressed ||
      k.isAltPressed ||
      k.isControlPressed && commandKey != CommandKey.control;
}

/// A Markdown list item's start: its indent, and `1.`, `1)`, `-` or `*`
/// with a space after.
final _listItem = RegExp(r'^([ \t]*)(?:(\d{1,9})([.)])|([-*]))[ \t]+');

/// Puts a line break in [text] at its selection, in place of what's
/// selected, the cursor after it. A line that's a list item continues the
/// list, as GitHub's and Slack's boxes do: the new line starts with the next
/// number (`2. ` after `1. `) or the same bullet, at the same indent. On an
/// item with nothing in it yet, the line break ends the list instead: the
/// marker goes, and the line is left blank. One change to the text, so one
/// undo takes the line and its marker back.
void startLine(TextEditingController text) {
  final v = text.value;
  final s = v.selection.isValid
      ? v.selection
      : TextSelection.collapsed(offset: v.text.length);
  final from = s.start == 0 ? 0 : v.text.lastIndexOf('\n', s.start - 1) + 1;
  final to = v.text.indexOf('\n', s.end);
  final end = to < 0 ? v.text.length : to;
  final item = _listItem.firstMatch(v.text.substring(from, s.start));
  final (String put, int start, int stop) = switch (item) {
    null => ('\n', s.start, s.end),
    final m
        when m.end == s.start - from &&
            v.text.substring(s.end, end).trim().isEmpty =>
      ('', from, end),
    final m => ('\n${m[1]}${_nextMarker(m)}', s.start, s.end),
  };
  text.value = TextEditingValue(
    text: v.text.replaceRange(start, stop, put),
    selection: TextSelection.collapsed(offset: start + put.length),
  );
}

/// The marker of the item after [item]: its number and one, or its bullet.
String _nextMarker(RegExpMatch item) => switch (item[2]) {
  final n? => '${int.parse(n) + 1}${item[3]} ',
  null => '${item[4]} ',
};

/// Enter sends or starts a line by [isSendKey]'s rule. Without a [send]
/// shortcut (the phone composer), even ⌘⏎ starts a line.
KeyEventResult enterKey(
  KeyEvent e,
  TextEditingController text,
  VoidCallback? send,
) {
  if (!_isEnter(e)) return KeyEventResult.ignored;
  if (send != null && isSendKey(e)) {
    send();
  } else {
    startLine(text);
  }
  return KeyEventResult.handled;
}

/// [child], a multi-line text field on [controller], with the composer's
/// keys ([isSendKey]): the send key runs [onEnter], a line key starts a
/// line; while an input method composes, its keys are its own
/// ([composingKey]: ⏎ commits there).
class EnterSends extends StatelessWidget {
  const new({
    required this.controller,
    required this.onEnter,
    required this.child,
    super.key,
  });

  final TextEditingController controller;
  final VoidCallback onEnter;
  final Widget child;

  @override
  Widget build(BuildContext context) => Focus(
    skipTraversal: true,
    onKeyEvent: (_, e) => composingKey(e) ?? enterKey(e, controller, onEnter),
    child: child,
  );
}

/// The end of the box's row (ADR 0111; a phone's box has its own,
/// `composer_phone.dart`): while a turn runs and something is
/// [written], Queue (⏎, or ⌘⏎ with "Enter starts a new line" on: it waits
/// for the agent's next chance) and Stop and send (⌘⏎, or ⇧⌘⏎;
/// [sendKeyLabel], [sendNowKeyLabel]), pills on the card with their
/// [words] where the row has room, else round buttons with the same icons;
/// Stop, the square in a circle it always was ([stopIcon]), while a turn
/// runs or the agent works on its own; and Send, round on the accent's
/// fill, once something is written and no turn runs.
/// Those coming pop in once the box is there ([pop]). In command mode
/// ([run], ADR 0148) Run takes Send's place, Queue's and Stop and send's
/// while a turn runs, Stop staying at the end.
class SendButtons extends StatelessWidget {
  const new(
    this.chat,
    this.daemon, {
    required this.written,
    required this.pop,
    required this.onSend,
    this.words = true,
    this.needsModel = false,
    this.run,
    super.key,
  });

  /// Whether a model has to be picked first: Send says so, and opens the
  /// models.
  final bool needsModel;

  /// The box's Run, in command mode; null otherwise.
  final Widget? run;

  final ChatState chat;
  final Daemon daemon;
  final bool written;
  final bool pop;
  final bool words;

  /// Sends the box's message; `now` stops the turn first.
  final Future<void> Function({bool now}) onSend;

  /// The narrowest box whose pills keep their words beside the pickers.
  static const wordsFrom = 620.0;

  @override
  Widget build(BuildContext context) {
    Widget act(String label, String key, IconData icon, VoidCallback run) {
      final tooltip = withKey(label, key);
      return words
          ? PillButton(
              label: label,
              icon: icon,
              tooltip: tooltip,
              onPressed: run,
            )
          : RoundButton(
              tooltip: tooltip,
              onPressed: run,
              glyph: (color) => Icon(icon, size: 16, color: color),
            );
    }

    return Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 6,
      children: [
        // Queue (after this turn; Send instead, where it takes the agent's
        // question back) and Stop and send (stop it, and this goes
        // now): ⏎ and ⌘⏎ as buttons. One coming pops in (Enter.pop).
        if (run case final run?)
          Enter.pop(key: const ValueKey('run'), play: pop, child: run)
        else if (written && chat.busy) ...[
          Enter.pop(
            // Two things to do, so two buttons: a press held on one isn't
            // the other's.
            key: ValueKey(takesQuestionBack(chat) ? 'instead' : 'queue'),
            play: pop,
            child: takesQuestionBack(chat)
                ? act('Send instead', sendKeyLabel, Icons.arrow_upward, onSend)
                : act('Queue', sendKeyLabel, Icons.queue, onSend),
          ),
          if (chat.started != null)
            Enter.pop(
              key: const ValueKey('now'),
              play: pop,
              child: act(
                'Stop and send',
                sendNowKeyLabel,
                Icons.fast_forward,
                () => onSend(now: true),
              ),
            ),
        ],
        if (chat.canStop)
          Enter.pop(
            key: const ValueKey('stop'),
            play: pop,
            child: boxButton(
              chat.stopping ? 'Stopping…' : withKey('Stop', stopKeyText),
              () => stopTurn(context, chat, daemon),
              // Stopping, from the press until the turn has ended: the
              // same ring, a spinner turning in the square's place.
              stopIcon(
                NushiTheme.of(context).t.textSecondary,
                stopping: chat.stopping,
              ),
            ),
          ),
        if (written && !chat.busy && run == null)
          Enter.pop(
            key: const ValueKey('send'),
            play: pop,
            child: RoundButton(
              kind: RoundKind.primary,
              tooltip: needsModel
                  ? 'Pick a model first'
                  : withKey('Send', sendKeyLabel),
              onPressed: onSend,
              glyph: (color) =>
                  Icon(Icons.arrow_upward, size: 17, color: color),
            ),
          ),
      ],
    );
  }
}
