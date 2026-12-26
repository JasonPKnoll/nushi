import 'package:flutter/widgets.dart';

/// A list that can be pulled while [on] even with all of it in view, where
/// it otherwise takes no drag: how the reader asks for the page before when
/// the list doesn't on its own. Read as it's dragged, so it's one object
/// for the list's life and never swaps its scroll position.
class PullPhysics extends ScrollPhysics {
  const new(this.on, {super.parent});

  final bool Function() on;

  @override
  PullPhysics applyTo(ScrollPhysics? ancestor) =>
      PullPhysics(on, parent: buildParent(ancestor));

  @override
  bool shouldAcceptUserOffset(ScrollMetrics position) =>
      on() || super.shouldAcceptUserOffset(position);
}
