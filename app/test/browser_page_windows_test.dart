import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/browser/browser_page.dart';
import 'package:nushi/browser/browser_page_windows.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/preview/preview_entry.dart';
import 'package:nushi/settings/settings.dart' show localNetworkSites;
import 'package:nushi/web/outside_page.dart';

import 'harness.dart';

const _channel = MethodChannel('nushi/webview');

/// The runner's side of a browser tab's web view, faked: the calls the app
/// made, in order, and whether it makes the web view at all.
class _Runner {
  new(this.tester, {this.made = true, this.history}) {
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(_channel, (
      call,
    ) async {
      final args = (call.arguments as Map).cast<String, Object?>();
      calls.add((call.method, args));
      if (call.method == 'make') {
        id = args['id']! as int;
        if (!made) throw PlatformException(code: 'no-tab');
      }
      if (call.method == 'sites' && refuseSites) {
        throw PlatformException(code: 'sites');
      }
      if (call.method == 'history') {
        if (history == null) throw PlatformException(code: 'history');
        return history;
      }
      return null;
    });
  }

  final WidgetTester tester;
  final bool made;
  final String? history;
  final calls = <(String, Map<String, Object?>)>[];
  int? id;
  bool refuseSites = false;

  /// The calls of [method]'s arguments.
  List<Map<String, Object?>> of(String method) => [
    for (final (m, a) in calls)
      if (m == method) a,
  ];

  /// The runner tells the app [method] of the tab.
  Future<void> tell(String method, [Map<String, Object?> args = const {}]) =>
      tester.binding.defaultBinaryMessenger.handlePlatformMessage(
        _channel.name,
        const StandardMethodCodec().encodeMethodCall(
          MethodCall(method, {'id': id, ...args}),
        ),
        (_) {},
      );
}

/// Chromium's history of two pages, the second on screen.
const _twoPages =
    '{"currentIndex":1,"entries":['
    '{"id":1,"url":"https://site.example/a","title":"A"},'
    '{"id":2,"url":"http://localhost:5173/","title":"B"}]}';

