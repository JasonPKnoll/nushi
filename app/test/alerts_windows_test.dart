import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/alerts/alerts_windows.dart';
import 'package:nushi/alerts/pairing_alerts.dart';
import 'package:nushi/alerts/toast_xml.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/native.dart';
import 'package:xml/xml.dart';

import 'fake_daemon.dart';

// Windows's toasts, against a runner faked on the channel: what the app
// asks the runner for, and the XML it writes. No toast is shown.

const _channel = MethodChannel('nushi/alerts');

/// The runner, faked: the calls it was sent, and its answer to "status".
class _Runner {
  final calls = <MethodCall>[];
  final shown = <String, String>{}; // tag to group, retained across launches
  String? status;
}

_Runner _fake(WidgetTester tester) {
  final runner = _Runner();
  tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(_channel, (
    c,
  ) async {
    runner.calls.add(c);
    switch (c.method) {
      case 'status':
        return runner.status;
      case 'delivered':
        return runner.shown.keys.toList();
      case 'post':
        final args = c.arguments as Map;
        runner.shown[args['tag'] as String] = args['group'] as String;
      case 'withdraw':
        (c.arguments as List).forEach(runner.shown.remove);
      case 'clear':
        runner.shown.removeWhere((_, group) => group == c.arguments);
    }
    return null;
  });
  addTearDown(
    () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      _channel,
      null,
    ),
  );
  return runner;
}

/// The runner sending [method] with [arguments] to the app, as a click.
Future<void> _send(WidgetTester tester, String method, Object? arguments) =>
    tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      _channel.name,
      _channel.codec.encodeMethodCall(MethodCall(method, arguments)),
      (_) {},
    );

/// The texts of toast [xml], in order.
List<String> _texts(String xml) => [
  for (final t in XmlDocument.parse(xml).findAllElements('text')) t.innerText,
];

