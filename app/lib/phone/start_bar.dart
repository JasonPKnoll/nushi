import 'dart:async' show FutureOr;

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Under New chat's lists, over the keyboard: which agent would start in
/// which folder, wherever those are scrolled to, and Start chat.
class StartBar extends StatelessWidget {
  const new({
    required this.agent,
    required this.folder,
    required this.changes,
    required this.starting,
    required this.onStart,
    super.key,
  });

  /// The agent, '' for none.
  final String agent;

  /// The folder's path, '' for none.
  final String folder;

  /// Another each time [agent] became one nobody here picked: a press on
  /// Start chat then ends, and it waits a moment before the next.
  final int changes;
  final bool starting;
  final FutureOr<void> Function() onStart;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final says = agent.isEmpty
        ? const SizedBox.shrink()
        : Row(
            children: [
              AgentMark(agent),
              const SizedBox(width: 8),
              Expanded(child: _Says(agentTitle(agent), folder)),
            ],
          );
    final start = Settled(
      what: changes,
      child: PhoneButton(
        key: ValueKey(changes),
        starting ? 'Starting…' : 'Start chat',
        primary: true,
        onTap: starting || agent.isEmpty ? null : onStart,
      ),
    );
    return DecoratedBox(
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: t.line)),
      ),
      child: PhoneColumn(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            // A toast shows over the bar, not over Start chat.
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 8),
              child: SizedBox(height: 0, child: ToastAnchor()),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: PhoneGroup.margin,
                vertical: 8,
              ),
              child: LayoutBuilder(
                // On one line on a phone's side, whose height is the lists'.
                builder: (context, box) =>
                    box.maxWidth / MediaQuery.textScalerOf(context).scale(1) >=
                            300 &&
                        MediaQuery.sizeOf(context).height < _short
                    ? Row(
                        spacing: 16,
                        children: [
                          Expanded(child: says),
                          IntrinsicWidth(child: start),
                        ],
                      )
                    : Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        spacing: 8,
                        children: [says, start],
                      ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// A phone on its side is less high than this.
  static const _short = 480.0;
}

/// "Claude in /Users/me/shed": [agent] and the [folder]'s path on one line,
/// as much of the path's end as fits after a "…/", which tells two folders
/// of one name apart. A screen reader has all of it.
class _Says extends StatelessWidget {
  const new(this.agent, this.folder);

  final String agent;
  final String folder;

  /// [path], then with fewer and fewer of its folders, down to its own name.
  static List<String> _shorter(String path) {
    final parts = path.split('/');
    return [
      path,
      for (var i = 1; i < parts.length; i++)
        if (i > 1 || parts.first.isNotEmpty) '…/${parts.skip(i).join('/')}',
      parts.last,
    ];
  }

  @override
  Widget build(BuildContext context) {
    final style = phoneText(context, size: 14);
    if (folder.isEmpty) return Text('$agent, no folder', style: style);
    // As typed it may end in a slash, which names no folder.
    final whole = tildePath(folder.replaceFirst(RegExp(r'(?<=.)/+$'), ''));
    // As the Text below draws it, with what it takes from around it.
    final drawn = DefaultTextStyle.of(context).style
        .merge(style)
        .merge(
          MediaQuery.boldTextOf(context)
              ? const TextStyle(fontWeight: .bold)
              : null,
        );
    return LayoutBuilder(
      builder: (context, box) {
        bool fits(String path) {
          final line = TextPainter(
            text: TextSpan(text: '$agent in $path', style: drawn),
            textDirection: Directionality.of(context),
            textScaler: MediaQuery.textScalerOf(context),
            maxLines: 1,
          )..layout();
          final wide = line.width;
          line.dispose();
          return wide <= box.maxWidth;
        }

        final ways = _shorter(whole);
        return Text(
          '$agent in ${ways.firstWhere(fits, orElse: () => ways.last)}',
          semanticsLabel: '$agent in $whole',
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: style,
        );
      },
    );
  }
}
