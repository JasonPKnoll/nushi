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
import 'package:nushi/composer/browser_field_web.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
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
    tester.state<BrowserFieldState>(box).attach(area);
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
    field.text.clear();
    await tester.runAsync(phone.drafts.flush);
    await tester.runAsync(phone.close);
    await tester.pumpWidget(const SizedBox());
    await tester.runAsync(platform.clear);
  });
}
