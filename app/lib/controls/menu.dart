import 'dart:async' show FutureOr;
import 'dart:math';

import 'package:flutter/gestures.dart'
    show
        GestureDisposition,
        GestureRecognizerState,
        PrimaryPointerGestureRecognizer,
        kPrimaryButton;
import 'package:flutter/services.dart';
import 'package:nushi/actions/run_action.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/picker.dart';
import 'package:nushi/controls/submenu.dart';
import 'package:nushi/controls/widgets.dart' show revealRow;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/theme/theme.dart';

part 'menu_rows.dart';

/// A row saying what the menu waits for ([label], "Loading…"), unavailable,
/// a spinner in its icon's place (docs/design.md's Waiting words).
MenuEntry loadingEntry(String label) =>
    MenuEntry(label, mark: const Center(child: BusySpinner()));

/// One row of a [Menu]: [icon] (if any), [label], then [detail] dimmed on
/// the same line, and a check on the right when [checked], or with a key
/// [shortcut] the check and then the key, at the right; in red when it
/// is [danger] (it deletes or loses something), in muted ink when it is
/// [muted] (something no longer live: a removed worktree). Picking it
/// runs [onPick]; with [submenu] it opens those rows beside it instead,
/// its [detail] (the value it sets) at the right before a chevron, as
/// macOS and Claude draw one; an empty [submenu] is one that can't be
/// changed now. Without either it shows unavailable. [tooltip] shows on
/// hover. [controls], for a row that isn't one choice (a chat's color):
/// what it holds after its [label], given what closes the menu; each
/// picks for itself, and the row itself does nothing. A pick goes through
/// [PressPlace.run] (ADR 0153), with the window's toasts and the route
/// taken as the menu opened: a Future [onPick] returns is guarded by
/// [guard], its error shown, and past a moment a toast says [running].
/// [pill], given, is a short muted note in a pill after the label
/// (Claude's "Recommended" beside its own pick), or in [pillTone].
class MenuEntry {
  const new(
    this.label, {
    this.detail = '',
    this.checked = false,
    this.onPick,
    this.submenu,
    this.tooltip = '',
    this.icon,
    this.line,
    this.mark,
    this.danger = false,
    this.shortcut = '',
    this.controls,
    this.lit = false,
    this.inTap = false,
    this.muted = false,
    this.guard,
    this.running,
    this.pill = '',
    this.pillTone = NoteTone.muted,
  }) : heading = false,
       note = false,
       custom = null;

  /// A row [custom] draws whole, given what closes the menu, as high as it
  /// needs: one that is more than a choice (a Servers menu's server, its
  /// name over its command and its ▶ at the end). It picks for itself.
  const new row(Widget Function(VoidCallback close) this.custom)
    : label = '',
      detail = '',
      checked = false,
      onPick = null,
      submenu = null,
      tooltip = '',
      icon = null,
      line = null,
      mark = null,
      danger = false,
      shortcut = '',
      controls = null,
      lit = false,
      inTap = false,
      muted = false,
      guard = null,
      running = null,
      pill = '',
      pillTone = NoteTone.muted,
      heading = false,
      note = false;

  /// A group's name over its rows.
  const new heading(this.label)
    : detail = '',
      checked = false,
      onPick = null,
      submenu = null,
      tooltip = '',
      icon = null,
      line = null,
      mark = null,
      danger = false,
      shortcut = '',
      controls = null,
      lit = false,
      inTap = false,
      muted = false,
      guard = null,
      running = null,
      pill = '',
      pillTone = NoteTone.muted,
      heading = true,
      note = false,
      custom = null;

  /// A sentence about the rows near it (why they're off, what they
  /// do), set as a heading was before sections got their line: no line,
  /// plain words. [detail], a second sentence, goes under it, both wrapped
  /// rather than widen the menu.
  const new note(this.label, {this.detail = ''})
    : checked = false,
      onPick = null,
      submenu = null,
      tooltip = '',
      icon = null,
      line = null,
      mark = null,
      danger = false,
      shortcut = '',
      controls = null,
      lit = false,
      inTap = false,
      muted = false,
      guard = null,
      running = null,
      pill = '',
      pillTone = NoteTone.muted,
      heading = true,
      note = true,
      custom = null;

  /// The line between groups of rows.
  static const divider = MenuEntry('');

  final String label;
  final String detail;

