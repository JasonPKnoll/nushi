import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/alerts/alerts_macos.dart';
import 'package:nushi/alerts/alerts_settings.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

/// The Swift side, faked: what it was asked, and its answer to "status".
class _Swift {
  final calls = <MethodCall>[];
  final delivered = <String>[];
  String status = 'notDetermined';

  List<Object?> posted() => [
    for (final c in calls)
      if (c.method == 'post') (c.arguments as Map)['title'],
  ];

  List<Object?> badges() => [
    for (final c in calls)
      if (c.method == 'badge') c.arguments,
  ];
}

_Swift _fake() {
  final swift = _Swift();
  TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
      .setMockMethodCallHandler(alertsChannel, (c) async {
        swift.calls.add(c);
        if (c.method == 'delivered') return swift.delivered;
        return c.method == 'status' ? swift.status : null;
      });
  addTearDown(
    () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(alertsChannel, null),
  );
  return swift;
}

EventsResponse _status(
  String id, {
  bool running = false,
  bool waiting = false,
}) => EventsResponse(
  chatId: id,
  status: ChatStatus(
    busy: running,
    waiting: waiting,
    started: running ? Int64(1000) : Int64.ZERO,
  ),
);

/// The status a turn's end publishes, as the daemon judged it (API 107).
EventsResponse _ended(String id, TurnEnd end, [String failure = '']) =>
    EventsResponse(
      chatId: id,
      status: ChatStatus(ended: end, failure: failure),
    );

EventsResponse _item(String id, ItemKind kind, String status, [String? item]) =>
    EventsResponse(
      chatId: id,
      item: ItemEvent(
        item: Item(id: item ?? '$id-$status', kind: kind, status: status),
      ),
    );

/// The alerts on a daemon with chats a (Claude's) and b (Codex's).
Future<(FakeDaemon, Daemon, ChatAlerts)> _connect(WidgetTester tester) async {
  final fake = FakeDaemon([
    chat('a', 'claude', 'Fix the login'),
    chat('b', 'codex', 'Tidy the docs', age: 1),
  ]);
  final d = await fake.connect(tester);
  return (fake, d, ChatAlerts(d));
}

