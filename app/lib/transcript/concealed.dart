import 'package:flutter/widgets.dart';

/// [child] laid out but not there for the user while [on]: not drawn, and
/// no finger, pointer, key, focus or screen reader reaches what's in it
/// (Opacity alone still takes every tap). The same widgets either way, so
/// what's in it keeps its state as it comes to show.
class Concealed extends StatelessWidget {
  const new({required this.on, required this.child, super.key});

  final bool on;
  final Widget child;

  @override
  Widget build(BuildContext context) => IgnorePointer(
    ignoring: on,
    child: ExcludeFocus(
      excluding: on,
      child: Opacity(opacity: on ? 0 : 1, child: child),
    ),
  );
}