  /// A short note in a pill after [label]; '' for none. Muted unless
  /// [pillTone] says (an option's change that waits: the accent's).
  final String pill;
  final NoteTone pillTone;
  final bool checked;
  final FutureOr<void> Function()? onPick;

  /// The key its pick's call is guarded by, past the menu's close (a
  /// control's or an action's, `AppAction.guard`); none, the menu's own.
  final Object? guard;

  /// What its toast says while its call runs: what is happening
  /// ("Removing fern-db…"); empty for none (what it does shows it). A pick
  /// that waits with none fails a debug assert (PressPlace.run).
  final String? running;
  final List<MenuEntry>? submenu;
  final String tooltip;
  final bool heading;

  /// A [heading] that is a sentence, not a section's name.
  final bool note;
  final IconData? icon;

  /// A drawn icon, in [icon]'s place.
  final LineIcon? line;

  /// A widget in [icon]'s place, 16 square: an agent's mark.
  final Widget? mark;
  final bool danger;
  final String shortcut;
  final Widget Function(VoidCallback close)? controls;

  /// The row drawn whole ([MenuEntry.row]).
  final Widget Function(VoidCallback close)? custom;

  /// Marked as the row Enter picks, when the keys are handled elsewhere.
  final bool lit;

  /// Runs [onPick] in the tap itself, not a frame later as Flutter's menus
  /// do: Safari opens a file picker only from inside the tap.
  final bool inTap;

  /// Its label in muted ink: what it names is no longer live.
  final bool muted;

  /// Whether it can be picked or opened.
  bool get _on => onPick != null || (submenu?.isNotEmpty ?? false);

  bool get _pickable => onPick != null && submenu == null;

  bool get _hasIcon => icon != null || line != null || mark != null;
}

/// Picks a row: runs its [MenuEntry.onPick] as [PressPlace.run] does.
typedef _Pick = void Function(MenuEntry e);

/// Opens the menu: under (or over) the button, or at [at] in it.
typedef OpenMenu = void Function([Offset? at]);

/// A context menu's key handler on what it opens over: Escape closes
/// [menu] while it's open; any other key, or Escape with it shut, goes on.
KeyEventResult closeOnEscape(MenuController menu, KeyEvent e) {
  if (e is! KeyDownEvent ||
      e.logicalKey != LogicalKeyboardKey.escape ||
      !menu.isOpen) {
    return KeyEventResult.ignored;
  }
  menu.close();
  return KeyEventResult.handled;
}

/// Says the [Menu]s below open from a button at the end of a row (a panel
/// widget's ⋯): under it, ending under its right edge, as macOS and Claude
/// draw a trailing button's menu. Flutter opens a menu from its opener's
/// left edge, and one with no room on its right it pushes back from the
/// window's edge by the room it was laid out in, at least the theme's
/// least width, though it draws narrower at that room's left: so a short
/// menu ended left of a button at the window's right. Only for menus their
/// button opens: one opened at a point (a right-click) would be laid out
/// from that point the other way.
class TrailingMenus extends InheritedWidget {
  const new({required super.child, super.key});

  static bool of(BuildContext context) =>
      context.getInheritedWidgetOfExactType<TrailingMenus>() != null;

  @override
  bool updateShouldNotify(TrailingMenus oldWidget) => false;
}

/// Sent up the tree as a [Menu] opens ([open]) and once it has closed, so
/// what holds its opener can keep its look while the pointer is on the
/// menu, which lies outside it.
class MenuOpened extends Notification {
  const new({required this.open});

  final bool open;
}

/// The app's one menu: it opens at once, without an animation, under or
/// over what [builder] draws (given the opener), or where it asks. What
/// opens it is a control of `controls.dart` (a [MenuField], a
/// [MenuButton], a [MenuIcon]) or a row's right-click: never bare text.
/// With [digits] the keys 1–9 pick its first rows, numbered on their right.
/// A list of choices longer than ten gets a filter field; an action menu
/// ([filter] false: a chat's) never does, keeping its groups and icons.
/// [onOpen] runs as it opens, [onClose] once it has closed. With [above], a
/// short menu of plain rows opens over its opener, though there's room under
/// it: for what sits at the window's bottom. [controller], given, is what
/// else opens and closes it. With [keepFocus] the pointer over a row leaves
/// the focus where it is, for a menu whose keys are handled by the text field
/// under it. With [aboveOf] an [above] menu opens over that widget instead
/// (the box its opener sits in), clear of its border, as Claude's composer
/// menu floats over its box. [largeIcons] draws the rows' icons in the
/// labels' ink and a little larger than the text, as that menu does.
class Menu extends StatefulWidget {
  const new({
    required this.entries,
    required this.builder,
    super.key,
    this.digits = false,
    this.filter = true,
    this.above = false,
    this.keepFocus = false,
    this.aboveOf,
    this.largeIcons = false,
    this.controller,
    this.onOpen,
    this.onClose,
  });

