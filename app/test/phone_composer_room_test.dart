import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/completions.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/composer/composer_folded.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/composer/composer_room.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/transcript.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// How the phone's box shares a small screen with the chat it's about: some
// of the chat always shows, what sends and stops is always in reach, and
// the rest is a scroll or a tap on the + away.

const _draft = 'Keep the old behaviour when the clock goes back';

final Finder _stop = find.byTooltip('Stop');
final Finder _queue = find.widgetWithText(Button, 'Queue');
final Finder _stopAndSend = find.widgetWithText(Button, 'Stop and send');

typedef _Screen = ({Size size, EdgeInsets insets, double scale, double keys});

extension on _Screen {
  /// Whether not even a row of what's over the box has room, with what says
  /// the agent waits.
  bool folds({required bool waits}) =>
      waits && scale == 2 && size.width > size.height;
}

const _small = Size(320, 568);
const _side = Size(844, 390);
const _smallInsets = EdgeInsets.only(top: 20);
const _sideInsets = EdgeInsets.fromLTRB(47, 0, 47, 21);

/// The screens with the least room, over a keyboard `keys` high and
/// without one.
const Map<String, _Screen> _screens = {
  '320 over the keyboard': (
    size: _small,
    insets: _smallInsets,
    scale: 1,
    keys: 227,
  ),
  '320 at 2 over the keyboard': (
    size: _small,
    insets: _smallInsets,
    scale: 2,
    keys: 227,
  ),
  '320 at 2': (size: _small, insets: _smallInsets, scale: 2, keys: 0),
  'its side over the keyboard': (
    size: _side,
    insets: _sideInsets,
    scale: 1,
    keys: 203,
  ),
  'its side at 1.6 over the keyboard': (
    size: _side,
    insets: _sideInsets,
    scale: 1.6,
    keys: 203,
  ),
  'its side at 2 over the keyboard': (
    size: _side,
    insets: _sideInsets,
    scale: 2,
    keys: 203,
  ),
  'a narrower side at 2 over the keyboard': (
    size: Size(740, 360),
    insets: _sideInsets,
    scale: 2,
    keys: 190,
  ),
  'a small side at 2 over the keyboard': (
    size: Size(667, 375),
    insets: EdgeInsets.zero,
    scale: 2,
    keys: 200,
  ),
  'its side at 1.6': (size: _side, insets: _sideInsets, scale: 1.6, keys: 0),
};

Future<(Phone, FakeDaemon)> _open(
  WidgetTester tester,
  _Screen on, {
  ChatStatus? status,
  List<Item>? items,
}) async {
  final (phone, fake) = await openFern(
    tester,
    c: fernChat(status: status),
    items: items,
    size: on.size,
    insets: on.insets,
    scale: on.scale,
  );
  await says(tester, fake, config: fernConfig());
  return (phone, fake);
}

Future<void> _keyboard(WidgetTester tester, Phone phone, double high) async {
  if (high > 0) await tester.showKeyboard(boxField);
  phone.platform.keyboard.value = high;
  await settled(tester);
}

Future<void> _close(WidgetTester tester, Phone phone) async {
  phone.platform.keyboard.value = 0;
  await tester.pumpAndSettle();
  await endPhone(tester, phone);
}

/// How much of the chat's own words shows: under the title, over what says
/// how its turn goes.
double _shows(WidgetTester tester) =>
    tester.getSize(find.byType(Transcript)).height -
    tester.getSize(find.byType(TurnFoot)).height;

/// That a finger anywhere on 44 of [button]'s height gets it.
void _reached(WidgetTester tester, Finder button) {
  final parts = find.descendant(
    of: button,
    matching: find.bySubtype<RenderObjectWidget>(),
    matchRoot: true,
  );
  final its = {...tester.renderObjectList(parts)};
  final middle = tester.getCenter(button);
  for (final dy in const [-21.0, 0.0, 21.0]) {
    final hit = tester.hitTestOnBinding(middle + Offset(0, dy));
    expect(
      hit.path.any((e) => its.contains(e.target)),
      isTrue,
      reason: '$button, $dy from its middle',
    );
  }
}

/// The strip over the box that scrolls.
final Finder _strip = find
    .descendant(
      of: find.byType(ScrollsOver).first,
      matching: find.byType(SingleChildScrollView),
    )
    .first;

