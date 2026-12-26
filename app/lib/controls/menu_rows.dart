part of 'menu.dart';

// A menu's long list under its filter field, and a row whose pick runs in
// the tap itself.

/// A long list under a field that takes the focus and narrows it by name
/// and description as you type, wherever the focus is by then. ↑ and ↓ move,
/// Enter picks, Escape clears the field, then closes the menu.
class _Filtered extends StatefulWidget {
  const new(this.entries, this.close, this.pick);

  final List<MenuEntry> entries;
  final VoidCallback close;
  final _Pick pick;

  @override
  State<_Filtered> createState() => _FilteredState();
}

class _FilteredState extends State<_Filtered> {
  final _text = TextEditingController();
  final _field = FocusNode(debugLabel: 'menu filter');
  final GlobalKey<State<StatefulWidget>> _lit = GlobalKey();
  // The row Enter picks, of those shown: the current one at first.
  late int _at = max(0, _shown.indexWhere((e) => e.checked));

  /// Opens on the current row, wherever it is in a long list (a font
  /// among hundreds), in the middle of what shows.
  @override
  void initState() {
    super.initState();
    FocusManager.instance.addEarlyKeyEventHandler(_typed);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_lit.currentContext case final c? when _at > 0) {
        Scrollable.ensureVisible(c, alignment: 0.5);
      }
    });
  }

  @override
  void dispose() {
    FocusManager.instance.removeEarlyKeyEventHandler(_typed);
    _field.dispose();
    _text.dispose();
    super.dispose();
  }

  List<MenuEntry> get _shown => [
    for (final e in widget.entries)
      if (e._pickable &&
          matchesWords('${e.label} ${e.detail} ${e.tooltip}', _text.text))
        e,
  ];

  void _changed() => setState(() => _at = 0);

  /// The text a key types, or null: a key's release, a shortcut, an arrow.
  static String? _textOf(KeyEvent e) {
    final keys = HardwareKeyboard.instance;
    final c = e is KeyUpEvent ? null : e.character;
    return c == null ||
            c.isEmpty ||
            keys.isMetaPressed ||
            keys.isControlPressed ||
            c.runes.any((r) => r < 0x20 || r == 0x7f)
        ? null
        : c;
  }

  /// A key typed while the menu is open and the focus is elsewhere (on the
  /// row that opened this list, in the box under the menu) is the field's,
  /// before what has the focus sees it: a numbered menu would pick a row by
  /// a digit.
  KeyEventResult _typed(KeyEvent e) {
    final text = _textOf(e);
    // A space with nothing typed is the focused row's, as Enter is.
    if (text == null ||
        _field.hasFocus ||
        (text == ' ' && _text.text.isEmpty)) {
      return KeyEventResult.ignored;
    }
    final all = _text.text + text;
    _text.value = TextEditingValue(
      text: all,
      selection: TextSelection.collapsed(offset: all.length),
    );
    _field.requestFocus();
    _changed();
    return KeyEventResult.handled;
  }

  KeyEventResult _onKey(FocusNode _, KeyEvent e) {
    final shown = _shown;
    final result = pickKey(
      e,
      count: shown.length,
      at: _at,
      move: (to, by) {
        setState(() => _at = to);
        revealRow(_lit, down: by > 0);
      },
      pick: () {
        widget.close();
        widget.pick(shown[_at]);
      },
      escape: _text.text.isEmpty
          ? null
          : () {
              _text.clear();
              _changed();
            },
    );
    // Text goes on to the field alone, not to the menu this list opened
    // from, whose rows a digit picks.
    return result == KeyEventResult.ignored && _textOf(e) != null
        ? KeyEventResult.skipRemainingHandlers
        : result;
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final shown = _shown;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Focus(
          onKeyEvent: _onKey,
          skipTraversal: true,
          child: TextField(
            controller: _text,
            focusNode: _field,
            autofocus: true,
            // The next key goes after the one that took the focus here.
            selectAllOnFocus: false,
            style: theme.ui(t.text),
            onChanged: (_) => _changed(),
            decoration: const InputDecoration(
              hintText: 'Filter',
              border: InputBorder.none,
              prefixIcon: Icon(Icons.search, size: 15),
              prefixIconConstraints: BoxConstraints(minWidth: 28),
            ),
          ),
        ),
        const Divider(height: 1),
        ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 360),
          child: SingleChildScrollView(
            primary: false,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final (i, e) in shown.indexed)
                  _row(
                    context,
                    e,
                    widget.close,
                    widget.pick,
                    icons: widget.entries.any((e) => e._hasIcon),
                    lit: i == _at,
                    // The pointer over a row leaves the field its focus.
                    keepFocus: true,
                    key: i == _at ? _lit : null,
                  ),
                if (shown.isEmpty)
                  Padding(
                    padding: const EdgeInsets.all(8),
                    child: Text('No match', style: theme.ui(t.textMuted)),
                  ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

/// A row whose pick runs in the tap itself ([MenuEntry.inTap]): as the
/// finger lifts from a tap ([_Lift]), before Flutter's button, which runs
/// its own a frame later (and still does for the keyboard's Enter).
class _InTap extends StatefulWidget {
  const new({required this.onPick, required this.builder, super.key});

  final VoidCallback onPick;
  final Widget Function(VoidCallback onPressed) builder;

  @override
  State<_InTap> createState() => _InTapState();
}

class _InTapState extends State<_InTap> {
  bool _ran = false;

  void _lifted() {
    _ran = true;
    widget.onPick();
  }

  @override
  Widget build(BuildContext context) => RawGestureDetector(
    excludeFromSemantics: true, // the button has its own
    gestures: {
      _Lift: GestureRecognizerFactoryWithHandlers<_Lift>(
        _Lift.new,
        (it) => it.onLift = _lifted,
      ),
    },
    child: widget.builder(() {
      if (!_ran) widget.onPick();
      _ran = false;
    }),
  );
}

/// Tells of a tap on the button under it as the finger lifts, inside the
/// lift's own event. It goes by what the button's own tap goes by, so the
/// two agree: a primary press, never past the slop (a drag back to where
/// it began is none), not cancelled, and not taken by a scroll. The button
/// is the one to win: this only hears of the lift first. A second finger
/// on the row makes neither a tap, the button's included.
class _Lift extends PrimaryPointerGestureRecognizer {
  new() : super(allowedButtonsFilter: (buttons) => buttons == kPrimaryButton);

  VoidCallback? onLift;
  bool _second = false;

  @override
  void addAllowedPointer(PointerDownEvent event) {
    final second = state == GestureRecognizerState.possible;
    super.addAllowedPointer(event);
    if (!second) return;
    _second = true;
    resolve(GestureDisposition.accepted); // taken from the button
  }

  @override
  void handlePrimaryPointer(PointerEvent event) {
    if (event is PointerUpEvent && !_second) onLift?.call();
    if (event is PointerCancelEvent) resolve(GestureDisposition.rejected);
  }

  @override
  void didStopTrackingLastPointer(int pointer) {
    super.didStopTrackingLastPointer(pointer);
    _second = false;
  }

  @override
  String get debugDescription => 'menu row lift';
}
