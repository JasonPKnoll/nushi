@TestOn('browser')
library;

import 'dart:js_interop';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/browser_field_web.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/keyboard_web.dart';
import 'package:nushi/theme/theme.dart';
import 'package:web/web.dart' as web;

// Serve the same face the relay ships, without building the web app.
const _styles = '''
import 'dart:convert';
import 'dart:io';
void hybridMain(dynamic channel) {
  final css = File('web/app.css').readAsStringSync();
  final font = File('../tools/webbuild/cut/IBMPlexSans.ttf').readAsBytesSync();
  channel.sink.add(css.replaceAll(
    'assets/fonts/IBMPlexSans.ttf',
    'data:font/ttf;base64,' + base64Encode(font),
  ));
}
''';

void main() {
  setUpAll(() async {
    final css = await spawnHybridCode(_styles).stream.first as String;
    final sheet = web.HTMLStyleElement()..textContent = css;
    web.document.head!.append(sheet);
    void removeSheet() => sheet.remove();
    addTearDown(removeSheet);
    final faces = await web.document.fonts
        .load('16px "${NushiTheme.uiFont}"', 'sprout')
        .toDart;
    expect(faces.toDart.single.status, 'loaded');
  });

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

  testWidgets('the browser edits the visible draft through layout changes', (
    tester,
  ) async {
    final text = TextEditingController(text: '🌱 **fern**');
    final focus = FocusNode();
    final host = web.HTMLDivElement()..id = 'app';
    host.style
      ..width = '180px'
      ..height = '44px';
    final area = web.HTMLTextAreaElement();
    host.append(area);
    web.document.body!.append(host);
    addTearDown(() {
      host.remove();
      text.dispose();
      focus.dispose();
    });

    Future<BrowserFieldState> draw({int lines = 3, bool locked = false}) async {
      final field = browserField(
        text,
        focus,
        hint: 'Message',
        locked: locked,
        lines: lines,
      );
      await tester.pumpWidget(
        MaterialApp(
          theme: const NushiTheme(Tokens.dark).toThemeData(),
          home: MediaQuery(
            data: const MediaQueryData(textScaler: TextScaler.linear(1.15)),
            child: Center(child: SizedBox(width: 180, child: field)),
          ),
        ),
      );
      return tester.state<BrowserFieldState>(find.byWidget(field));
    }

    final state = await draw();
    state.attach(area);
    final platform = find.byType(HtmlElementView);
    double height() => tester.getSize(platform).height;
    expect(height(), 44);
    expect(area.value, text.text);
    expect(area.spellcheck, isTrue);
    expect(area.placeholder, 'Message');
    final style = web.window.getComputedStyle(area);
    expect(style.fontFamily, contains(NushiTheme.uiFont));
    expect(style.fontSize, '16.1px');
    expect(style.paddingLeft, '6px');
    expect(style.backgroundColor, 'rgba(0, 0, 0, 0)');
    expect(
      web.window.getComputedStyle(area, '::selection').backgroundColor,
      isNot('rgba(0, 0, 0, 0)'),
    );

    area
      ..focus()
      ..setSelectionRange(5, 9, 'backward');
    web.document.dispatchEvent(web.Event('selectionchange'));
    // The browser delivered focus outside the widget test's fake clock.
    await tester.runAsync(() => Future<void>.delayed(Duration.zero));
    await tester.pump();
    expect(focus.hasFocus, isTrue);
    expect(text.selection, const TextSelection(baseOffset: 9, extentOffset: 5));
    expect(await draw(lines: 1), same(state));
    expect(area.selectionStart, 5);
    expect(area.selectionDirection, 'backward');
    expect(web.document.activeElement, area);

    // A tap beside the text gives the focus to what holds the field: it
    // comes back, and the keyboard stays. Another field keeps it.
    Future<void> focusOn(web.HTMLElement e) async {
      e.focus();
      await tester.runAsync(() => Future<void>.delayed(Duration.zero));
      await tester.pump();
    }

    host.tabIndex = -1;
    await focusOn(host);
    expect(web.document.activeElement, area);
    expect(focus.hasFocus, isTrue);
    expect(area.selectionStart, 5);
    final other = web.HTMLInputElement();
    host.append(other);
    await focusOn(other);
    expect(web.document.activeElement, other);
    expect(focus.hasFocus, isFalse);
    other.remove();
    await focusOn(area);
    expect(focus.hasFocus, isTrue);

    area
      ..dispatchEvent(web.Event('compositionstart'))
      ..setRangeText('芽', 5, 9, 'end')
      ..dispatchEvent(web.Event('input'));
    await draw();
    expect(text.text, '🌱 **芽**');
    expect(area.selectionStart, 6);
    area
      ..dispatchEvent(web.Event('compositionend'))
      ..value = 'one\ntwo\nthree\nfour'
      ..dispatchEvent(web.Event('input'));
    await tester.pump();
    expect(height(), closeTo(44 + 2 * 16.1 * 1.4, 0.01));
    expect(text.text, area.value);
    host.style.height = '${height()}px';
    area
      ..setSelectionRange(1, 4)
      ..scrollTop = 10;
    web.document.dispatchEvent(web.Event('selectionchange'));
    expect(area.scrollTop, 10);
    await draw(lines: 1, locked: true);
    expect(area.readOnly, isTrue);
    area
      ..value = 'late edit'
      ..dispatchEvent(web.Event('compositionend'));
    expect(text.text, 'one\ntwo\nthree\nfour');
    expect(area.value, text.text);
    expect(height(), 44);
    await draw();
    expect(area.readOnly, isFalse);
    openMenus.value++;
    expect(area.style.pointerEvents, 'none');
    openMenus.value--;
    expect(area.style.pointerEvents, 'auto');

    text.value = const TextEditingValue(
      text: '/grow fern',
      selection: TextSelection.collapsed(offset: 6),
    );
    await tester.pump();
    expect(area.value, text.text);
    expect(area.selectionStart, 6);
    expect(height(), 44);
    text.text =
        'a long [link](https://example.org/seeds/growing/fern) that wraps';
    await tester.pump();
    expect(height(), greaterThan(44));
    text.clear();
    expect(area.value, isEmpty);
    focus.unfocus();
    await tester.pump();
    expect(web.document.activeElement, isNot(area));
    await tester.pumpWidget(const SizedBox());
    area
      ..value = 'gone'
      ..dispatchEvent(web.Event('input'));
    expect(text.text, isEmpty);
  });
}
