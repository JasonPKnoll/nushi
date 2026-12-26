// Where a chat was read on the phone, scrolled up, as it's opened again
// from the chats: the same line at the same height, whatever came in below
// or however the screen changed meanwhile (ADR 0154).

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/transcript/jump_chip.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'phone_place_fixture.dart';

void main() {
  setUpAll(loadFonts);

  final changes = <String, void Function(Reading)>{
    'nothing came in': (r) {},
    'three turns came in below': (r) => r.moreTurns(),
    'the last answer went on': (r) {
      for (var i = 0; i < 20; i++) {
        r.streams('\n\nParagraph $i of what the beds need this spring.');
      }
    },
    'a fresh snapshot came with more': (r) {
      r.paged.items.addAll(longChat('n', turns: 3));
      r.phone.daemon!.chats['c']!.stale!();
    },
  };
  for (final MapEntry(key: name, value: change) in changes.entries) {
    testWidgets('read three screens up, it opens at the same line after '
        '$name', (tester) async {
      final r = await readChat(tester);
      await r.up(3);
      final (id, at) = r.line;
      final asked = r.pages.length;
      await r.back();
      change(r);
      await tester.pumpAndSettle();
      await r.opensAt(id, at);
      expect(r.pages, hasLength(asked), reason: 'no page of its own');
      await tester.tap(find.byType(JumpChip));
      await tester.pumpAndSettle();
      r.atLatest();
      await endPhone(tester, r.phone);
    });
  }

  testWidgets('with motion too, it opens there with no glide', (tester) async {
    final r = await readChat(tester, still: false);
    await r.up(3);
    final (id, at) = r.line;
    await r.back();
    r.moreTurns();
    await tester.pumpAndSettle();
    await r.opensAt(id, at);
    await endPhone(tester, r.phone);
  });

  testWidgets('left with the keyboard up and a draft, it opens at the same '
      'line without the keyboard, the draft in the box', (tester) async {
    final r = await readChat(tester);
    await r.up(3);
    await tester.enterText(find.byType(TextField).last, 'And the hedge?');
    await r.keyboard(336);
    final (id, at) = r.line;
    await r.back();
    await r.keyboard(0);
    r.moreTurns();
    await tester.pumpAndSettle();
    await r.opensAt(id, at);
    expect(find.text('And the hedge?'), findsOneWidget);
    await endPhone(tester, r.phone);
  });

  testWidgets('while it is read, the keyboard and what comes in move '
      'nothing', (tester) async {
    final r = await readChat(tester);
    await r.up(3);
    final (id, at) = r.line;
    for (final height in [336.0, 0.0]) {
      await r.keyboard(height);
      expect(r.down(id), moreOrLessEquals(at, epsilon: 0.01));
    }
    for (var i = 0; i < 20; i++) {
      r.streams('\n\nParagraph $i of what the beds need this spring.');
      await tester.pump();
      expect(r.down(id), moreOrLessEquals(at, epsilon: 0.01));
    }
    r.moreTurns();
    await tester.pumpAndSettle();
    expect(r.down(id), moreOrLessEquals(at, epsilon: 0.01));
    await endPhone(tester, r.phone);
  });

  testWidgets('left again while it fills in, the place is kept', (
    tester,
  ) async {
    final r = await readChat(tester);
    await r.up(6);
    final (id, at) = r.line;
    await r.back();
    r.moreTurns();
    await tester.tap(find.text(chatTitle));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 16));
    expect(r.seen, isFalse);
    await r.back();
    await r.opensAt(id, at);
    await endPhone(tester, r.phone);
  });

  final latest = <String, Future<void> Function(Reading)>{
    'it needs you': (r) async {
      await r.up(3);
      await r.back();
      r.waits();
    },
    'it was left at its latest': (r) async {
      await r.back();
      r.moreTurns();
    },
    'what was read is gone': (r) async {
      await r.up(3);
      await r.back();
      r.cut(r.phone.daemon!.chats['c']!.items[4].id);
    },
  };
  for (final MapEntry(key: why, value: leave) in latest.entries) {
    testWidgets('it opens at its latest when $why', (tester) async {
      final r = await readChat(tester);
      await leave(r);
      await tester.pumpAndSettle();
      await r.open();
      r.atLatest();
      await endPhone(tester, r.phone);
    });
  }
}
