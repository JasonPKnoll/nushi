import 'dart:js_interop';
import 'dart:math' as math;

import 'package:flutter/widgets.dart';
import 'package:nushi/composer/composer_phone.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

/// One visible editor inside the phone's card. The browser lays out the
/// text it selects, scrolls and checks for spelling (ADR 0175).
Widget browserField(
  TextEditingController text,
  FocusNode focus, {
  required String hint,
  required bool locked,
  required int lines,
}) => BrowserField._(text, focus, hint, locked, lines);

class BrowserField extends StatefulWidget {
  new _(this.text, this.focus, this.hint, this.locked, this.lines)
    : super(key: ObjectKey(text));

  final TextEditingController text;
  final FocusNode focus;
  final String hint;
  final bool locked;
  final int lines;

  @override
  State<BrowserField> createState() => BrowserFieldState();
}

class BrowserFieldState extends State<BrowserField> {
  web.HTMLTextAreaElement? _area;
  final _events = web.AbortController();
  web.ResizeObserver? _resize;
  bool _reading = false;
  bool _composing = false;
  bool _current = true;
  double _line = 0;
  double _around = 0;
  int _rows = 1;

  @override
  void initState() {
    super.initState();
    widget.text.addListener(_write);
    openMenus.addListener(_cover);
  }

  @override
  void dispose() {
    _events.abort();
    _resize?.disconnect();
    openMenus.removeListener(_cover);
    widget.text.removeListener(_write);
    super.dispose();
  }

  /// Widget tests supply the element since they draw no platform views.
  @visibleForTesting
  void attach(Object element) {
    if (!mounted) return;
    final area = element as web.HTMLTextAreaElement;
    _area = area
      ..className = 'draft'
      ..rows = 1
      ..spellcheck = true
      ..setAttribute('autocorrect', 'on')
      ..setAttribute('autocapitalize', 'off');
    area.style
      ..width = '100%'
      ..height = '100%';
    final options = web.AddEventListenerOptions(signal: _events.signal);
    void listen(web.EventTarget target, String event, VoidCallback f) {
      target.addEventListener(event, ((web.Event _) => f()).toJS, options);
    }

    listen(area, 'focus', () => widget.focus.requestFocus());
    area.addEventListener('blur', _blurred.toJS, options);
    listen(area, 'compositionstart', () => _composing = true);
    listen(area, 'compositionend', () {
      _composing = false;
      _read();
    });
    listen(area, 'input', _read);
    listen(area, 'select', _selection);
    listen(area, 'selectionchange', _selection);
    // Older WebKit reports caret moves on the document.
    listen(web.document, 'selectionchange', _selection);
    listen(web.document.fonts, 'loadingdone', _measure);
    _appearance();
    _updateField();
    _write();
    _resize = web.ResizeObserver(
      ((JSArray<web.ResizeObserverEntry> _, web.ResizeObserver _) {
        if (!mounted || !area.isConnected) return;
        _measure();
        if (widget.focus.hasFocus) _focus(true);
      }).toJS,
    )..observe(area);
  }

  /// A tap on the card, its buttons or a menu can hand the browser's focus
  /// to the view Flutter draws in, which closes the keyboard. Take it back,
  /// as Flutter's own fields do. When the app lets go of the field itself
  /// ([_focus]) no element gains the focus, and another field that gains it
  /// keeps it.
  void _blurred(web.FocusEvent e) {
    if (!widget.focus.hasFocus) return;
    final area = _area!;
    final to = e.relatedTarget;
    if (to != null && (to as web.Node).contains(area)) {
      area.focus(web.FocusOptions(preventScroll: true));
    } else {
      widget.focus.unfocus();
    }
  }

  void _focus(bool focused) {
    final area = _area;
    if (area == null || !area.isConnected) return;
    if (focused && web.document.activeElement != area) {
      area.focus(web.FocusOptions(preventScroll: true));
    } else if (!focused && web.document.activeElement == area) {
      area.blur();
    }
  }

  // A Flutter menu or dialog above a platform view doesn't intercept DOM
  // touches. Keep a press on that overlay from moving the cursor.
  void _cover() {
    _area?.style.pointerEvents = _current && openMenus.value == 0
        ? 'auto'
        : 'none';
  }

  void _selection() {
    if (web.document.activeElement == _area) _read();
  }

