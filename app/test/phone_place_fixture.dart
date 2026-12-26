import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/transcript/items.dart' show ItemView;
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/scroll_anchor.dart';
import 'package:nushi/transcript/transcript.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'paged_chat.dart';
import 'transcript_scroll_fixture.dart';

// A long invented chat on the phone, read some screens up, left for the
// chats and opened again (ADR 0154).

const chatTitle = 'Plan the garden';

/// The phone on a long chat, and what comes in to it.
class Reading {
  new(this.tester, this.phone, this.fake, this.paged);

  final WidgetTester tester;
  final Phone phone;
  final FakeDaemon fake;
  final PagedChat paged;
  int _seq = 0;

  Future<void> open([String title = chatTitle]) async {
    await tester.tap(find.text(title));
    await tester.pumpAndSettle();
  }

  Future<void> back() async {
    await tester.tap(find.bySemanticsLabel('Back').first);
    await tester.pumpAndSettle();
  }

  /// Up by [screens], as a finger goes.
  Future<void> up(double screens) async {
    final list = tester.getRect(find.byType(SelectionArea));
    for (var i = 0; i < screens * 2; i++) {
      await tester.dragFrom(list.center, Offset(0, list.height / 2));
      await tester.pumpAndSettle();
    }
  }

  /// [it] comes in last.
  void comes(Item it) {
    paged.items.add(it);
    _tell(it, paged.items.length - 1, append: false);
  }

  /// [text] is streamed onto the last item.
  void streams(String text) {
    final last = paged.items.last;
    paged.items.last = last.deepCopy()..text = last.text + text;
    _tell(
      Item(id: last.id, kind: last.kind, text: text),
      paged.items.length - 1,
      append: true,
    );
  }

  /// The agent asks and waits on an answer.
  void waits() {
    paged.chat.status = ChatStatus(busy: true, waiting: true);
    fake.emit(
      EventsResponse(
        chatId: paged.chat.id,
        seq: Int64(++_seq),
        status: paged.chat.status,
      ),
    );
  }

  /// The chat is rewound to before [id].
  void cut(String id) {
    paged.items.removeRange(
      paged.items.indexWhere((it) => it.id == id),
      paged.items.length,
    );
    fake.emit(
      EventsResponse(chatId: paged.chat.id, seq: Int64(++_seq), cut: id),
    );
  }

  void _tell(Item it, int index, {required bool append}) => fake.emit(
    EventsResponse(
      chatId: paged.chat.id,
      seq: Int64(++_seq),
      item: ItemEvent(item: it, index: index, append: append),
    ),
  );

  /// The keyboard over the bottom [height], as the browser reports it.
  Future<void> keyboard(double height) async {
    phone.platform.keyboard.value = height;
    await tester.pumpAndSettle();
  }

  /// The first message or step whose top shows, and how far down the list.
  (String, double) get line {
    final e = firstShownItem(tester);
    final id = (e.widget as ItemView).item.id;
    return (id, down(id)!);
  }

  /// The item whose entry the chat's place is kept by.
  String get place => keptAnchor[phone.daemon!.chats['c']!]!.item;

  /// How far down the list [id]'s message or step is, whatever the screen
  /// around the list does; null while it isn't built.
  double? down(String id) {
    final it = find.byWidgetPredicate((w) => w is ItemView && w.item.id == id);
    if (it.evaluate().isEmpty) return null;
    final list = tester.renderObject(find.byType(SelectionArea).first);
    return tester
        .renderObject<RenderBox>(it.first)
        .localToGlobal(Offset.zero, ancestor: list)
        .dy;
  }

  /// Whether the list can be seen, not filling in to where it was.
  bool get seen =>
      _list.evaluate().isNotEmpty &&
      tester
              .widget<Opacity>(
                find
                    .ancestor(of: _list.first, matching: find.byType(Opacity))
                    .first,
              )
              .opacity ==
          1;

  final Finder _list = find.descendant(
    of: find.byType(Transcript),
    matching: find.byType(SingleChildScrollView),
  );