void main() {
  test('a history item is the one Back, Forward or Reload loads', () {
    expect(historyItem(_twoPages, -1), 'https://site.example/a');
    expect(historyItem(_twoPages, 0), 'http://localhost:5173/');
    expect(historyItem(_twoPages, 1), isNull);
    expect(historyItem(_twoPages, -2), isNull);
    expect(() => historyItem('{}', -1), throwsFormatException);
    expect(() => historyItem('not json', -1), throwsFormatException);
  });

  test("WebView2's error statuses say what went wrong", () {
    for (final s in [1, 2, 4, 5]) {
      expect(failureKind(s), PageFailureKind.badCertificate, reason: '$s');
    }
    expect(failureKind(3), PageFailureKind.insecure);
    for (final s in [0, 6, 9, 12, 13, 99]) {
      expect(failureKind(s), PageFailureKind.unreachable, reason: '$s');
    }
    expect(failureReason(2), 'The certificate has expired.');
    expect(failureReason(99), 'The page didn’t load.');
  });

  testWidgets('it tells the runner the sites let through before its first '
      'load, and again as they change', (tester) async {
    final runner = _Runner(tester);
    localNetworkSites.value = {'dev.example', 'bad host'};
    final tab = BrowserTab();
    final host = WindowsTab(tab);
    addTearDown(host.dispose);
    await host.open(Uri.parse('http://localhost:3000/'));
    expect([for (final (m, _) in runner.calls) m], ['make', 'sites', 'open']);
    expect(runner.of('make').single['tab'], isTrue);
    expect(runner.of('sites').single['hosts'], ['dev.example']);
    expect(runner.of('open').single['url'], 'http://localhost:3000/');
    expect(tab.address.value, 'http://localhost:3000/');

    localNetworkSites.value = {'dev.example', 'other.example'};
    await tester.pump();
    expect(runner.of('sites').last['hosts'], ['dev.example', 'other.example']);
  });

  testWidgets('a file, a script and a user name are no page to open', (
    tester,
  ) async {
    final runner = _Runner(tester);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    for (final url in [
      'file:///C:/Users/someone/a.html',
      'javascript:alert(1)',
      'https://bank.example@evil.example/',
    ]) {
      await host.open(Uri.parse(url));
    }
    expect(runner.of('open'), isEmpty);
  });

  testWidgets('the address moves as loads commit; the page moves it only '
      'within its origin', (tester) async {
    final runner = _Runner(tester);
    final tab = BrowserTab();
    final host = WindowsTab(tab);
    addTearDown(host.dispose);
    await host.open(Uri.parse('https://site.example/'));
    await runner.tell('committed', {'url': 'https://site.example/'});
    await runner.tell('changed', {'url': 'https://site.example/#part'});
    expect(tab.address.value, 'https://site.example/#part');
    await runner.tell('changed', {'url': 'https://other.example/'});
    expect(tab.address.value, 'https://site.example/#part');
    await runner.tell('moved', {
      'title': 'A site',
      'back': true,
      'forward': false,
    });
    expect(tab.title.value, 'A site');
    expect(host.canBack.value, isTrue);
    expect(host.canForward.value, isFalse);
  });

  testWidgets('a download or blocked redirect leaves the address on the '
      'page still in sight', (tester) async {
    final runner = _Runner(tester);
    final tab = BrowserTab();
    final host = WindowsTab(tab);
    addTearDown(host.dispose);
    const page = 'http://site.example/';
    const file = 'https://files.example/download';
    const next = 'https://next.example/';
    await host.open(Uri.parse(page));
    await runner.tell('committed', {'url': page});

    await host.open(Uri.parse(file));
    await runner.tell('started');
    expect(tab.address.value, page);
    await runner.tell('failed', {'url': file, 'status': 9});
    await runner.tell('download', {'url': file});
    expect(tab.address.value, page);

    await host.open(Uri.parse(next));
    await runner.tell('started');
    await runner.tell('blocked', {'url': 'http://localhost:3000/'});
    expect(tab.address.value, page);
    await host.open(Uri.parse(next));
    await runner.tell('committed', {'url': next});
    expect(tab.address.value, next);
  });

  testWidgets('a failure hides the native window until a load starts', (
    tester,
  ) async {
    final runner = _Runner(tester);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    await host.open(Uri.parse('https://site.example/'));
    await tester.pumpWidget(themed(Builder(builder: host.view)));
    await tester.pump();
    expect(runner.of('bounds').last['visible'], isTrue);

    await runner.tell('failed', {'url': 'https://site.example/', 'status': 5});
    await tester.pump();
    expect(runner.of('bounds').last['visible'], isFalse);
    await runner.tell('started');
    await tester.pump();
    expect(runner.of('bounds').last['visible'], isTrue);
  });

  testWidgets('a failed change of allowed sites closes the old page '
      'and keeps the explanation in sight', (tester) async {
    final runner = _Runner(tester);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    await host.open(Uri.parse('https://site.example/'));
    await runner.tell('committed', {'url': 'https://site.example/'});
    runner.refuseSites = true;
    localNetworkSites.value = {'other.example'};
    await tester.pump();
    expect(runner.of('close'), hasLength(1));
    await runner.tell('started');
    await host.open(Uri.parse('https://next.example/'));
    expect(runner.of('open'), hasLength(1));
    expect(host.failed.value?.reason, contains('local network'));
  });

  testWidgets('a failure says why, until the next load starts; a download '
      'is none', (tester) async {
    final runner = _Runner(tester);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    await host.open(Uri.parse('https://site.example/'));
    await runner.tell('failed', {'url': 'https://site.example/', 'status': 5});
    expect(host.failed.value, (
      kind: PageFailureKind.badCertificate,
      reason: 'The certificate isn’t trusted.',
      url: 'https://site.example/',
    ));
    await runner.tell('started');
    expect(host.failed.value, isNull);

    await runner.tell('failed', {'url': 'https://site.example/f', 'status': 9});
    await runner.tell('download', {'url': 'https://site.example/f'});
    expect(host.failed.value, isNull);
  });

  testWidgets('a local address refused is said each time', (tester) async {
    final runner = _Runner(tester);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    final said = <Uri?>[];
    host.blockedLocal.addListener(() => said.add(host.blockedLocal.value));
    await host.open(Uri.parse('https://site.example/'));
    for (var i = 0; i < 2; i++) {
      await runner.tell('blocked', {'url': 'http://127.0.0.1:8080/'});
    }
    expect(said.whereType<Uri>(), [
      Uri.parse('http://127.0.0.1:8080/'),
      Uri.parse('http://127.0.0.1:8080/'),
    ]);
  });

  testWidgets('Back names the history item it goes to; with none it does '
      'nothing', (tester) async {
    final runner = _Runner(tester, history: _twoPages);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    await host.open(Uri.parse('http://localhost:5173/'));
    await host.back();
    expect(runner.of('step').single, {
      'id': runner.id,
      'by': -1,
      'url': 'https://site.example/a',
    });
    await host.forward();
    expect(runner.of('step'), hasLength(1), reason: 'nothing forward');
  });

  testWidgets('Reload before any load opens the address; after one, the '
      'page itself, unasked when WebView2 names no item', (tester) async {
    final runner = _Runner(tester);
    final tab = BrowserTab('https://site.example/');
    final host = WindowsTab(tab);
    addTearDown(host.dispose);
    await host.reload();
    expect(runner.of('open').single['url'], 'https://site.example/');
    await runner.tell('committed', {'url': 'https://site.example/'});
    await host.reload();
    expect(runner.of('step').single, {'id': runner.id, 'by': 0});
  });

  testWidgets('without the runtime it is the placeholder, and loads '
      'nothing', (tester) async {
    final runner = _Runner(tester, made: false);
    final host = WindowsTab(BrowserTab());
    addTearDown(host.dispose);
    await host.open(Uri.parse('https://site.example/'));
    await tester.pumpWidget(themed(Builder(builder: host.view)));
    await tester.pump();
    expect(find.byType(OutsideView), findsOneWidget);
    expect(find.text('site.example'), findsOneWidget);
    expect(runner.of('open'), isEmpty);
    expect(host.failed.value, isNull);
  });
}
