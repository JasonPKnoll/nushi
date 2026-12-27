import 'package:nushi/text/fnv.dart';

/// What Windows's toasts are made of (ADR 0178): the XML of one, and the
/// tag and group names it goes by. Plain Dart, so any machine tests it.

/// The longest tag or group Windows takes for a toast.
const _keyLimit = 64;

/// [name] as a toast's tag or group: itself up to 64 characters, else its
/// first 55 then `#` and its FNV-1a in 8 hex digits, the same for each
/// run, so a toast left from before is still found by its id.
String toastKey(String name) {
  if (name.length <= _keyLimit) return name;
  final hash = fnv1a32Units(name.codeUnits).toRadixString(16).padLeft(8, '0');
  return '${_cut(name, _keyLimit - 9)}#$hash';
}

/// The most of a title, and of a body, a toast is given: Windows shows a
/// few lines of each, and refuses a toast past its size.
const _titleLimit = 200;
const _bodyLimit = 600;

/// The toast for a notification: [title] over [body]'s first line and the
/// rest (ToastGeneric shows three texts), silent unless [sound], and its
/// click's argument [chat]. Every text is XML's, escaped, so a chat's
/// title (the agent's words) or a failure shows as written and adds
/// nothing to the toast: no image to fetch, no button, no other launch.
String toastXml({
  required String chat,
  required String title,
  required String body,
  required bool sound,
}) {
  final lines = _capped(body, _bodyLimit).split('\n');
  final texts = [
    _capped(title, _titleLimit),
    lines.first,
    lines.skip(1).join('\n'),
  ].where((t) => t.trim().isNotEmpty);
  return [
    '<toast launch="${xmlEscaped(chat)}">',
    '<visual><binding template="ToastGeneric">',
    for (final t in texts) '<text>${xmlEscaped(t)}</text>',
    '</binding></visual>',
    if (!sound) '<audio silent="true"/>',
    '</toast>',
  ].join();
}

/// [text] as XML's text or an attribute's value: its markup characters
/// escaped, and the characters XML can't hold left out (a control
/// character, such as a terminal's escape in a failure) or replaced (half
/// a surrogate pair, by U+FFFD), so Windows never refuses a toast for them.
String xmlEscaped(String text) {
  final b = StringBuffer();
  for (final c in text.runes) {
    switch (c) {
      case 0x26:
        b.write('&amp;');
      case 0x3c:
        b.write('&lt;');
      case 0x3e:
        b.write('&gt;');
      case 0x22:
        b.write('&quot;');
      case 0x27:
        b.write('&apos;');
      case 0x9 || 0xa || 0xd:
        b.writeCharCode(c);
      case < 0x20 || 0x7f:
        break;
      case (>= 0xd800 && <= 0xdfff) || 0xfffe || 0xffff:
        b.writeCharCode(0xfffd);
      default:
        b.writeCharCode(c);
    }
  }
  return b.toString();
}

/// [text] at most [limit] code units long: cut with an ellipsis, never
/// between a surrogate pair's halves.
String _capped(String text, int limit) =>
    text.length <= limit ? text : '${_cut(text, limit - 1)}…';

/// [text]'s first [n] code units, one fewer where the nth is a pair's
/// first half.
String _cut(String text, int n) {
  final end = (text.codeUnitAt(n - 1) & 0xfc00) == 0xd800 ? n - 1 : n;
  return text.substring(0, end);
}
