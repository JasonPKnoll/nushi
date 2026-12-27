import 'dart:js_interop';
import 'dart:js_interop_unsafe';

import 'package:file_selector/file_selector.dart';
import 'package:web/web.dart' as web;

/// Calls [f] with the files a paste into the page carries (a copied photo,
/// a file from Files), each as the file picker gives one; its text pastes
/// as usual. Heard as the event goes down, before Flutter's text field.
void watchPastes(void Function(List<XFile> files) f) =>
    web.document.addEventListener(
      'paste',
      ((web.ClipboardEvent e) {
        final files = e.clipboardData?.files;
        if (files == null || files.length == 0) return;
        f([
          for (var i = 0; i < files.length; i++)
            if (files.item(i) case final file?)
              XFile(
                web.URL.createObjectURL(file),
                name: file.name,
                length: file.size,
                mimeType: file.type,
              ),
        ]);
      }).toJS,
      true.toJS,
    );

/// Read only on the user's tap. Prefer the plain text of a copied link
/// over a picture of it. The file URLs live until [paste] has read them.
Future<void> readPaste(
  Future<void> Function(String, List<XFile>) paste, {
  web.Clipboard? clipboard,
}) async {
  final source = clipboard ?? web.window.navigator.clipboard;
  if (!source.has('read')) {
    await paste((await source.readText().toDart).toDart, const []);
    return;
  }
  final items = (await source.read().toDart).toDart;
  final text = <String>[];
  final files = <XFile>[];
  try {
    for (final item in items) {
      final types = item.types.toDart.map((s) => s.toDart);
      if (types.contains('text/plain')) {
        final blob = await item.getType('text/plain').toDart;
        final words = (await blob.text().toDart).toDart;
        if (words.isNotEmpty) {
          text.add(words);
          continue;
        }
      }
      if (types.contains('image/png')) {
        final blob = await item.getType('image/png').toDart;
        files.add(
          XFile(
            web.URL.createObjectURL(blob),
            name: 'Pasted image ${files.length + 1}.png',
            length: blob.size,
            mimeType: blob.type,
          ),
        );
      }
    }
    await paste(text.join('\n'), files);
  } finally {
    for (final file in files) {
      web.URL.revokeObjectURL(file.path);
    }
  }
}