  /// Browser offsets and Dart string offsets both count UTF-16 code units.
  /// Preserve the moving end when the user selects back toward the start.
  void _read() {
    final area = _area!;
    final start = area.selectionStart;
    final end = area.selectionEnd;
    final back = area.selectionDirection == 'backward';
    final text = area.value;
    final changed = widget.text.text != text;
    // An input method can finish after a rewind has locked the draft.
    if (widget.locked && changed) {
      _write();
      return;
    }
    _reading = true;
    try {
      widget.text.value = TextEditingValue(
        text: text,
        selection: TextSelection(
          baseOffset: back ? end : start,
          extentOffset: back ? start : end,
        ),
      );
    } finally {
      _reading = false;
    }
    if (changed) _measure();
  }

  /// Only outside edits (Paste, a completion, recall, clearing on send)
  /// go back to the browser. Echoing an input can end composition, clear
  /// undo or move the selection under a finger.
  void _write() {
    final area = _area;
    if (_reading || area == null) return;
    final value = widget.text.value;
    final changed = area.value != value.text;
    if (changed) {
      _composing = false;
      area.value = value.text;
    }
    final range = value.selection.isValid
        ? value.selection
        : TextSelection.collapsed(offset: value.text.length);
    final back = range.baseOffset > range.extentOffset;
    if (range.start != area.selectionStart ||
        range.end != area.selectionEnd ||
        back != (area.selectionDirection == 'backward')) {
      area.setSelectionRange(
        range.start,
        range.end,
        back ? 'backward' : 'forward',
      );
    }
    if (changed) {
      _measure();
      if (range.start == value.text.length) {
        area.scrollTop = area.scrollHeight.toDouble();
      }
    }
  }

  /// Ask this same element where its lines wrap. Once it's scrolling,
  /// leave it alone unless the text might have shrunk to fit again.
  void _measure() {
    final area = _area!;
    if (!area.isConnected || area.clientWidth == 0) return;
    // scrollHeight is at least clientHeight. Only when several rows
    // fit could that hide a shrink. Measure at one row in that case.
    final shrink =
        area.clientHeight > (_line + _around).round() &&
        area.scrollHeight <= area.clientHeight;
    if (shrink) area.style.height = 'auto';
    final count = area.value.isEmpty
        ? 1
        : math.max(1, ((area.scrollHeight - _around) / _line).round());
    if (shrink) area.style.height = '100%';
    if (_rows != count) setState(() => _rows = count);
  }

  @override
  void didUpdateWidget(BrowserField oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.hint != widget.hint || oldWidget.locked != widget.locked) {
      _updateField();
    }
  }

  void _updateField() {
    _area
      ?..placeholder = widget.hint
      ..setAttribute('aria-label', widget.hint)
      ..readOnly = widget.locked;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _appearance();
  }

  void _appearance() {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final size = MediaQuery.textScalerOf(context).scale(PhoneBox.textSize);
    final line = PhoneBox.textHeight(context);
    final resized = line != _line;
    _line = line;
    _around = PhoneBox.lineHeight(context) - line;
    _current = ModalRoute.isCurrentOf(context) ?? true;
    final area = _area;
    if (area == null) return;
    area.style
      ..color = _css(t.text)
      ..setProperty('color-scheme', t.brightness.name)
      ..setProperty('--size', '${size}px')
      ..setProperty('--line', '${line}px')
      ..setProperty('--pad', '${_around / 2}px')
      ..setProperty('--hint', _css(t.hintOn(t.raised)))
      ..setProperty('--selection', _css(t.textSelection));
    _cover();
    if (resized) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _measure();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Focus(
      focusNode: widget.focus,
      onFocusChange: _focus,
      onKeyEvent: (_, _) => _composing || widget.locked
          ? KeyEventResult.skipRemainingHandlers
          : KeyEventResult.ignored,
      child: TextFieldTapRegion(
        onTapOutside: (e) {
          if (widget.focus.hasFocus) {
            Actions.maybeInvoke(
              context,
              EditableTextTapOutsideIntent(
                focusNode: widget.focus,
                pointerDownEvent: e,
              ),
            );
          }
        },
        onTapUpOutside: (e) {
          if (widget.focus.hasFocus) {
            Actions.maybeInvoke(
              context,
              EditableTextTapUpOutsideIntent(
                focusNode: widget.focus,
                pointerUpEvent: e,
              ),
            );
          }
        },
        child: SizedBox(
          height: _around + math.min(_rows, widget.lines) * _line,
          child: HtmlElementView.fromTagName(
            tagName: 'textarea',
            onElementCreated: attach,
          ),
        ),
      ),
    );
  }
}

/// CSS puts alpha last.
String _css(Color color) {
  final hex = color.toARGB32().toRadixString(16).padLeft(8, '0');
  return '#${hex.substring(2)}${hex.substring(0, 2)}';
}
