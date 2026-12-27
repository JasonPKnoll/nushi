// The phone's web app as it runs, in a real browser: paired (its record in
// IndexedDB), its chats listed, one opened. The widget tests run the
// phone on the VM, where kIsWeb is false and dart:io works, so they take
// the desktop side of every guard; this one takes the phone's, where a
// file read or an unset native edge throws.
// Run with: flutter test --platform chrome test/web
@TestOn('browser')
library;

import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/services.dart' show LogicalKeyboardKey;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/browser_field_web.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/phone/platform.dart';
import 'package:nushi/transcript/findings_card.dart';
import 'package:web/web.dart' as web;

import '../fake_daemon.dart';

/// A review's findings as an agent writes them: one inside the chat's
/// folder, written absolute, which the phone must place without looking
/// the folder up on disk.
final String _review = [
  'Two things to fix:',
  '```json',
  jsonEncode([
    {
      'file': '/Users/me/nushi/calc/calc.go',
      'line': 6,
      'summary': 'Average skips the first element.',
    },
    {'file': '/etc/hosts', 'line': 1, 'summary': 'Outside the folder.'},
  ]),
  '```',
].join('\n');

void main() {
  testWidgets('paired, it lists the chats, opens one and places a '
      'finding’s path without reading a file', (tester) async {
    tester.view
      ..devicePixelRatio = 2
      ..physicalSize = const Size(390, 844) * 2;
    addTearDown(tester.view.reset);
    addTearDown(() => phoneHost = macConventions);
    final c = chat('c', 'claude', 'Review the calculator');
    final fake = FakeDaemon([c, chat('d', 'codex', 'Fix the cart', age: 5)])
      ..chatItems['c'] = [
        userSays('u', 'Review calc.go.'),
        agentSays('a', _review),
      ];
    final platform = PhonePlatform();
    await tester.runAsync(
      () => platform.save({
        'key': Uint8List(32)..[0] = 7,
        'name': 'iPhone',
        'relay': 'wss://relay.example.com',
        'daemon': 'ArJKFXeGeF5z4WCydMz-dOXinj4sE99eMxmb-oJ3qLE',
        'daemonKey': Uint8List(32)..[0] = 9,
      }),
    );
    late final Phone phone;
    phone = Phone(
      platform,
      connectTo: (_) =>
          Daemon(transport: fake, remote: true, drafts: phone.drafts),
    );
    await tester.pumpWidget(PhoneApp(phone));
    // The start connects on the real clock, so the list it brings is
    // waited for there too: the start ends once it has asked whether push
    // is on, which is at once where the browser has no Notification or
    // PushManager (Flutter 3.50's test Chrome runs with
    // --disable-notifications), before the events' first message and the
    // list it asks for.
    await tester.runAsync(() async {
      await phone.start();
      final d = phone.daemon!;
      final listed = Completer<void>();
      void check() {
        if (d.chatsListed && !listed.isCompleted) listed.complete();
      }

      d.addListener(check);
      check();
      await listed.future;
      d.removeListener(check);
    });
    for (var i = 0; i < 8; i++) {
      await tester.pump();
    }
    expect(tester.takeException(), isNull);
    expect(phone.paired, isNotNull);
    expect(find.text('Review the calculator'), findsOneWidget);
    expect(find.text('Fix the cart'), findsOneWidget);

    await tester.tap(find.text('Review the calculator'));
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(tester.takeException(), isNull);
    expect(find.byType(FindingsCard), findsOneWidget);
    // Both open: the one in the folder in Changes, the other as a link's.
    expect(find.byTooltip('/Users/me/nushi/calc/calc.go:6'), findsOneWidget);
    expect(find.byTooltip('/etc/hosts:1'), findsOneWidget);
    expect(fake.calls.whereType<WatchChatFileRequest>(), isEmpty);

    final box = find.byType(BrowserField);
    final field = tester.widget<BrowserField>(box);
    final area = web.HTMLTextAreaElement();
    web.document.body!.append(area);
    void removeArea() => area.remove();
    addTearDown(removeArea);
    final editor = tester.state<BrowserFieldState>(box)..attach(area);
    field.focus.requestFocus();
    await tester.pump();
    expect(field.focus.hasFocus, isTrue);
    area
      ..value = '/co'
      ..dispatchEvent(web.Event('input'))
      ..dispatchEvent(web.Event('compositionstart'));
    // Committing a candidate mustn't accept a suggestion.
    expect(await tester.sendKeyEvent(LogicalKeyboardKey.enter), isFalse);
    expect(field.text.text, '/co');
    area.dispatchEvent(web.Event('compositionend'));
    expect(await tester.sendKeyEvent(LogicalKeyboardKey.enter), isTrue);
    expect(area.value, '/copy ');
    // With the choices closed, Return reaches the browser.
    expect(await tester.sendKeyEvent(LogicalKeyboardKey.enter), isFalse);
    expect(field.text.text, '/copy ');
    expect(fake.calls.whereType<SendPromptRequest>(), isEmpty);

    // A selection spanning two lines stays in the same browser field
    // when the keyboard and attachment cards move the box.
    area
      ..value = 'Water the fern\nthen check the soil\nin the morning.'
      ..dispatchEvent(web.Event('input'))
      ..setSelectionRange(10, 25, 'backward');
    web.document.dispatchEvent(web.Event('selectionchange'));
    final draft = phone.daemon!.chats['c']!.draft;
    draft.files.value = const [
      AttachedFile(name: 'fern.png', size: 2100),
      AttachedFile(name: 'soil.png', size: 3400),
    ];
    for (final inset in [336.0, 0.0]) {
      platform.keyboard.value = inset;
      await tester.pump();
      await tester.pump(Motion.standard);
      expect(tester.state(box), same(editor));
      expect(web.document.activeElement, area);
      expect((area.selectionStart, area.selectionEnd), (10, 25));
      expect(area.selectionDirection, 'backward');
      expect(
        draft.text.selection,
        const TextSelection(baseOffset: 25, extentOffset: 10),
      );
    }
    draft.files.value = const [];
    field.text.clear();
    await tester.runAsync(phone.drafts.flush);
    await tester.runAsync(phone.close);
    await tester.pumpWidget(const SizedBox());
    await tester.runAsync(platform.clear);
  });
}
