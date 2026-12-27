import 'dart:math' as math;

import 'package:flutter/rendering.dart';
import 'package:nushi/composer/composer_folded.dart';
import 'package:nushi/composer/composer_phone.dart';
import 'package:nushi/composer/composer_ways.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// How a phone's composer shares the height a screen has under its title
/// and over its keyboard, so that some of the chat always shows to write
/// about. The text and what sends or stops it come first. The messages
/// queued and the cards on the draft scroll in what's left of its share,
/// a row at least, and where there's little of it ([tight]) both do in one
/// strip over the box, and the agent's options are behind the +. Where not
/// even a row of it fits ([folds]), a button in the box shows it.
class PhoneRoom {
  const new _({
    required this.tight,
    required this.foldOptions,
    required this.folds,
    required this.lines,
    required this.most,
    required this.box,
  });

  /// The shares for a screen with [height] to give: [width], the box's;
  /// [ways], what's offered under the text; [options], whether the agent
  /// has any; [over], whether anything stands over the box, and [cards],
  /// whether any are on the draft; [choosing], whether the commands or
  /// files show, which are what's wanted then; [waits], whether the agent
  /// waits on the user, which the screen says over the composer;
  /// [unfolded], whether what [folds] shows all the same, as asked.
  factory of(
    BuildContext context,
    double height, {
    required double width,
    required List<PhoneWay> ways,
    required bool options,
    required bool keyboardOpen,
    required bool over,
    required bool cards,
    required bool choosing,
    required bool waits,
    required bool unfolded,
  }) {
    final scaler = MediaQuery.textScalerOf(context);
    final tight = height / scaler.scale(1) < _tightUnder;
    final foldOptions = keyboardOpen || tight;
    final line = PhoneBox.textHeight(context);
    final first = PhoneBox.lineHeight(context) - line;
    double under({required bool folded}) =>
        ways.isEmpty ||
            PhoneBox.beside(
                  context,
                  ways,
                  width,
                  tight: tight,
                  folded: folded,
                ) !=
                null
        ? 0
        : PhoneWays.gap +
              PhoneWays.height(context, ways, width - edges, tight: tight);
    // What's left of it over a box with [lines] of text: a line of the chat
    // at least, over what says it waits on the user.
    double left(int lines, double under) =>
        height - outside - edges - under - first - lines * line;
    final chat = line + (waits ? scaler.scale(_status) + 6 : 0);
    final strip = over || cards && tight;
    final folds =
        tight &&
        strip &&
        !choosing &&
        left(1, under(folded: false)) < chat + row;
    final above = strip && !(folds && !unfolded);
    final foot = under(folded: folds);
    final share = choosing
        ? 0.85
        : tight
        ? 0.6
        : 0.72;
    final most = folds && unfolded
        // A line of text and a row, and no more of the chat's than that.
        ? edges + foot + first + line + row
        : math.max(
            0,
            height * share -
                outside -
                (options && !foldOptions ? TouchTargets.size : 0),
          );
    // Two places that scroll, or in a tight one the same for both.
    final inBox = cards && !tight;
    final box = most - (above ? row : 0);
    final fit = (box - edges - foot - (inBox ? row : 0) - first) / line;
    final wanted = (height * 0.35 / line).floor().clamp(2, _mostLines);
    final two = !above && !inBox && left(2, foot) >= chat;
    return PhoneRoom._(
      tight: tight,
      foldOptions: foldOptions,
      folds: folds,
      lines: math.min(wanted, fit.floor()).clamp(two ? 2 : 1, _mostLines),
      most: most.toDouble(),
      box: box.toDouble() - edges,
    );
  }

  /// Under this, for text at its own size, there's little: an upright
  /// phone's keyboard leaves more, but for the smallest's.
  static const _tightUnder = 260.0;

  static const _mostLines = 6;

  /// A line of what says how the turn goes, for text at its own size.
  static const _status = 17.0;

  /// The room around the composer: its own gutters, and the 6 under it.
  static const outside = 14.0;

  /// The box's padding and its edge, both sides.
  static const double edges = 2 * (6 + 1);

