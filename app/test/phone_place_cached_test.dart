// A chat opened on the phone at its kept place on the items it still had,
// as its fresh copy is on its way (ADR 0154): the copy may have gone on
// past the place, or never come.

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/scroll_anchor.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'phone_place_fixture.dart';
import 'transcript_scroll_fixture.dart';

void main() {
  setUpAll(loadFonts);

  /// The next frames, every one that shows the list showing [id] [at] down
  /// it.
  Future<void> staysAt(Reading r, String id, double at) async {
    for (var i = 0; i < 60; i++) {
      await r.runs(1);
      if (!r.seen) continue;
      expect(r.down(id), moreOrLessEquals(at, epsilon: 1), reason: 'frame $i');
    }
    expect(r.seen, isTrue);
  }

  testWidgets('a copy that went on past the place takes one page to it, and '
      'the line stays', (tester) async {
    final r = await readChat(tester);
    final (id, at, fresh) = await r.opensCached();
    r.paged.items.addAll(longChat('n', turns: 40));
    fresh.complete();
    await staysAt(r, id, at);
    expect(r.pages.single.through, isNotEmpty);
    expect(find.byType(JumpChip), findsOne);
    await endPhone(tester, r.phone);
  });

  testWidgets('a copy that went on past what a page reaches shows its '
      'latest', (tester) async {
    final r = await readChat(tester);
    final (_, _, fresh) = await r.opensCached();
    r.paged
      ..reach = 24
      ..items.addAll(longChat('n', turns: 40));
    fresh.complete();
    await r.runs(2);
    await r.showsLatest();
    expect(r.pages, hasLength(1));
    await endPhone(tester, r.phone);
  });

  testWidgets('a copy that has the place shows it in every frame', (
    tester,
  ) async {
    final r = await readChat(tester);
    final (id, at, fresh) = await r.opensCached();
    r.paged.items.addAll(longChat('n', turns: 3));
    fresh.complete();
    for (var i = 0; i < 40; i++) {
      await r.runs(1);
      expect(r.seen, isTrue, reason: 'frame $i');
      expect(r.down(id), moreOrLessEquals(at, epsilon: 1), reason: 'frame $i');
    }
    expect(r.pages, isEmpty);
    await endPhone(tester, r.phone);
  });

  final moved = <String, Future<void> Function(Reading)>{
    'scrolled on': (r) => r.up(0.5),
    'gone to its latest': (r) async {
      await r.tester.tap(find.byType(JumpChip));
      await r.tester.pumpAndSettle();
      r.atLatest();
    },
  };
  for (final MapEntry(key: how, value: move) in moved.entries) {
    testWidgets('$how before the copy came, the reader is not taken back', (
      tester,
    ) async {
      final r = await readChat(tester);
      final (_, _, fresh) = await r.opensCached();
      await move(r);
      r.paged.items.addAll(longChat('n', turns: 40));
      fresh.complete();
      for (var i = 0; i < 40; i++) {
        await r.runs(1);
        expect(r.seen, isTrue, reason: 'frame $i');
      }
      expect(r.pages.where((p) => p.through.isNotEmpty), isEmpty);
      if (how == 'gone to its latest') r.atLatest();
      await endPhone(tester, r.phone);
    });
  }

  testWidgets('with no copy to be had, what it had stays there to read, and '
      'the place holds for the copy that comes', (tester) async {
    final r = await readChat(tester);
    r.paged.failChat = true;
    final (id, at, fresh) = await r.opensCached();
    fresh.complete();
    await staysAt(r, id, at);
    r.paged
      ..failChat = false
      ..items.addAll(longChat('n', turns: 40));
    await tester.pump(const Duration(seconds: 3)); // tried again
    await staysAt(r, id, at);
    expect(r.phone.daemon!.chats['c']!.loaded, isTrue);
    expect(r.pages.single.through, isNotEmpty);
    await endPhone(tester, r.phone);
  });

  testWidgets('the place gone from what it had, it shows its latest while '
      'the link is down', (tester) async {
    final r = await readChat(tester);
    await r.up(3);
    await r.back();
    await r.link(up: false);
    await tester.pump(const Duration(seconds: 1));
    final chat = r.phone.daemon!.chats['c']!..unload();
    final place = keptAnchor[chat]!.item;
    chat.items.removeWhere((it) => it.id == place);
    await tester.tap(find.text(chatTitle));
    await r.runs();
    expect(r.phone.daemon!.connected, isFalse);
    expect(r.seen, isTrue);
    final p = transcriptScroll(tester);
    expect(p.pixels, p.maxScrollExtent);
    await endPhone(tester, r.phone);
  });
}