  /// The room between a menu and the control it hangs from, under it or
  /// over it (Flutter turns one that doesn't fit under over it, the same
  /// room kept), so it never sits flush on its opener. A menu opened at a
  /// point (a right-click) has no opener and none; a submenu opens to the
  /// side.
  static const gap = 4.0;

  /// A row's height, a phone's taller, and the panel's padding, in the
  /// theme's menu (its border is drawn inside it, adding nothing).
  static const _row = 30.0;
  static const _touchRow = 48.0;
  static const double _edges = 2 * NushiTheme.menuPad;

  final List<MenuEntry> entries;
  final Widget Function(BuildContext context, OpenMenu open) builder;
  final bool digits;
  final bool filter;
  final bool above;
  final bool keepFocus;
  final GlobalKey? aboveOf;
  final bool largeIcons;
  final MenuController? controller;
  final VoidCallback? onOpen;
  final VoidCallback? onClose;

  @override
  State<Menu> createState() => _MenuState();
}

/// How many menus are open: a key typed while one is goes to it, not to
/// the chat's box (ADR 0121).
final ValueNotifier<int> openMenus = runValue(0);

class _MenuState extends State<Menu> {
  late final MenuController _menu = widget.controller ?? MenuController();
  final _focus = FocusNode(debugLabel: 'menu');

  /// Whether this one counts in [openMenus].
  bool _counted = false;

  void _count({required bool open}) {
    if (open == _counted) return;
    _counted = open;
    openMenus.value += open ? 1 : -1;
  }

  @override
  void dispose() {
    _count(open: false);
    _focus.dispose();
    super.dispose();
  }

  double _height(BuildContext context) {
    final padded =
        Theme.of(context).materialTapTargetSize == MaterialTapTargetSize.padded;
    final row = padded ? Menu._touchRow : Menu._row;
    final entries = widget.entries;
    var height = Menu._edges;
    for (final (i, e) in entries.indexed) {
      height += identical(e, MenuEntry.divider) ? _dividerHeight : row;
      if (_ledByLine(entries, i)) height += _dividerHeight;
    }
    return height;
  }

  /// Whether it was opened at a point (a right-click), not by its opener.
  bool _atPoint = false;

  /// Where its picks report, taken as it opens: a pick may unmount what
  /// opened it, a row's sidebar entry or a ⋯ shown on hover.
  PressPlace? _place;

  void _pick(MenuEntry e) => (_place ?? PressPlace.of(context)).run(
    e.onPick!,
    guard: e.guard,
    running: e.running,
    label: e.label,
  );

  void _open([Offset? at]) {
    if (_menu.isOpen && at == null) return _menu.close();
    _atPoint = at != null;
    _menu.open(position: at ?? _overOf());
  }

  /// A click on what was right-clicked closes its menu, and is still the
  /// click it would be: Flutter counts a menu's opener as part of the menu,
  /// for a button that closes its own, so a click there, a whole file's
  /// text at times, isn't one outside it.
  void _pressed(PointerDownEvent e) {
    if (_atPoint && _menu.isOpen && e.buttons == kPrimaryButton) _menu.close();
  }

  Widget _opener(BuildContext context) => Listener(
    behavior: HitTestBehavior.translucent,
    onPointerDown: _pressed,
    child: widget.builder(context, _open),
  );

  /// Where an [Menu.above] menu opens over [Menu.aboveOf], from the
  /// opener's top left, as laid out now; null without one.
  Offset? _overOf() {
    final over = widget.aboveOf?.currentContext?.findRenderObject();
    final opener = context.findRenderObject();
    if (!widget.above || over is! RenderBox || opener is! RenderBox) {
      return null;
    }
    final top =
        over.localToGlobal(Offset.zero).dy -
        opener.localToGlobal(Offset.zero).dy;
    return Offset(0, top - _height(context) - _aboveGap);
  }