  /// The least of what scrolls that shows: a queued row and the gap by it.
  static const double row = TouchTargets.size + 6;

  /// Whether there's little room.
  final bool tight;

  /// Move the agent's options into + while typing, even on a tall phone.
  final bool foldOptions;

  /// Whether there's none for what's over the box, with a line of the chat:
  /// it's behind a button in the box then ([FoldedOver]).
  final bool folds;

  /// The lines the text grows to; past them it scrolls.
  final int lines;

  /// The most what's over the box and the box take together.
  final double most;

  /// The most the cards in the box and its text take together.
  final double box;
}

/// [give], which scrolls, over [keep]: [keep] is as tall as it is, and
/// [give] at most what that leaves of [most], but [PhoneRoom.row] at
/// least. At its end when that's less than all of it, next to [keep],
/// unless [fromTop].
class ScrollsOver extends StatelessWidget {
  const new({
    required this.most,
    required this.give,
    required this.keep,
    super.key,
    this.cap = double.infinity,
    this.fromTop = false,
  });

  final double most;
  final Widget give;
  final Widget keep;

  /// The most [give] takes however much is left.
  final double cap;
  final bool fromTop;

  @override
  Widget build(BuildContext context) => _ScrollsOver(
    most: most,
    cap: cap,
    children: [
      SingleChildScrollView(
        // Another list, so not where the other was scrolled to.
        key: ValueKey(fromTop),
        primary: false,
        reverse: !fromTop,
        child: give,
      ),
      KeyedSubtree(key: const ValueKey('keep'), child: keep),
    ],
  );
}

class _ScrollsOver extends MultiChildRenderObjectWidget {
  const new({required this.most, required this.cap, required super.children});

  final double most;
  final double cap;

  @override
  RenderObject createRenderObject(BuildContext context) =>
      _RenderScrollsOver(most, cap);

  @override
  void updateRenderObject(
    BuildContext context,
    _RenderScrollsOver renderObject,
  ) => renderObject
    ..most = most
    ..cap = cap;
}

class _Part extends ContainerBoxParentData<RenderBox>;

class _RenderScrollsOver extends RenderBox
    with
        ContainerRenderObjectMixin<RenderBox, _Part>,
        RenderBoxContainerDefaultsMixin<RenderBox, _Part> {
  new(this._most, this._cap);

  double _most;
  double get most => _most;
  set most(double v) {
    if (v == _most) return;
    _most = v;
    markNeedsLayout();
  }

  double _cap;
  double get cap => _cap;
  set cap(double v) {
    if (v == _cap) return;
    _cap = v;
    markNeedsLayout();
  }

  @override
  void setupParentData(RenderBox child) {
    if (child.parentData is! _Part) child.parentData = _Part();
  }

  @override
  void performLayout() {
    final give = firstChild!;
    final keep = lastChild!;
    final wide = BoxConstraints.tightFor(width: constraints.maxWidth);
    keep.layout(wide, parentUsesSize: true);
    final left = math.max(PhoneRoom.row, _most - keep.size.height);
    give.layout(
      wide.copyWith(maxHeight: math.min(left, _cap)),
      parentUsesSize: true,
    );
    (keep.parentData! as _Part).offset = Offset(0, give.size.height);
    size = constraints.constrain(
      Size(constraints.maxWidth, give.size.height + keep.size.height),
    );
  }

  @override
  void paint(PaintingContext context, Offset offset) =>
      defaultPaint(context, offset);

  @override
  bool hitTestChildren(BoxHitTestResult result, {required Offset position}) =>
      defaultHitTestChildren(result, position: position);
}

/// [child], with no height while [folded], but there: what it holds (the
/// agent's menus) still opens, from elsewhere, where it would be.
class FoldedAway extends StatelessWidget {
  const new({required this.folded, required this.child, super.key});

  final bool folded;
  final Widget child;

  @override
  Widget build(BuildContext context) => ExcludeFocusTraversal(
    excluding: folded,
    child: ClipRect(
      child: Align(
        alignment: Alignment.topLeft,
        heightFactor: folded ? 0 : 1,
        child: child,
      ),
    ),
  );
}
