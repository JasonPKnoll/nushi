// A touch outside a focused text field in a phone's browser, where the
// framework itself lets go of the field on the touch's press (kIsWeb): a
// scroll closed the keyboard. The phone's TouchOutside lets go on a tap's
// lift only (touch_outside.dart).
// Run with: flutter test --platform chrome test/web
@TestOn('browser')
library;

import 'package:flutter/gestures.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/touch_outside.dart';

/// A list to scroll over a field with the focus, as the chat has them.
Future<FocusNode> _typing(WidgetTester tester, {required bool phone}) async {
  final focus = FocusNode();
  addTearDown(focus.dispose);
  final page = Scaffold(
    body: Column(
      children: [
        Expanded(
          child: ListView(
            children: [
              for (var i = 0; i < 40; i++)
                SizedBox(height: 40, child: Text('Answer $i')),
            ],
          ),
        ),
        TextField(focusNode: focus),
      ],
    ),
  );
  await tester.pumpWidget(
    MaterialApp(home: phone ? TouchOutside(child: page) : page),
  );
  focus.requestFocus();
  await tester.pump();
  expect(focus.hasFocus, isTrue);
  return focus;
}

/// A finger down on answer [i].
Future<TestGesture> _touch(WidgetTester tester, int i) =>
    tester.startGesture(tester.getCenter(find.text('Answer $i')));

/// An iPhone's Safari.
final _iPhone = TargetPlatformVariant.only(TargetPlatform.iOS);

void main() {
  testWidgets("the framework's own rule: a scroll lets go of the field", (
    tester,
  ) async {
    final focus = await _typing(tester, phone: false);
    await tester.drag(find.text('Answer 3'), const Offset(0, -200));
    await tester.pump();
    expect(focus.hasFocus, isFalse);
  }, variant: _iPhone);

  testWidgets("the phone's: a scroll keeps the field", (tester) async {
    final focus = await _typing(tester, phone: true);
    await tester.drag(find.text('Answer 3'), const Offset(0, -200));
    await tester.pump();
    expect(find.text('Answer 3'), findsNothing, reason: 'scrolled');
    expect(focus.hasFocus, isTrue);
  }, variant: _iPhone);

  testWidgets("the phone's: a tap lets go as the finger lifts", (tester) async {
    final focus = await _typing(tester, phone: true);
    final finger = await tester.startGesture(
      tester.getCenter(find.text('Answer 3')),
    );
    await tester.pump();
    expect(focus.hasFocus, isTrue);
    await finger.up();
    await tester.pump();
    expect(focus.hasFocus, isFalse);
  }, variant: _iPhone);

  testWidgets("the phone's: a mouse's press lets go at once", (tester) async {
    final focus = await _typing(tester, phone: true);
    final mouse = await tester.startGesture(
      tester.getCenter(find.text('Answer 3')),
      kind: PointerDeviceKind.mouse,
    );
    await tester.pump();
    expect(focus.hasFocus, isFalse);
    await mouse.up();
  }, variant: _iPhone);

  testWidgets("the phone's: a scroll back to where it began keeps the field", (
    tester,
  ) async {
    final focus = await _typing(tester, phone: true);
    final finger = await _touch(tester, 5);
    await finger.moveBy(const Offset(0, -60));
    await finger.moveBy(const Offset(0, 58));
    await finger.up();
    await tester.pump();
    expect(focus.hasFocus, isTrue);

    // The next touch is judged afresh.
    await tester.tap(find.text('Answer 3'));
    await tester.pump();
    expect(focus.hasFocus, isFalse);
  }, variant: _iPhone);

  testWidgets("the phone's: a tap may waver within the slop", (tester) async {
    final focus = await _typing(tester, phone: true);
    final finger = await _touch(tester, 5);
    await finger.moveBy(const Offset(0, kTouchSlop - 1));
    await finger.moveBy(const Offset(0, -kTouchSlop));
    await finger.up();
    await tester.pump();
    expect(focus.hasFocus, isFalse);
  }, variant: _iPhone);

  testWidgets("the phone's: a cancelled touch keeps the field, and the tap "
      'after it lets go', (tester) async {
    final focus = await _typing(tester, phone: true);
    final finger = await _touch(tester, 5);
    await finger.cancel();
    await tester.pump();
    expect(focus.hasFocus, isTrue);
    await tester.tap(find.text('Answer 3'));
    await tester.pump();
    expect(focus.hasFocus, isFalse);
  }, variant: _iPhone);

  for (final firstUp in [true, false]) {
    testWidgets("the phone's: two fingers are no tap, the "
        '${firstUp ? 'first' : 'second'} lifted first', (tester) async {
      final focus = await _typing(tester, phone: true);
      final one = await _touch(tester, 3);
      final two = await _touch(tester, 7);
      await (firstUp ? one : two).up();
      await tester.pump();
      expect(focus.hasFocus, isTrue);
      await (firstUp ? two : one).up();
      await tester.pump();
      expect(focus.hasFocus, isTrue);
      await tester.tap(find.text('Answer 3'));
      await tester.pump();
      expect(focus.hasFocus, isFalse, reason: 'one finger again');
    }, variant: _iPhone);
  }

  testWidgets("the phone's: a finger resting on the field makes another's "
      'touch no tap', (tester) async {
    final focus = await _typing(tester, phone: true);
    final resting = await tester.startGesture(
      tester.getCenter(find.byType(TextField)),
    );
    await tester.tap(find.text('Answer 3'));
    await tester.pump();
    expect(focus.hasFocus, isTrue);
    await resting.cancel();
    await tester.tap(find.text('Answer 3'));
    await tester.pump();
    expect(focus.hasFocus, isFalse);
  }, variant: _iPhone);

  testWidgets("the phone's: a tap on another field moves the focus there", (
    tester,
  ) async {
    final from = FocusNode();
    final to = FocusNode();
    addTearDown(from.dispose);
    addTearDown(to.dispose);
    await tester.pumpWidget(
      MaterialApp(
        home: TouchOutside(
          child: Scaffold(
            body: Column(
              children: [
                TextField(focusNode: from),
                TextField(focusNode: to),
              ],
            ),
          ),
        ),
      ),
    );
    from.requestFocus();
    await tester.pump();
    await tester.tap(find.byType(TextField).last);
    await tester.pump();
    expect(from.hasFocus, isFalse);
    expect(to.hasFocus, isTrue);
  }, variant: _iPhone);

  testWidgets("the phone's: a pen's press lets go at once", (tester) async {
    final focus = await _typing(tester, phone: true);
    final pen = await tester.startGesture(
      tester.getCenter(find.text('Answer 3')),
      kind: PointerDeviceKind.stylus,
    );
    await tester.pump();
    expect(focus.hasFocus, isFalse);
    await pen.up();
  }, variant: _iPhone);
}
