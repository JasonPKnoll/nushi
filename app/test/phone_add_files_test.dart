// Add files or photos in the phone's + menu: the browser opens its picker
// only from inside a tap, so the row picks as the finger lifts, and only
// from a tap: once, never for a scroll, a cancelled touch or two fingers.

import 'package:file_selector/file_selector.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/phone.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

final Finder _row = find.text('Add files or photos');

const _step = Duration(milliseconds: 45);

var _picks = 0;

/// The chat on [size] (on its side with the keyboard up), its + menu open;
/// the picker only counts, and picks nothing.
Future<Phone> _menu(WidgetTester tester, Size size) async {
  final (pick, whole) = (pickFiles, sendWhole);
  addTearDown(() {
    pickFiles = pick;
    sendWhole = whole;
  });
  _picks = 0;
  sendWhole = true;
  pickFiles = () async {
    _picks++;
    return <XFile>[];
  };
  final (phone, fake) = await openFern(tester, size: size);
  await says(tester, fake, config: fernConfig());
  if (size.width > size.height) {
    await tester.tap(boxField);
    phone.platform.keyboard.value = 203;
    await tester.pumpAndSettle();
  }
  await _open(tester);
  return phone;
}

Future<void> _open(WidgetTester tester) async {
  await tester.tap(find.byType(PlusButton));
  await tester.pumpAndSettle();
  expect(_row, findsOne);
}

/// Nothing was picked, at the lift or a frame later, and a tap after it
/// picks once, in the tap itself.
Future<void> _noneThenOne(WidgetTester tester) async {
  expect(_picks, 0, reason: 'at the lift');
  await tester.pumpAndSettle();
  expect(_picks, 0, reason: 'nor later');
  if (_row.evaluate().isEmpty) await _open(tester);
  // In landscape that drag can now scroll the first row out of view.
  await tester.ensureVisible(_row);
  await tester.pumpAndSettle();
  await _tapPicks(tester);
}

Future<void> _tapPicks(WidgetTester tester) async {
  final was = _picks;
  final finger = await tester.startGesture(tester.getCenter(_row));
  await tester.pump(_step);
  expect(_picks, was, reason: 'not on the press');
  await finger.up();
  expect(_picks, was + 1, reason: 'in the tap, with no frame between');
  await tester.pumpAndSettle();
  expect(_picks, was + 1, reason: 'once');
  expect(_row, findsNothing, reason: 'the menu closed');
}

void main() {
  setUpAll(loadFonts);

  for (final size in const [Size(390, 844), Size(844, 390)]) {
    final on = '${size.width.round()} wide';

    testWidgets('a tap picks once, in the tap: $on', (tester) async {
      final phone = await _menu(tester, size);
      await _tapPicks(tester);
      await _open(tester);
      await _tapPicks(tester);
      await endPhone(tester, phone);
    });

    testWidgets('a drag out and back picks nothing: $on', (tester) async {
      final phone = await _menu(tester, size);
      final finger = await tester.startGesture(tester.getCenter(_row));
      for (final y in [36.0, 26.0, -61.0]) {
        await finger.moveBy(Offset(0, y));
        await tester.pump(_step);
      }
      await finger.up();
      await _noneThenOne(tester);
      await endPhone(tester, phone);
    });

    testWidgets('a drag sideways and back picks nothing: $on', (tester) async {
      final phone = await _menu(tester, size);
      final finger = await tester.startGesture(tester.getCenter(_row));
      for (final x in [kTouchSlop + 1, -kTouchSlop - 1]) {
        await finger.moveBy(Offset(x, 0));
        await tester.pump(_step);
      }
      await finger.up();
      await _noneThenOne(tester);
      await endPhone(tester, phone);
    });

    testWidgets('a cancelled touch picks nothing: $on', (tester) async {
      final phone = await _menu(tester, size);
      final finger = await tester.startGesture(tester.getCenter(_row));
      await tester.pump(_step);
      await finger.cancel();
      await _noneThenOne(tester);
      await endPhone(tester, phone);
    });

    for (final firstUp in [true, false]) {
      testWidgets('two fingers on the row pick nothing, the '
          '${firstUp ? 'first' : 'second'} lifted first: $on', (tester) async {
        final phone = await _menu(tester, size);
        final at = tester.getCenter(_row);
        final one = await tester.startGesture(at - const Offset(30, 0));
        final two = await tester.startGesture(at + const Offset(30, 0));
        await tester.pump(_step);
        await (firstUp ? one : two).up();
        await tester.pump(_step);
        expect(_picks, 0);
        await (firstUp ? two : one).up();
        expect(_picks, 0);
        await tester.pumpAndSettle();
        expect(_row, findsOne, reason: 'no tap, so the menu stays');
        await _noneThenOne(tester);
        await endPhone(tester, phone);
      });
    }

    testWidgets("held as another row's tap closes the menu, it picks nothing: "
        '$on', (tester) async {
      final phone = await _menu(tester, size);
      final held = await tester.startGesture(tester.getCenter(_row));
      await tester.tap(find.text('Mention a file'));
      await tester.pumpAndSettle();
      expect(_row, findsNothing);
      await held.up();
      await _noneThenOne(tester);
      await endPhone(tester, phone);
    });
  }

  testWidgets('after a drag and a right-click, Enter still picks once', (
    tester,
  ) async {
    final phone = await _menu(tester, const Size(390, 844));
    final finger = await tester.startGesture(tester.getCenter(_row));
    await finger.moveBy(const Offset(0, 40));
    await finger.moveBy(const Offset(0, -40));
    await finger.up();
    await tester.tap(_row, buttons: kSecondaryMouseButton);
    await tester.pumpAndSettle();
    expect(_picks, 0);
    Focus.of(tester.element(_row)).requestFocus();
    await tester.pump();
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(_picks, 1);
    await endPhone(tester, phone);
  });
}
