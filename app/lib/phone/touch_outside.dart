import 'package:flutter/gestures.dart';
import 'package:flutter/widgets.dart';

/// What a touch outside a focused text field does on the phone: a tap
/// (one finger, lifted without ever going past [kTouchSlop]) lets go of the
/// field, and the keyboard closes; a drag (a scroll of the transcript, one
/// back to where it began too) keeps it, so the chat scrolls with the
/// keyboard up. A mouse's or a pen's press lets go at once, as the
/// framework does.
///
/// The framework's own rule, in a mobile browser, lets go on a touch's
/// press (EditableText's `_EditableTextTapOutsideAction`, under `kIsWeb`),
/// before it can tell a scroll from a tap; this overrides its intents for
/// every field below it.
class TouchOutside extends StatefulWidget {
  const new({required this.child, super.key});

  final Widget child;

  @override
  State<TouchOutside> createState() => _TouchOutsideState();
}

class _TouchOutsideState extends State<TouchOutside> {
  /// The pointers down, and the touch among them that may yet be a tap
  /// outside the focused field: alone, and where it went down. Nothing
  /// shows them, so a finger's moves build nothing.
  final _pointers = <int>{};
  ({int pointer, Offset at})? _tap;

  /// A pointer [e] went down, before [_pressed] hears of it (the tap
  /// regions' surface is above this): a second finger makes neither a tap.
  void _down(PointerDownEvent e) {
    _pointers.add(e.pointer);
    _tap = null;
  }

  /// Past [kTouchSlop] it is a drag, whatever comes after.
  void _moved(PointerMoveEvent e) {
    if (_tap case final tap? when tap.pointer == e.pointer) {
      if ((e.position - tap.at).distance > kTouchSlop) _tap = null;
    }
  }

  void _cancelled(PointerCancelEvent e) {
    _pointers.remove(e.pointer);
    if (_tap?.pointer == e.pointer) _tap = null;
  }

  void _pressed(EditableTextTapOutsideIntent i) {
    final e = i.pointerDownEvent;
    if (e.kind != PointerDeviceKind.touch) {
      i.focusNode.unfocus();
      return;
    }
    if (_pointers.length == 1) _tap = (pointer: e.pointer, at: e.position);
  }

  void _lifted(EditableTextTapUpOutsideIntent i) {
    final e = i.pointerUpEvent;
    final tap = _tap;
    if (tap == null || tap.pointer != e.pointer) return;
    _tap = null;
    if ((e.position - tap.at).distance <= kTouchSlop) i.focusNode.unfocus();
  }

  @override
  Widget build(BuildContext context) => Actions(
    actions: {
      EditableTextTapOutsideIntent:
          CallbackAction<EditableTextTapOutsideIntent>(onInvoke: _pressed),
      EditableTextTapUpOutsideIntent:
          CallbackAction<EditableTextTapUpOutsideIntent>(onInvoke: _lifted),
    },
    child: Listener(
      onPointerDown: _down,
      onPointerMove: _moved,
      // Its tap is for [_lifted], which hears of the lift after this.
      onPointerUp: (e) => _pointers.remove(e.pointer),
      onPointerCancel: _cancelled,
      child: widget.child,
    ),
  );
}
