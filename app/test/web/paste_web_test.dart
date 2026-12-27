@TestOn('browser')
library;

import 'dart:js_interop';
import 'dart:js_interop_unsafe';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/phone/paste_web.dart';
import 'package:web/web.dart' as web;

web.ClipboardItem _item(Map<String, String> data) {
  final blobs = JSObject();
  for (final entry in data.entries) {
    blobs[entry.key] = web.Blob(
      [entry.value.toJS].toJS,
      web.BlobPropertyBag(type: entry.key),
    );
  }
  return web.ClipboardItem(blobs);
}

void main() {
  test('a copied link pastes once, a separate screenshot as a file', () async {
    final items = [
      _item({'text/plain': 'https://fern.example', 'image/png': 'preview'}),
      _item({'image/png': 'picture'}),
    ].toJS;
    final clipboard = JSObject()
      ..['read'] = (() => Future.value(items).toJS).toJS;
    await readPaste((words, files) async {
      expect(words, 'https://fern.example');
      final image = files.single;
      expect(image.name, endsWith('.png'));
      expect(image.mimeType, 'image/png');
      expect(await image.readAsBytes(), 'picture'.codeUnits);
    }, clipboard: clipboard as web.Clipboard);
  });

  test('a browser with only readText can still paste text', () async {
    final clipboard = JSObject()
      ..['readText'] = (() => Future.value('basil'.toJS).toJS).toJS;
    await readPaste((words, files) async {
      expect(words, 'basil');
      expect(files, isEmpty);
    }, clipboard: clipboard as web.Clipboard);
  });
}