void main() {
  testWidgets('a permission prompt and a question are posted once, in the '
      "phone's words, the chat's title under them", (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    fake
      ..emit(_status('a', running: true))
      ..emit(_item('a', ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p1'))
      ..emit(_item('a', ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p1'))
      ..emit(_item('b', ItemKind.ITEM_KIND_QUESTION, 'pending', 'q1'));
    await tester.pump();
    expect(swift.posted(), ['Claude needs you', 'Codex has a question']);
    final post = swift.calls.firstWhere((c) => c.method == 'post');
    expect(post.arguments, {
      'id': 'a/permission',
      'chat': 'a',
      'title': 'Claude needs you',
      'body': 'Fix the login',
      'sound': false,
    });
    alerts.dispose();
    d.dispose();
  });

  testWidgets("a turn's end is posted 2 s later as the daemon judged it: "
      'done or failed, with what ended it; not when the agent goes on, nor '
      'for a stopped one', (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    fake
      ..emit(_status('a', running: true))
      ..emit(_ended('a', TurnEnd.TURN_END_DONE))
      ..emit(_status('a'));
    await tester.pump(const Duration(seconds: 1));
    expect(swift.posted(), isEmpty);
    await tester.pump(const Duration(seconds: 1));
    expect(swift.posted(), ['Claude finished']);

    // Went straight on: nothing.
    fake
      ..emit(_status('a', running: true))
      ..emit(_ended('a', TurnEnd.TURN_END_DONE))
      ..emit(_status('a', running: true));
    await tester.pump(const Duration(seconds: 3));
    // Stopped, though the agent's answer came first: nothing. A status
    // that merely has no turn running isn't an end.
    fake
      ..emit(_item('a', ItemKind.ITEM_KIND_AGENT_MESSAGE, 'done'))
      ..emit(_ended('a', TurnEnd.TURN_END_STOPPED))
      ..emit(_status('a'));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ['Claude finished']);

    // Its agent quit mid-turn: failed, saying so; an error notice in a
    // turn the daemon judged done is no failure.
    fake
      ..emit(_status('b', running: true))
      ..emit(_ended('b', TurnEnd.TURN_END_FAILED, 'The agent quit mid-turn.'))
      ..emit(_status('a', running: true))
      ..emit(_item('a', ItemKind.ITEM_KIND_NOTICE, 'error'))
      ..emit(_ended('a', TurnEnd.TURN_END_DONE));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), [
      'Claude finished',
      "Codex's turn failed",
      'Claude finished',
    ]);
    final failed = swift.calls.firstWhere(
      (c) => c.method == 'post' && (c.arguments as Map)['id'] == 'b/ended',
    );
    expect(
      (failed.arguments as Map)['body'],
      'Tidy the docs\nThe agent quit mid-turn.',
    );
    alerts.dispose();
    d.dispose();
  });

  testWidgets("a quiet scheduled run's end is posted to nobody; the next "
      'turn that ends as usual is', (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    fake
      ..emit(_status('a', running: true))
      ..emit(
        EventsResponse(
          chatId: 'a',
          status: ChatStatus(ended: TurnEnd.TURN_END_DONE, quiet: true),
        ),
      )
      ..emit(_status('a'));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), isEmpty);
    fake
      ..emit(_status('a', running: true))
      ..emit(_ended('a', TurnEnd.TURN_END_DONE))
      ..emit(_status('a'));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ['Claude finished']);
    alerts.dispose();
    d.dispose();
  });

  testWidgets("the assistant's chat is notified as Assistant, and a quiet "
      "run of it isn't; a click opens its place", (tester) async {
    final swift = _fake();
    final fake = withAssistant(
      FakeDaemon([chat('a', 'claude', 'Fix the login')]),
    );
    // Titled by the first prompt it was ever sent, months ago.
    fake.chats.firstWhere((c) => c.id == assistantChatId).title =
        'What needs watering this week?';
    final d = await fake.connect(tester);
    final alerts = ChatAlerts(d);
    fake
      ..emit(_status(assistantChatId, running: true))
      ..emit(
        EventsResponse(
          chatId: assistantChatId,
          status: ChatStatus(ended: TurnEnd.TURN_END_DONE, quiet: true),
        ),
      )
      ..emit(_status(assistantChatId));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), isEmpty);
    fake
      ..emit(_status(assistantChatId, running: true))
      ..emit(_ended(assistantChatId, TurnEnd.TURN_END_DONE))
      ..emit(_status(assistantChatId));
    await tester.pump(const Duration(seconds: 3));
    fake.emit(
      _item(assistantChatId, ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p1'),
    );
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ['Assistant finished', 'Assistant needs you']);
    // Not that old prompt under each: the chat has no title of its own.
    for (final c in swift.calls.where((c) => c.method == 'post')) {
      expect((c.arguments as Map)['body'], '');
    }
    await TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .handlePlatformMessage(
          alertsChannel.name,
          alertsChannel.codec.encodeMethodCall(
            const MethodCall('open', assistantChatId),
          ),
          (_) {},
        );
    expect(d.place, isA<AssistantPlace>());
    alerts.dispose();
    d.dispose();
  });

  testWidgets("in front on the assistant's Schedules its chat is posted, "
      "on Today it isn't, and Today clears it", (tester) async {
    final swift = _fake();
    final fake = withAssistant(
      FakeDaemon([chat('a', 'claude', 'Fix the login')]),
    );
    final d = await fake.connect(tester);
    final alerts = ChatAlerts(d);
    d.go(const AssistantPlace(AssistantPage.schedules));
    fake.emit(
      _item(assistantChatId, ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p1'),
    );
    await tester.pump();
    expect(swift.posted(), ['Assistant needs you']);
    d.go(const AssistantPlace(AssistantPage.today));
    expect(swift.calls.last.method, 'clear');
    expect(swift.calls.last.arguments, assistantChatId);
    fake.emit(
      _item(assistantChatId, ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p2'),
    );
    await tester.pump();
    expect(swift.posted(), ['Assistant needs you']);
    alerts.dispose();
    d.dispose();
  });

  testWidgets("a workflow's end is posted once, from the event the daemon "
      "marks: in its words, in the slot of a turn's end, by the turn "
      "settings; its item again isn't", (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    EventsResponse call(String state, {bool ended = false}) => EventsResponse(
      chatId: 'a',
      item: ItemEvent(
        workflowEnded: ended,
        item: Item(
          id: 'w',
          kind: ItemKind.ITEM_KIND_TOOL_CALL,
          tool: 'Workflow',
          workflow: Workflow(name: 'audit-docs', state: state),
        ),
      ),
    );
    fake
      ..emit(call('running'))
      ..emit(call('done', ended: true))
      ..emit(call('done'));
    await tester.pump();
    expect(swift.posted(), ["Claude's workflow finished"]);
    final post = swift.calls.lastWhere((c) => c.method == 'post');
    expect((post.arguments as Map)['id'], 'a/ended');
    expect(
      (post.arguments as Map)['body'],
      'Fix the login\nWorkflow: audit-docs',
    );
    // Stopped or failed goes by "A turn fails"; finished by "A turn ends".
    alertFailed.value = false;
    fake.emit(call('stopped', ended: true));
    await tester.pump();
    alertFailed.value = true;
    alertFinished.value = false;
    fake
      ..emit(call('done', ended: true))
      ..emit(call('failed', ended: true));
    await tester.pump();
    expect(swift.posted(), [
      "Claude's workflow finished",
      "Claude's workflow failed",
    ]);
    alerts.dispose();
    d.dispose();
  });

  testWidgets('in front, only the chat on screen is left out; in the '
      'background every chat is posted, and showing a chat clears its', (
    tester,
  ) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    d.select('a');
    fake
      ..emit(_item('a', ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p1'))
      ..emit(_item('b', ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p2'));
    await tester.pump();
    expect(swift.posted(), ['Codex needs you']);

    alerts.focused = false;
    fake.emit(_item('a', ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p3'));
    await tester.pump();
    expect(swift.posted(), ['Codex needs you', 'Claude needs you']);

    // Back in front on chat a: its notification goes.
    alerts.focused = true;
    expect(swift.calls.last.method, 'clear');
    expect(swift.calls.last.arguments, 'a');
    d.select('b');
    expect(swift.calls.last.arguments, 'b');
    alerts.dispose();
    d.dispose();
  });

  testWidgets("a gone chat's notifications are cleared: deleted, or "
      'deleted while the app was away', (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    List<Object?> cleared() => [
      for (final c in swift.calls)
        if (c.method == 'clear') c.arguments,
    ];
    for (final id in ['a', 'b']) {
      fake
        ..emit(_status(id, running: true))
        ..emit(_ended(id, TurnEnd.TURN_END_DONE))
        ..emit(_status(id));
    }
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ['Claude finished', 'Codex finished']);

    fake
      ..chats.removeWhere((c) => c.id == 'a')
      ..emit(EventsResponse(chatId: 'a', removed: true));
    await tester.pump();
    expect(cleared(), ['a']);

    // b goes while the link is down: the list after it has no b.
    fake.down = true;
    await tester.pump();
    fake.chats.removeWhere((c) => c.id == 'b');
    fake.down = false;
    await tester.pump(const Duration(seconds: 2));
    await tester.pump();
    expect(d.chats, isEmpty);
    expect(cleared(), ['a', 'b']);
    alerts.dispose();
    d.dispose();
  });

  testWidgets('each kind can be off, and the sound on', (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    alertNeedsYou.value = false;
    alertFinished.value = false;
    alertSound.value = true;
    fake
      ..emit(_item('a', ItemKind.ITEM_KIND_PERMISSION, 'pending', 'p1'))
      ..emit(_status('b', running: true))
      ..emit(_ended('b', TurnEnd.TURN_END_DONE))
      ..emit(_status('a', running: true))
      ..emit(_ended('a', TurnEnd.TURN_END_FAILED, 'overloaded'));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ["Claude's turn failed"]);
    final post = swift.calls.lastWhere((c) => c.method == 'post');
    expect((post.arguments as Map)['sound'], true);
    alerts.dispose();
    d.dispose();
  });

  // A turn's end takes the place of the one before even when its kind is
  // off: a Try again that worked (on the phone, say) leaves no stale
  // failure.
  testWidgets('with "A turn ends" off, a turn that then ends well takes '
      'back the failure before it', (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    alertFinished.value = false;
    fake
      ..emit(_status('a', running: true))
      ..emit(_ended('a', TurnEnd.TURN_END_FAILED, 'overloaded'));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ["Claude's turn failed"]);
    fake
      ..emit(_status('a', running: true))
      ..emit(_ended('a', TurnEnd.TURN_END_DONE));
    await tester.pump(const Duration(seconds: 3));
    expect(swift.posted(), ["Claude's turn failed"]);
    final withdrawn = [
      for (final c in swift.calls)
        if (c.method == 'withdraw') c.arguments,
    ];
    expect(withdrawn, [
      ['a/ended'],
    ]);
    alerts.dispose();
    d.dispose();
  });

  testWidgets('the Dock badge counts the chats that need you, and goes '
      'when turned off', (tester) async {
    final swift = _fake();
    final (fake, d, alerts) = await _connect(tester);
    fake
      ..emit(_status('a', running: true, waiting: true))
      ..emit(_status('b', running: true, waiting: true));
    await tester.pump();
    fake.emit(_status('a', running: true));
    await tester.pump();
    expect(swift.badges(), ['', '1', '2', '1']); // none at first
    dockBadge.value = false;
    expect(swift.badges().last, '');
    alerts.dispose();
    d.dispose();
  });

  testWidgets("a notification's click opens its chat", (tester) async {
    _fake();
    final (_, d, alerts) = await _connect(tester);
    await TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .handlePlatformMessage(
          alertsChannel.name,
          alertsChannel.codec.encodeMethodCall(const MethodCall('open', 'b')),
          (_) {},
        );
    expect(d.selectedId, 'b');
    alerts.dispose();
    d.dispose();
  });

  // A click on a notification left from before launches Nushi, and its
  // "open" comes before the daemon has listed any chat.
  testWidgets("a click that launches Nushi opens its chat once it's listed", (
    tester,
  ) async {
    final swift = _fake()..delivered.addAll(['a/ended', 'b/ended']);
    final d = Daemon(
      transport: FakeDaemon([
        chat('a', 'claude', 'Fix the login'),
        chat('b', 'codex', 'Tidy the docs', age: 1),
      ]),
    );
    final alerts = ChatAlerts(d);
    expect(d.chatsListed, isFalse);
    expect(swift.calls.where((c) => c.method == 'delivered'), isEmpty);
    await TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .handlePlatformMessage(
          alertsChannel.name,
          alertsChannel.codec.encodeMethodCall(const MethodCall('open', 'b')),
          (_) {},
        );
    await frames(tester, 5);
    expect(d.chatsListed, isTrue);
    expect(d.selectedId, 'b');
    expect(swift.calls.singleWhere((c) => c.method == 'clear').arguments, 'b');
    alerts.dispose();
    d.dispose();
  });

  testWidgets('Settings: the switches set each kind, a failure taking in an '
      'agent that quits mid-turn; macOS having them off says so with a way '
      'to its settings', (tester) async {
    final swift = _fake()..status = 'denied';
    await tester.pumpWidget(
      themed(const SingleChildScrollView(child: NotificationsGroup())),
    );
    await tester.pump();
    expect(
      find.text(
        'An error, the agent quit mid-turn, or a workflow failed or stopped.',
      ),
      findsOne,
    );
    expect(find.text('macOS has notifications off for Nushi.'), findsOne);
    await tester.tap(find.text('Open Notifications…'));
    await tester.pump();
    expect(swift.calls.last.method, 'openSettings');

    Finder switchOf(String label) => find.descendant(
      of: find.ancestor(of: find.text(label), matching: find.byType(Row)).first,
      matching: find.byType(Toggle),
    );
    expect(tester.widget<Toggle>(switchOf('Sound')).value, false);
    expect(tester.widget<Toggle>(switchOf('Dock badge')).value, true);
    await tester.tap(switchOf('A turn ends'));
    await tester.tap(switchOf('Sound'));
    await tester.pump();
    expect(alertFinished.value, false);
    expect(alertSound.value, true);
  });
}
