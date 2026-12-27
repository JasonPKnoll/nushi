import 'dart:async' show FutureOr;

import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Rows of one subject on a card of the phone's (New chat, Settings), a
/// hairline between them, under its [title] if it has one.
class PhoneGroup extends StatelessWidget {
  const new({
    required this.rows,
    super.key,
    this.title = '',
    this.dividerInset = 16,
  });

  final String title;
  final List<Widget> rows;

  /// Zero for lists of choices, so the lines span the selection's width.
  final double dividerInset;

  /// The room at a card's sides.
  static const margin = 12.0;

  /// The widest a group is, on a phone's side or a tablet.
  static const widest = 640.0;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return PhoneColumn(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (title.isEmpty)
            const SizedBox(height: 16)
          else
            Padding(
              padding: const EdgeInsets.only(left: margin),
              child: Semantics(header: true, child: PhoneHeading(title)),
            ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: margin),
            child: Material(
              color: t.raised,
              borderRadius: BorderRadius.circular(NushiTheme.panel),
              clipBehavior: Clip.antiAlias, // a pressed row's tint
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  for (final (i, row) in rows.indexed) ...[
                    if (i > 0)
                      Container(
                        height: 1,
                        margin: EdgeInsets.symmetric(horizontal: dividerInset),
                        color: t.line,
                      ),
                    row,
                  ],
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// [child] in the middle, no wider than a [PhoneGroup].
class PhoneColumn extends StatelessWidget {
  const new({required this.child, super.key});

  final Widget child;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.topCenter,
    heightFactor: 1,
    child: ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: PhoneGroup.widest),
      child: child,
    ),
  );
}

/// One of a group's rows to pick one from: [mark], [label] over [detail],
/// both whole, and a check at the end of the one [picked].
class PhoneChoice extends StatelessWidget {
  const new(
    this.label, {
    required this.picked,
    required this.onTap,
    required this.mark,
    super.key,
    this.detail = '',
  });

  final String label;
  final String detail;
  final bool picked;
  final FutureOr<void> Function()? onTap;
  final Widget mark;

  /// The width of a row's mark, and the room after it.
  static const double markWide = 20;
  static const double markGap = 12;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Semantics(
      inMutuallyExclusiveGroup: true,
      child: Tap(
        onTap: onTap,
        selected: picked,
        radius: 0,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: touch + 4),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Row(
              children: [
                SizedBox(
                  width: markWide,
                  child: Center(child: mark),
                ),
                const SizedBox(width: markGap),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(label, style: phoneText(context)),
                      if (detail.isNotEmpty)
                        Text(
                          detail,
                          style: phoneText(
                            context,
                            size: 13,
                            color: t.textSecondary,
                          ),
                        ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                // Its room is kept: nothing in a row moves as it's picked.
                SizedBox(
                  width: 20,
                  child: picked
                      ? Icon(Icons.check, size: 20, color: t.accentInk)
                      : null,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
