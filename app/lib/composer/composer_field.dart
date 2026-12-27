import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/browser_field_stub.dart'
    if (dart.library.js_interop) 'package:nushi/composer/browser_field_web.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_guard.dart';
import 'package:nushi/composer/code_box_panels.dart';
import 'package:nushi/composer/composer_phone.dart';
import 'package:nushi/composer/fences.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/spelling/spell_field.dart';
import 'package:nushi/theme/theme.dart';

/// The phone edits plain text in the browser. Desktop adds code boxes
/// and a spelling menu whose keys come before the box's ([SpellField]).
class ComposerField extends StatelessWidget {
  const new(
    this.chat, {
    required this.text,
    required this.focus,
    required this.hint,
    required this.locked,
    required this.bleed,
    required this.pad,
    required this.lines,
    super.key,
  });

  final ChatState chat;
  final ComposerText text;
  final FocusNode focus;
  final String hint;

  /// Whether it's read-only for now ([ChatState.rewinding]).
  final bool locked;

  /// How far a code box's panel goes past the text's sides.
  final double bleed;

  /// The room over and under the text; a phone's is what its buttons take.
  final double pad;

  /// The most lines that fit above the phone keyboard. Resize the field
  /// in place so a change of height leaves composition alone.
  final int? lines;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final touch = TouchTargets.of(context);
    if (touch && lines != null) {
      final field = browserField(
        text,
        focus,
        hint: hint,
        locked: locked,
        lines: lines!,
      );
      if (field != null) return field;
    }
    // Apply the phone's scale once in widget tests and renders too.
    final size = touch
        ? MediaQuery.textScalerOf(context).scale(PhoneBox.textSize)
        : PhoneBox.textSize;
    final line = PhoneBox.textHeight(context);
    final around = PhoneBox.lineHeight(context) - line;
    return SpellField(
      text,
      focus: focus,
      chat: chat,
      locked: chat.rewinding,
      builder: (context, focus, menu) => CodePanels(
        text: text,
        focus: focus,
        bleed: bleed,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: switch (lines) {
              final n? => n * line + around,
              null => double.infinity,
            },
          ),
          child: _field(
            touch,
            TextField(
              controller: text,
              focusNode: focus,
              readOnly: locked,
              inputFormatters: [
                KeepFences(text),
                FenceKeeper(isCommand: text.isCommand),
                CloserTypedThrough(on: (t) => text.boxes.isNotEmpty),
                LineAfterBox(text),
              ],
              onTap: menu.tapped,
              contextMenuBuilder: menu.toolbar,
              autofocus: !touch, // no keyboard popping up
              minLines: 1,
              maxLines: 10,
              style: theme.ui(t.text, size: size),
              textAlignVertical: TextAlignVertical.center,
              decoration: InputDecoration(
                hintText: hint,
                hintStyle: theme.ui(t.hintOn(t.raised), size: size),
                // The box is one row: a hint never makes it two, even hidden
                // under what's typed (a long one ends in "…").
                hintMaxLines: 1,
                border: InputBorder.none,
                contentPadding: EdgeInsets.symmetric(
                  horizontal: 6,
                  vertical: touch ? around / 2 : pad,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _field(bool touch, TextField field) =>
      touch ? MediaQuery.withNoTextScaling(child: field) : field;
}