  /// Opens the chat a frame at a time: [id] is [at] down the list in every
  /// frame that shows it, and that is soon.
  Future<void> opensAt(String id, double at) async {
    await tester.tap(find.text(chatTitle));
    var unseen = 0;
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(milliseconds: 16));
      if (!seen) {
        unseen++;
      } else {
        expect(down(id), moreOrLessEquals(at, epsilon: 1), reason: 'frame $i');
      }
    }
    expect(unseen, lessThan(12), reason: 'frames');
    await tester.pumpAndSettle();
    expect(down(id), moreOrLessEquals(at, epsilon: 1));
    expect(find.byType(JumpChip), findsOneWidget);
  }

  /// The next frames, every one that shows the list showing its latest.
  Future<void> showsLatest() async {
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(milliseconds: 16));
      if (!seen) continue;
      final p = transcriptScroll(tester);
      expect(p.pixels, p.maxScrollExtent, reason: 'frame $i');
    }
    await tester.pumpAndSettle();
    atLatest();
  }

  /// That the chat shows its latest, following it.
  void atLatest() {
    final p = transcriptScroll(tester);
    expect(p.pixels, p.maxScrollExtent);
    expect(seen, isTrue);
    expect(find.byType(JumpChip), findsNothing);
  }

  /// Leaves the chat three screens up, let go for others: where it was
  /// read, no request counted yet; [atTop], a message's first line at the
  /// list's top.
  Future<(String, double)> letGo({bool atTop = false}) async {
    await up(3);
    if (atTop) {
      final p = transcriptScroll(tester);
      p.jumpTo(p.pixels + line.$2 + 1);
      await tester.pumpAndSettle();
    }
    final read = line;
    await back();
    for (var i = 0; i < Daemon.keptChats; i++) {
      await open('Other $i');
      await back();
    }
    expect(phone.daemon!.chats['c']!.items, isEmpty);
    paged.asked.clear();
    return read;
  }

  /// Opens the chat let go ([letGo]) after more came in than it had, [last]
  /// at its end, the page to its place asked for and held: complete it to
  /// let it in.
  Future<Completer<void>> opensHeld({List<Item> last = const []}) async {
    paged.items
      ..addAll(longChat('n', turns: 12))
      ..addAll(last);
    final page = heldPage();
    await tester.tap(find.text(chatTitle));
    await runs();
    return page;
  }

  /// Leaves the chat three screens up, its items kept, and opens it again
  /// once the link was lost and is back: at its place, on what it had, the
  /// chat's fresh copy asked for and held.
  Future<(String, double, Completer<void>)> opensCached() async {
    await up(3);
    final (id, at) = line;
    await back();
    await link(up: false);
    await link(up: true);
    await tester.pumpAndSettle();
    final chat = phone.daemon!.chats['c']!;
    expect(chat.loaded, isFalse);
    expect(chat.items, isNotEmpty);
    paged.asked.clear();
    final fresh = paged.holdChat = Completer<void>();
    await opensAt(id, at);
    expect(chat.loaded, isFalse);
    return (id, at, fresh);
  }

  /// What the pages asked for from now on wait for.
  Completer<void> heldPage() => paged.hold = Completer<void>();

  /// [frames] frames, whether or not anything still moves.
  Future<void> runs([int frames = 40]) async {
    for (var i = 0; i < frames; i++) {
      await tester.pump(const Duration(milliseconds: 16));
    }
  }

  /// The link to the computer comes back, or is lost.
  Future<void> link({required bool up}) async {
    final daemon = phone.daemon!;
    fake.down = !up;
    unawaited(daemon.ping());
    await tester.pump(const Duration(milliseconds: 100));
    expect(daemon.connected, up);
  }

  void moreTurns() => longChat('n', turns: 3).forEach(comes);

  Iterable<GetChatItemsRequest> get pages => paged.pages;
}

/// The phone with the long chat open; [still], with Reduce Motion on.
Future<Reading> readChat(WidgetTester tester, {bool still = true}) async {
  final paged = PagedChat(
    chat('c', 'claude', chatTitle),
    longChat('c', turns: 40),
  );
  final fake = FakeDaemon([
    paged.chat,
    for (var i = 0; i < 8; i++) chat('o$i', 'claude', 'Other $i', age: i + 1),
  ])..on(paged.answer);
  final phone = await startPhone(tester, fake, still: still);
  final r = Reading(tester, phone, fake, paged);
  await r.open();
  return r;
}