  /// The room between a menu opened over [Menu.aboveOf] and it: clear of
  /// the box's border, as it has been drawn (its height was read 2 points
  /// too tall, which this keeps).
  static const _aboveGap = 8.0;

  KeyEventResult _onKey(FocusNode _, KeyEvent e) {
    final n = int.tryParse(e.character ?? '') ?? 0;
    final picks = widget.entries.where((e) => e._pickable).take(9).toList();
    if (!widget.digits || e is! KeyDownEvent || n < 1 || n > picks.length) {
      return KeyEventResult.ignored;
    }
    _menu.close();
    _pick(picks[n - 1]);
    return KeyEventResult.handled;
  }

  @override
  Widget build(BuildContext context) {
    if (!TrailingMenus.of(context)) return _anchor(context);
    // Flutter lays a menu out from its opener's start edge, toward the
    // text's end, so a trailing button's menu is laid out as in the other
    // direction, from its end edge; its opener and rows keep the real one.
    final real = Directionality.of(context);
    return Directionality(
      textDirection: real == TextDirection.ltr
          ? TextDirection.rtl
          : TextDirection.ltr,
      child: _anchor(context, real: real),
    );
  }

  /// The menu, its opener and rows in [real] when it's laid out in the
  /// other direction.
  Widget _anchor(BuildContext context, {TextDirection? real}) => Focus(
    focusNode: _focus,
    skipTraversal: true, // focused only while the menu is open
    onKeyEvent: _onKey,
    child: MenuAnchor(
      controller: _menu,
      // Flutter positions a menu above the keyboard, but gives it the
      // whole screen to grow into. Let long menus scroll above it too.
      reservedPadding: MediaQuery.viewInsetsOf(context).bottom > 0
          ? MediaQuery.viewInsetsOf(context) + MediaQuery.paddingOf(context)
          : null,
      style: widget.above
          ? const MenuStyle(alignment: AlignmentDirectional.topStart)
          : null,
      // Flutter only opens one upward when it wouldn't fit under; then it
      // keeps the same gap over the opener as under it.
      alignmentOffset: widget.above
          ? Offset(0, -_height(context) - Menu.gap)
          : const Offset(0, Menu.gap),
      menuChildren: [
        for (final row in _rows(
          context,
          widget.entries,
          _menu.close,
          _pick,
          digits: widget.digits,
          filter: widget.filter,
          keepFocus: widget.keepFocus,
          largeIcons: widget.largeIcons,
        ))
          if (real == null)
            row
          else
            Directionality(
              textDirection: real,
              // Where the row sits in the real direction.
              child: Align(
                alignment: AlignmentDirectional.centerStart,
                child: row,
              ),
            ),
      ],
      onOpen: () {
        _place = PressPlace.of(context);
        _count(open: true);
        if (widget.digits) _focus.requestFocus();
        const MenuOpened(open: true).dispatch(context);
        widget.onOpen?.call();
      },
      // After the menu has settled its own focus.
      onClose: () => WidgetsBinding.instance.addPostFrameCallback((_) {
        _count(open: false);
        if (mounted) const MenuOpened(open: false).dispatch(context);
        widget.onClose?.call();
      }),
      child: real == null
          ? _opener(context)
          : Directionality(textDirection: real, child: _opener(context)),
    ),
  );
}

/// Lists longer than this get a filter field, which leaves their headings and
/// notes out.
const menuFilterPast = 10;

/// The height of the line between a menu's groups.
const _dividerHeight = 11.0;

/// Whether entry [i] is a heading that gets a line over it: one with rows
/// before it that the menu's own divider doesn't already part it from. A
/// section's name alone, set as its rows are, read as one more row.
bool _ledByLine(List<MenuEntry> entries, int i) =>
    entries[i].heading &&
    !entries[i].note &&
    i > 0 &&
    !identical(entries[i - 1], MenuEntry.divider) &&
    !entries[i - 1].heading;

/// A row's text's inset from the panel's padding (the menu buttons' theme).
const _rowInset = 10.0;

/// The width of a row's check, and of a submenu's chevron under it.
const _check = 14.0;