/// Scrolls the strip back, a little at a time, till a finger reaches [to].
Future<void> _backTo(WidgetTester tester, Finder to) async {
  for (var i = 0; i < 40 && to.hitTestable().evaluate().isEmpty; i++) {
    await tester.dragFrom(
      tester.getRect(_strip).centerLeft + const Offset(4, 0),
      const Offset(0, 60),
    );
    await tester.pumpAndSettle();
  }
  expect(to.hitTestable(), findsWidgets);
}

void main() {
  setUpAll(loadFonts);

  for (final MapEntry(key: name, value: on) in _screens.entries) {
    for (final waits in [false, true]) {
      testWidgets('everything at once leaves some of the chat, and all of it '
          'in reach: $name, ${waits ? 'waiting' : 'at work'}', (tester) async {
        final (phone, fake) = await _open(
          tester,
          on,
          status: waits ? fernWaits() : null,
          items: waits ? [...fernItems().take(6), fernPermission()] : null,
        );
        await says(tester, fake, queue: fernQueue());
        await attachAll(tester, phone);
        await write(tester, _draft);
        await _keyboard(tester, phone, on.keys);
        if (on.scale == 2 && on.size == _side) {
          final at = waits ? 'waiting' : 'busy';
          await render(tester, find.byType(PhoneApp), 'chat_box_side_x2_$at');
        }

        final folds = on.folds(waits: waits);

        // A line of the chat at least, at the size it's read in.
        final line =
            MediaQuery.textScalerOf(tester.element(find.byType(Transcript)))
                .scale(14) *
            1.4;
        expect(_shows(tester), greaterThanOrEqualTo(line));
        expectTextInside(tester, on.size.width);

        // What's written, and what's done with it.
        expect(boxField.hitTestable(), findsOne);
        expect(tester.getSize(boxField).height, greaterThanOrEqualTo(44));
        expect(_stop, findsNothing);
        for (final b in [_queue, _stopAndSend]) {
          _reached(tester, b);
        }
        final bottom = tester.getRect(find.byType(Composer)).bottom;
        expect(bottom, lessThanOrEqualTo(on.size.height - on.keys));
        if (waits) {
          expect(find.text('Waiting for you').hitTestable(), findsOne);
        }

        // The rest is a scroll away, all of it.
        final cards = find.byTooltip('Remove');
        final folded = find.byType(FoldedOver);
        expect(folded, folds ? findsOne : findsNothing);
        if (folds) {
          expect(cards.hitTestable(), findsNothing);
          expect(
            find.byTooltip('Show 2 queued messages and 3 attachments'),
            findsOne,
          );
          _reached(tester, folded);
          await tester.tap(folded);
          await settled(tester);
          if (on.size == _side) {
            await render(tester, find.byType(PhoneApp), 'chat_box_unfolded');
          }
          expect(_shows(tester), greaterThan(0));
          expect(find.text('Waiting for you').hitTestable(), findsOne);
          for (final b in [_queue, _stopAndSend, folded]) {
            _reached(tester, b);
          }
        }
        if (folds) {
          // From the first, the cards under them.
          expect(find.text(fernQueue().first.text).hitTestable(), findsOne);
          await tester.drag(_strip, const Offset(0, -900));
          await tester.pumpAndSettle();
        }
        await _backTo(tester, cards);
        await _backTo(tester, find.text(fernQueue().first.text));
        expect(asked(fake).sent, isEmpty);
        if (folds) {
          await tester.tap(folded);
          await settled(tester);
          expect(cards.hitTestable(), findsNothing);
          expect(_shows(tester), greaterThanOrEqualTo(line));
        }
        await _close(tester, phone);
      });
    }

    if (on.keys > 0) {
      testWidgets('a tap on what shows of the chat puts the keyboard away: '
          '$name', (tester) async {
        final (phone, fake) = await _open(tester, on);
        await says(tester, fake, queue: fernQueue());
        await attachAll(tester, phone);
        await write(tester, _draft);
        await _keyboard(tester, phone, on.keys);
        final node = tester.widget<TextField>(boxField).focusNode!;
        expect(node.hasFocus, isTrue);
        final chat = tester.getRect(find.byType(Transcript));
        // At the side, where no row is.
        await tester.tapAt(Offset(chat.left + 6, chat.top + 8));
        await tester.pumpAndSettle();
        expect(node.hasFocus, isFalse);
        expect(tester.widget<TextField>(boxField).controller!.text, _draft);
        await _close(tester, phone);
      });
    }
  }

  testWidgets('waiting, Jump to latest is in reach over the fullest box', (
    tester,
  ) async {
    final on = _screens['320 at 2']!;
    final (phone, fake) = await _open(
      tester,
      on,
      status: fernWaits(),
      items: [...fernItems(), fernPermission()],
    );
    await says(tester, fake, queue: fernQueue());
    await attachAll(tester, phone);
    await write(tester, _draft);
    await tester.drag(find.byType(Transcript), const Offset(0, 600));
    await settled(tester);
    final jump = find.byType(JumpChip);
    expect(jump.hitTestable(), findsOne);
    await tester.tap(jump);
    await settled(tester);
    expect(jump, findsNothing);
    await _close(tester, phone);
  });

  group('the options', () {
    final on = _screens['320 over the keyboard']!;

    testWidgets('on a tall phone the keyboard frees the entire options row '
        'and closing it brings the row back', (tester) async {
      final (phone, fake) = await openFern(tester);
      await says(tester, fake, config: fernConfig());
      await write(tester, 'Go on');
      final field = tester.state(find.byType(EditableText));
      final options = find.text('Auto').hitTestable();
      final box = find.byType(Composer);
      final height = tester.getSize(box).height;
      expect(options, findsOne);
      await _keyboard(tester, phone, 336);
      expect(options, findsNothing);
      expect(find.byTooltip(plusOptionsTooltip), findsOne);
      expect(tester.getSize(box).height, height - TouchTargets.size);
      await _keyboard(tester, phone, 0);
      expect(options, findsOne);
      expect(tester.getSize(box).height, height);
      expect(tester.state(find.byType(EditableText)), same(field));
      expect(fernState(phone).draft.text.text, 'Go on');
      await _close(tester, phone);
    });

    testWidgets('a long + menu scrolls above the landscape keyboard', (
      tester,
    ) async {
      final side = _screens['its side over the keyboard']!;
      final (phone, fake) = await _open(tester, side);
      await write(tester, _draft);
      await _keyboard(tester, phone, side.keys);
      await tester.tap(find.byType(PlusButton));
      await tester.pumpAndSettle();
      expect(find.text('Paste').hitTestable(), findsOne);
      final model = find.textContaining(
        'Model   Fern Large',
        findRichText: true,
      );
      await tester.ensureVisible(model);
      await tester.pumpAndSettle();
      final bottom = side.size.height - side.keys;
      expect(tester.getRect(model).bottom, lessThanOrEqualTo(bottom));
      await tester.tap(model.hitTestable());
      await tester.pumpAndSettle();
      final pick = find.text('Fern Small');
      expect(tester.getRect(pick).bottom, lessThanOrEqualTo(bottom));
      await tester.tap(pick.hitTestable());
      await settled(tester);
      expect(
        fake.calls.whereType<SetConfigOptionRequest>().last.value,
        'fern-small',
      );
      await _close(tester, phone);
    });

    testWidgets('are under the box with room, and in the +’s menu without, '
        'where they open and pick the same', (tester) async {
      final (phone, fake) = await _open(tester, on);
      final mode = find.text('Auto');
      expect(mode.hitTestable(), findsOne);
      expect(find.byTooltip(plusTooltip), findsOne);

      await _keyboard(tester, phone, on.keys);
      expect(mode.hitTestable(), findsNothing);
      for (final (row, value, id, picked) in [
        ('Mode   Auto', 'Plan', 'mode', 'plan'),
        ('Model   Fern Large', 'Fern Small', 'model', 'fern-small'),
      ]) {
        await tester.tap(find.byTooltip(plusOptionsTooltip));
        await tester.pumpAndSettle();
        if (id == 'mode') {
          await render(tester, find.byType(PhoneApp), 'chat_box_options_320');
        }
        // Its name, then what it is now.
        final its = find.textContaining(row, findRichText: true).hitTestable();
        await tester.tap(its);
        await tester.pumpAndSettle();
        await tester.tap(find.text(value).hitTestable());
        await settled(tester);
        final set = fake.calls.whereType<SetConfigOptionRequest>().last;
        expect((set.configId, set.value), (id, picked));
      }
      await _close(tester, phone);
    });

    testWidgets('open from Send too, with no model picked and no room for '
        'them', (tester) async {
      final agents = agentList.value;
      addTearDown(() => agentList.value = agents);
      final (phone, fake) = await _open(tester, on, status: fernIdle());
      agentList.value = {
        'claude': Agent(name: 'claude', title: 'Claude', builtIn: true),
      };
      await says(tester, fake, config: fernConfig()..last.current = '');
      await write(tester, 'Go on');
      await _keyboard(tester, phone, on.keys);
      await tester.tap(find.byTooltip('Pick a model first'));
      await tester.pumpAndSettle();
      expect(asked(fake).sent, isEmpty);
      await tester.tap(find.text('Fern Small').hitTestable());
      await settled(tester);
      final set = fake.calls.whereType<SetConfigOptionRequest>().single;
      expect((set.configId, set.value), ('model', 'fern-small'));
      expect(tester.widget<TextField>(boxField).controller!.text, 'Go on');
      await _close(tester, phone);
    });
  });

  testWidgets('a word being composed stays so as a turn ends, the keyboard '
      'comes and goes, and the phone turns', (tester) async {
    final (phone, fake) = await _open(tester, _screens['320 at 2']!);
    await _keyboard(tester, phone, 227);
    const typed = TextEditingValue(
      text: 'Water the ふぇ',
      selection: TextSelection.collapsed(offset: 12),
      composing: TextRange(start: 10, end: 12),
    );
    tester.testTextInput
      ..updateEditingValue(typed)
      ..log.clear();
    await settled(tester);
    final state = tester.state(find.byType(EditableText));
    final field = tester.widget<TextField>(boxField);

    Future<void> kept(String after) async {
      await settled(tester);
      final now = tester.widget<TextField>(boxField);
      expect(now.controller!.value, typed, reason: after);
      expect(now.maxLines, field.maxLines, reason: after);
      expect(now.focusNode!.hasFocus, isTrue, reason: after);
      expect(tester.state(find.byType(EditableText)), same(state));
      // Nothing that would have the input method start again.
      expect(
        tester.testTextInput.log.map((c) => c.method),
        isNot(
          anyOf(
            contains('TextInput.clearClient'),
            contains('TextInput.setClient'),
            contains('TextInput.setEditingState'),
          ),
        ),
        reason: after,
      );
    }

    await says(tester, fake, status: fernIdle());
    await kept('the turn ended');
    await says(tester, fake, status: fernChat().status);
    await kept('another began');
    phone.platform.keyboard.value = 0;
    await kept('the keyboard folded');
    phone.platform.keyboard.value = 227;
    await says(tester, fake, status: fernIdle(), queue: fernQueue());
    await kept('the keyboard back as the turn ended');
    tester.view.physicalSize = _side * tester.view.devicePixelRatio;
    await kept('on its side');
    await _close(tester, phone);
  });

  testWidgets('the commands show from their first over a box with little '
      'room, and what they hid comes back', (tester) async {
    final on = _screens['its side over the keyboard']!;
    final (phone, fake) = await _open(tester, on);
    await says(tester, fake, queue: fernQueue());
    await _keyboard(tester, phone, on.keys);
    await says(
      tester,
      fake,
      commands: [
        for (final name in const ['water', 'prune', 'repot', 'mist'])
          Command(name: name, description: 'For one bed'),
      ],
    );
    await write(tester, '/');
    await render(tester, find.byType(PhoneApp), 'chat_box_commands_landscape');
    final list = tester.getRect(find.byType(ChoiceList));
    expect(list.top, moreOrLessEquals(tester.getRect(_strip).top, epsilon: 1));
    expect(
      find.textContaining('mist', findRichText: true).hitTestable(),
      findsOne,
    );
    // A keyboard's ↓ brings each in sight, and past the last the first.
    final names = [
      for (final c
          in tester.widget<ChoiceList>(find.byType(ChoiceList)).choices)
        c.label,
    ];
    for (final name in [...names.skip(1), names.first]) {
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
      await tester.pumpAndSettle();
      final row = tester.getRect(
        find.descendant(
          of: find.byType(ChoiceList),
          matching: find.textContaining(name, findRichText: true),
        ),
      );
      final shown = tester.getRect(_strip);
      expect(row.top, greaterThanOrEqualTo(shown.top), reason: name);
      expect(row.bottom, lessThanOrEqualTo(shown.bottom), reason: name);
    }
    await write(tester, '');
    expect(find.text('And say what changed').hitTestable(), findsOne);
    await _close(tester, phone);
  });
}
