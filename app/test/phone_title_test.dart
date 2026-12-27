import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/artifacts_screen.dart';
import 'package:nushi/phone/chat_sheet.dart';
import 'package:nushi/phone/phone_title.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/worktrees/worktree.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// The phone's chat bar: the chat's title over the project and branch it's
// of, in the middle; one line where the screen is short; nothing of the
// assistant's home; and the whole of what it cuts in the chat's ⋯.

/// What the title says the chat is of, in one text.
Finder _under(String words) => find.descendant(
  of: find.byType(PhoneTitle),
  matching: find.textContaining(words, findRichText: true),
);

Finder _title(String words) =>
    find.descendant(of: find.byType(PhoneTitle), matching: find.text(words));

void main() {
  setUpAll(loadFonts);

  testWidgets('the title is over the project and the branch, in the middle, '
      'with no path', (tester) async {
    final (phone, _) = await openFern(tester);
    final title = tester.getRect(_title('Water the ferns on time'));
    final under = tester.getRect(_under('fernery'));
    expect(title.center.dx, closeTo(195, 1));
    expect(under.center.dx, closeTo(195, 1));
    expect(under.top, greaterThanOrEqualTo(title.bottom - 1));
    expect(_under('quiet-moss'), findsOne);
    expect(_under('/'), findsNothing);
    expect(_under('.worktrees'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a new chat keeps the project in the title and hides its '
      'folder and worktree row over the keyboard', (tester) async {
    final (phone, _) = await openFern(
      tester,
      c: fernChat(status: fernIdle()),
      items: const [],
      still: false,
    );
    final bar = find.byType(NewChatBar);
    final folder = tester.state(bar);
    await write(tester, 'Try the sprinkler');
    final field = tester.state(find.byType(EditableText));
    phone.platform.keyboard.value = 336;
    await tester.pump();
    expect(bar, findsNothing);
    await tester.pumpAndSettle();
    expect(_under('fernery'), findsOne);
    expect(tester.state(find.byType(EditableText)), same(field));
    phone.platform.keyboard.value = 0;
    await tester.pumpAndSettle();
    expect(tester.state(bar), same(folder));
    expect(fernState(phone).draft.text.text, 'Try the sprinkler');
    await endPhone(tester, phone);
  });

  testWidgets('a chat in no worktree has its project alone, one in no folder '
      'says so', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: chat('f', 'claude', 'Label the pots', folder: '/Users/me/play/pots'),
    );
    expect(_under('pots'), findsWidgets);
    expect(
      find.descendant(
        of: find.byType(PhoneTitle),
        matching: find.byIcon(Icons.account_tree_outlined),
      ),
      findsNothing,
    );
    fake.emit(
      EventsResponse(
        chat: chat('f', 'claude', 'Label the pots')..scratch = true,
      ),
    );
    await tester.pumpAndSettle();
    expect(_under('No folder'), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('an archived chat says so before its project', (tester) async {
    final (phone, _) = await openFern(tester, c: fernChat()..archived = true);
    final text = tester
        .widget<RichText>(
          find.descendant(
            of: find.byType(PhoneTitle),
            matching: find.textContaining('Archived', findRichText: true),
          ),
        )
        .text
        .toPlainText(includePlaceholders: false);
    expect(text.indexOf('Archived'), lessThan(text.indexOf('fernery')));
    await endPhone(tester, phone);
  });

  for (final (size, scale) in const [
    (Size(320, 568), 1.0),
    (Size(320, 568), 2.0),
    (Size(390, 844), 1.6),
    (Size(812, 375), 1.0),
  ]) {
    testWidgets('a long title leaves the buttons their room, '
        '${size.width.round()} wide at $scale', (tester) async {
      const long =
          'Water the ferns on time however many hours the clocks go back';
      final (phone, _) = await openFern(
        tester,
        c: fernChat(title: long),
        items: [
          ...fernItems(),
          for (var i = 0; i < 12; i++) wrote('w$i', 'notes/bed$i.md'),
        ],
        size: size,
        scale: scale,
      );
      final title = tester.getRect(find.byType(PhoneTitle));
      final back = tester.getRect(
        find.ancestor(
          of: find.byIcon(Icons.arrow_back_ios_new),
          matching: find.byType(PhoneIcon),
        ),
      );
      final artifacts = tester.getRect(find.byType(ArtifactsAction));
      final more = tester.getRect(
        find.ancestor(
          of: find.byIcon(Icons.more_horiz),
          matching: find.byType(PhoneIcon),
        ),
      );
      for (final r in [back, artifacts, more]) {
        expect(r.width, greaterThanOrEqualTo(44));
        expect(r.height, greaterThanOrEqualTo(44));
      }
      expect(title.left, greaterThanOrEqualTo(back.right));
      expect(title.right, lessThanOrEqualTo(artifacts.left));
      expect(artifacts.right, lessThanOrEqualTo(more.left));
      expect(title.width, greaterThan(60));

      // Whole in its ⋯.
      await tester.tap(find.bySemanticsLabel('Chat'));
      await tester.pumpAndSettle();
      final whole = find.descendant(
        of: find.byType(ChatSheet),
        matching: find.text(long),
      );
      expect(whole, findsOne);
      expect(tester.widget<Text>(whole).maxLines, isNull);
      await endPhone(tester, phone);
    });
  }

  testWidgets('one line on its side, and over the keyboard on a small phone', (
    tester,
  ) async {
    final (phone, _) = await openFern(tester, size: const Size(812, 375));
    final title = tester.getRect(_title('Water the ferns on time'));
    final under = tester.getRect(_under('fernery'));
    expect(under.center.dy, closeTo(title.center.dy, 2));
    await endPhone(tester, phone);
  });

  testWidgets('over the keyboard a small phone keeps the title alone', (
    tester,
  ) async {
    final (phone, _) = await openFern(tester, size: const Size(320, 568));
    expect(_under('fernery'), findsOne);
    phone.platform.keyboard.value = 270;
    await tester.pumpAndSettle();
    expect(_title('Water the ferns on time'), findsOne);
    expect(_under('fernery'), findsNothing);
    phone.platform.keyboard.value = 0;
    await tester.pumpAndSettle();
    expect(_under('fernery'), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets("the assistant's home is in neither its bar nor its ⋯, nor "
      'asked about', (tester) async {
    final fake = FakeDaemon([])..assistantOn();
    final home = fake.chats.single.folder;
    final phone = await startPhone(tester, fake, still: true);
    phone.opening.value = assistantChatId;
    await tester.pumpAndSettle();
    expect(_title('Assistant'), findsOne);
    expect(
      find.descendant(of: find.byType(PhoneTitle), matching: find.byType(Icon)),
      findsNothing,
    );
    await tester.tap(find.bySemanticsLabel('Chat'));
    await tester.pumpAndSettle();
    expect(find.byType(ChatSheet), findsOne);
    expect(find.text('Folder'), findsNothing);
    expect(find.text('Branch'), findsNothing);
    expect(home, isNotEmpty);
    expect(find.textContaining(home), findsNothing);
    expect(fake.calls.whereType<GetFolderStatusRequest>(), isEmpty);
    await endPhone(tester, phone);
  });
}
