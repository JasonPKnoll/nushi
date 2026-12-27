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
Future<void> pasteInto(
  ChatState chat,
  BuildContext context,
  FocusNode focus,
) async {
  final controller = chat.draft.text;
  final before = controller.value;
  bool current() =>
      context.mounted &&
      !chat.rewinding.value &&
      (ModalRoute.isCurrentOf(context) ?? true) &&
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
        // The browser counts a line break as one character.
        final insert = text.replaceAll(RegExp(r'\r\n?'), '\n');
        controller.value = TextEditingValue(
          text: before.text.replaceRange(range.start, range.end, insert),
          selection: TextSelection.collapsed(
            offset: range.start + insert.length,
          ),
        );
        focus.requestFocus();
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
