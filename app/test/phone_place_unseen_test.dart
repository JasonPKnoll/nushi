// A chat put back at its kept place on the phone while it can't be seen yet
// (ADR 0154): what it hides takes no finger, key or focus, and a prompt
// that comes meanwhile shows it at once.

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/rail.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'phone_chat_fixture.dart';
import 'phone_place_fixture.dart';
import 'transcript_scroll_fixture.dart';

final Finder _yes = find.widgetWithText(Button, 'Yes');

List<AnswerPermissionRequest> _answers(Reading r) => [
  ...r.fake.calls.whereType<AnswerPermissionRequest>(),
];

void main() {
  setUpAll(loadFonts);

  testWidgets('what the list holds takes no tap, long press, focus or key '
      'until it is seen, then a tap once', (tester) async {
    final semantics = tester.ensureSemantics();
    final r = await readChat(tester);
    r.fake.on(
      (i) => i is AnswerPermissionRequest ? AnswerPermissionResponse() : null,
    );
    await r.letGo();
    r.paged.reach = 24; // its page won't bring the place: at its latest
    final page = await r.opensHeld(last: [fernPermission()]);

    // Over the prompt's button, where the hidden list has it: at once, and
    // under the skeleton once that shows.
    for (var i = 0; i < 2; i++) {
      final p = transcriptScroll(tester);
      p.jumpTo(p.maxScrollExtent);
      await r.runs();
      expect(r.seen, isFalse);
      expect(_yes, findsOne);
      expect(_yes.hitTestable(), findsNothing);
      final at = tester.getCenter(_yes);
      await tester.tapAt(at);
      await tester.longPressAt(at - const Offset(0, 120));
      await r.runs(4);
      expect(find.text('Copy'), findsNothing);
      final focus = Focus.of(tester.element(find.text('Yes')))..requestFocus();
      await r.runs(2);
      expect(focus.hasFocus, isFalse);
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      expect(find.semantics.byLabel('Yes'), findsNothing);
      await r.runs();
    }
    expect(_answers(r), isEmpty);
    // The box under it takes words all the while.
    await tester.enterText(find.byType(TextField).last, 'And the hedge?');
    expect(find.text('And the hedge?'), findsOne);

    page.complete();
    await r.showsLatest();
    expect(_answers(r), isEmpty, reason: 'nothing pressed comes later');
    await tester.pump(Settled.wait);
    await tester.tap(_yes);
    await tester.pumpAndSettle();
    expect(_answers(r).single.optionId, 'y');
    semantics.dispose();
    await endPhone(tester, r.phone);
  });

  testWidgets('pressed the moment it opens, before the skeleton shows, it '
      'takes nothing', (tester) async {
    final r = await readChat(tester);
    await r.letGo();
    r.paged
      ..reach = 24
      ..items.addAll([...longChat('n', turns: 12), fernPermission()]);
    r.heldPage();
    await tester.tap(find.text(chatTitle));
    var tried = 0;
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 16));
      if (_yes.evaluate().isEmpty || r.seen) continue;
      final p = transcriptScroll(tester);
      p.jumpTo(p.maxScrollExtent);
      await tester.tapAt(tester.getCenter(_yes));
      tried++;
    }
    expect(tried, greaterThan(3));
    await tester.pump(Settled.most);
    await tester.tapAt(tester.getCenter(_yes));
    await tester.pump();
    expect(_answers(r), isEmpty);
    await endPhone(tester, r.phone);
  });

  // The agent asks as the page to the place is on its way.
  for (final (what, prompt, control) in [
    ('permission', fernPermission(), _yes),
    ('question', fernQuestion(), find.text('Wait for the next run')),
  ]) {
    testWidgets('a $what that comes meanwhile shows at once, and the page '
        'coming late moves nothing', (tester) async {
      final r = await readChat(tester);
      r.fake.on(
        (i) => i is AnswerPermissionRequest ? AnswerPermissionResponse() : null,
      );
      final (id, _) = await r.letGo();
      final page = await r.opensHeld();
      expect(r.seen, isFalse);
      r
        ..comes(prompt)
        ..waits();
      await r.runs(3);
      r.atLatest();
      // An arriving prompt shows before its buttons take a tap.
      final list = tester.getRect(find.byType(SelectionArea));
      expect(list.contains(tester.getCenter(control)), isTrue);
      expect(r.pages, hasLength(1));
      expect(page.isCompleted, isFalse);
      await tester.pump(Settled.wait);
      expect(control.hitTestable(), findsOne);
      await tester.tap(control);
      await r.runs();
      if (what == 'permission') {
        final answer = _answers(r).single;
        expect(answer.itemId, prompt.id);
        expect(answer.optionId, 'y');
      } else {
        expect(find.text('“Wait for the next run”'), findsOne);
        expect(r.fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
      }
      expect(page.isCompleted, isFalse);
      r.atLatest();

      // The page brings the place after all: it isn't gone to.
      page.complete();
      await r.showsLatest();
      expect(
        r.phone.daemon!.chats['c']!.items.map((it) => it.id),
        contains(id),
      );
      expect(r.pages, hasLength(1));
      await endPhone(tester, r.phone);
    });
  }

  testWidgets('a prompt the chat is found to wait on as it loads asks for no '
      'page', (tester) async {
    final r = await readChat(tester);
    await r.letGo();
    r.paged.items.addAll([...longChat('n', turns: 12), fernPermission()]);
    r.fake.on((i) {
      if (i is GetChatRequest) r.paged.chat.status = fernWaits();
      return null;
    });
    r.heldPage();
    await tester.tap(find.text(chatTitle));
    await r.showsLatest();
    expect(r.pages, isEmpty);
    await endPhone(tester, r.phone);
  });

  testWidgets('a prompt that comes as the reader reads leaves them where they '
      'are, with the way to it', (tester) async {
    final r = await readChat(tester);
    await r.up(3);
    final (id, at) = r.line;
    await r.back();
    await r.opensAt(id, at);
    r
      ..comes(fernPermission())
      ..waits();
    await r.runs();
    expect(r.down(id), moreOrLessEquals(at, epsilon: 1));
    expect(find.byType(JumpChip), findsOne);
    await endPhone(tester, r.phone);
  });

  testWidgets('a pin picked meanwhile is gone to, and stays', (tester) async {
    final r = await readChat(tester);
    await r.letGo();
    final page = await r.opensHeld();
    r.phone.daemon!.chats['c']!.pinnedMessages = ['n-a10'];
    r.streams('.');
    await r.runs(2);
    expect(r.seen, isFalse);
    tester.widget<Rail>(find.byType(Rail)).onPick('n-a10');
    await r.runs(4);
    page.complete();
    await tester.pumpAndSettle(const Duration(milliseconds: 16));
    expect(r.seen, isTrue);
    expect(r.down('n-a10'), inInclusiveRange(0, 40));
    await endPhone(tester, r.phone);
  });
}