void main() {
  group('the XML', () {
    test('is the title over the body’s first line and the rest, with the '
        'chat as its launch', () {
      final xml = toastXml(
        chat: 'CHATB7',
        title: 'Claude finished',
        body: 'Tidy the docs\nexit status 2\nafter 3 tries',
        sound: true,
      );
      final toast = XmlDocument.parse(xml).rootElement;
      expect(toast.name.local, 'toast');
      expect(toast.getAttribute('launch'), 'CHATB7');
      expect(
        toast.findAllElements('binding').single.getAttribute('template'),
        'ToastGeneric',
      );
      expect(_texts(xml), [
        'Claude finished',
        'Tidy the docs',
        'exit status 2\nafter 3 tries',
      ]);
      expect(toast.findAllElements('audio'), isEmpty);
    });

    test('has no body texts for no body, and is silent without sound', () {
      final xml = toastXml(
        chat: 'c',
        title: 'Assistant needs you',
        body: '',
        sound: false,
      );
      expect(_texts(xml), ['Assistant needs you']);
      final audio = XmlDocument.parse(xml).findAllElements('audio').single;
      expect(audio.getAttribute('silent'), 'true');
    });

    test('shows an agent’s markup as written, adding nothing to the toast', () {
      const title = 'Codex finished';
      const body = '<image src="https://example.test/a.png"/> & "quotes"';
      const chat = 'x" activationType="protocol';
      final xml = toastXml(chat: chat, title: title, body: body, sound: true);
      final toast = XmlDocument.parse(xml).rootElement;
      expect(toast.findAllElements('image'), isEmpty);
      expect(toast.getAttribute('activationType'), isNull);
      expect(toast.getAttribute('launch'), chat);
      expect(_texts(xml), [title, body]);
    });

    test('leaves out what XML can’t hold, so Windows takes the toast', () {
      final xml = toastXml(
        chat: 'c',
        title: "Pi's turn failed",
        body: 'Fix the build\n\x1b[31mexit\x00 2\x1b[0m ${'\ud83d'}!',
        sound: true,
      );
      expect(_texts(xml), [
        "Pi's turn failed",
        'Fix the build',
        '[31mexit 2[0m \ufffd!',
      ]);
    });

    test('cuts a long body, never between a pair’s halves', () {
      final long = 'a' * 598 + '😀' * 3;
      final texts = _texts(
        toastXml(chat: 'c', title: 'T', body: long, sound: true),
      );
      expect(texts[1], '${'a' * 598}…');
      expect(texts[1].length, 599);
    });
  });

  test('a key is its name up to 64 characters, else cut and hashed, the '
      'same each time', () {
    expect(toastKey('CHATB7/permission'), 'CHATB7/permission');
    final long = 'paired:${'d' * 80}';
    expect(toastKey(long), hasLength(64));
    expect(toastKey(long), startsWith(long.substring(0, 55)));
    expect(toastKey(long), toastKey(long));
    expect(toastKey('${long}e'), isNot(toastKey(long)));
  });

  testWidgets('a post names its toast by its id and chat', (tester) async {
    final runner = _fake(tester);
    await const WindowsAlertCenter().post(
      id: 'CHATB7/ended',
      chat: 'CHATB7',
      title: 'Claude finished',
      body: 'Tidy the docs',
      sound: false,
    );
    final call = runner.calls.single;
    expect(call.method, 'post');
    final args = (call.arguments as Map).cast<String, Object?>();
    expect(args['tag'], 'CHATB7/ended');
    expect(args['group'], 'CHATB7');
    expect(_texts(args['xml']! as String), [
      'Claude finished',
      'Tidy the docs',
    ]);
  });

  testWidgets('withdraw sends the ids’ tags, and nothing for none; clear, '
      'the chat’s group', (tester) async {
    final runner = _fake(tester);
    const center = WindowsAlertCenter();
    await center.withdraw([]);
    await center.withdraw(['c/permission', 'c/question']);
    await center.clear('c');
    expect([for (final c in runner.calls) c.method], ['withdraw', 'clear']);
    expect(runner.calls.first.arguments, ['c/permission', 'c/question']);
    expect(runner.calls.last.arguments, 'c');
  });

  testWidgets('allowed is what the runner says Windows lets it do', (
    tester,
  ) async {
    final runner = _fake(tester);
    const center = WindowsAlertCenter();
    expect(await center.allowed(), isNull);
    runner.status = 'denied';
    expect(await center.allowed(), NotifyPermission.denied);
    runner.status = 'allowed';
    expect(await center.allowed(), NotifyPermission.allowed);
  });

  test('its settings open in Windows’s Settings, through Explorer', () async {
    final started = <(String, List<String>)>[];
    await WindowsAlertCenter(
      start: (program, args) async => started.add((program, args)),
    ).openSettings();
    expect(started.single.$1, endsWith(r'\explorer.exe'));
    expect(started.single.$2, ['ms-settings:notifications']);
  });

  testWidgets('a click opens its chat once the app listens, and nothing '
      'once it stops', (tester) async {
    final runner = _fake(tester);
    const center = WindowsAlertCenter();
    final opened = <String>[];
    center.onOpen(opened.add);
    await tester.pump();
    await _send(tester, 'open', 'CHATB7');
    await _send(tester, 'open', 42); // not a chat
    center.onOpen(null);
    await tester.pump();
    await _send(tester, 'open', 'CHATB8');
    expect(opened, ['CHATB7']);
    expect(
      [
        for (final c in runner.calls)
          if (c.method == 'listen') c.arguments,
      ],
      [true, false],
    );
  });

  testWidgets("a chat's prompt is a toast in its chat's group, and its "
      'click opens the chat', (tester) async {
    final runner = _fake(tester);
    native.alerts = const WindowsAlertCenter();
    final d = await FakeDaemon([
      chat('a', 'claude', 'Fix the login'),
      chat('b', 'codex', 'Tidy the docs', age: 1),
    ]).connect(tester);
    final alerts = ChatAlerts(d);
    addTearDown(() {
      alerts.dispose();
      d.dispose();
    });
    d.onEvent!(
      EventsResponse(
        chatId: 'b',
        item: ItemEvent(
          item: Item(
            id: 'q1',
            kind: ItemKind.ITEM_KIND_QUESTION,
            status: 'pending',
          ),
        ),
      ),
    );
    await tester.pump();
    final post = runner.calls.singleWhere((c) => c.method == 'post');
    final args = (post.arguments as Map).cast<String, Object?>();
    expect((args['tag'], args['group']), ('b/question', 'b'));
    final xml = args['xml']! as String;
    expect(_texts(xml), ['Codex has a question', 'Tidy the docs']);
    expect(XmlDocument.parse(xml).rootElement.getAttribute('launch'), 'b');

    await _send(tester, 'open', 'b');
    expect(d.selectedId, 'b');
  });

  testWidgets('after restart, a deleted chat and an answered prompt go, '
      'a waiting prompt stays and opening a chat clears its toast', (
    tester,
  ) async {
    final runner = _fake(tester);
    native.alerts = const WindowsAlertCenter();
    final fake = FakeDaemon([
      chat('a', 'claude', 'Fix the login'),
      chat('b', 'codex', 'Tidy the docs', age: 1),
      chat('c', 'claude', 'Fix the tests', status: ChatStatus(waiting: true)),
    ]);
    final d = await fake.connect(tester);
    final first = ChatAlerts(d);
    fake.emit(
      EventsResponse(
        chatId: 'b',
        status: ChatStatus(ended: TurnEnd.TURN_END_FAILED),
      ),
    );
    await tester.pump(const Duration(seconds: 3));
    expect(runner.shown, {'b/ended': 'b'});
    first.dispose();
    runner.shown.addAll({
      'b/permission': 'b',
      'c/question': 'c',
      'gone/ended': 'gone',
      'paired:phone': remoteAlertTarget,
    });

    final second = ChatAlerts(d);
    addTearDown(() {
      second.dispose();
      d.dispose();
    });
    await tester.pump();
    expect(runner.shown, {
      'b/ended': 'b',
      'c/question': 'c',
      'paired:phone': remoteAlertTarget,
    });
    await _send(tester, 'open', 'b');
    fake.emit(EventsResponse(chatId: 'c', status: ChatStatus()));
    await tester.pump();
    expect(runner.shown, {'paired:phone': remoteAlertTarget});
  });
}
