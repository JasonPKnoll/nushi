import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/markdown/mermaid_windows.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/native/native_windows.dart';
import 'package:nushi/web/web_page_windows.dart';
import 'package:nushi/web/web_view_windows.dart';

// The Windows runner's web views (windows/runner/web_views.cpp, ADR 0134)
// against the real WebView2, through the Dart that uses them:
// `flutter test integration_test/windows_web_views_test.dart -d windows`
// with NUSHI_DATA naming a throwaway folder (the web views keep their data
// beside it, in `<folder>.WebView2`; without it every test skips rather
// than write beside the user's).
// The diagrams need `make mermaid`'s mermaid.min.js.

final Object _skip = !Platform.isWindows
    ? 'Windows only'
    : Platform.environment['NUSHI_DATA'] == null
    ? 'needs NUSHI_DATA, a throwaway data folder'
    : false;

/// A 1×1 PNG.
const _dot =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGA'
    'WjR9awAAAABJRU5ErkJggg==';

/// A script that reads [path] by a synchronous XHR: its status, or the
/// error's name.
String _xhr(String path) =>
    '(() => { try { const x = new XMLHttpRequest(); '
    "x.open('GET', '$path', false); x.send(); return x.status; } "
    'catch (e) { return e.name; } })()';

/// Waits on the real clock, 20 s at most, until [done] answers non-null.
Future<T> _until<T>(String what, FutureOr<T?> Function() done) async {
  final end = DateTime.now().add(const Duration(seconds: 20));
  while (DateTime.now().isBefore(end)) {
    if (await done() case final T found) return found;
    await Future<void>.delayed(const Duration(milliseconds: 100));
  }
  fail('never: $what');
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();
  native = windowsNative();

  testWidgets(
    "a page shows at its widget's place, loads its folder's files but "
    'reads none, keeps no cookies, and stays put when a script leaves',
    (tester) async {
      final base = Directory.systemTemp.createTempSync('nushi-page-').path;
      addTearDown(() => Directory(base).deleteSync(recursive: true));
      final root = '$base\\root';
      File('$base\\outside.png').writeAsBytesSync(base64Decode(_dot));
      File('$root\\inside.txt')
        ..createSync(recursive: true)
        ..writeAsStringSync('from the root');
      File('$root\\style.css').writeAsStringSync('p { color: rgb(1, 2, 3) }');
      File('$root\\dot.png').writeAsBytesSync(base64Decode(_dot));
      File('$root\\cors.css').writeAsStringSync('b { color: rgb(4, 5, 6) }');
      File('$root\\run.mjs')
          .writeAsStringSync("document.body.dataset.module = 'ran';");
      File('$root\\frame.png').writeAsBytesSync(base64Decode(_dot));
      File('$root\\frame.html').writeAsStringSync(
        '<img src="frame.png"><script>onload = () => '
        'parent.postMessage(document.images[0].naturalWidth, "*")</script>',
      );
      final page = '$root\\docs\\page one.html';
      File(page)
        ..createSync(recursive: true)
        ..writeAsStringSync(
          '<!doctype html><title>ok</title> '
          '<link rel="stylesheet" href="../style.css"><p>A page</p> '
          '<img id="dot" src="../dot.png"> '
          // An opaque frame needs its own requests filtered too.
          '<script>onmessage = e => window.frameWidth = e.data</script> '
          '<iframe src="../frame.html"></iframe> '
          // CORS requests, which its opaque origin makes cross-origin.
          '<link rel="stylesheet" crossorigin href="../cors.css"><b>B</b> '
          '<script type="module" src="../run.mjs"></script> '
          // Out of the folder, its separator escaped.
          '<img id="out" src="../..%2foutside.png">'
          // It tries to leave on its own, with no click.
          " <script>setTimeout(() => location.href = 'https://example.com/', "
          '12000)</script>',
        );
      final host = WindowsPage();
      addTearDown(host.dispose);
      final left = <String>[];
      host.web.onLeave = left.add;
      await tester.pumpWidget(
        MaterialApp(
          home: Align(
            alignment: Alignment.topLeft,
            child: SizedBox(
              width: 400,
              height: 300,
              child: Builder(builder: host.view),
            ),
          ),
        ),
      );
      expect(await host.web.ready, isTrue);
      await host.load(page, root);
      await tester.pump();
      await _until('the page', () async {
        final title = await host.web.script('document.title');
        return title == 'ok' ? true : null;
      });
      // Laid out at the widget's size, in CSS pixels.
      await _until('its size', () async {
        await tester.pump();
        final w = await host.web.script('window.innerWidth');
        return w == 400 ? true : null;
      });
      // Its style and its picture load; the picture outside doesn't.
      await _until('its style', () async {
        final color = await host.web.script(
          "getComputedStyle(document.querySelector('p')).color",
        );
        return color == 'rgb(1, 2, 3)' ? true : null;
      });
      Future<int> width(String id) => _until('the picture $id', () async {
        final w = await host.web.script(
          "(() => { const i = document.getElementById('$id'); "
          'return i.complete ? i.naturalWidth : null; })()',
        );
        return w is int ? w : null;
      });
      expect(await width('dot'), 1);
      expect(await width('out'), 0);
      await _until('a picture in a sandboxed frame', () async {
        final w = await host.web.script('window.frameWidth');
        return w == 1 ? true : null;
      });
      await _until('its CORS style', () async {
        final color = await host.web.script(
          "getComputedStyle(document.querySelector('b')).color",
        );
        return color == 'rgb(4, 5, 6)' ? true : null;
      });
      await _until('its module', () async {
        final ran = await host.web.script('document.body.dataset.module');
        return ran == 'ran' ? true : null;
      });
      // Its origin is opaque: no cookies, no storage.
      expect(await host.web.script('self.origin'), 'null');
      for (final what in ['document.cookie', 'localStorage.length']) {
        expect(
          await host.web.script(
            '(() => { try { $what; return "read"; } '
            'catch (e) { return e.name; } })()',
          ),
          'SecurityError',
          reason: what,
        );
      }
      // Its script reads no file of the folder, of a type served or not.
      for (final path in [
        '/inside.txt',
        '/style.css',
        '/docs/page%20one.html',
      ]) {
        expect(await host.web.script(_xhr(path)), isNot(200), reason: path);
      }
      final at = await host.web.script('location.href');
      expect('$at', endsWith('/docs/page%20one.html'));
      // Past ExecuteScript's own user activation (5 s) and the page's leave.
      await Future<void>.delayed(const Duration(seconds: 15));
      expect(await host.web.script('location.href'), at);
      expect(left, isEmpty, reason: "the page's own script is no click");
    },
    skip: _skip != false,
  );

  testWidgets('a diagram comes out as a PNG; a broken one says why', (
    tester,
  ) async {
    final mermaid = File('${mermaidFolder()}\\mermaid.min.js');
    if (!mermaid.existsSync()) {
      markTestSkipped('needs make mermaid');
      return;
    }
    const diagrams = WindowsDiagrams();
    final drawn = await diagrams.draw(
      'flowchart LR\n  A[Start] --> B{Is it?}\n  B -->|Yes| C[OK]',
      dark: false,
      width: 600,
      background: const ui.Color(0xFFFFFFFF),
      foreground: const ui.Color(0xFF000000),
    );
    expect(drawn.error, '');
    expect(drawn.png!.sublist(1, 4), 'PNG'.codeUnits);
    expect(drawn.width, greaterThan(100));
    final codec = await ui.instantiateImageCodec(drawn.png!);
    final image = (await codec.getNextFrame()).image;
    expect(image.width, greaterThanOrEqualTo(drawn.width.floor()));
    final broken = await diagrams.draw(
      'flowchart LR\n  A -->',
      dark: true,
      width: 600,
      background: const ui.Color(0xFF000000),
      foreground: const ui.Color(0xFFFFFFFF),
    );
    expect((broken.png, broken.retry), (null, false));
    expect(broken.error, isNotEmpty);
    // A chain taller than a canvas may be (32767 pixels): drawn smaller,
    // not blank.
    final tall = await diagrams.draw(
      [
        'flowchart TB',
        for (var i = 0; i < 450; i++) '  n$i --> n${i + 1}',
      ].join('\n'),
      dark: false,
      width: 600,
      background: const ui.Color(0xFFFFFFFF),
      foreground: const ui.Color(0xFF000000),
    );
    expect(tall.error, '');
    expect(tall.height, greaterThan(32767));
    final tallImage = (await (await ui.instantiateImageCodec(
      tall.png!,
    )).getNextFrame()).image;
    expect(tallImage.height, lessThanOrEqualTo(16384));
    expect(tallImage.height, greaterThan(1000));
  }, skip: _skip != false);
}
