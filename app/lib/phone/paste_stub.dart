import 'package:file_selector/file_selector.dart';
import 'package:flutter/services.dart';

/// Nothing outside a browser: tests add to `pastedFiles` themselves.
void watchPastes(void Function(List<XFile> files) f) {}

/// Widget tests supply the clipboard through the platform channel.
Future<void> readPaste(Future<void> Function(String, List<XFile>) paste) async {
  final data = await Clipboard.getData(Clipboard.kTextPlain);
  await paste(data?.text ?? '', const []);
}
