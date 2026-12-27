@TestOn('browser')
library;

import 'dart:js_interop';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/phone/keyboard_web.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

// Serve the same face the relay ships, without building the web app.
const _face = '''
import 'dart:convert';
import 'dart:io';
void hybridMain(dynamic channel) {
  final css = File('web/app.css').readAsStringSync();
  final start = css.indexOf('@font-face');
  final face = css.substring(start, css.indexOf('}', start) + 1);
  final font = File('../tools/webbuild/cut/IBMPlexSans.ttf').readAsBytesSync();
  channel.sink.add(face.replaceAll(
    'assets/fonts/IBMPlexSans.ttf',
    'data:font/ttf;base64,' + base64Encode(font),
  ));
}
''';

void main() {
  test('focus restores spelling for prose but leaves pairing out', () {
    final host = web.HTMLDivElement()..spellcheck = false;
    watchSpelling(host);
    final field = web.HTMLTextAreaElement()..spellcheck = false;
    host.append(field);
    for (final value in ['on', 'off']) {
      field
        ..setAttribute('autocorrect', value)
        ..dispatchEvent(web.FocusEvent('focus'));
      expect(field.spellcheck, value == 'on');
    }
    final input = web.HTMLInputElement()
      ..spellcheck = false
      ..setAttribute('autocorrect', 'on');
    host.append(input);
    input.dispatchEvent(web.FocusEvent('focus'));
    expect(input.spellcheck, isFalse);
    expect(host.spellcheck, isFalse);
  });

  test('the browser can load the message font as shipped', () async {
    final css = await spawnHybridCode(_face).stream.first as String;
    final sheet = web.HTMLStyleElement()..textContent = css;
    web.document.head!.append(sheet);
    try {
      final faces = await web.document.fonts
          .load('16px "${NushiTheme.uiFont}"', 'sprout')
          .toDart;
      expect(faces.toDart.single.status, 'loaded');
    } finally {
      sheet.remove();
    }
  });
}
