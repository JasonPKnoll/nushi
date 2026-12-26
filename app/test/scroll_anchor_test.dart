import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat_looks.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show GetChatItemsRequest;
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/transcript/items.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/scroll_anchor.dart';
import 'package:nushi/window/where_you_were.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'paged_chat.dart';
import 'transcript_scroll_fixture.dart';

// The transcript opens where it was read after a relaunch (ADR 0154): at
// the item that was at the view's top and as far into it, put back unseen
// once laid out, with no glide and no second build of its rows.

/// What a launch built of the transcript's rows: each row's first build,
/// and the builds again of one built before.
typedef _Builds = ({int first, int again});

/// The app on [paged]'s chat, picked as the last launch left it (or by
/// hand when nothing was kept), settled; and what it built of the rows.
Future<(Daemon, _Builds)> _launch(WidgetTester tester, PagedChat paged) async {
  viewport(tester, const Size(1400, 900));
  showDetails.value = false;
  final fake = FakeDaemon([paged.chat])..on(paged.answer);
  var first = 0;
  var again = 0;
  debugOnRebuildDirtyWidget = (e, builtOnce) {
    if (e.widget is! ItemView) return;
    builtOnce ? again++ : first++;
  };
  try {
    final d = await fake.connect(tester);
    if (d.selectedId == null) d.select(paged.chat.id);
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    return (d, (first: first, again: again));
  } finally {
    debugOnRebuildDirtyWidget = null;
  }
}

/// The app going to the back, as before an update quits it, then gone,
/// and the prefs read from `app.json` as the next launch reads them.
Future<void> _quit(WidgetTester tester, Daemon d) async {
  tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
  await tester.pump();
  tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
  await closeView(tester, d);
  final saved = readSaved();
  chatLooks.readFrom(saved);
  whereYouWere.readFrom(saved);
}

PagedChat _chat({int turns = 40}) => PagedChat(
  chat('c', 'claude', 'Plan the garden'),
  longChat('c', turns: turns),
);

