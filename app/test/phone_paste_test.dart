import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/flutter_ui.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

Future<void> _open(WidgetTester tester) async {
  await tester.tap(find.byType(PlusButton));
  await tester.pumpAndSettle();
  expect(find.text('Paste').hitTestable(), findsOne);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('Paste reads only in the tap and replaces the selection', (
    tester,
  ) async {
    final (phone, fake) = await openFern(tester);
    await write(tester, 'Pick red flowers');
    final box = tester.widget<TextField>(boxField);
    box.controller!.selection = const TextSelection(
      baseOffset: 8,
      extentOffset: 5,
    );
    var reads = 0;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method != 'Clipboard.getData') return null;
        reads++;
        return {'text': 'blue'};
      },
    );
    await _open(tester);
    expect(reads, 0);
    await tester.tap(find.text('Paste'));
    expect(reads, 1, reason: 'before the next frame');
    await settled(tester);
    expect(reads, 1);
    expect(box.controller!.text, 'Pick blue flowers');
    expect(box.controller!.selection, const TextSelection.collapsed(offset: 9));
    expect(box.focusNode!.hasFocus, isTrue);
    expect(asked(fake).sent, isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('Paste also starts a draft with the keyboard down', (
    tester,
  ) async {
    final (phone, fake) = await openFern(tester);
    clipboardCopies(tester, pasted: 'Blue\r\nflowers');
    await _open(tester);
    await tester.tap(find.text('Paste'));
    await settled(tester);
    expect(fernState(phone).draft.text.text, 'Blue\nflowers');
    expect(asked(fake).sent, isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('a paste that waited for permission leaves newer edits alone', (
    tester,
  ) async {
    final (phone, _) = await openFern(tester);
    final answer = Completer<String>();
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async => call.method == 'Clipboard.getData'
          ? {'text': await answer.future}
          : null,
    );
    await _open(tester);
    await tester.tap(find.text('Paste'));
    await tester.pumpAndSettle();
    await write(tester, 'Keep this');
    answer.complete('Old');
    await settled(tester);
    expect(fernState(phone).draft.text.text, 'Keep this');
    await endPhone(tester, phone);
  });

  testWidgets('denied access leaves the draft and explains how to paste', (
    tester,
  ) async {
    final (phone, _) = await openFern(tester);
    await write(tester, 'Blue');
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.getData') {
          throw PlatformException(code: 'denied');
        }
        return null;
      },
    );
    await _open(tester);
    await tester.tap(find.text('Paste'));
    await settled(tester);
    expect(find.textContaining('Touch and hold'), findsOne);
    expect(fernState(phone).draft.text.text, 'Blue');
    await endPhone(tester, phone);
  });
}