List<Widget> _rows(
  BuildContext context,
  List<MenuEntry> entries,
  VoidCallback close,
  _Pick pick, {
  bool digits = false,
  bool filter = true,
  bool keepFocus = false,
  bool largeIcons = false,
}) {
  if (filter && entries.where((e) => e._pickable).length > menuFilterPast) {
    return [_Filtered(entries, close, pick)];
  }
  final theme = NushiTheme.of(context);
  final t = theme.t;
  var n = 0;
  // Rows without an icon keep its room when others have one, so the
  // labels line up; the check's room only where a row can have one, so a
  // key sits at the right edge, as macOS draws it.
  final icons = entries.any((e) => e._hasIcon);
  final checks = entries.any((e) => e.checked);
  return [
    for (final (i, e) in entries.indexed) ...[
      if (_ledByLine(entries, i))
        const Divider(
          height: _dividerHeight,
          indent: _rowInset,
          endIndent: _rowInset,
        ),
      if (identical(e, MenuEntry.divider))
        // From the rows' text to their end, as Claude's.
        const Divider(
          height: _dividerHeight,
          indent: _rowInset,
          endIndent: _rowInset,
        )
      else if (e.heading)
        // A size under the rows and semibold: a name over rows, not one
        // of them.
        Padding(
          padding: EdgeInsets.fromLTRB(10, e.note ? 8 : 6, 10, 3),
          child: e.detail.isNotEmpty
              ? _twoLines(theme, e)
              : Text(
                  e.label,
                  style: e.note
                      ? theme.ui(t.textMuted, size: 12)
                      : theme.ui(
                          t.textMuted,
                          size: 11,
                          weight: FontWeight.w600,
                        ),
                ),
        )
      else if (e.custom case final custom?)
        custom(close)
      else if (e.controls case final controls?)
        _controlsRow(context, e, controls(close), icons: icons)
      else
        _row(
          context,
          e,
          close,
          pick,
          icons: icons,
          largeIcons: largeIcons,
          checks: checks,
          keepFocus: keepFocus,
          digit: !digits
              ? null
              : e._pickable && n < 9
              ? '${++n}'
              : '',
        ),
    ],
  ];
}

/// A note's two sentences ([MenuEntry.note]), the first the heavier.
Widget _twoLines(NushiTheme theme, MenuEntry e) {
  final style = theme.ui(theme.t.textMuted, size: 12);
  return ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: 200),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(e.label, style: style.copyWith(fontWeight: FontWeight.w500)),
        Text(e.detail, style: style),
      ],
    ),
  );
}

/// A row of [e]'s [controls] after its label, as high as the others and
/// lined up with them; a menu's width grows to take it.
Widget _controlsRow(
  BuildContext context,
  MenuEntry e,
  Widget controls, {
  required bool icons,
}) {
  final theme = NushiTheme.of(context);
  final t = theme.t;
  return ConstrainedBox(
    constraints: const BoxConstraints(minHeight: Menu._row),
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 10),
      child: Row(
        children: [
          if (icons)
            SizedBox(
              width: 16,
              child: e.icon == null
                  ? null
                  : Icon(e.icon, size: 16, color: t.textSecondary),
            ),
          if (icons) const SizedBox(width: 8),
          Text(e.label, style: theme.ui(t.text, weight: FontWeight.w400)),
          const SizedBox(width: 12),
          const Spacer(),
          controls,
        ],
      ),
    ),
  );
}

