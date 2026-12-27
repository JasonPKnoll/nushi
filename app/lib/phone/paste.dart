import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/paste_stub.dart'
    if (dart.library.js_interop) 'package:nushi/phone/paste_web.dart';

export 'paste_stub.dart'
    if (dart.library.js_interop) 'paste_web.dart'
    show watchPastes;

/// The phone's + menu. Start the read inside the tap, then make sure the
/// browser's permission prompt hasn't outlived the draft or the selection.
Future<void> pasteInto(ChatState chat, EditableTextState field) async {
  final context = field.context;
  final controller = field.widget.controller;
  final before = controller.value;
  bool current() =>
      context.mounted &&
      !chat.rewinding.value &&
      (ModalRoute.isCurrentOf(context) ?? true) &&
      controller == field.widget.controller &&
      controller.value == before;
  if (!current()) return;
  try {
    await readPaste((text, files) async {
      if (!current()) return;
      if (text.isEmpty && files.isEmpty) {
        showError(context, 'No text or picture to paste.');
        return;
      }
      if (text.isNotEmpty) {
        final range = before.selection.isValid
            ? before.selection
            : TextSelection.collapsed(offset: before.text.length);
        field
          ..hideToolbar()
          ..userUpdateTextEditingValue(
            TextEditingValue(
              text:
                  range.textBefore(before.text) +
                  text +
                  range.textAfter(before.text),
              selection: TextSelection.collapsed(
                offset: range.start + text.length,
              ),
            ),
            SelectionChangedCause.toolbar,
          )
          ..requestKeyboard();
      }
      if (files.isNotEmpty) await attached(context, attachFiles(chat, files));
    });
  } on Object {
    if (context.mounted && current()) {
      showError(
        context,
        'Couldn’t paste. Touch and hold the message box to use '
        'the browser’s Paste menu.',
      );
    }
  }
}
