import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart' show agentList;
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/composer/draft_cards.dart';
import 'package:nushi/composer/queue.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// The phone's box: what it says and offers idle and at work, that each
// button does its one thing, and that the field keeps the keyboard and
// its place as they come and go.

final Finder _send = find.byTooltip('Send');
final Finder _stop = find.byTooltip('Stop');
final Finder _queue = find.widgetWithText(Button, 'Queue');
final Finder _stopAndSend = find.widgetWithText(Button, 'Stop and send');

String? _hint(WidgetTester tester) =>
    tester.widget<TextField>(boxField).decoration?.hintText;

bool _typing(WidgetTester tester) =>
    tester.widget<TextField>(boxField).focusNode!.hasFocus;

Future<void> _tap(WidgetTester tester, Finder f) async {
  await tester.tap(f);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('idle: whom it writes to, and Send once there is something', (
    tester,
  ) async {
    final agents = agentList.value;
    addTearDown(() => agentList.value = agents);
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernIdle()),
    );
    expect(_hint(tester), 'Message Claude');
    agentList.value = {'claude': Agent(name: 'claude', title: 'Claude Two')};
    await tester.pumpAndSettle();
    expect(_hint(tester), 'Message Claude Two');

    final button = find.byType(RoundButton).last;
    expect(tester.widget<RoundButton>(button).onPressed, isNull);
    await tester.tap(button, warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(asked(fake).sent, isEmpty);
    final at = tester.getRect(button);
    await _tap(tester, boxField);
    await write(tester, 'Go on');
    expect(tester.getRect(button), at, reason: 'the same button, lit');
    expect(_queue, findsNothing);
    expect(_stop, findsNothing);
    await _tap(tester, _send);
    final sent = asked(fake).sent.single;
    expect((sent.text, sent.queue, sent.now), ('Go on', false, false));
    expect(_typing(tester), isTrue);
    await endPhone(tester, phone);
  });

  for (final (name, size, scale) in const [
    ('390', Size(390, 844), 1.0),
    ('320', Size(320, 568), 1.0),
    ('320 at 2', Size(320, 568), 2.0),
    ('its side', Size(844, 390), 1.0),
    ('its side at 1.6', Size(844, 390), 1.6),
  ]) {
    testWidgets('at work: Queue and Stop and send, each apart and a '
        'finger’s size, $name', (tester) async {
      final (phone, fake) = await openFern(tester, size: size, scale: scale);
      expect(_hint(tester), 'Queue a message');
      expect(_queue, findsNothing);
      expect(_stop, findsOne);
      await write(tester, 'Go on');
      expect(_stop, findsNothing);
      final targets = [
        find.byType(PlusButton),
        _queue,
        _stopAndSend,
      ].map(tester.getRect).toList();
      for (final (i, r) in targets.indexed) {
        expect(r.height, greaterThanOrEqualTo(44));
        expect(r.left, greaterThanOrEqualTo(20));
        expect(r.right, lessThanOrEqualTo(size.width - 20));
        for (final o in targets.skip(i + 1)) {
          expect(r.overlaps(o), isFalse);
        }
        expect(r.overlaps(tester.getRect(boxField)), isFalse);
      }
      // A round one's face is smaller than its target.
      for (final e in find.byType(RoundButton).evaluate()) {
        expect(e.size!.width, greaterThanOrEqualTo(44));
        expect(e.size!.height, greaterThanOrEqualTo(44));
      }
      expectTextInside(tester, size.width);
      expect(asked(fake).sent, isEmpty);
      expect(asked(fake).stopped, isEmpty);
      await endPhone(tester, phone);
    });
  }

  for (final (label, button, now) in [
    ('Queue', _queue, false),
    ('Stop and send', _stopAndSend, true),
  ]) {
    testWidgets('$label sends once, ${now ? 'in place of' : 'after'} the turn, '
        'the keyboard kept', (tester) async {
      final (phone, fake) = await openFern(tester);
      await tester.tap(boxField);
      await write(tester, 'Go on');
      final field = tester.state(find.byType(EditableText));
      await tester.tap(button);
      await tester.tap(button, warnIfMissed: false);
      await tester.pumpAndSettle();
      final sent = asked(fake).sent.single;
      expect((sent.text, sent.queue, sent.now), ('Go on', true, now));
      expect(asked(fake).stopped, isEmpty, reason: 'the send stops it');
      expect(tester.state(find.byType(EditableText)), same(field));
      expect(_typing(tester), isTrue);
      expect(_queue, findsNothing);
      await endPhone(tester, phone);
    });
  }

  testWidgets('Stop moves to + and keeps the draft without sending it', (
    tester,
  ) async {
    final (phone, fake) = await openFern(tester);
    final width = tester.getSize(boxField).width;
    await write(tester, 'Go on');
    expect(tester.getSize(boxField).width, greaterThan(width));
    await _tap(tester, find.byType(PlusButton));
    await _tap(tester, find.text('Stop and keep draft'));
    expect(asked(fake).stopped, hasLength(1));
    expect(asked(fake).sent, isEmpty);
    expect(tester.widget<TextField>(boxField).controller!.text, 'Go on');
    await endPhone(tester, phone);
  });

  testWidgets('clearing a draft restores Stop, also available during the '
      'agent’s own work with no Stop and send', (tester) async {
    final (phone, fake) = await openFern(tester);
    await write(tester, 'Go on');
    expect(_stop, findsNothing);
    await write(tester, '');
    expect(_stop.hitTestable(), findsOne);
    await says(tester, fake, status: ChatStatus(busy: true, ownTurn: true));
    await write(tester, 'Go on');
    expect(_stopAndSend, findsNothing);
    expect(_stop.hitTestable(), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('a turn that starts or ends under the finger: the button that '
      'takes the other’s place waits a moment', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernIdle()),
      still: false,
    );
    await write(tester, 'Go on');
    final at = tester.getCenter(_send);
    await tester.tapAt(at);
    await tester.pump();
    fake.emit(
      EventsResponse(chatId: 'fern', seq: Int64(1), status: fernChat().status),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(_stop, findsOne);
    await tester.tapAt(at); // the second of two
    await tester.pump(const Duration(milliseconds: 500));
    expect(asked(fake).sent, hasLength(1));
    expect(asked(fake).stopped, isEmpty);
    await tester.tapAt(at);
    await tester.pump(const Duration(milliseconds: 500));
    expect(asked(fake).stopped, hasLength(1));

    await tester.enterText(boxField, 'And then');
    await tester.pump(const Duration(milliseconds: 500));
    fake.emit(
      EventsResponse(chatId: 'fern', seq: Int64(2), status: fernIdle()),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(_send, warnIfMissed: false); // meant for Stop
    await tester.pump(const Duration(milliseconds: 500));
    expect(asked(fake).sent, hasLength(1));
    await tester.tap(_send);
    await tester.pump(const Duration(milliseconds: 500));
    expect(asked(fake).sent, hasLength(2));
    await endPhone(tester, phone);
  });

  testWidgets('the field keeps the keyboard, its text and its selection as '
      'the buttons and the keyboard come and go', (tester) async {
    final (phone, fake) = await openFern(tester);
    await tester.tap(boxField);
    phone.platform.keyboard.value = 336;
    await tester.pumpAndSettle();
    await write(tester, 'Water the ferns');
    final text = tester.widget<TextField>(boxField).controller!
      ..selection = const TextSelection(baseOffset: 6, extentOffset: 9);
    final field = tester.state(find.byType(EditableText));
    for (final status in [fernIdle(), fernChat().status, fernWaits()]) {
      await says(tester, fake, status: status);
      expect(tester.state(find.byType(EditableText)), same(field));
      expect(_typing(tester), isTrue);
      expect(text.text, 'Water the ferns');
      expect((text.selection.start, text.selection.end), (6, 9));
    }
    phone.platform.keyboard.value = 0;
    await tester.pumpAndSettle();
    expect(text.text, 'Water the ferns');
    expect(asked(fake).sent, isEmpty);
    expect(asked(fake).stopped, isEmpty);
    await endPhone(tester, phone);
  });

  for (final (label, button, busy) in [
    ('Send', _send, false),
    ('Queue', _queue, true),
  ]) {
    testWidgets('Return starts a line and waits for a tap on $label', (
      tester,
    ) async {
      final (phone, fake) = await openFern(
        tester,
        c: busy ? fernChat() : fernChat(status: fernIdle()),
      );
      await write(tester, 'Go on');
      expect(
        tester.testTextInput.setClientArgs!['inputAction'],
        'TextInputAction.newline',
      );
      final text = tester.widget<TextField>(boxField).controller!
        ..selection = const TextSelection(baseOffset: 2, extentOffset: 3);
      await press(tester, LogicalKeyboardKey.enter);
      expect(text.text, 'Go\non');
      expect(text.selection, const TextSelection.collapsed(offset: 3));
      await press(tester, LogicalKeyboardKey.enter, cmd: true);
      await press(tester, LogicalKeyboardKey.numpadEnter);
      await settled(tester);
      expect(text.text, 'Go\n\n\non');
      expect(_typing(tester), isTrue);
      expect(asked(fake).sent, isEmpty);
      expect(asked(fake).stopped, isEmpty);

      await _tap(tester, button);
      final sent = asked(fake).sent.single;
      expect((sent.text, sent.queue, sent.now), ('Go\n\n\non', busy, false));
      await endPhone(tester, phone);
    }, variant: onPhone);
  }

  testWidgets('its edge says the keyboard is its own', (tester) async {
    final (phone, _) = await openFern(tester);
    Color edge() {
      final box = tester.widget<Container>(
        find
            .ancestor(
              of: find.byType(PlusButton),
              matching: find.byWidgetPredicate(
                (w) =>
                    w is Container &&
                    w.decoration is BoxDecoration &&
                    (w.decoration! as BoxDecoration).border != null,
              ),
            )
            .first,
      );
      return ((box.decoration! as BoxDecoration).border! as Border).top.color;
    }

    final t = NushiTheme.of(tester.element(boxField)).t;
    expect(edge(), t.line);
    await _tap(tester, boxField);
    expect(edge(), t.focus);
    await endPhone(tester, phone);
  });

  testWidgets('each card on the draft comes off by its own ×, and nothing '
      'else does', (tester) async {
    final (phone, fake) = await openFern(tester);
    await attachAll(tester, phone);
    final draft = fernState(phone).draft;
    final remove = find.descendant(
      of: find.byType(DraftCards),
      matching: find.byTooltip('Remove'),
    );
    expect(remove, findsNWidgets(3));
    for (var i = 0; i < 3; i++) {
      final size = tester.getSize(remove.at(i));
      expect(size.width, greaterThanOrEqualTo(44));
      expect(size.height, greaterThanOrEqualTo(44));
    }
    await _tap(tester, remove.at(1));
    expect(draft.files.value, isEmpty);
    expect(draft.replies.value, hasLength(1));
    await _tap(tester, remove.first);
    expect(draft.replies.value, isEmpty);
    await _tap(tester, remove.first);
    expect(draft.images.value, isEmpty);
    expect(_queue, findsNothing);
    expect(asked(fake).sent, isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('queued: a row each, taken back, sent now or removed; many '
      'scroll and leave the chat its room', (tester) async {
    final (phone, fake) = await openFern(tester);
    final unqueued = <UnqueueRequest>[];
    fake.answer = (r) {
      if (r is! UnqueueRequest) return null;
      unqueued.add(r);
      return UnqueueResponse(
        message: fernQueue(4).firstWhere((m) => m.id == r.id),
      );
    };
    await says(tester, fake, queue: fernQueue());
    final pills = find.byType(QueuePills);
    for (final m in fernQueue()) {
      final row = find.descendant(of: pills, matching: find.text(m.text));
      expect(row, findsOne);
    }
    expect(tester.getSize(pills).width, 350);
    await _tap(tester, find.text('Send now').first);
    expect((unqueued.last.id, unqueued.last.sendNow), ('q0', true));
    await _tap(
      tester,
      find.descendant(of: pills, matching: find.byTooltip('Remove')).last,
    );
    expect((unqueued.last.id, unqueued.last.sendNow), ('q1', false));
    expect(tester.widget<TextField>(boxField).controller!.text, isEmpty);
    await _tap(tester, find.text('And say what changed'));
    expect(
      tester.widget<TextField>(boxField).controller!.text,
      'And say what changed',
    );
    expect(unqueued, hasLength(3));

    await says(tester, fake, queue: fernQueue(4));
    final scrolls = find
        .ancestor(of: pills, matching: find.byType(SingleChildScrollView))
        .first;
    expect(tester.getSize(scrolls).height, lessThan(3 * 50));
    // The last ones by the box, the first a drag away.
    final first = find.text(fernQueue(4).first.text).hitTestable();
    expect(find.text('Leave the herbs out').hitTestable(), findsOne);
    expect(first, findsNothing);
    await tester.drag(scrolls, const Offset(0, 120));
    await tester.pumpAndSettle();
    expect(first, findsOne);
    expect(asked(fake).sent, isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('a long text scrolls in what the keyboard leaves, with some of '
      'the chat over it', (tester) async {
    final (phone, _) = await openFern(tester, size: const Size(320, 568));
    await tester.tap(boxField);
    phone.platform.keyboard.value = 227;
    await write(tester, List.filled(12, 'Water the ferns').join('\n'));
    final top = tester.getRect(boxField).top;
    expect(top, greaterThan(100));
    expect(_queue.hitTestable(), findsOne);
    expect(_stopAndSend.hitTestable(), findsOne);
    phone.platform.keyboard.value = 0;
    await tester.pumpAndSettle();
    await endPhone(tester, phone);
  });

  testWidgets('the options are under the box, idle and at work', (
    tester,
  ) async {
    final (phone, fake) = await openFern(tester);
    await says(tester, fake, config: fernConfig());
    for (final status in [fernIdle(), fernChat().status]) {
      await says(tester, fake, status: status);
      for (final name in ['Auto', 'Fern Large']) {
        expect(
          tester
              .getRect(find.textContaining(name, findRichText: true).first)
              .top,
          greaterThan(tester.getRect(boxField).bottom),
        );
      }
    }
    expect(_stop.hitTestable(), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('beside Deshi’s question a message goes instead of an answer, '
      'and says so', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [
        call('t1', 'other', 'Ask', status: 'in_progress')
          ..mcpServer = 'nushi'
          ..mcpTool = 'ask',
        fernQuestion()..questionCall = 't1',
      ],
    );
    expect(_hint(tester), 'Send instead of an answer');
    await write(tester, 'Neither: skip it');
    expect(_queue, findsNothing);
    await _tap(tester, find.widgetWithText(Button, 'Send instead'));
    final sent = asked(fake).sent.single;
    expect(
      (sent.text, sent.queue, sent.now),
      ('Neither: skip it', true, false),
    );
    expect(fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('while a message is on its way back the box is read-only and '
      'sends nothing', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernIdle()),
    );
    await write(tester, 'Go on');
    fernState(phone).rewinding.value = true;
    await tester.pumpAndSettle();
    expect(_hint(tester), 'Rewinding…');
    expect(tester.widget<TextField>(boxField).readOnly, isTrue);
    await tester.tap(find.byType(RoundButton).last, warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(asked(fake).sent, isEmpty);
    fernState(phone).rewinding.value = false;
    await tester.pumpAndSettle();
    await _tap(tester, _send);
    expect(asked(fake).sent.single.text, 'Go on');
    await endPhone(tester, phone);
  });

  testWidgets('with no model picked, Send opens the models and keeps the '
      'message', (tester) async {
    final agents = agentList.value;
    addTearDown(() => agentList.value = agents);
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernIdle()),
    );
    agentList.value = {
      'claude': Agent(name: 'claude', title: 'Claude', builtIn: true),
    };
    await says(tester, fake, config: fernConfig()..last.current = '');
    expect(_hint(tester), 'Pick a model');
    await write(tester, 'Go on');
    await _tap(tester, find.byTooltip('Pick a model first'));
    expect(asked(fake).sent, isEmpty);
    expect(find.text('Fern Small'), findsOne);
    expect(tester.widget<TextField>(boxField).controller!.text, 'Go on');
    await tester.tapAt(const Offset(195, 150));
    await tester.pumpAndSettle();
    await endPhone(tester, phone);
  });
}