/// A row: [digit] shows its key on the right; [lit] marks it as the one
/// Enter picks.
Widget _row(
  BuildContext context,
  MenuEntry e,
  VoidCallback close,
  _Pick pick, {
  String? digit,
  bool lit = false,
  bool icons = false,
  bool largeIcons = false,
  bool checks = true,
  bool keepFocus = false,
  Key? key,
}) {
  final theme = NushiTheme.of(context);
  final t = theme.t;
  final on = e._on;
  final color = !on || e.muted
      ? t.textMuted
      : e.danger
      ? t.crashed
      : t.text;
  final iconColor = !on
      ? t.textMuted
      : e.danger
      ? t.crashed
      : largeIcons
      ? t.text
      : t.textSecondary;
  // A phone's larger text takes its icons with it.
  final iconSize = largeIcons
      ? MediaQuery.textScalerOf(context).scale(18)
      : 16.0;
  final icon = icons
      ? SizedBox(
          width: iconSize,
          child:
              e.mark ??
              e.line?.view(size: iconSize, color: iconColor) ??
              (e.icon == null
                  ? null
                  : Icon(e.icon, size: iconSize, color: iconColor)),
        )
      : null;
  // Narrower on a narrow screen (the phone's), so the menu fits on it.
  final screen = MediaQuery.sizeOf(context).width;
  final words = Text.rich(
    TextSpan(
      children: [
        TextSpan(
          text: e.label,
          style: theme.ui(color, weight: FontWeight.w400),
        ),
        if (e.detail.isNotEmpty && e.submenu == null)
          TextSpan(
            text: '   ${e.detail}',
            style: theme.ui(t.textMuted, size: 12, weight: FontWeight.w400),
          ),
      ],
    ),
    maxLines: 1,
    overflow: TextOverflow.ellipsis,
  );
  Widget label = ConstrainedBox(
    constraints: BoxConstraints(maxWidth: max(120, min(380, screen - 150))),
    // The phone’s + menu keeps action names whole at large text sizes.
    child: largeIcons && e.detail.isEmpty && TouchTargets.of(context)
        ? FittedBox(
            alignment: AlignmentDirectional.centerStart,
            fit: BoxFit.scaleDown,
            child: words,
          )
        : words,
  );
  if (e.pill.isNotEmpty) {
    label = Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 8,
      children: [
        Flexible(child: label),
        NotePill(e.pill, tone: e.pillTone, small: true),
      ],
    );
  }
  if (e.tooltip.isNotEmpty) label = tooltip(context, e.tooltip, label);
  if (e.submenu case final sub?) {
    // Its value and chevron as the one decoration, so the row's space
    // goes before them and they sit at its end.
    final end = Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 10,
      children: [
        if (e.detail.isNotEmpty)
          Text(
            e.detail,
            style: theme.ui(t.textMuted, size: 12, weight: FontWeight.w400),
          ),
        LineIcon.chevron.view(
          size: _check,
          color: on ? t.textSecondary : color,
        ),
      ],
    );
    return Submenu(
      key: key,
      leadingIcon: icon,
      submenuIcon: WidgetStatePropertyAll(end),
      menuChildren: _rows(context, sub, close, pick),
      child: Padding(padding: const EdgeInsets.only(right: 12), child: label),
    );
  }
  return _button(
    theme,
    e,
    label,
    pick,
    digit: digit,
    lit: lit || e.lit,
    icon: icon,
    checks: checks,
    keepFocus: keepFocus,
    key: key,
  );
}

Widget _button(
  NushiTheme theme,
  MenuEntry e,
  Widget label,
  _Pick pick, {
  required String? digit,
  required bool lit,
  required bool checks,
  bool keepFocus = false,
  Widget? icon,
  Key? key,
  VoidCallback? onPressed,
}) {
  final t = theme.t;
  if (e.inTap && e.onPick != null && onPressed == null) {
    return _InTap(
      key: key,
      onPick: () => pick(e),
      builder: (onPressed) => _button(
        theme,
        e,
        label,
        pick,
        digit: digit,
        lit: lit,
        checks: checks,
        keepFocus: keepFocus,
        icon: icon,
        onPressed: onPressed,
      ),
    );
  }
  return MenuItemButton(
    key: key,
    onPressed: onPressed ?? (e.onPick == null ? null : () => pick(e)),
    requestFocusOnHover: !keepFocus,
    leadingIcon: icon,
    style: lit ? MenuItemButton.styleFrom(backgroundColor: t.hover) : null,
    trailingIcon: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        // A row with a key has its check before it and the key at the
        // row's end, as Claude desktop's Show file tree ✓ ⇧⌘Y.
        if (e.shortcut.isNotEmpty) ...[
          if (e.checked)
            Padding(
              padding: const EdgeInsets.only(left: 24),
              child: Icon(Icons.check, size: _check, color: t.accentInk),
            ),
          Padding(
            padding: EdgeInsets.only(left: e.checked ? 10 : 24),
            child: keyText(
              e.shortcut,
              // The label's font; its keys' symbols from the bundled code
              // font, which has them.
              theme.ui(t.textMuted).thenFonts(const [NushiTheme.codeFont]),
            ),
          ),
        ] else if (checks)
          // The accent's, as Claude's and the app's other checks.
          SizedBox(
            width: _check,
            child: e.checked
                ? Icon(Icons.check, size: _check, color: t.accentInk)
                : null,
          ),
        if (digit != null)
          SizedBox(
            width: 22,
            child: Text(
              digit,
              textAlign: TextAlign.right,
              style: theme.ui(t.textMuted, size: 12),
            ),
          ),
      ],
    ),
    child: Padding(padding: const EdgeInsets.only(right: 12), child: label),
  );
}
