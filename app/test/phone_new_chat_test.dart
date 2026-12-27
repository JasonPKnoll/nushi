// The phone's New chat screen: what it opens on, picking an agent and a
// folder, Start chat in reach on every screen, and each way a start ends
// (its chat, a failure, no to the folder's code, back). What it looks
// like: phone_new_chat_renders_test.dart.
import 'dart:async';

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart' show Button, ToastCard;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/phone/start_bar.dart';
import 'package:nushi/phone/start_failure.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';
import 'new_chat_fixture.dart';

/// A daemon whose starts give the chat `new`.
FakeDaemon _fake([List<Chat>? chats]) =>
    FakeDaemon(chats ?? usualChats())
      ..answer = (input) =>
          input is StartChatRequest ? StartChatResponse(chatId: 'new') : null;

/// [_fake], its folders bringing [folderRuns] nobody trusted.
FakeDaemon _untrusted() => _fake()
  ..on(
    (input) => switch (input) {
      CheckFolderRequest() => CheckFolderResponse(key: 'k', runs: folderRuns),
      TrustFolderRequest() => TrustFolderResponse(),
      _ => null,
    },
  );

Future<void> _start(WidgetTester tester) async {
  await tester.tap(find.text('Start chat'));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('opens on the last agent and folder, the agents first: one tap '
      'starts, and opens its chat once', (tester) async {
    final fake = _fake();
    final phone = await openNewChat(tester, fake);
    expect(pickedRows(tester), ['Claude', 'shed']);
    expect(barSays(tester), 'Claude in /Users/me/shed');
    expect(
      tester.getRect(find.text('Agent')).top,
      lessThan(tester.getRect(find.text('Folder')).top),
    );
    await _start(tester);
    expect(fake.started.single.agent, 'claude');
    expect(fake.started.single.folder, shed);
    expect(newChatShown, findsNothing);
    expect(tester.widget<ChatScreen>(find.byType(ChatScreen)).chat.id, 'new');
    // Back from it is the chats, not New chat again.
    expect(phone.platform.back(), isTrue);
    await tester.pumpAndSettle();
    expect(find.text('Chats'), findsOne);
    expect(find.byType(ChatScreen), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('folders of one name are told apart by their paths, and the '
      'bar follows what is picked', (tester) async {
    final fake = _fake();
    final phone = await openNewChat(tester, fake);
    expect(choice('seeds'), findsNWidgets(2));
    await pickRow(tester, 'seeds', '/Users/me/play');
    await pickRow(tester, 'Codex');
    expect(pickedRows(tester), ['Codex', 'seeds']);
    expect(barSays(tester), 'Codex in /Users/me/play/seeds');
    await _start(tester);
    expect(fake.started.single.agent, 'codex');
    expect(fake.started.single.folder, shop);
    await endPhone(tester, phone);
  });

  for (final MapEntry(key: name, value: screen) in iPhones.entries) {
    testWidgets('choices, dividers and Start chat line up on $name', (
      tester,
    ) async {
      final phone = await openNewChat(
        tester,
        _fake(manyFolders()),
        size: screen.size,
        insets: screen.insets,
        brightness: .light,
      );
      await pickRow(tester, 'Codex');
      await pickRow(tester, 'seeds', '/Users/me/play');
      await tester.ensureVisible(find.byType(PhoneGroup).first);
      await tester.pumpAndSettle();
      final rows = find.byType(PhoneChoice);
      final card = tester.getRect(rows.first);
      final line = NushiTheme.of(tester.element(rows.first)).t.line;
      final dividers = find.descendant(
        of: find.byType(PhoneGroup),
        matching: find.byWidgetPredicate(
          (w) => w is ColoredBox && w.color == line,
        ),
      );
      expect(dividers, findsWidgets);
      for (final parts in [rows, dividers]) {
        for (final part in tester.widgetList<Widget>(parts)) {
          final rect = tester.getRect(find.byWidget(part));
          expect((rect.left, rect.right), (card.left, card.right));
        }
      }
      final start = tester.getRect(find.widgetWithText(Button, 'Start chat'));
      expect(start.right, card.right);
      if (screen.size.height > screen.size.width) expect(start.left, card.left);
      await render(tester, find.byType(PhoneApp), 'new_chat_picked_$name');
      await endPhone(tester, phone);
    });
  }

  group('many agents', () {
    testWidgets('three show, in their order, then how many more: another '
        'folder is a tap away with no scroll', (tester) async {
      final (:size, :insets) = iPhones['390']!;
      final fake = _fake(manyFolders());
      expect(fake.agents, hasLength(10));
      final phone = await openNewChat(tester, fake, size: size, insets: insets);
      final all = [for (final a in fake.agents) a.title];
      List<String> shown() => [
        for (final title in all)
          if (choice(title).evaluate().isNotEmpty) title,
      ];
      expect(shown(), all.take(3));
      expect(find.text('7 more agents'), findsOne);
      final other = choice('seeds', '/Users/me/play');
      expect(other.hitTestable(), findsOne);
      await tester.tap(other);
      await tester.pumpAndSettle();
      expect(barSays(tester), 'Claude in /Users/me/play/seeds');

      await tester.tap(find.text('7 more agents'));
      await tester.pumpAndSettle();
      expect(shown(), all);
      final tops = [for (final t in all) tester.getRect(choice(t)).top];
      expect(tops, [...tops]..sort());
      // One picked leaves them all there, where they were.
      await tester.tap(choice('PiG'));
      await tester.pumpAndSettle();
      expect(pickedRows(tester).first, 'PiG');
      expect(shown(), all);
      expect(find.textContaining('more agents'), findsNothing);
      expect([for (final t in all) tester.getRect(choice(t)).top], tops);
      await endPhone(tester, phone);
    });

    testWidgets('the one it opens on is among the three', (tester) async {
      final fake = _fake([
        chat('p', 'pig', 'Stake the beans', folder: shed),
        ...inboxChats(),
      ]);
      final phone = await openNewChat(tester, fake);
      expect(pickedRows(tester).first, 'PiG');
      expect(choice('Claude'), findsOne);
      expect(choice('Codex'), findsOne);
      expect(choice('Ante'), findsNothing);
      // Picking another of them keeps the three.
      await pickRow(tester, 'Codex');
      expect(choice('PiG'), findsOne);
      expect(find.text('7 more agents'), findsOne);
      await endPhone(tester, phone);
    });

    testWidgets('four all show', (tester) async {
      final fake = _fake();
      fake.agents = fake.agents.take(4).toList();
      final phone = await openNewChat(tester, fake);
      expect(find.textContaining('more agents'), findsNothing);
      for (final a in fake.agents) {
        expect(choice(a.title), findsOne);
      }
      await endPhone(tester, phone);
    });
  });

  testWidgets('the bar says the folder’s path, or as much of its end as fits, '
      'and all of it to a screen reader', (tester) async {
    final phone = await openNewChat(
      tester,
      _fake(),
      size: const Size(320, 568),
    );
    for (final (path, says) in [
      ('/Users/me/shed/', '/Users/me/shed'),
      ('/', '/'),
      ('/Users/me/work/clients/orchard/north/seeds', '…/orchard/north/seeds'),
      (
        '/Users/me/greenhouse-heating-and-ventilation-controls',
        'greenhouse-heating-and-ventilation-controls',
      ),
    ]) {
      await tester.enterText(find.byType(TextField), path);
      await tester.pumpAndSettle();
      expect(barSays(tester), 'Claude in $says');
      final whole = path.length > 1 && path.endsWith('/')
          ? path.substring(0, path.length - 1)
          : path;
      expect(find.bySemanticsLabel('Claude in $whole'), findsOne);
    }
    await endPhone(tester, phone);
  });

  for (final (how, scale, bold) in [
    ('', 1.0, false),
    (' in large text', 2.0, false),
    (' in bold', 1.0, true),
  ]) {
    testWidgets('the end of the path the bar says is never cut where it fits'
        '$how', (tester) async {
      final phone = await openNewChat(tester, _fake(), scale: scale);
      tester.platformDispatcher.accessibilityFeaturesTestValue =
          FakeAccessibilityFeatures(disableAnimations: true, boldText: bold);
      const path = '/Users/me/play/orchard/pears';
      await tester.enterText(find.byType(TextField), path);
      final said = <String>{};
      // Each width a little more, on its side too: past every place where
      // one more folder fits.
      for (var width = 320.0; width <= 860; width += 3) {
        tester.view.physicalSize =
            Size(width, 480) * tester.view.devicePixelRatio;
        await tester.pump();
        final words = find.descendant(
          of: find.byType(StartBar),
          matching: find.byType(RichText),
        );
        final line = tester.renderObject<RenderParagraph>(words.first);
        final says = line.text.toPlainText();
        expect(says, startsWith('Claude in '));
        expect(says, endsWith('pears'));
        expect(line.didExceedMaxLines, isFalse, reason: '"$says" at $width');
        said.add(says);
      }
      expect(said.length, greaterThan(1), reason: 'some of it left out');
      expect(find.bySemanticsLabel('Claude in $path'), findsOne);
      await endPhone(tester, phone);
    });
  }

  testWidgets('what is picked is said to a screen reader', (tester) async {
    final semantics = tester.ensureSemantics();
    final phone = await openNewChat(tester, _fake());
    for (final (label, picked) in [('Claude', true), ('Codex', false)]) {
      expect(
        tester.getSemantics(choice(label)),
        isSemantics(isSelected: picked, isInMutuallyExclusiveGroup: true),
        reason: label,
      );
    }
    semantics.dispose();
    await endPhone(tester, phone);
  });

  testWidgets('older folders are a tap away, and stay picked out of sight', (
    tester,
  ) async {
    final fake = _fake(manyFolders());
    final phone = await openNewChat(tester, fake, size: const Size(320, 568));
    expect(choice('dahlias'), findsNothing);
    await tester.ensureVisible(find.text('3 more folders'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('3 more folders'));
    await tester.pumpAndSettle();
    expect(find.textContaining('more folders'), findsNothing);
    await pickRow(tester, 'dahlias');
    await tester.ensureVisible(find.text('Agent'));
    await tester.pumpAndSettle();
    expect(choice('dahlias').hitTestable(), findsNothing);
    expect(barSays(tester), 'Claude in /Users/me/plots/dahlias');
    await _start(tester);
    expect(fake.started.single.folder, '/Users/me/plots/dahlias');
    await endPhone(tester, phone);
  });

  testWidgets('no folder, then a path typed over the keyboard, then a row '
      'again', (tester) async {
    final fake = _fake(manyFolders());
    final phone = await openNewChat(tester, fake);
    await pickRow(tester, 'No folder');
    expect(barSays(tester), 'Claude, no folder');
    await tester.ensureVisible(find.byType(TextField));
    await tester.pumpAndSettle();
    await tester.showKeyboard(find.byType(TextField));
    await keyboardUp(tester, phone, 0.4);
    expect(find.byType(TextField).hitTestable(), findsOne);
    expect(find.text('Start chat').hitTestable(), findsOne);
    await tester.enterText(find.byType(TextField), ' /Users/me/orchard ');
    await tester.pumpAndSettle();
    expect(pickedRows(tester), ['Claude'], reason: 'no row, but the path');
    expect(barSays(tester), 'Claude in /Users/me/orchard');
    // A row takes over from the path, and puts the keyboard away.
    await pickRow(tester, 'No folder');
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      '',
    );
    expect(tester.testTextInput.isVisible, isFalse);
    expect(pickedRows(tester), ['Claude', 'No folder']);
    await tester.enterText(find.byType(TextField), '/Users/me/orchard');
    await tester.pumpAndSettle();
    await _start(tester);
    expect(fake.started.single.folder, '/Users/me/orchard');
    await endPhone(tester, phone);
  });

  for (final (width, height, scale, keyboard) in const [
    (390.0, 844.0, 1.0, 0.4),
    (320.0, 568.0, 1.0, 0.45),
    (320.0, 568.0, 2.0, 0.45),
    (844.0, 390.0, 1.0, 0.52),
    (844.0, 390.0, 2.0, 0.52),
    (667.0, 375.0, 2.0, 0.52),
  ]) {
    testWidgets('Start chat is in reach at ${width.toInt()}×'
        '${height.toInt()}, text ×$scale, with every folder shown and with '
        'the keyboard up', (tester) async {
      final fake = _fake(manyFolders());
      final phone = await openNewChat(
        tester,
        fake,
        size: Size(width, height),
        scale: scale,
      );
      final start = find.text('Start chat').hitTestable();
      expect(start, findsOne);
      expectTextInside(tester, width);
      await tester.ensureVisible(find.text('3 more folders'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('3 more folders'));
      await tester.pumpAndSettle();
      expect(start, findsOne);
      expectTextInside(tester, width);
      // Each row can be scrolled to and picked.
      await tester.ensureVisible(find.text('7 more agents'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('7 more agents'));
      await tester.pumpAndSettle();
      for (final row in ['Deshi', 'dahlias', 'No folder']) {
        await pickRow(tester, row);
        expect(pickedRows(tester), contains(row));
      }
      await tester.ensureVisible(find.byType(TextField));
      await tester.pumpAndSettle();
      await tester.showKeyboard(find.byType(TextField));
      await keyboardUp(tester, phone, keyboard);
      final top = height * (1 - keyboard);
      expect(tester.getRect(start).bottom, lessThan(top));
      final field = find.byType(TextField);
      expect(field.hitTestable(), findsOne);
      final list = tester.getRect(
        find.ancestor(of: field, matching: find.byType(SingleChildScrollView)),
      );
      expect(tester.getRect(field).top, greaterThanOrEqualTo(list.top));
      expect(tester.getRect(field).bottom, lessThanOrEqualTo(list.bottom));
      await endPhone(tester, phone);
    });
  }

  testWidgets('pressed twice, it starts one chat; nothing changes under it '
      'meanwhile', (tester) async {
    final held = Completer<CheckFolderResponse>();
    final fake = _fake()
      ..on((input) => input is CheckFolderRequest ? held.future : null);
    final phone = await openNewChat(tester, fake);
    final at = tester.getCenter(find.text('Start chat'));
    await tester.tapAt(at);
    await tester.tapAt(at); // before the first one is drawn
    await tester.pump();
    expect(find.text('Starting…'), findsOne);
    await tester.tapAt(at);
    await tester.tap(choice('Codex'), warnIfMissed: false);
    await tester.pump();
    expect(pickedRows(tester), ['Claude', 'shed']);
    held.complete(CheckFolderResponse());
    await tester.pumpAndSettle();
    expect(fake.started, hasLength(1));
    expect(find.byType(ChatScreen), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('back while it starts: its chat does not open over the chats', (
    tester,
  ) async {
    final held = Completer<StartChatResponse>();
    final fake = _fake()
      ..on((input) => input is StartChatRequest ? held.future : null);
    final phone = await openNewChat(tester, fake);
    await tester.tap(find.text('Start chat'));
    await tester.pump();
    expect(phone.platform.back(), isTrue);
    await tester.pumpAndSettle();
    held.complete(StartChatResponse(chatId: 'new'));
    await tester.pumpAndSettle();
    expect(find.text('Chats'), findsOne);
    expect(find.byType(ChatScreen), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a start that fails says why and keeps what was picked: Start '
      'chat tries it again', (tester) async {
    final fake = _fake()
      ..startError = 'claude: exit status 1'
      ..startWhy = 'Claude needs an update.';
    final phone = await openNewChat(tester, fake);
    await pickRow(tester, 'seeds', '/Users/me/work');
    await _start(tester);
    expect(find.byType(StartFailure), findsOne);
    expect(find.text('Claude needs an update.'), findsOne);
    expect(pickedRows(tester), ['Claude', 'seeds']);
    // It's over the bar, so the button is there for the next try.
    expect(
      tester.getRect(find.byType(ToastCard)).bottom,
      lessThan(tester.getRect(find.byType(StartBar)).top),
    );
    fake.startError = null;
    await _start(tester);
    expect(
      [for (final s in fake.started) (s.agent, s.folder)],
      [('claude', seeds), ('claude', seeds)],
    );
    expect(find.byType(ChatScreen), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('on its side in large text over the keyboard, a failure can '
      'be read and closed', (tester) async {
    final fake = _fake()
      ..startError = 'claude: exit status 1'
      ..startWhy = 'Claude needs an update. Update it on your computer.';
    final phone = await openNewChat(
      tester,
      fake,
      size: const Size(844, 390),
      scale: 2,
    );
    await tester.ensureVisible(find.byType(TextField));
    await tester.showKeyboard(find.byType(TextField));
    await keyboardUp(tester, phone, 0.52);
    await _start(tester);
    expect(tester.getRect(find.byType(ToastCard)).top, greaterThan(0));
    expect(find.text('Start chat').hitTestable(), findsOne);
    await tester.tap(find.byIcon(Icons.close));
    await tester.pumpAndSettle();
    expect(find.byType(StartFailure), findsNothing);
    await endPhone(tester, phone);
  });

  group("a folder's code", () {
    testWidgets('each thing it runs is there whole, and starting anyway '
        'trusts it', (tester) async {
      final fake = _untrusted();
      final phone = await openNewChat(tester, fake);
      await _start(tester);
      expect(find.text('Start Claude here?'), findsOne);
      expect(find.text('MCP server garden (.mcp.json)'), findsOne);
      expect(
        find.text('Hook on SessionStart (.claude/settings.json)'),
        findsOne,
      );
      for (final r in folderRuns) {
        expect(find.text(r.command), findsOne);
      }
      expect(fake.started, isEmpty);
      // The answers stay in reach under a command longer than the screen.
      await tester.pump(Settled.wait);
      await tester.tap(find.text('Start anyway'));
      await tester.pumpAndSettle();
      expect(fake.calls.whereType<TrustFolderRequest>().single.key, 'k');
      expect(fake.started, hasLength(1));
      expect(find.byType(ChatScreen), findsOne);
      await endPhone(tester, phone);
    });

    for (final (how, leave) in <(String, Future<void> Function(WidgetTester))>[
      ('Cancel', (tester) => tester.tap(find.text('Cancel'))),
      ('a tap outside', (tester) => tester.tapAt(const Offset(5, 5))),
    ]) {
      testWidgets('$how is a no, and it can be asked again', (tester) async {
        final fake = _untrusted();
        final phone = await openNewChat(tester, fake);
        await _start(tester);
        await leave(tester);
        await tester.pumpAndSettle();
        expect(find.text('Start Claude here?'), findsNothing);
        expect(fake.calls.whereType<TrustFolderRequest>(), isEmpty);
        expect(fake.started, isEmpty);
        expect(newChatShown, findsOne);
        expect(pickedRows(tester), ['Claude', 'shed']);
        await _start(tester);
        expect(find.text('Start Claude here?'), findsOne);
        await endPhone(tester, phone);
      });
    }

    testWidgets("the browser's back is a no", (tester) async {
      final fake = _untrusted();
      final phone = await openNewChat(tester, fake);
      await _start(tester);
      expect(phone.platform.back(), isTrue);
      await tester.pumpAndSettle();
      expect(find.text('Start Claude here?'), findsNothing);
      expect(fake.calls.whereType<TrustFolderRequest>(), isEmpty);
      expect(fake.started, isEmpty);
      await endPhone(tester, phone);
    });
  });

  testWidgets("the assistant's own folder is not offered", (tester) async {
    final fake = _fake()..assistantOn();
    final phone = await openNewChat(tester, fake);
    expect(phone.daemon!.isAssistantHome(assistantHome), isTrue);
    expect(choice(assistantHome.split('/').last), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('an agent that is not ready says why, and is not what it opens '
      'on', (tester) async {
    final fake = _fake();
    fake.agents.firstWhere((a) => a.name == 'claude')
      ..ready = false
      ..problem = 'Sign in on your computer.';
    final phone = await openNewChat(tester, fake);
    expect(find.text('Sign in on your computer.'), findsOne);
    expect(pickedRows(tester).first, isNot('Claude'));
    await endPhone(tester, phone);
  });
}
