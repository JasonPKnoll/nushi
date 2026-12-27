import 'dart:async' show FutureOr;

import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/composer_folded.dart';
import 'package:nushi/composer/composer_parts.dart';
import 'package:nushi/composer/composer_room.dart';
import 'package:nushi/composer/composer_ways.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/grow.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The phone's box, inside its card: the + and what sends or stops at the
/// ends of the text, each a finger's target by its last line. At the end
/// is Send, faint till there is something to send, or Stop while a turn
/// runs. With Stop and send available, Stop moves into the + menu.
/// Something written meanwhile has its two ways to go in words,
/// under the text or, where the box is wide (a phone on its side, its
/// keyboard up), beside it: Queue ("Send instead" where it takes the
/// agent's question back), and Stop and send, which ends the turn. The
/// field stays where it is in the tree as they come and go, so it keeps
/// the keyboard. A button that has just come, or moved, waits a moment
/// before it takes a finger ([Settled]), and a press held as the buttons
/// change does what was pressed while that's still offered, else nothing.
class PhoneBox extends StatefulWidget {
  const new(
    this.chat,
    this.daemon, {
    required this.plus,
    required this.field,
    required this.written,
    required this.stopInMenu,
    required this.width,
    required this.pop,
    required this.needsModel,
    required this.onSend,
    super.key,
    this.tight = false,
    this.folded,
  });

  /// What shows what's folded over the box, by the +, where it is
  /// ([PhoneRoom.folds]).
  final Widget? folded;

  /// Whether the screen has little room for it (`PhoneRoom.tight`).
  final bool tight;

  final ChatState chat;
  final Daemon daemon;
  final Widget plus;
  final Widget field;

  /// Whether there is something to send.
  final bool written;

  /// Stop is still available without sending the draft.
  final bool stopInMenu;

  /// The box's width.
  final double width;

  /// Whether a button coming pops in.
  final bool pop;

  /// Whether a model has to be picked first: Send opens the models.
  final bool needsModel;

  /// Sends the box's message; `now` stops the turn first.
  final Future<void> Function({bool now}) onSend;

  @override
  State<PhoneBox> createState() => _PhoneBoxState();

  /// The scale of the words of [ways] beside what's written in a box
  /// [width] wide, any phone's on its side, where a line under the text
  /// would cost the most; null where they go under it. [folded] as there's
  /// a button for what is.
  static TextScaler? beside(
    BuildContext context,
    List<PhoneWay> ways,
    double width, {
    required bool tight,
    required bool folded,
  }) => PhoneWays.beside(
    context,
    ways,
    width -
        PhoneRoom.edges -
        2 * TouchTargets.size -
        (folded ? FoldedOver.wide : 0),
    least: MediaQuery.textScalerOf(context).scale(_leastText),
    tight: tight,
  );

  /// The least of the text's line with words beside it, for text at its own
  /// size: a word or two.
  static const _leastText = 90.0;

  /// The text's size.
  static const textSize = 14.0;

  /// A line of the box: a finger's height, or the text's where it's
  /// larger. The buttons are centred on one, the last.
  static double lineHeight(BuildContext context) {
    final text = textHeight(context) + 2 * _pad;
    return text < TouchTargets.size ? TouchTargets.size : text;
  }

  /// A line of the text itself.
  static double textHeight(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.text, size: textSize);
    return MediaQuery.textScalerOf(context).scale(textSize) * style.height!;
  }

  static const _pad = 6.0;
}

class _PhoneBoxState extends State<PhoneBox> {
  /// What is offered for what's written, as the chat is now.
  List<PhoneWay> get _ways => PhoneWay.of(widget.chat, written: widget.written);

  /// Goes [way], unless it's no longer offered: its button is there till the
  /// next frame, and folds away for a moment after, under a finger that may
  /// still be on it.
  FutureOr<void> _go(PhoneWay way) =>
      _ways.contains(way) ? widget.onSend(now: way == .now) : null;

  @override
  Widget build(BuildContext context) {
    final PhoneBox(:chat, :written, :width, :pop) = widget;
    final line = PhoneBox.lineHeight(context);
    Widget slot(Widget button) => SizedBox(
      width: TouchTargets.size,
      height: line,
      child: Center(child: button),
    );
    final ways = _ways;
    final scaler = PhoneBox.beside(
      context,
      ways,
      width,
      tight: widget.tight,
      folded: widget.folded != null,
    );
    final beside = scaler != null;
    final stops = chat.canStop && !widget.stopInMenu;
    final sends = !chat.busy && (written || !chat.canStop);
    // Where the buttons are: the last line goes up as the words come under
    // it, and down again onto their place as they go.
    final what = '$beside $ways $stops $sends';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Settled(
              key: const ValueKey('plus'),
              what: what,
              child: slot(widget.plus),
            ),
            if (widget.folded case final folded?)
              SizedBox(
                key: const ValueKey('folded'),
                height: line,
                child: Center(
                  child: Settled(came: pop, child: folded),
                ),
              ),
            Expanded(key: const ValueKey('field'), child: widget.field),
            // One for them all, there without any too: a button that comes
            // in another's place is no newcomer to it.
            Settled(
              key: const ValueKey('beside'),
              what: what,
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (scaler != null)
                    for (final way in ways)
                      Padding(
                        key: ValueKey(way),
                        padding: const EdgeInsets.only(left: 8),
                        child: SizedBox(
                          height: line,
                          child: Center(
                            child: MediaQuery(
                              data: MediaQuery.of(context)
                                  .copyWith(textScaler: scaler),
                              child: ControlScale.large(
                                child: Enter.pop(
                                  play: pop,
                                  child: way.button(_go),
                                ),
                              ),
                            ),
                          ),
                        ),
                      ),
                ],
              ),
            ),
            Settled(
              key: const ValueKey('end'),
              what: what,
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (stops)
                    Enter.pop(
                      key: const ValueKey('stop'),
                      play: pop,
                      child: slot(_Stop(chat, widget.daemon)),
                    ),
                  if (sends)
                    Enter.pop(
                      key: const ValueKey('send'),
                      play: pop,
                      child: slot(
                        RoundButton(
                          kind: RoundKind.primary,
                          tooltip: widget.needsModel && written
                              ? 'Pick a model first'
                              : 'Send',
                          onPressed: written ? widget.onSend : null,
                          glyph: (color) =>
                              Icon(Icons.arrow_upward, size: 17, color: color),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ],
        ),
        Settled(
          what: what,
          child: GrowLine(
            child: beside || ways.isEmpty
                ? null
                : Padding(
                    padding: const EdgeInsets.only(top: PhoneWays.gap),
                    child: PhoneWays(ways, onGo: _go, tight: widget.tight),
                  ),
          ),
        ),
      ],
    );
  }
}

/// Stop, as round as Send and in its place: a square, or while the turn is
/// [ChatState.stopping] a spinner.
class _Stop extends StatelessWidget {
  const new(this.chat, this.daemon);

  final ChatState chat;
  final Daemon daemon;

  @override
  Widget build(BuildContext context) => RoundButton(
    tooltip: chat.stopping ? 'Stopping…' : 'Stop',
    onPressed: () => stopTurn(context, chat, daemon),
    glyph: (color) => chat.stopping
        ? BusySpinner(size: 14, color: color)
        : Container(
            width: 11,
            height: 11,
            decoration: BoxDecoration(
              color: color,
              // not a corner: the drawn square's soft edge, as an icon's
              borderRadius: BorderRadius.circular(2),
            ),
          ),
  );
}
