import 'package:fixnum/fixnum.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft_cards.dart';
import 'package:nushi/composer/queue.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// The phone's box under a finger while its buttons come, go and move: the
// second of two taps lands on none that took the first one's place, and a
// press held as they change does what was pressed or nothing.

final Finder _send = find.byTooltip('Send');
final Finder _stop = find.byTooltip('Stop');
final Finder _queue = find.widgetWithText(Button, 'Queue');
final Finder _instead = find.widgetWithText(Button, 'Send instead');
final Finder _stopAndSend = find.widgetWithText(Button, 'Stop and send');

const _step = Duration(milliseconds: 20);

/// At work, with or without a start: a turn the daemon has just taken up,
/// or one of the agent's own, has none.
ChatStatus _busy({bool started = true}) =>
    started ? fernChat().status : ChatStatus(busy: true);

var _seq = 100;

/// The daemon says [status], and one frame draws it.
Future<void> _becomes(
  WidgetTester tester,
  FakeDaemon fake,
  ChatStatus status,
) async {
  fake.emit(EventsResponse(chatId: 'fern', seq: Int64(++_seq), status: status));
  await tester.pump();
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);

  for (final still in [false, true]) {
    final motion = still ? ', with no motion' : '';
    for (final (name, size, scale) in const [
      ('390', Size(390, 844), 1.0),
      ('320 at 2', Size(320, 568), 2.0),
      ('its side', Size(844, 390), 1.0),
    ]) {
      for (final (label, button, now) in [
        ('Queue', _queue, false),
        ('Stop and send', _stopAndSend, true),
      ]) {
        testWidgets('two taps on one place of $label send once and stop '
            'nothing, however far apart: $name$motion', (tester) async {
          for (final apart in [40, 120, 220, 340]) {
            final (phone, fake) = await openFern(
              tester,
              size: size,
              scale: scale,
              still: still,
            );
            await write(tester, 'Go on');
            final r = tester.getRect(button);
            // Its right end, which is over Stop's place under it.
            final at = Offset(r.right - 22, r.center.dy);
            await tester.tapAt(at);
            for (var t = 0; t < apart; t += _step.inMilliseconds) {
              await tester.pump(_step);
            }
            await tester.tapAt(at);
            await settled(tester);
            final sent = asked(fake).sent.single;
            expect((sent.text, sent.queue, sent.now), ('Go on', true, now));
            expect(asked(fake).stopped, isEmpty, reason: '$apart ms');
            // Meant, a moment later, it stops.
            await tester.tap(_stop);
            await settled(tester);
            expect(asked(fake).stopped, hasLength(1));
            await endPhone(tester, phone);
          }
        });
      }
    }

    testWidgets('Send under a finger becomes Stop, and takes no second tap for '
        'the whole wait$motion', (tester) async {
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(status: fernIdle()),
        still: still,
      );
      await write(tester, 'Go on');
      final at = tester.getCenter(_send);
      await tester.tapAt(at);
      await tester.pump();
      await _becomes(tester, fake, _busy());
      expect(_stop, findsOne);
      var waited = Duration.zero;
      while (waited + _step < Settled.wait) {
        await tester.tapAt(at);
        await tester.pump(_step);
        waited += _step;
      }
      expect(asked(fake).sent, hasLength(1));
      expect(asked(fake).stopped, isEmpty);
      await tester.pump(_step * 2);
      await tester.tapAt(at);
      await tester.pump();
      expect(asked(fake).stopped, hasLength(1));
      await settled(tester);
      await endPhone(tester, phone);
    });

    testWidgets('a screen reader has the buttons, and their taps, all the '
        'while$motion', (tester) async {
      final semantics = tester.ensureSemantics();
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(status: fernIdle()),
        still: still,
      );
      await _becomes(tester, fake, _busy());
      await tester.pump(_step);
      final node = tester.getSemantics(
        find.ancestor(of: _stop, matching: find.byType(RoundButton)),
      );
      expect(node.getSemanticsData().hasAction(SemanticsAction.tap), isTrue);
      tester.binding.performSemanticsAction(
        SemanticsActionEvent(
          type: SemanticsAction.tap,
          viewId: tester.view.viewId,
          nodeId: node.id,
        ),
      );
      await tester.pump();
      expect(asked(fake).stopped, hasLength(1), reason: 'it names Stop');
      await settled(tester);
      semantics.dispose();
      await endPhone(tester, phone);
    });
  }

  for (final (name, size) in const [
    ('390', Size(390, 844)),
    ('its side', Size(844, 390)),
  ]) {
    group('a press held on $name', () {
      Future<void> held(
        WidgetTester tester, {
        required ChatStatus from,
        required ChatStatus to,
        required Finder on,
        required Finder? over,
        required List<bool>? sends, // each one's `now`; null for any one
        List<Item>? items,
      }) async {
        final (phone, fake) = await openFern(
          tester,
          c: fernChat(status: from),
          items: items,
          size: size,
        );
        await write(tester, 'Go on');
        final press = await tester.startGesture(
          tester.getRect(on).centerLeft + const Offset(20, 0),
        );
        await tester.pump(const Duration(milliseconds: 60));
        await _becomes(tester, fake, to);
        if (over != null) expect(over, findsOne);
        await tester.pump(const Duration(milliseconds: 60));
        await press.up();
        await settled(tester);
        expect(asked(fake).stopped, isEmpty);
        final sent = [for (final s in asked(fake).sent) s.now];
        expect(sent, sends);
        await endPhone(tester, phone);
      }

      testWidgets(
        'Queue stays Queue as Stop and send comes in its place',
        (tester) => held(
          tester,
          from: _busy(started: false),
          to: _busy(),
          on: _queue,
          over: _stopAndSend,
          sends: [false],
        ),
      );

      testWidgets(
        'Stop and send does nothing once there is no turn of yours',
        (tester) => held(
          tester,
          from: _busy(),
          to: _busy(started: false),
          on: _stopAndSend,
          over: _queue,
          sends: [],
        ),
      );

      for (final (label, button) in [
        ('Queue', _queue),
        ('Stop and send', _stopAndSend),
      ]) {
        testWidgets(
          '$label does nothing once the turn has ended',
          (tester) => held(
            tester,
            from: _busy(),
            to: fernIdle(),
            on: button,
            over: _send,
            sends: [],
          ),
        );
      }

      testWidgets(
        'Send does nothing once a turn has begun',
        (tester) => held(
          tester,
          from: fernIdle(),
          to: _busy(),
          on: _send,
          over: _queue,
          sends: [],
        ),
      );

      final asks = [
        call('t1', 'other', 'Ask', status: 'in_progress')
          ..mcpServer = 'nushi'
          ..mcpTool = 'ask',
        fernQuestion()..questionCall = 't1',
      ];
      testWidgets(
        'Queue does nothing once it would answer a question',
        (tester) => held(
          tester,
          from: _busy(),
          to: fernWaits(),
          on: _queue,
          over: _instead,
          sends: [],
          items: asks,
        ),
      );
      testWidgets(
        'nor Send instead once the question is gone',
        (tester) => held(
          tester,
          from: fernWaits(),
          to: _busy(),
          on: _instead,
          over: _queue,
          sends: [],
          items: asks,
        ),
      );
    });
  }

  group('the queue', () {
    Future<(FakeDaemon, List<UnqueueRequest>, Future<void> Function())> open(
      WidgetTester tester, {
      Size size = const Size(390, 844),
      ChatStatus? status,
      bool still = true,
    }) async {
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(status: status ?? _busy()),
        size: size,
        still: still,
      );
      final asked = <UnqueueRequest>[];
      fake.answer = (r) {
        if (r is! UnqueueRequest) return null;
        asked.add(r);
        return UnqueueResponse(
          message: fernQueue(4).firstWhere((m) => m.id == r.id),
        );
      };
      await says(tester, fake, queue: fernQueue());
      return (fake, asked, () => endPhone(tester, phone));
    }

    Finder of(String tooltip) => find.descendant(
      of: find.byType(QueuePills),
      matching: find.byTooltip(tooltip),
    );
    const now = 'Send now: stop the turn and send it';

    for (final still in [false, true]) {
      for (final (what, tooltip) in [('×', 'Remove'), ('Send now', now)]) {
        testWidgets('two taps on $what take one message, not the next too'
            '${still ? ', with no motion' : ''}', (tester) async {
          final (fake, unqueued, end) = await open(tester, still: still);
          final at = tester.getCenter(of(tooltip).last);
          await tester.tapAt(at);
          fake.emit(
            EventsResponse(
              chatId: 'fern',
              seq: Int64(++_seq),
              queue: ChatQueue(messages: fernQueue(1)),
            ),
          );
          bool there() =>
              of(tooltip).evaluate().length == 1 &&
              tester.getRect(of(tooltip)).contains(at);
          for (var i = 0; i < 40 && !there(); i++) {
            await tester.pump(_step);
          }
          expect(there(), isTrue, reason: 'the other one has come under it');
          await tester.tapAt(at);
          await settled(tester);
          expect(unqueued.single.id, 'q1');
          await tester.tapAt(at);
          await settled(tester);
          expect([for (final r in unqueued) r.id], ['q1', 'q0']);
          await end();
        });
      }
    }

    // Both are icons on a narrow one.
    for (final size in const [Size(390, 844), Size(320, 568)]) {
      testWidgets('a held × is no Send now as a turn starts, nor the other '
          'way: ${size.width.round()}', (tester) async {
        final (fake, unqueued, end) = await open(
          tester,
          size: size,
          status: _busy(started: false),
        );
        expect(of(now), findsNothing);
        var press = await tester.startGesture(
          tester.getCenter(of('Remove').first),
        );
        await tester.pump(const Duration(milliseconds: 60));
        await _becomes(tester, fake, _busy());
        expect(of(now), findsNWidgets(2));
        await press.up();
        await settled(tester);
        expect((unqueued.single.id, unqueued.single.sendNow), ('q0', false));

        press = await tester.startGesture(tester.getCenter(of(now).last));
        await tester.pump(const Duration(milliseconds: 60));
        await _becomes(tester, fake, _busy(started: false));
        await press.up();
        await settled(tester);
        expect(unqueued, hasLength(1));
        await end();
      });
    }

    testWidgets('a held Send now does nothing once the agent has taken the '
        'message', (tester) async {
      final (fake, unqueued, end) = await open(tester, still: false);
      final press = await tester.startGesture(tester.getCenter(of(now).first));
      await tester.pump(const Duration(milliseconds: 60));
      fake.emit(
        EventsResponse(
          chatId: 'fern',
          seq: Int64(++_seq),
          queue: ChatQueue(messages: fernQueue().skip(1)),
        ),
      );
      await tester.pump();
      await tester.pump(_step);
      await press.up();
      await settled(tester);
      expect(unqueued, isEmpty);
      await end();
    });
  });

  testWidgets('two taps on a card’s × take one card off', (tester) async {
    final (phone, _) = await openFern(tester);
    await attachAll(tester, phone);
    final images = fernState(phone).draft.images;
    images.value = [for (var i = 0; i < 3; i++) images.value.first.deepCopy()];
    await settled(tester);
    final remove = find.descendant(
      of: find.byType(DraftCards),
      matching: find.byTooltip('Remove'),
    );
    final at = tester.getCenter(remove.at(2));
    await tester.tapAt(at);
    await tester.pump(const Duration(milliseconds: 100));
    await tester.tapAt(at);
    await settled(tester);
    expect(images.value, hasLength(2));
    await tester.tap(remove.at(2));
    await settled(tester);
    expect(images.value, hasLength(1));
    await endPhone(tester, phone);
  });
}