void main() {
  setUpAll(loadFonts); // the real fonts, as the rows are sized for

  testWidgets('a chat read halfway up opens at the same line, unseen until '
      'it’s there, with no row built twice', (tester) async {
    final (d, atEnd) = await _launch(tester, _chat());
    final p = transcriptScroll(tester);
    p.jumpTo(p.maxScrollExtent * 0.6);
    await tester.pumpAndSettle();
    final left = anchorOf(d.chats['c']!)!;
    await _quit(tester, d);
    final kept = chatLooks.value['c']!.anchor!;
    expect(kept.item, left.item);
    expect(kept.dy, moreOrLessEquals(left.dy, epsilon: 0.05));

    final (again, builds) = await _launch(tester, _chat());
    expect(again.selectedId, 'c');
    final now = anchorOf(again.chats['c']!)!;
    expect(now.item, left.item);
    expect(now.dy, moreOrLessEquals(left.dy, epsilon: 0.5));
    expect(find.byType(JumpChip), findsOneWidget);
    // Every row built once: the restore lays out no row a second time,
    // and builds no more of them than an open at the end did.
    expect(builds.again, 0, reason: '$builds against $atEnd at the end');
    expect(builds.first, atEnd.first);
    await closeView(tester, again);
  }, variant: onMac);

  testWidgets('a chat left at its end opens at its end, following it', (
    tester,
  ) async {
    final (d, _) = await _launch(tester, _chat());
    await _quit(tester, d);
    expect(chatLooks.value['c']?.anchor, isNull);

    final (again, _) = await _launch(tester, _chat());
    final p = transcriptScroll(tester);
    expect(p.pixels, p.maxScrollExtent);
    expect(find.byType(JumpChip), findsNothing);
    await closeView(tester, again);
  }, variant: onMac);

  testWidgets('an anchor above what the chat opens with is paged to', (
    tester,
  ) async {
    final paged = _chat(turns: 60); // 650 or so items, past a recent part
    const item = 'c-u3'; // a message of the fourth turn
    chatLooks.value = {'c': const KeptLook(anchor: ScrollAnchor(item, 12, 0))};
    whereYouWere.value = const Where(chat: 'c');

    final (d, _) = await _launch(tester, paged);
    expect(paged.asked.whereType<GetChatItemsRequest>(), isNotEmpty);
    expect(anchorOf(d.chats['c']!)!.item, item);
    expect(find.byType(JumpChip), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on the Mac an anchor further up than one page reaches is '
      'paged to until it comes', (tester) async {
    final paged = _chat(turns: 60)..reach = 150;
    const item = 'c-u3';
    chatLooks.value = {'c': const KeptLook(anchor: ScrollAnchor(item, 12, 0))};
    whereYouWere.value = const Where(chat: 'c');

    final (d, _) = await _launch(tester, paged);
    expect(paged.pages.length, greaterThan(1));
    expect(anchorOf(d.chats['c']!)!.item, item);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an anchor gone since (a rewind) opens at the end', (
    tester,
  ) async {
    for (final turns in [10, 60]) {
      final paged = _chat(turns: turns);
      chatLooks.value = {
        'c': const KeptLook(anchor: ScrollAnchor('gone', 0, 0)),
      };
      whereYouWere.value = const Where(chat: 'c');
      final (d, _) = await _launch(tester, paged);
      final p = transcriptScroll(tester);
      expect(p.pixels, p.maxScrollExtent, reason: '$turns turns');
      expect(find.byType(JumpChip), findsNothing);
      await closeView(tester, d);
    }
  }, variant: onMac);

  testWidgets('an anchor on an item drawn no longer (its turn stayed quiet) '
      'opens at the end', (tester) async {
    for (final turns in [10, 60]) {
      final paged = _chat(turns: turns);
      paged.items.last.quiet = true;
      chatLooks.value = {
        'c': KeptLook(anchor: ScrollAnchor(paged.items.last.id, 0, 0)),
      };
      whereYouWere.value = const Where(chat: 'c');
      final (d, _) = await _launch(tester, paged);
      final p = transcriptScroll(tester);
      expect(p.pixels, p.maxScrollExtent, reason: '$turns turns');
      expect(anchorOf(d.chats['c']!), isNull, reason: 'placed, so it shows');
      expect(paged.asked.whereType<GetChatItemsRequest>(), isEmpty);
      await closeView(tester, d);
    }
  }, variant: onMac);

  // An update's relaunch onto a chat read halfway up with a subagent's
  // pane open: before, nothing picked; after, the chat as it was left.
  renderTest('the relaunch, before and after', (tester) async {
    sidebarHidden.value = false;
    final (d, _) = await _launch(tester, _chat());
    viewport(tester, const Size(1700, 1000), brightness: Brightness.dark);
    showDetails.value = true;
    d.chats['c']!.pane.value = 'c-sa30';
    await tester.pumpAndSettle();
    final p = transcriptScroll(tester);
    p.jumpTo(p.maxScrollExtent * 0.55);
    await tester.pumpAndSettle();
    await _quit(tester, d);
    final saved = readSaved();

    // As a launch read nothing kept, before.
    chatLooks.value = {};
    whereYouWere.value = null;
    viewport(tester, const Size(1700, 1000), brightness: Brightness.dark);
    final fake = FakeDaemon([_chat().chat])..on(_chat().answer);
    final before = await fake.connect(tester);
    await tester.pumpWidget(NushiApp(daemon: before));
    await tester.pumpAndSettle();
    expect(before.selectedId, isNull);
    await render(tester, find.byType(NushiApp), 'before-relaunch');
    await closeView(tester, before);

    chatLooks.readFrom(saved);
    whereYouWere.readFrom(saved);
    final (after, _) = await _launch(tester, _chat());
    viewport(tester, const Size(1700, 1000), brightness: Brightness.dark);
    await tester.pumpAndSettle();
    expect(after.chats['c']!.pane.value, 'c-sa30');
    await render(tester, find.byType(NushiApp), 'after-relaunch');
    await closeView(tester, after);
  }, variant: onMac);

  test('an anchor reads only what it wrote', () {
    const a = ScrollAnchor('item-9', 31.25, 240);
    expect(ScrollAnchor.read(a.json), const ScrollAnchor('item-9', 31.3, 240));
    expect(ScrollAnchor.read({'item': '', 'dy': 1, 'items': 2}), isNull);
    expect(ScrollAnchor.read({'item': 'x', 'dy': -1, 'items': 2}), isNull);
    expect(
      ScrollAnchor.read({'item': 'x', 'dy': 1, 'items': 99999})!.items,
      ScrollAnchor.mostItems,
    );
    expect(ScrollAnchor.read('wrong'), isNull);
  });
}
